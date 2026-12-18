package mock

import (
	"time"

	"slopement/model"
)

// Realistic makes the mock's busiest DM carry on the way a real chat does:
// runs of short messages from one person, replies, a ping, a GIF and a
// reaction. It is for looking at the interface (SLOPEMENT_MOCK=1); tests use
// New alone, whose fixed data several of them index into.
func (s *Source) Realistic(now time.Time) {
	const room = "!dm-alex"
	alex, me := "@alex:example.com", s.me.ID
	at := func(m int) time.Time { return now.Add(-time.Duration(m) * time.Minute) }
	msg := func(sender string, ago int, body string) model.Event {
		return model.Event{ID: s.id("$e"), Room: room, Sender: sender, Time: at(ago), Body: body}
	}
	last := s.timeline[room]
	if len(last) == 0 {
		return
	}
	next := []model.Event{
		msg(me, 3, "yes, 10 at the café"),
		msg(me, 3, "oh, and Mike's coming too"),
		msg(alex, 2, "@Robin ooh nice, is he bringing the dog?"),
		msg(alex, 2, "https://static.klipy.com/ii/c3a19a0b747a76e98651f2b9a3cca5ff/8a/b1/uAaLRrFA.gif"),
		msg(me, 1, "lol, probably"),
		msg(me, 1, "he can't leave him alone for five minutes"),
	}
	next[0].ReplyTo = last[len(last)-1].ID // "sounds good, tomorrow 10?"
	next[4].ReplyTo = next[2].ID
	next[2].Mentions = true
	next[4].Reactions = []model.Reaction{
		{Key: "😂", Count: 1, People: []model.ReactionPerson{{Sender: alex, Timestamp: at(0).UnixMilli()}}},
	}
	s.timeline[room] = append(last, next...)
	if r, ok := s.rooms[room]; ok {
		r.LastActivity, r.Preview = at(1), "You: he can't leave him alone for five minutes"
	}
}
