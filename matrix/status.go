package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
	"slopement/model"
)

// A person's status, in Matrix terms, is their presence's status message
// (status_msg): free text that FluffyChat and others set, with an emoji at
// its start when the person chose one. The app shows it as emoji and text;
// SetStatus writes it back the same way, so every client agrees.

// isEmojiRune reports a rune that can be part of an emoji: a pictographic
// symbol, a joiner, a variation selector, a skin tone, a flag half or the
// keycap mark.
func isEmojiRune(r rune) bool {
	switch {
	case r == 0x200D, r == 0xFE0F, r == 0x20E3:
		return true
	case r >= 0x1F1E6 && r <= 0x1F1FF, r >= 0x1F3FB && r <= 0x1F3FF:
		return true
	}
	return unicode.Is(unicode.So, r)
}

// parseStatus splits a status message into its emoji and its text: a first
// word made only of emoji is the emoji ("🎧 Focusing" → 🎧, "Focusing"), a
// message that is only emoji is only the emoji, and anything else is text.
func parseStatus(msg string) model.Status {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return model.Status{}
	}
	first, rest, _ := strings.Cut(msg, " ")
	for _, r := range first {
		if !isEmojiRune(r) {
			return model.Status{Text: msg}
		}
	}
	return model.Status{Emoji: first, Text: strings.TrimSpace(rest)}
}

// statusMessage is a status as the status message that carries it.
func statusMessage(st model.Status) string {
	return strings.TrimSpace(st.Emoji + " " + st.Text)
}

// setPresence accepts contact presence, or own presence from a direct GET.
// UI thread.
func (s *Source) setPresence(who, name string, presence model.Presence, msg string, lastActiveAgo int64) {
	status := parseStatus(msg)
	var seen time.Time
	if lastActiveAgo > 0 {
		seen = time.Now().Add(-time.Duration(lastActiveAgo) * time.Millisecond)
	}
	if who == s.me.ID {
		s.me.Presence = presence
		s.setKnownStatus(status)
		s.reconcileStatus()
		return
	}
	p, ok := s.people[who]
	if !ok {
		p = &model.Person{ID: who, Name: name, Contact: true}
		s.people[who] = p
	}
	p.Presence, p.Status = presence, status
	if !seen.IsZero() {
		p.LastSeen = seen
	}
	s.dirtyMeta = true
	s.schedulePersist()
}

func (s *Source) setKnownStatus(st model.Status) {
	st.Until = time.Time{}
	if statusMessage(st) != statusMessage(s.statusKnown) {
		s.statusLocalEnd = false
	}
	s.statusKnown = st
	s.statusCleared = statusMessage(st) == ""
	if s.statusCleared {
		s.statusClearSeen = true
		s.statusLocalEnd = false
	}
}

type statusFields uint8

const (
	statusPresence statusFields = 1 << iota
	statusMetadata
	statusBoth = statusPresence | statusMetadata
)

type ownStatusCheck struct {
	parent                context.Context
	cancel                context.CancelFunc
	timer                 *time.Timer
	fields                statusFields
	inFlight, invalidated bool
	failures              int
}

func (s *Source) statusParent(fallback context.Context) context.Context {
	if s.statusContext != nil {
		return s.statusContext // account lifetime, not a single /sync run
	}
	if fallback != nil {
		return fallback
	}
	return context.Background()
}

func (s *Source) checkOwnStatus(ctx context.Context, fields statusFields) {
	ctx = s.statusParent(ctx)
	if fields == 0 || s.cli == nil || ctx.Err() != nil {
		return
	}
	if s.statusEdit != nil {
		s.statusRecheck |= fields
		return // read after the latest queued write, not before it
	}
	if check := s.statusCheck; check != nil {
		check.fields |= fields
		check.invalidated = check.inFlight
		return
	}
	check := &ownStatusCheck{parent: ctx, fields: fields}
	s.statusCheck = check
	s.readOwnStatus(check)
}

func (s *Source) cancelOwnStatusCheck() {
	if check := s.statusCheck; check != nil {
		if check.cancel != nil {
			check.cancel()
		}
		if check.timer != nil {
			check.timer.Stop()
		}
		s.statusCheck = nil
	}
}

