package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.mau.fi/util/retryafter"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/format"
	"slopement/model"
)

// serverPins is the room's pinned events as the server has them now. A room
// that never had any has none (M_NOT_FOUND is an empty list, not an error).
func (s *Source) serverPins(ctx context.Context, room string) ([]id.EventID, error) {
	var content event.PinnedEventsEventContent
	err := s.cli.StateEvent(ctx, id.RoomID(room), event.StatePinnedEvents, "", &content)
	if err != nil {
		if errors.Is(err, mautrix.MNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return content.Pinned, nil
}

// RefreshPins asks the server for a room's pins and for the pinned messages
// this app does not hold (older than what it loaded, or from before a cache
// that never learned of them): the sync only tells of a pin when it changes,
// so a resumed sync can never say what was pinned before. Once per room per
// run (with a cooldown on transient failure), and again when the room's
// pins change. UI thread; the work is off it.
func (s *Source) RefreshPins(room string) {
	if s.cli == nil || s.update == nil {
		return
	}
	r, ok := s.rooms[room]
	if !ok || r.pinWriteTail != nil {
		return
	}
	now := time.Now()
	if r.pinsCurrent && !r.pinEventsRetryAt.IsZero() && !now.Before(r.pinEventsRetryAt) {
		r.pinEventsRetryAt = time.Time{}
		go s.fetchPinEvents(r, r.pinRevision, r.pinned, 0)
	}
	if r.pinsAsked || now.Before(r.pinListRetryAt) {
		return
	}
	r.pinsAsked = true
	revision := r.pinRevision
	go func() {
		pins, err := retryPinRead(context.Background(), func(ctx context.Context) ([]id.EventID, error) {
			return s.serverPins(ctx, room)
		})
		s.post(func() {
			if s.rooms[room] != r || r.pinRevision != revision {
				return // a sync or local pin change already supplied a newer list
			}
			if err == nil {
				s.setPins(r, "", pinIDs(pins))
			} else if at := pinRetryAt(err); !at.IsZero() {
				r.pinsAsked, r.pinListRetryAt = false, at
			}
		})
	}()
}

func pinIDs(pins []id.EventID) []string {
	list := make([]string, len(pins))
	for i, p := range pins {
		list[i] = p.String()
	}
	return list
}

// setPins takes the list from the server and fetches its missing messages.
// The ordinary pins panel needs only the list, not the state event's ID.
func (s *Source) setPins(r *room, stateID id.EventID, pins []string) {
	if stateID != "" && stateID == r.redactedPinState {
		pins = nil
	}
	r.resetPinConfirmation()
	r.pinStateID = stateID
	r.pinListRetryAt, r.pinEventsRetryAt = time.Time{}, time.Time{}
	r.pinned, r.pinsAsked, r.pinsCurrent = pins, true, true
	r.pinRevision++
	s.markDirty(r.id)
	if s.cli != nil && len(pins) != 0 {
		go s.fetchPinEvents(r, r.pinRevision, pins, 0)
	}
}

func (r *room) invalidatePins() {
	r.resetPinConfirmation()
	r.pinsAsked, r.pinsCurrent = false, false
	r.pinListRetryAt, r.pinEventsRetryAt = time.Time{}, time.Time{}
	r.pinRevision++
}

func (r *room) resetPinConfirmation() {
	r.confirmedPin = model.Event{}
	r.pinCheckRetryAt = time.Time{}
	r.pinCheckRedactions = nil
	if r.pinConfirmation != nil {
		r.pinConfirmation()
		r.pinConfirmation = nil
	}
}

func (s *Source) redactPinState(r *room, target id.EventID) {
	if r.pinCheckRedactions != nil {
		r.pinCheckRedactions[target] = struct{}{}
	}
	if target != "" && target == r.pinStateID {
		r.redactedPinState = target
		s.setPins(r, target, nil)
	}
}

// A locally observed redaction or edit dominates any in-flight response.
func (r *room) rejectPinConfirmation(pid string) {
	if len(r.pinned) == 1 && r.pinned[0] == pid && r.pinConfirmation != nil {
		r.confirmedPin = model.Event{}
		r.pinCheckRedactions = nil
		r.pinConfirmation() // keep the guard set for this list revision
	}
}

// ConfirmedPin is for room actions, not the ordinary pin panel. Never use a
// timeline/cache event as positive evidence, even when the pin list is fresh.
func (s *Source) ConfirmedPin(room string) (model.Event, bool) {
	r := s.rooms[room]
	if r == nil || !r.postingRestricted || !r.pinsCurrent || r.pinWriteTail != nil || len(r.pinned) != 1 {
		return model.Event{}, false
	}
	pid := r.pinned[0]
	if len(r.pendingMutations[pid]) != 0 || len(r.pendingMutations[r.pinStateID.String()]) != 0 {
		return model.Event{}, false
	}
	if !validPinEventID(pid) {
		return model.Event{}, false
	}
	if cached, ok := r.pinEvents[pid]; ok && (cached.ID == "" || cached.Edited) {
		return model.Event{}, false
	}
	if _, edited := r.edits[pid]; edited {
		return model.Event{}, false
	}
	if i := r.indexOf(pid); i >= 0 && r.events[i].Edited {
		return model.Event{}, false
	}
	if r.pinConfirmation == nil && !time.Now().Before(r.pinCheckRetryAt) && s.cli != nil && s.update != nil {
		ctx, cancel := context.WithCancel(context.Background())
		r.pinConfirmation = cancel
		r.pinCheckRedactions = make(map[id.EventID]struct{})
		go s.confirmPin(ctx, r, r.pinRevision, pid)
	}
	if r.confirmedPin.ID != pid {
		return model.Event{}, false
	}
	// A Megolm replacement announces its target outside the ciphertext.
	// Only its real sender can edit the declaration. While it is locked,
	// neither the old action nor any route from the ciphertext is usable.
	for _, raw := range r.raw {
		if raw.evt.Sender.String() == r.confirmedPin.Sender {
			if enc := raw.evt.Content.AsEncrypted(); enc != nil && enc.RelatesTo != nil &&
				enc.RelatesTo.Type == event.RelReplace && enc.RelatesTo.EventID.String() == pid {
				return model.Event{}, false
			}
		}
	}
	return r.confirmedPin, true
}

func (s *Source) readPinDeclaration(ctx context.Context, room, pid string) (model.Event, error) {
	evt, err := s.cli.GetEvent(ctx, id.RoomID(room), id.EventID(pid))
	if err != nil {
		return model.Event{}, err
	}
	if evt == nil || evt.ID.String() != pid || evt.StateKey != nil || evt.Sender == "" ||
		(evt.RoomID != "" && evt.RoomID.String() != room) || evt.Unsigned.RedactedBecause != nil ||
		evt.Unsigned.Relations.GetLatestEdit() != nil || evt.Content.ParseRaw(evt.Type) != nil {
		return model.Event{}, nil // untrusted or unsupported: don't retry
	}
	evt.RoomID = id.RoomID(room)
	if evt.Type == event.EventEncrypted {
		enc := evt.Content.AsEncrypted()
		if s.helper == nil || enc.Algorithm != id.AlgorithmMegolmV1 || enc.SessionID == "" || len(enc.MegolmCiphertext) == 0 ||
			(enc.RelatesTo != nil && enc.RelatesTo.Type == event.RelReplace) {
			return model.Event{}, nil
		}
		evt = s.decryptFetched(ctx, evt)
		if evt == nil {
			return model.Event{}, errPinLocked
		}
	}
	if evt.Type != event.EventMessage {
		return model.Event{}, nil
	}
	c := evt.Content.AsMessage()
	if (c.MsgType != event.MsgText && c.MsgType != event.MsgNotice) ||
		(c.RelatesTo != nil && c.RelatesTo.Type == event.RelReplace) {
		return model.Event{}, nil
	}
	return textEvent(s.me.ID, evt), nil
}

func (s *Source) confirmPin(ctx context.Context, expected *room, revision uint64, pid string) {
	room := expected.id
	var state *pinStateSnapshot
	ev, err := retryPinRead(ctx, func(ctx context.Context) (model.Event, error) {
		state = nil
		ev, err := s.readPinDeclaration(ctx, room, pid)
		if err != nil || ev.ID == "" || ev.ReplyTo != "" || ev.ThreadRoot != "" {
			return model.Event{}, err
		}
		var doc *format.Node
		if ev.Formatted != "" {
			doc = format.ParseHTML(ev.Formatted)
		} else {
			doc = format.ParseRoomLink(ev.Body)
		}
		if _, route, _ := format.RoomLinkAnchor(doc); route == "" {
			return model.Event{}, nil
		}
		// Retry the pair, not just state: an event from before an error
		// might gain a redaction or replacement during backoff.
		state, err = s.canonicalPinState(ctx, room)
		if err != nil {
			return model.Event{}, err
		}
		return ev, nil
	})
	s.post(func() {
		if r := s.rooms[room]; r == expected && r.pinRevision == revision && ctx.Err() == nil {
			redactions := r.pinCheckRedactions
			r.pinCheckRedactions = nil
			if at := pinRetryAt(err); !at.IsZero() {
				r.resetPinConfirmation()
				r.pinCheckRetryAt = at
				return
			}
			if err != nil || state == nil {
				return
			}
			_, redactedInFlight := redactions[state.id]
			switch {
			case state.id == "":
				s.setPins(r, "", nil) // the server has no pin state
			case state.redacted || redactedInFlight || state.id == r.redactedPinState:
				r.redactedPinState = state.id
				s.setPins(r, state.id, nil)
			case state.pins == nil:
				return // invalid payload: keep the ordinary list, never confirm a link
			case len(state.pins) == 1 && state.pins[0].String() == pid:
				r.pinStateID, r.confirmedPin = state.id, ev
			default:
				// A fresh list can disprove the shortcut and still be valid
				// pin state. Don't leave the older list in the ordinary panel.
				s.setPins(r, state.id, pinIDs(state.pins))
			}
		}
	})
}

func validPinEventID(s string) bool {
	return len(s) >= 2 && strings.HasPrefix(s, "$") && !strings.ContainsAny(s, " 	\r\n")
}

type pinStateSnapshot struct {
	id       id.EventID
	pins     []id.EventID // nil for an existing, unreadable list
	redacted bool
}

// The standard content-only endpoint can't identify the state event that
// supplied the pin. Read full state only for a real declaration candidate.
// Do not use Client.State here: it replaces cached members and other state,
// potentially overwriting a newer sync while this response is in flight.
func (s *Source) canonicalPinState(ctx context.Context, room string) (*pinStateSnapshot, error) {
	var state []struct {
		ID       id.EventID      `json:"event_id"`
		Type     string          `json:"type"`
		StateKey *string         `json:"state_key"`
		RoomID   id.RoomID       `json:"room_id"`
		Content  json.RawMessage `json:"content"`
		Unsigned struct {
			RedactedBecause *struct{} `json:"redacted_because"`
		} `json:"unsigned"`
	}
	_, err := s.cli.MakeFullRequest(ctx, mautrix.FullRequest{
		Method: http.MethodGet, URL: s.cli.BuildClientURL("v3", "rooms", room, "state"),
		ResponseJSON: &state, ResponseSizeLimit: 16 << 20,
	})
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, nil // null is not an authoritative state array
	}
	canonical := &pinStateSnapshot{}
	for _, evt := range state {
		if evt.Type != event.StatePinnedEvents.Type || evt.StateKey == nil || *evt.StateKey != "" {
			continue
		}
		if canonical.id != "" || !validPinEventID(evt.ID.String()) || (evt.RoomID != "" && evt.RoomID.String() != room) {
			return nil, nil
		}
		canonical.id, canonical.redacted = evt.ID, evt.Unsigned.RedactedBecause != nil
		var content map[string]json.RawMessage
		if canonical.redacted || json.Unmarshal(evt.Content, &content) != nil || content == nil {
			continue
		}
		if len(content) == 0 {
			// Redaction strips all fields. Some servers omit unsigned data.
			canonical.redacted = true
			continue
		}
		var pins []id.EventID
		if json.Unmarshal(content["pinned"], &pins) == nil &&
			!slices.ContainsFunc(pins, func(pid id.EventID) bool { return !validPinEventID(pid.String()) }) {
			canonical.pins = pins
		}
	}
	return canonical, nil
}

var errPinLocked = errors.New("pin still encrypted")

// At most three reads for this revision, with backoff away from rendering.
// A denial, missing event, or invalid response stays unavailable until the
// list changes; only transport failures, server overload, and missing keys retry.
func retryPinRead[T any](parent context.Context, read func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	ctx = context.WithValue(ctx, mautrix.MaxAttemptsContextKey, 1)
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			var zero T
			return zero, err
		}
		res, err := read(ctx)
		delay := pinRetryDelay(err, time.Second<<attempt)
		if delay <= 0 || attempt >= 2 {
			return res, err
		}
		t := time.NewTimer(delay)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return res, err // retain Retry-After if it outlasted our deadline
		}
	}
}

