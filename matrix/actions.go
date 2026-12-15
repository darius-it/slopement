package matrix

import (
	"context"
	"slices"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// Message actions: edit, delete and pin. Each shows its effect at once (the
// message is edited, gone, pinned) and goes to the server after; if the
// server says no, a quiet line in the room says why. The sync's echo then
// confirms what was already shown.

// notice puts a quiet line in a room's timeline: something that did not
// work, said where it happened. It is not an event: it is never stored.
func (s *Source) notice(room, text string) {
	s.post(func() {
		r := s.roomOf(room)
		r.appendEvent(model.Event{ID: localPrefix + "notice-" + s.cli.TxnID(), Room: room, Kind: model.EventSystem,
			Body: text, Time: time.Now()}, "", true)
	})
}

// Optimistic changes are presentation-only until accepted. A refused write
// removes just its own overlay, not an edit/redaction that arrived via sync.
type pendingMutation struct {
	edit   editMark
	redact bool
}

func (r *room) beginMutation(target string, m *pendingMutation) {
	if r.pendingMutations == nil {
		r.pendingMutations = make(map[string][]*pendingMutation)
	}
	r.pendingMutations[target] = append(r.pendingMutations[target], m)
	if len(r.pinned) == 1 && (r.pinned[0] == target || r.pinStateID.String() == target) {
		r.resetPinConfirmation()
	}
}

func (r *room) endMutation(target string, m *pendingMutation) {
	left := slices.DeleteFunc(r.pendingMutations[target], func(other *pendingMutation) bool { return other == m })
	if len(left) == 0 {
		delete(r.pendingMutations, target)
	} else {
		r.pendingMutations[target] = left
	}
}

func (r *room) displayMutation(e *model.Event) bool {
	var latest *pendingMutation
	for _, m := range r.pendingMutations[e.ID] {
		if m.redact {
			return false
		}
		latest = m
	}
	if latest != nil && e.Kind != model.EventUndecryptable && e.Kind != model.EventSystem {
		latest.edit.apply(e)
	}
	return true
}

// Edit replaces the text of one of the user's messages (Markdown in, as
// Send takes it).
func (s *Source) Edit(room, eventID, text string) {
	if s.cli == nil || eventID == "" {
		return
	}
	body := contentOf(text)
	edit := *body
	edit.Body = "* " + body.Body
	if body.FormattedBody != "" {
		edit.FormattedBody = "* " + body.FormattedBody
	}
	edit.NewContent = body
	edit.RelatesTo = (&event.RelatesTo{}).SetReplace(id.EventID(eventID))
	r := s.roomOf(room)
	prior := r.edits[eventID]
	pending := &pendingMutation{edit: editMark{Body: body.Body, Formatted: body.FormattedBody}}
	r.beginMutation(eventID, pending)
	s.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := s.cli.SendMessageEvent(ctx, id.RoomID(room), event.EventMessage, &edit)
		s.post(func() {
			if s.rooms[room] == r {
				r.endMutation(eventID, pending)
				if err == nil && r.edits[eventID] == prior {
					// The response has no server timestamp. Keep the last
					// known timestamp so a later sync can supersede this.
					r.editEvent(eventID, pending.edit.Body, pending.edit.Formatted, prior.TS)
					s.markDirty(room)
				}
			}
		})
		if err != nil {
			s.notice(room, "Could not edit the message: "+plain(err))
		}
	}()
}

// Redact deletes a message: it goes from the timeline at once.
func (s *Source) Redact(room, eventID string) {
	if s.cli == nil || eventID == "" {
		return
	}
	r := s.roomOf(room)
	pending := &pendingMutation{redact: true}
	r.beginMutation(eventID, pending)
	s.changed()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := s.cli.RedactEvent(ctx, id.RoomID(room), id.EventID(eventID))
		s.post(func() {
			if s.rooms[room] == r {
				r.endMutation(eventID, pending)
				if err == nil {
					s.applyRedaction(r, eventID)
				}
			}
		})
		if err != nil {
			s.notice(room, "Could not delete the message: "+plain(err))
		}
	}()
}

// Pin pins a message to the room, or takes its pin away.
func (s *Source) Pin(room, eventID string, on bool) {
	if s.cli == nil || eventID == "" {
		return
	}
	r, ok := s.rooms[room]
	if !ok {
		return
	}
	var pinned []string
	for _, p := range r.pinned {
		if p != eventID {
			pinned = append(pinned, p)
		}
	}
	if on {
		pinned = append(pinned, eventID)
	}
	// Keep the usual optimistic pin UI, but do not promote a URL to a room
	// action until the server has accepted the pin list.
	r.resetPinConfirmation()
	r.pinned, r.pinsAsked, r.pinsCurrent = pinned, true, false
	r.pinRevision++
	revision := r.pinRevision
	// Chain in submission order before launching goroutines; a mutex inside
	// them would serialize requests but would not preserve submission order.
	previous, done := r.pinWriteTail, make(chan struct{})
	r.pinWriteTail = done
	s.markDirty(room)
	s.changed()
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		finish := func(stateID id.EventID, next []id.EventID, err error) {
			s.post(func() {
				if s.rooms[room] != r || r.pinWriteTail != done {
					return
				}
				r.pinWriteTail = nil
				if err == nil && r.pinRevision == revision {
					s.setPins(r, stateID, pinIDs(next))
				} else {
					r.invalidatePins() // no authoritative result; refresh the list
				}
			})
			if err != nil {
				s.notice(room, "Could not change the pins: "+plain(err))
			}
		}
		// Built on what the server has now, not on what this app happens to
		// know: a pin list this device never learned must not be replaced by
		// a list of one.
		current, err := s.serverPins(ctx, room)
		if err != nil {
			finish("", nil, err)
			return
		}
		next := make([]id.EventID, 0, len(current))
		for _, p := range current {
			if p.String() != eventID {
				next = append(next, p)
			}
		}
		if on {
			next = append(next, id.EventID(eventID))
		}
		resp, err := s.cli.SendStateEvent(ctx, id.RoomID(room), event.StatePinnedEvents, "", &event.PinnedEventsEventContent{Pinned: next})
		if err != nil {
			finish("", nil, err)
			return
		}
		finish(resp.EventID, next, nil)
	}()
}

// IsPinned says whether a message is pinned in its room. UI thread.
func (s *Source) IsPinned(room, eventID string) bool {
	if r, ok := s.rooms[room]; ok {
		for _, p := range r.pinned {
			if p == eventID {
				return true
			}
		}
	}
	return false
}

// Pinned lists a room's pinned events, in the order they were pinned. UI
// thread.
func (s *Source) Pinned(room string) []string {
	if r, ok := s.rooms[room]; ok {
		return append([]string(nil), r.pinned...)
	}
	return nil
}

// onPinned is the room's pinned events, as the server has them.
func (s *Source) onPinned(ctx context.Context, evt *event.Event) {
	if evt.StateKey == nil || *evt.StateKey != "" {
		return
	}
	if evt.Unsigned.RedactedBecause != nil {
		s.post(func() {
			r := s.roomOf(evt.RoomID.String())
			r.redactedPinState = evt.ID
			s.setPins(r, evt.ID, nil)
		})
		return
	}
	c, ok := evt.Content.Parsed.(*event.PinnedEventsEventContent)
	if !ok || c == nil {
		return
	}
	pinned := pinIDs(c.Pinned)
	room := evt.RoomID.String()
	s.post(func() {
		s.setPins(s.roomOf(room), evt.ID, pinned)
	})
}

var _ model.Actions = (*Source)(nil)