func (s *Source) readOwnStatus(check *ownStatusCheck) {
	if check.parent.Err() != nil {
		s.cancelOwnStatusCheck()
		return
	}
	ctx, cancel := context.WithTimeout(check.parent, 10*time.Second)
	check.cancel = cancel
	check.inFlight, check.invalidated = true, false
	fields, cli := check.fields, s.cli
	go func() {
		defer cancel()
		ctx := mautrix.WithMaxRetries(ctx, 0) // retries are coalesced by this check
		var text model.Status
		var data storedStatus
		var failed statusFields
		if fields&statusMetadata != 0 {
			if err := cli.GetAccountData(ctx, statusData, &data); err != nil && !errors.Is(err, mautrix.MNotFound) {
				failed |= statusMetadata
			}
		}
		if fields&statusPresence != 0 && ctx.Err() == nil {
			p, err := cli.GetPresence(ctx, cli.UserID)
			if err != nil || p == nil {
				failed |= statusPresence
			} else {
				text = parseStatus(p.StatusMsg)
			}
		} else {
			failed |= fields & statusPresence
		}
		s.post(func() {
			if s.statusCheck != check {
				return
			}
			check.inFlight = false
			if check.parent.Err() != nil {
				s.cancelOwnStatusCheck()
				return
			}
			if check.invalidated {
				s.readOwnStatus(check)
				return
			}
			if fields&^failed&statusMetadata != 0 {
				s.setStatusMetadata(data.modelStatus())
				s.statusDataSeen = true
			}
			if fields&^failed&statusPresence != 0 {
				s.setKnownStatus(text)
				s.statusRevision++
			}
			s.reconcileStatus()
			check.failures++
			if failed == 0 || check.failures >= 3 {
				s.cancelOwnStatusCheck()
				return
			}
			check.fields = failed
			check.timer = time.AfterFunc(time.Duration(check.failures)*100*time.Millisecond, func() {
				if check.parent.Err() == nil {
					s.post(func() {
						if s.statusCheck == check {
							s.readOwnStatus(check)
						}
					})
				}
			})
		})
	}()
}

func presenceOf(p event.Presence) model.Presence {
	switch p {
	case event.PresenceOnline:
		return model.Online
	case event.PresenceUnavailable:
		return model.Away
	}
	return model.Offline
}

// fetchPresence asks the homeserver for the presence and status of the
// people who matter most — the other person of each DM, and the user — at
// the start. A resumed sync only sends what changed since, and a status that
// was set long ago would never arrive. Ask for our own presence first, so a
// server that forbids even that does not get a request for every DM.
func (s *Source) fetchPresence(ctx context.Context) {
	if s.cli == nil || s.update == nil || ctx.Err() != nil {
		return
	}
	type presenceSnapshot struct {
		ids      []string
		revision uint64
	}
	done := make(chan presenceSnapshot, 1)
	s.update(func() {
		ids := []string{s.me.ID}
		seen := map[string]bool{s.me.ID: true}
		for _, r := range s.rooms {
			if r.dm && r.partner != "" && !seen[r.partner] {
				seen[r.partner] = true
				ids = append(ids, r.partner)
			}
		}
		done <- presenceSnapshot{ids, s.statusRevision}
	})
	var snapshot presenceSnapshot
	select {
	case snapshot = <-done:
	case <-ctx.Done():
		return
	}
	for i, who := range snapshot.ids {
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		resp, err := s.cli.GetPresence(c, id.UserID(who))
		cancel()
		if err != nil || resp == nil {
			if i == 0 && isForbidden(err) {
				return // the server won't even give us our own presence
			}
			continue
		}
		who, resp := who, resp
		s.post(func() {
			if ctx.Err() != nil {
				return
			}
			if who == s.me.ID && (snapshot.revision != s.statusRevision || s.statusEdited || (s.statusCheck != nil && s.statusCheck.fields&statusPresence != 0)) {
				return // a sync observation (even a blank) or edit superseded this startup GET
			}
			name := ""
			if p, ok := s.people[who]; ok {
				name = p.Name
			}
			s.setPresence(who, name, presenceOf(resp.Presence), resp.StatusMsg, int64(resp.LastActiveAgo))
		})
	}
}