func pinRetryDelay(err error, backoff time.Duration) time.Duration {
	if errors.Is(err, errPinLocked) {
		return 8 * backoff
	}
	var httpErr mautrix.HTTPError
	if errors.As(err, &httpErr) && httpErr.Response != nil {
		res := httpErr.Response
		switch res.StatusCode {
		case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
			http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return max(backoff, retryafter.Parse(res.Header.Get("Retry-After"), backoff))
		}
		if res.StatusCode >= 300 {
			return 0
		}
	}
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) {
		return backoff
	}
	return 0
}

// Exhausted transient reads become eligible again on demand, not on a timer
// or at the next frame. Respect longer Retry-After values as well.
func pinRetryAt(err error) time.Time {
	if delay := pinRetryDelay(err, time.Second); delay > 0 {
		return time.Now().Add(max(30*time.Second, delay))
	}
	return time.Time{}
}

// decryptFetched decrypts an event this app fetched on its own: with the
// keys it has, else with the session from the server's key backup (as the
// timeline's waiting messages are looked for), else asking the user's other
// devices for it. Nil when it is still locked.
func (s *Source) decryptFetched(ctx context.Context, evt *event.Event) *event.Event {
	if dec, err := s.helper.Decrypt(ctx, evt); err == nil {
		return dec
	}
	enc := evt.Content.AsEncrypted()
	if enc == nil {
		return nil
	}
	if s.verify != nil {
		if key := s.verify.savedBackupKey(); key != nil {
			if info, err := s.cli.GetKeyBackupLatestVersion(ctx); err == nil {
				s.importSession(ctx, info.Version, key, evt.RoomID, enc.SessionID)
				if dec, err := s.helper.Decrypt(ctx, evt); err == nil {
					return dec
				}
			}
		}
	}
	s.helper.RequestSession(ctx, evt.RoomID, enc.SenderKey, enc.SessionID, evt.Sender, enc.DeviceID)
	return nil
}

