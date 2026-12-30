package matrix

import (
	"context"
	"slices"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// The server's unread count is a count of notifications: a room set to
// mentions only, or an account with its notifications off, has a count of
// zero however much was said. What the user has not seen is kept here, from
// what arrived and their own read receipts, so that a chat with new messages
// always shows it.

// unseenMark is one message of somebody else's the user has not read.
type unseenMark struct {
	Event  string
	Thread string // the thread's root; "" for the main timeline
	TS     int64  // the event's own time, for a receipt whose place is unknown
}

// noteArrival is a row the timeline took. Only events a sync just brought
// count: history and late keys are not news.
func (r *room) noteArrival(e model.Event, added, fromMe bool) {
	thread, live := r.arriving[e.ID]
	if e.ThreadRoot != "" {
		thread = e.ThreadRoot
	}
	if !live || e.Kind == model.EventSystem {
		return
	}
	if fromMe {
		// Who answers has read what came before, there (the server moves the
		// user's place the same way).
		r.unseen = slices.DeleteFunc(r.unseen, func(m unseenMark) bool { return m.Thread == thread })
		return
	}
	if !added {
		return
	}
	r.unseen = append(r.unseen, unseenMark{Event: e.ID, Thread: thread, TS: e.Time.UnixMilli()})
	if extra := len(r.unseen) - timelineCap; extra > 0 {
		r.unseen = slices.Delete(r.unseen, 0, extra)
	}
}

// forgetUnseen drops an event that is no message after all: deleted, or a
// lock tile that opened to an edit or a reaction.
func (r *room) forgetUnseen(evtID string) {
	r.unseen = slices.DeleteFunc(r.unseen, func(m unseenMark) bool { return m.Event == evtID })
}

// readUnseen applies a receipt of the user's own. It reports false when the
// receipt's event is not one this room can place: nothing is cleared then.
func (r *room) readUnseen(target string, scope event.ThreadID) bool {
	if len(r.unseen) == 0 {
		return true
	}
	at := slices.IndexFunc(r.unseen, func(m unseenMark) bool { return m.Event == target })
	place := func(evtID string) int {
		return slices.IndexFunc(r.unseen, func(m unseenMark) bool { return m.Event == evtID })
	}
	if at < 0 {
		// The order the sync brought, which also has events without a row
		// (a reaction can be the last thing read), else the timeline's.
		// What is in neither any more is older than what is.
		if at = r.megolmPosition(id.EventID(target)); at >= 0 {
			place = func(evtID string) int { return r.megolmPosition(id.EventID(evtID)) }
		} else if at = r.indexOf(target); at >= 0 {
			place = r.indexOf
		} else {
			return false
		}
	}
	read := make(map[string]bool, len(r.unseen))
	for _, m := range r.unseen {
		read[m.Event] = place(m.Event) <= at && m.inScope(scope)
	}
	r.unseen = slices.DeleteFunc(r.unseen, func(m unseenMark) bool { return read[m.Event] })
	return true
}

func (m unseenMark) inScope(scope event.ThreadID) bool {
	switch scope {
	case "":
		return true
	case event.ReadReceiptThreadMain:
		return m.Thread == ""
	}
	return m.Thread == string(scope)
}

// placeReceipt asks the server when a receipt's event was sent, for one this
// run has never seen (read on another device up to a reaction from before the
// start). Until it answers the messages stay unread.
func (s *Source) placeReceipt(room, target string, scope event.ThreadID) {
	if s.cli == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		evt, err := s.cli.GetEvent(ctx, id.RoomID(room), id.EventID(target))
		if err != nil || evt == nil || evt.Timestamp == 0 {
			return
		}
		s.post(func() {
			r, ok := s.rooms[room]
			if !ok {
				return
			}
			before := len(r.unseen)
			r.unseen = slices.DeleteFunc(r.unseen, func(m unseenMark) bool {
				return m.TS <= evt.Timestamp && m.inScope(scope)
			})
			if len(r.unseen) != before {
				s.markDirty(room)
				s.changed()
			}
		})
	}()
}

// threadOfEnvelope is the thread an encrypted event says it is in: relations
// stay outside the ciphertext.
func threadOfEnvelope(evt *event.Event) string {
	if c, ok := evt.Content.Parsed.(*event.EncryptedEventContent); ok {
		return string(c.RelatesTo.GetThreadParent())
	}
	rel, _ := evt.Content.Raw["m.relates_to"].(map[string]any)
	if kind, _ := rel["rel_type"].(string); kind != string(event.RelThread) {
		return ""
	}
	root, _ := rel["event_id"].(string)
	return root
}
