package app

import (
	"sort"

	"slopement/kit"
	"slopement/model"
)

// Read receipts are one privacy setting, on unless the user turns it off:
// on, both ways are open. Off, nothing is shown of who has read what, and the
// receipts the user sends are private (the server and the user's own devices
// keep the unread counts right; nobody else learns anything).

// receiptsSync tells the source what the setting is, when it changes (and
// once at the start).
func (a *App) receiptsSync() {
	if a.receiptsApplied && a.receiptsVal == a.prefs.receipts {
		return
	}
	if rp, ok := a.src.(model.ReceiptPrivacy); ok {
		rp.SetPublicReceipts(a.prefs.receipts)
	}
	a.receiptsApplied, a.receiptsVal = true, a.prefs.receipts
}

// receiptState is where the user's own messages stand in a room, as
// Element X and WhatsApp show it: the last one is "sent" (a hollow check)
// until someone reaches it; then the check fills with the picture of whoever
// has read it — several, overlapping, in a group. Each reader shows once,
// at their own place, which need not be on an outgoing message.
type receiptState struct {
	sentID string              // the user's last message, when nobody has read it yet
	readID string              // furthest displayed reader position
	readBy map[string][]string // message → who is at this position
}

// delivered says the server has the message: it is not still being sent, and
// it did not fail. Only a delivered message gets the "sent" check.
func delivered(ev model.Event) bool { return !ev.Pending && !ev.Failed }

// receiptStateOf reads it off a room's timeline (one pass, once a frame).
//
// A reader's own sent message advances their displayed position even if
// their client hasn't sent a receipt. This is only a display inference.
//
// With the setting off no reader is ever shown. The user's last message still
// says "sent" (the server has it, nothing about anyone else) until somebody
// writes after it: a lone "sent" under an answered message would look stuck.
func (a *App) receiptStateOf(room string) (st receiptState) {
	me := a.src.Me().ID
	evs := a.src.Timeline(room)
	inlineReplies := !a.threadsOn()
	// Where each other person is: the furthest event their receipt names (with
	// the setting on), or that they wrote (setting or not).
	place := map[string]int{}
	at := func(who string, i int) {
		if who == me || who == "" {
			return
		}
		if p, ok := place[who]; !ok || i > p {
			place[who] = i
		}
	}
	visible := func(ev model.Event) bool {
		return ev.Kind != model.EventSystem && delivered(ev) && (inlineReplies || ev.ThreadRoot == "")
	}
	lastOwn := -1
	for i, ev := range evs {
		if a.prefs.receipts {
			for _, who := range ev.ReadBy {
				at(who, i)
			}
		}
		if ev.Kind != model.EventSystem && delivered(ev) {
			at(ev.Sender, i)
		}
		if ev.Sender == me && visible(ev) {
			lastOwn = i
		}
	}
	// The Sent check still depends on whether a reader reached the latest
	// outgoing message, independently of which row displays that reader.
	readers := make([]string, 0, len(place))
	for who := range place {
		readers = append(readers, who)
	}
	sort.Strings(readers) // the same order every frame
	furthest, furthestVisible := -1, -1
	for _, who := range readers {
		furthest = max(furthest, place[who])
		if !a.prefs.receipts {
			continue
		}
		for i := place[who]; i >= 0; i-- {
			if visible(evs[i]) && evs[i].Kind != model.EventUndecryptable {
				if st.readBy == nil {
					st.readBy = map[string][]string{}
				}
				st.readBy[evs[i].ID] = append(st.readBy[evs[i].ID], who)
				if i > furthestVisible {
					furthestVisible, st.readID = i, evs[i].ID
				}
				break
			}
		}
	}
	if lastOwn >= 0 && lastOwn > furthest {
		st.sentID = evs[lastOwn].ID
	}
	return
}

// readers are the pictures of the people whose displayed position is ev.
func (a *App) readers(ev model.Event) []kit.AvatarSpec {
	ids := a.rs.readBy[ev.ID]
	if len(ids) == 0 {
		return nil
	}
	out := make([]kit.AvatarSpec, 0, len(ids))
	for _, id := range ids {
		p, _ := a.person(id)
		out = append(out, a.avatar(p, 16))
	}
	return out
}