// pinRetries is how often a pin that is still locked is looked at again,
// seconds apart, before the next time the room opens does.
const pinRetries = 4

func (s *Source) fetchPinEvents(expected *room, revision uint64, pins []string, try int) {
	room := expected.id
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	stillLocked := false
	var retryAt time.Time
	defer func() {
		if stillLocked && try < pinRetries {
			time.AfterFunc(8*time.Second, func() { s.fetchPinEvents(expected, revision, pins, try+1) })
			return
		}
		if stillLocked {
			if at := pinRetryAt(errPinLocked); at.After(retryAt) {
				retryAt = at
			}
		}
		if !retryAt.IsZero() {
			s.post(func() {
				if r := s.rooms[room]; r == expected && r.pinRevision == revision {
					r.pinEventsRetryAt = retryAt
				}
			})
		}
	}()
	for _, pid := range pins {
		held := make(chan bool, 1)
		s.post(func() {
			r := s.rooms[room]
			if r != expected || r.pinRevision != revision {
				held <- true // this request is no longer current
				return
			}
			// Held in the timeline, or fetched and readable; one fetched but
			// still locked is looked for again.
			e, have := r.pinEvents[pid]
			held <- r.indexOf(pid) >= 0 || (have && e.Kind != model.EventUndecryptable)
		})
		select {
		case alreadyHeld := <-held:
			if alreadyHeld {
				continue
			}
		case <-ctx.Done():
			return
		}
		locked := false
		evt, err := retryPinRead(ctx, func(ctx context.Context) (*event.Event, error) {
			return s.cli.GetEvent(ctx, id.RoomID(room), id.EventID(pid))
		})
		if at := pinRetryAt(err); at.After(retryAt) {
			retryAt = at
		}
		if err != nil || evt == nil || evt.ID.String() != pid || evt.Unsigned.RedactedBecause != nil ||
			(evt.RoomID != "" && evt.RoomID.String() != room) {
			continue // gone, or not readable by this account
		}
		evt.RoomID = id.RoomID(room)
		if err := evt.Content.ParseRaw(evt.Type); err != nil && evt.Type != event.EventEncrypted {
			continue
		}
		if evt.Type == event.EventEncrypted && s.helper != nil {
			if dec := s.decryptFetched(ctx, evt); dec != nil {
				evt = dec
				evt.RoomID = id.RoomID(room)
			} else {
				locked = true
			}
		}
		var ev model.Event
		switch evt.Type {
		case event.EventMessage, event.EventSticker:
			c := evt.Content.AsMessage()
			if c == nil || (c.MsgType == "" && c.Body == "") {
				continue
			}
			ev = textEvent(s.me.ID, evt)
		case event.EventEncrypted:
			ev = undecryptable(evt) // shows as waiting for its keys
			locked = true
		default:
			continue
		}
		if locked {
			stillLocked = true
		}
		s.post(func() {
			if r := s.rooms[room]; r == expected && r.pinRevision == revision {
				if old, ok := r.pinEvents[ev.ID]; ok && old.ID == "" {
					return // redacted while the fetch was in flight
				}
				if r.pinEvents == nil {
					r.pinEvents = map[string]model.Event{}
				}
				r.pinEvents[ev.ID] = ev
				s.markDirty(room)
			}
		})
	}
}

