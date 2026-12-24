package matrix

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// callMemberTypes are the state events that say someone is in a call.
var callMemberTypes = []string{"m.rtc.member", "org.matrix.msc3401.call.member", "m.call.member"}

// ClearCallMembership removes this account's call memberships from a room:
// what a call that was never left properly (an app closed or crashed, a
// delayed leave that never ran) keeps showing as "in a call" on every client.
// It sets each of the user's memberships to empty, as leaving does. It says how
// many it cleared; with thisDeviceOnly, just this device's. Off the UI thread.
func (s *Source) ClearCallMembership(ctx context.Context, room string, thisDeviceOnly bool) (int, error) {
	if s.cli == nil {
		return 0, errors.New("not signed in")
	}
	state, err := s.cli.State(ctx, id.RoomID(room))
	if err != nil {
		return 0, err
	}
	cleared := 0
	for _, typ := range callMemberTypes {
		for key, evt := range state[event.Type{Type: typ, Class: event.StateEventType}] {
			if evt == nil || evt.Sender.String() != s.me.ID || len(evt.Content.VeryRaw) == 0 || string(evt.Content.VeryRaw) == "{}" {
				continue
			}
			// After a call, only this device's own membership is ended: another
			// device of the user may be in a call of its own.
			if thisDeviceOnly && !strings.Contains(key, string(s.cli.DeviceID)) {
				continue
			}
			if _, err := s.cli.SendStateEvent(ctx, id.RoomID(room), event.Type{Type: typ, Class: event.StateEventType}, key, map[string]any{}); err != nil {
				return cleared, err
			}
			cleared++
		}
	}
	return cleared, nil
}

// callPeople is how many different people are in the room's call.
func (r *room) callPeople() int {
	seen := map[string]bool{}
	for _, who := range r.callMembers {
		seen[who] = true
	}
	return len(seen)
}

// noteCallMember keeps the room's call memberships: one with content is
// someone in the call, an emptied one (what leaving does) is not.
func (s *Source) noteCallMember(evt *event.Event) {
	if evt.StateKey == nil {
		return
	}
	known := false
	for _, t := range callMemberTypes {
		known = known || t == evt.Type.Type
	}
	if !known {
		return
	}
	raw := strings.TrimSpace(string(evt.Content.VeryRaw))
	in := raw != "" && raw != "{}"
	room, key, who := evt.RoomID.String(), evt.Type.Type+"|"+*evt.StateKey, evt.Sender.String()
	fromTimeline := evt.Mautrix.EventSource&event.SourceTimeline != 0
	ts := eventTime(evt)
	s.post(func() {
		r := s.roomOf(room)
		wasIn := len(r.callMembers) > 0
		if in {
			if r.callMembers == nil {
				r.callMembers = map[string]string{}
			}
			r.callMembers[key] = who
			if !wasIn && r.callStart.IsZero() {
				r.callStart = ts // the first one in: the call begins
			}
		} else {
			delete(r.callMembers, key)
		}
		// The last person left a call that was going: say so, once, in the chat,
		// with how long it lasted.
		if wasIn && len(r.callMembers) == 0 {
			var length time.Duration
			if !r.callStart.IsZero() && ts.After(r.callStart) {
				length = ts.Sub(r.callStart)
			}
			r.callStart = time.Time{}
			if fromTimeline {
				r.appendEvent(model.Event{ID: linePrefix + "call-ended:" + room + ":" + strconv.FormatInt(ts.UnixMilli(), 10), Room: room, Sender: who,
					Time: ts, Kind: model.EventSystem, Body: "The call ended", Call: &model.CallLine{Ended: true, Duration: length}}, "", false)
			}
		}
	})
}

// RefreshCall asks who is in a room's call once a run (the sync does not
// resend state it has already given, so a call begun before the app started
// would otherwise go unseen). UI thread; the answer arrives through the update.
func (s *Source) RefreshCall(room string) {
	r, ok := s.rooms[room]
	if !ok || r.callAsked || s.cli == nil {
		return
	}
	r.callAsked = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		state, err := s.cli.State(ctx, id.RoomID(room))
		if err != nil {
			// This is a one-shot read of existing state. Sync still tells us
			// about changes. Don't redraw and immediately retry a refusal.
			return
		}
		found := map[string]string{}
		var began time.Time // the earliest of them: when the call going now began
		for _, typ := range callMemberTypes {
			for key, evt := range state[event.Type{Type: typ, Class: event.StateEventType}] {
				if evt == nil || len(evt.Content.VeryRaw) == 0 || strings.TrimSpace(string(evt.Content.VeryRaw)) == "{}" {
					continue
				}
				found[typ+"|"+key] = evt.Sender.String()
				if t := eventTime(evt); began.IsZero() || t.Before(began) {
					began = t
				}
			}
		}
		s.post(func() {
			if r, ok := s.rooms[room]; ok {
				r.callMembers = found
				if len(found) > 0 && r.callStart.IsZero() {
					r.callStart = began
				}
				s.changed()
			}
		})
	}()
}

func (s *Source) onCallEvent(_ context.Context, evt *event.Event) {
	s.noteCallMember(evt)
}