// Blank sync cannot distinguish a stale event from a real clear. Once we
// confirm a clear (or edit locally), treat subsequent changed text as an
// invalidation too: a read can see past more than one queued sync snapshot.
// Observed presence is independent of readback and the requested sync mode.
func (s *Source) observeOwnPresence(ctx context.Context, presence model.Presence, msg string) {
	if s.statusParent(ctx).Err() != nil {
		return
	}
	s.statusRevision++ // fence startup before doing anything with this observation
	s.me.Presence = presence
	status := parseStatus(msg)
	text := statusMessage(status)
	if s.statusEdited || s.statusClearSeen || text == "" {
		unknownBlank := text == "" && !s.statusCleared && s.statusEdit == nil
		if text != statusMessage(s.me.Status) || unknownBlank || s.readingStatus(statusPresence) {
			fields := statusPresence
			if text == "" && !s.statusCleared && !s.savedStatus.Until.IsZero() {
				fields |= statusMetadata // refresh in case the blank masks a renewal
			}
			s.checkOwnStatus(ctx, fields)
		}
		return
	}
	if check := s.statusCheck; check != nil && check.fields&statusPresence != 0 {
		fields := check.fields &^ statusPresence
		s.cancelOwnStatusCheck()
		s.checkOwnStatus(ctx, fields)
	}
	s.setKnownStatus(status)
	s.reconcileStatus()
}

func (s *Source) readingStatus(field statusFields) bool {
	check := s.statusCheck
	return check != nil && check.inFlight && check.fields&field != 0
}

// isForbidden reports a homeserver refusing the request outright (403, or
// an M_FORBIDDEN answer).
func isForbidden(err error) bool {
	var h mautrix.HTTPError
	if errors.As(err, &h) && h.Response != nil {
		return h.Response.StatusCode == 403
	}
	return false
}

// SetStatus publishes an optimistic local edit. Presence and expiry are
// independent Matrix resources, so the writer tracks both outcomes.
func (s *Source) SetStatus(st model.Status) {
	parent := s.statusParent(nil)
	if parent.Err() != nil {
		return
	}
	s.statusRevision++
	if check := s.statusCheck; check != nil {
		s.statusRecheck |= check.fields
		s.cancelOwnStatusCheck()
	}
	s.statusDataSeen = true
	s.me.Status = st
	if s.cli == nil {
		s.setKnownStatus(st)
		s.setStatusMetadata(st)
		s.statusLocalEnd = !s.statusCleared && !st.Until.IsZero()
	} else {
		s.statusEdited = true
		s.statusEdit = &st
		s.statusSaves.put(&st, func(edit *model.Status) { s.writeStatus(parent, edit) })
	}
	s.scheduleStatusEnd()
	s.changed()
}

type statusSaveResult struct {
	edit      *model.Status
	confirmed statusFields
}

