package matrix

import (
	"testing"

	"slopement/model"
)

// A message the server refused can be sent again: it goes to the end of the
// room, as it was written, and is sent once the server takes it.
func TestRetrySendsAFailedMessageAgain(t *testing.T) {
	q := newQueueTest(t)
	q.server.refuse("hello there", 1)
	q.ui(func() { q.s.Send("!r", "hello there", "$quoted") })
	q.wait("the refusal", func() bool { return len(q.r.events) == 1 && q.r.events[0].Failed })
	q.ui(func() { q.s.Send("!r", "after it", "") })
	q.wait("the next one", func() bool { return len(q.r.events) == 2 && !q.r.events[1].Pending })

	q.ui(func() {
		failedID := q.r.events[0].ID
		if !q.s.CanRetry("!r", failedID) || q.s.CanRetry("!r", "$not-mine") {
			t.Error("what can be retried is not the failed message alone")
		}
		q.s.Retry("!r", failedID)
		if e := q.r.events[1]; e.Body != "hello there" || !e.Pending || e.Failed || e.Error != "" {
			t.Errorf("after Try again: %+v", e)
		}
		if q.s.CanRetry("!r", failedID) {
			t.Error("it can be retried twice")
		}
		q.s.Retry("!r", failedID) // nothing to do, and nothing breaks
	})
	q.wait("it to be sent", func() bool { return !q.r.events[1].Pending })
	q.server.want(t, "after it", "hello there")
	if got := q.server.replies["hello there"]; got != "$quoted" {
		t.Fatalf("sent again as a reply to %q", got)
	}
	var _ model.Retrier = q.s
}