// An empty entry keeps a redacted pin hidden even if a fetch is in flight.
func (r *room) hideRedactedPin(id string) {
	if _, ok := r.pinEvents[id]; !ok && !slices.Contains(r.pinned, id) {
		return
	}
	if r.pinEvents == nil {
		r.pinEvents = map[string]model.Event{}
	}
	r.pinEvents[id] = model.Event{}
	r.rejectPinConfirmation(id)
}

// PinnedEvents are a room's pinned messages in the order they were pinned:
// as the timeline holds them (with their edits and reactions), or as they
// were fetched. Pins not fetched yet are left out until they arrive. UI
// thread.
func (s *Source) PinnedEvents(room string) []model.Event {
	r, ok := s.rooms[room]
	if !ok || len(r.pinned) == 0 {
		return nil
	}
	var out []model.Event
	for _, pid := range r.pinned {
		cached, have := r.pinEvents[pid]
		if have && cached.ID == "" {
			continue
		}
		if i := r.indexOf(pid); i >= 0 {
			ev := r.events[i]
			if r.displayMutation(&ev) {
				out = append(out, ev)
			}
		} else if have {
			if edit, ok := r.edits[pid]; ok && cached.Kind != model.EventUndecryptable {
				edit.apply(&cached)
			}
			if r.displayMutation(&cached) {
				out = append(out, cached)
			}
		}
	}
	return out
}

var _ model.Pins = (*Source)(nil)
var _ model.ConfirmedPins = (*Source)(nil)
