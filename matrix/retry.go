package matrix

import (
	"time"

	"slopement/model"
)

// A message the server refused stays in the timeline, marked, with how to send
// it kept beside the room's queue (sendqueue.go): "Try again" puts it back in
// the queue, "Discard" gives it up.

// CanRetry says a failed message can be sent again, or discarded.
func (s *Source) CanRetry(room, id string) bool {
	r, ok := s.rooms[room]
	return ok && r.out.failed[id] != nil
}

// Retry sends a failed message again, as it was written and to where it was
// meant: it goes to the end of the room, behind what is waiting already. It
// keeps its transaction ID, in case the server had taken it after all.
func (s *Source) Retry(room, id string) {
	if !s.CanRetry(room, id) {
		return
	}
	r := s.rooms[room]
	it := r.out.failed[id]
	delete(r.out.failed, id)
	if i := r.indexOf(id); i >= 0 {
		e := r.events[i]
		e.Failed, e.Error, e.Pending, e.Time = false, "", true, time.Now()
		r.removeAt(i)
		r.appendEvent(e, "You", true)
	}
	it.tries = 0
	r.out.items = append(r.out.items, it)
	s.markDirty(room)
	s.pumpSends(room)
	s.changed()
}

// Discard gives a failed message up: it goes from the timeline, and is never
// sent.
func (s *Source) Discard(room, id string) {
	if !s.CanRetry(room, id) {
		return
	}
	r := s.rooms[room]
	delete(r.out.failed, id)
	if i := r.indexOf(id); i >= 0 {
		r.removeAt(i)
	}
	s.markDirty(room)
	s.changed()
}

var _ model.Retrier = (*Source)(nil)