func (s *Source) writeStatus(parent context.Context, edit *model.Status) {
	if parent.Err() != nil {
		return // the queue may have waited behind an in-flight request at logout
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	ctx = mautrix.WithMaxRetries(ctx, 0) // a lost reply calls for a read, not a second PUT
	data := make(chan error, 1)
	go func() {
		if err := ctx.Err(); err != nil {
			data <- err
			return
		}
		data <- s.cli.SetAccountData(ctx, statusData, storedStatusOf(*edit))
	}()
	presenceErr := ctx.Err()
	if presenceErr == nil {
		// Status PUT also writes presence. Sample the session's choice at
		// dispatch, not when this edit was enqueued or from aggregate presence.
		presenceErr = s.cli.SetPresence(ctx, mautrix.ReqPresence{Presence: wireSyncPresence(s.SyncPresence()), StatusMsg: statusMessage(*edit)})
	}
	dataErr := <-data
	if parent.Err() != nil {
		return
	}
	result := statusSaveResult{edit: edit}
	if presenceErr == nil {
		result.confirmed |= statusPresence
	}
	if dataErr == nil {
		result.confirmed |= statusMetadata
	}
	// The writer finishes in submission order, but UI callbacks can be
	// delayed by a sync batch. Keep the results in write order independently
	// of publication, including acknowledgements for superseded edits.
	s.mu.Lock()
	s.statusResults = append(s.statusResults, result)
	s.mu.Unlock()
	s.post(func() {
		if parent.Err() != nil || s.statusEdit != edit {
			return
		}
		s.mu.Lock()
		results := s.statusResults
		s.statusResults = nil
		s.mu.Unlock()
		fields := s.statusRecheck
		for _, result := range results {
			if result.confirmed&statusPresence != 0 {
				s.setKnownStatus(*result.edit)
			}
			if result.confirmed&statusMetadata != 0 {
				s.setStatusMetadata(*result.edit)
			}
			if result.confirmed == statusBoth {
				s.statusLocalEnd = !s.statusCleared && !result.edit.Until.IsZero()
			}
			// A lost reply is not proof of success or failure. Read back
			// after the newest write; until then use the last acknowledgements.
			fields |= statusBoth &^ result.confirmed
		}
		s.statusEdit = nil
		s.statusRecheck = 0
		s.reconcileStatus()
		s.checkOwnStatus(parent, fields)
	})
}

// Account data stores the expiry for the matching presence message. It is
// not proof that an old message is still active: other Matrix clients can
// clear their presence status without editing this private data.
const statusData = "com.slopement.status"

var statusType = event.Type{Type: statusData, Class: event.AccountDataEventType}

type storedStatus struct {
	Emoji string `json:"emoji,omitempty"`
	Text  string `json:"text,omitempty"`
	Until int64  `json:"until,omitempty"` // Unix milliseconds; 0 for never
}

func (c storedStatus) modelStatus() model.Status {
	st := model.Status{Emoji: c.Emoji, Text: c.Text}
	if c.Until > 0 {
		st.Until = time.UnixMilli(c.Until)
	}
	return st
}

func storedStatusOf(st model.Status) storedStatus {
	c := storedStatus{Emoji: st.Emoji, Text: st.Text}
	if !st.Until.IsZero() {
		c.Until = st.Until.UnixMilli()
	}
	return c
}

func (s *Source) setStatusMetadata(st model.Status) {
	if storedStatusOf(st) != storedStatusOf(s.savedStatus) {
		s.statusLocalEnd = false
	}
	s.savedStatus = st
	s.statusDataKnown = true
}

func (s *Source) onStatusData(ctx context.Context, evt *event.Event) {
	s.receiveStatusData(ctx, evt, false)
}

func (s *Source) onStartupStatusData(ctx context.Context, evt *event.Event) {
	s.receiveStatusData(ctx, evt, true)
}

func (s *Source) receiveStatusData(ctx context.Context, evt *event.Event, startup bool) {
	var data storedStatus
	if json.Unmarshal(evt.Content.VeryRaw, &data) != nil {
		return
	}
	s.post(func() {
		if s.statusParent(ctx).Err() != nil || (startup && s.statusDataSeen) {
			return
		}
		s.statusDataSeen = true
		if s.statusEdited || s.statusClearSeen {
			current := s.savedStatus
			if s.statusEdit != nil {
				current = *s.statusEdit
			}
			if !s.statusDataKnown || data != storedStatusOf(current) || s.readingStatus(statusMetadata) {
				s.checkOwnStatus(ctx, statusMetadata)
			}
			return // equal payloads are not acknowledgements (including A → B → A)
		}
		if check := s.statusCheck; check != nil && check.inFlight && check.fields&statusMetadata != 0 {
			check.invalidated = true
		}
		s.setStatusMetadata(data.modelStatus())
		s.reconcileStatus()
	})
}

// A blank status never causes a write or republishes an old saved message.
func (s *Source) reconcileStatus() {
	if s.statusEdit != nil {
		return
	}
	s.me.Status = s.statusKnown
	// Once this session confirms a clear, even matching words and changed
	// account data may belong to different saves. Independent GETs cannot
	// link them. Keep the text untimed unless this session acknowledged both
	// writes from a timed edit; that is not an atomic cross-device snapshot.
	eligible := !s.statusClearSeen || s.statusLocalEnd
	if msg := statusMessage(s.me.Status); eligible && msg != "" && msg == statusMessage(s.savedStatus) {
		s.me.Status.Until = s.savedStatus.Until
	}
	s.scheduleStatusEnd()
}

// Expiry hides the status locally and refreshes both resources once. Neither
// resource offers compare-and-swap: even a fresh GET followed by a clear
// could erase a second device's new status. Only explicit edits write.
func (s *Source) scheduleStatusEnd() {
	st := model.Status{}
	if !s.me.Status.Until.IsZero() && statusMessage(s.me.Status) != "" {
		st = s.me.Status
	}
	if st == s.statusExpiry {
		return
	}
	s.statusExpiry = st
	if s.statusTimer != nil {
		s.statusTimer.Stop()
		s.statusTimer = nil
	}
	if st.Until.IsZero() || s.cli == nil || s.update == nil {
		return
	}
	parent := s.statusParent(nil)
	s.statusTimer = time.AfterFunc(time.Until(st.Until), func() {
		if parent.Err() == nil {
			s.post(func() {
				if s.statusExpiry == st && !st.Set(time.Now()) {
					s.checkOwnStatus(parent, statusBoth)
				}
			})
		}
	})
}
