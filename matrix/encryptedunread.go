package matrix

import (
	"slices"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// A homeserver usually can't see m.mentions in Megolm ciphertext. Keep
// just those locally discovered highlights separate from the raw /sync
// counts. A candidate is created on arrival, not when a key arrives.
// All of this evidence is session-local and bounded by the ordered sync
// window: cached ciphertext on its own does not prove an event is unread.
type megolmUnread struct {
	mention    bool
	serverSees bool
	arrived    string           // batch that supplied the ciphertext
	thread     id.EventID       // known after decryption; "main" for a non-thread message
	readIn     []event.ThreadID // scoped reads while this event was still locked
}

// Queue the wire order before the handlers' UI changes, including events
// with no tile. The rendered timeline mixes in timestamp-sorted history
// and optimistic local echoes, so it can't serve as receipt order.
func (s *Source) prepareMegolmUnread(resp *mautrix.RespSync, since string) {
	type wireEvent struct {
		id     id.EventID
		megolm bool
		public bool // server can see the mention in this envelope
		thread string
	}
	type timeline struct {
		room    string
		limited bool
		events  []wireEvent
	}
	// Don't read event pointers from the UI callback: mautrix mutates them
	// during dispatch, while key retries can hold on to those same events.
	timelines := make([]timeline, 0, len(resp.Rooms.Join))
	for roomID, joined := range resp.Rooms.Join {
		if len(joined.Timeline.Events) == 0 && !joined.Timeline.Limited {
			continue
		}
		batch := timeline{room: roomID.String(), limited: joined.Timeline.Limited, events: make([]wireEvent, 0, len(joined.Timeline.Events))}
		for _, evt := range joined.Timeline.Events {
			if evt == nil || evt.ID == "" {
				continue
			}
			wire := wireEvent{id: evt.ID}
			if evt.Type.Type == event.EventEncrypted.Type {
				wire.thread = threadOfEnvelope(evt)
			}
			if evt.Type.Type == event.EventEncrypted.Type && evt.StateKey == nil && evt.Sender.String() != s.me.ID {
				wire.megolm, wire.public = megolmBadgeEnvelope(evt, id.UserID(s.me.ID))
			}
			batch.events = append(batch.events, wire)
		}
		timelines = append(timelines, batch)
	}
	if since != "" && len(timelines) == 0 {
		return
	}
	next := resp.NextBatch
	s.post(func() {
		s.firstBatch = since == ""
		if since == "" {
			for _, r := range s.rooms {
				r.megolmOrder, r.megolmUnread = nil, nil
				r.unseen = nil
				r.synced = false
			}
		}
		for _, batch := range timelines {
			r := s.rooms[batch.room]
			if r == nil {
				r = s.roomOf(batch.room)
			}
			if batch.limited {
				// A gap may hide a read-through event or contain overlapping
				// history. Don't try to compare positions across it.
				r.megolmUnread = nil
			}
			live := since != "" && r.synced && !batch.limited
			// If the response overlaps what we already saw, only the
			// suffix beyond the last replayed event can be new.
			lastReplay := -1
			for i, evt := range batch.events {
				if r.megolmPosition(evt.id) >= 0 {
					lastReplay = i
				}
			}
			r.arriving = make(map[string]string, len(batch.events)-lastReplay-1)
			for _, evt := range batch.events[lastReplay+1:] {
				if r.megolmPosition(evt.id) >= 0 {
					continue
				}
				r.arriving[evt.id.String()] = evt.thread
				r.megolmOrder = append(r.megolmOrder, evt.id)
				if !live || !evt.megolm || r.raw[evt.id.String()] != nil || r.indexOf(evt.id.String()) >= 0 {
					continue
				}
				if r.megolmUnread == nil {
					r.megolmUnread = make(map[id.EventID]megolmUnread)
				}
				r.megolmUnread[evt.id] = megolmUnread{serverSees: evt.public, arrived: next}
			}
			if extra := len(r.megolmOrder) - timelineCap; extra > 0 {
				for _, evtID := range r.megolmOrder[:extra] {
					delete(r.megolmUnread, evtID)
				}
				r.megolmOrder = append(r.megolmOrder[:0], r.megolmOrder[extra:]...)
			}
		}
	})
}

func megolmBadgeEnvelope(evt *event.Event, me id.UserID) (megolm, public bool) {
	if c, ok := evt.Content.Parsed.(*event.EncryptedEventContent); ok {
		return c.Algorithm == id.AlgorithmMegolmV1, c.Mentions.Has(me)
	}
	// The sync decoder already populated the raw cleartext envelope.
	algorithm, _ := evt.Content.Raw["algorithm"].(string)
	mentions, _ := evt.Content.Raw["m.mentions"].(map[string]any)
	users, _ := mentions["user_ids"].([]any)
	for _, value := range users {
		if user, _ := value.(string); user == me.String() {
			public = true
			break
		}
	}
	return algorithm == string(id.AlgorithmMegolmV1), public
}

func (r *room) megolmPosition(evtID id.EventID) int {
	for i, known := range r.megolmOrder {
		if known == evtID {
			return i
		}
	}
	return -1
}

// noteMegolmMessage resolves a candidate once. In particular a second
// decryption or metadata-only sync can't bring back a read mention.
func (r *room) noteMegolmMessage(e model.Event) {
	evtID := id.EventID(e.ID)
	entry, ok := r.megolmUnread[evtID]
	if !ok || entry.mention {
		return
	}
	if !e.Mentions {
		delete(r.megolmUnread, evtID)
		return
	}
	entry.thread = id.EventID(e.ThreadRoot)
	if entry.thread == "" {
		entry.thread = event.ReadReceiptThreadMain
	}
	if slices.Contains(entry.readIn, entry.thread) {
		delete(r.megolmUnread, evtID)
		return
	}
	entry.mention, entry.readIn = true, nil
	r.megolmUnread[evtID] = entry
}

// readMegolmUnread handles only the local supplement. Do not infer a
// position from an unknown receipt target or from a receipt timestamp.
func (r *room) readMegolmUnread(target id.EventID, scope event.ThreadID, batch string) {
	if len(r.megolmUnread) == 0 {
		return
	}
	at := r.megolmPosition(target)
	if at < 0 {
		// Unknown targets aren't proof of a read. Leave existing badges
		// alone, but withhold new highlights under this scope.
		for evtID, entry := range r.megolmUnread {
			if !entry.mention {
				r.coverLockedMegolm(evtID, entry, scope)
			} else if batch != "" && entry.arrived == batch && (scope == "" || scope == entry.thread) {
				delete(r.megolmUnread, evtID)
			}
		}
		return
	}
	for _, evtID := range r.megolmOrder[:at+1] {
		entry, ok := r.megolmUnread[evtID]
		if !ok {
			continue
		}
		if scope == "" || scope == entry.thread {
			delete(r.megolmUnread, evtID)
		} else if !entry.mention {
			r.coverLockedMegolm(evtID, entry, scope)
		}
	}
}

func (r *room) coverLockedMegolm(evtID id.EventID, entry megolmUnread, scope event.ThreadID) {
	if scope == "" || len(entry.readIn) >= timelineCap {
		delete(r.megolmUnread, evtID)
	} else if !slices.Contains(entry.readIn, scope) {
		// The ciphertext may not expose its thread until it decrypts.
		entry.readIn = append(entry.readIn, scope)
		r.megolmUnread[evtID] = entry
	}
}

func (r *room) megolmMentions() int {
	var hidden, visible int
	for _, entry := range r.megolmUnread {
		switch {
		case !entry.mention:
		case entry.serverSees:
			visible++
		default:
			hidden++
		}
	}
	// Allow the server count to account for visible mentions without
	// offsetting hidden ones, which it could not have counted.
	return hidden + max(0, visible-r.mentions)
}

func (r *room) forgetMegolmUnread(evtID string) {
	delete(r.megolmUnread, id.EventID(evtID))
}

type megolmBatchKey struct{}
