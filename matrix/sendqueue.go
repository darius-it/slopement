package matrix

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"maunium.net/go/mautrix"

	"slopement/model"
)

// The messages on their way out, a queue per room: they reach the server in the
// order Send was pressed, one at a time, and a room that is stuck holds up no
// other. A message waits in the queue, shown as pending, while the server
// cannot be reached; when it can be again the queue goes on by itself.
//
// Every try of a message carries the same transaction ID, so one the server
// took, but whose answer was lost, is not sent twice: the server answers with
// the event it already has.
//
// A message the server refuses leaves the queue, for the ones behind it to go
// on, and stays in the timeline marked as failed until the user sends it again
// or discards it. The queue lives as long as the process: a message still in it
// at the end is not kept (persist.go).

// outgoing is one message in a queue.
type outgoing struct {
	local string // the ID it is shown under (localPrefix + the transaction ID)
	// send tries once. It runs off the UI thread, never twice at a time, and may
	// be run again after any failure.
	send    func(ctx context.Context) (eventID string, err error)
	timeout time.Duration
	// sent, when set, runs on the UI thread once the message has its event ID.
	sent func(eventID string)

	tries  int  // failures in a row that were not the connection's
	echoed bool // the sync has brought it back: it was sent
}

// outTry is a try under way.
type outTry struct {
	cancel  context.CancelFunc
	offline bool // begun while the connection was down
	dropped bool // cancelled, to begin again on the connection that is back
}

// outbox is a room's queue. UI thread.
type outbox struct {
	items  []*outgoing
	failed map[string]*outgoing // the refused ones, by local ID
	busy   *outTry
	wait   *time.Timer // the head waits before its next try
}

// outTries is how often a message is tried again while the server is there but
// has trouble (an error of its own, too many requests), before it is marked as
// failed. The connection being down is not counted.
const outTries = 10

// outWait is the wait before the n-th try again; a variable for the tests.
var outWait = syncRetry

// refusal is a message the app itself will not send, and why.
type refusal string

func (r refusal) Error() string { return string(r) }

// failureText is what a message that was not sent says.
func failureText(err error) string {
	var no refusal
	if errors.As(err, &no) {
		return string(no)
	}
	return notSent(err)
}

// worthRetrying says a failed try may well succeed later: no answer came, or
// the answer was that the server has trouble or is asked too often.
func worthRetrying(err error) bool {
	var no refusal
	if errors.As(err, &no) {
		return false
	}
	var he mautrix.HTTPError
	if errors.As(err, &he) && he.Response != nil {
		status := he.Response.StatusCode
		// An answer below 400 that came to an error was taken, and cut short.
		return status < 400 || status >= 500 || status == http.StatusTooManyRequests
	}
	var lost *url.Error // the request broke off: the server may have taken it or not
	return isNetworkError(err) || errors.As(err, &lost) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// queueSend shows a message and puts it at the end of its room's queue.
func (s *Source) queueSend(room string, shown model.Event, it *outgoing) {
	it.local = shown.ID
	if it.timeout == 0 {
		it.timeout = sendTimeout
	}
	s.post(func() {
		r := s.roomOf(room)
		r.appendEvent(shown, "You", true)
		r.out.items = append(r.out.items, it)
		s.pumpSends(room)
	})
}

// pumpSends starts the next try of a room's queue, unless one is under way or
// waiting. UI thread.
func (s *Source) pumpSends(room string) {
	r, ok := s.rooms[room]
	if !ok {
		return
	}
	o := &r.out
	for len(o.items) > 0 && o.busy == nil && o.items[0].echoed {
		o.items = o.items[1:]
	}
	if o.busy != nil || o.wait != nil || len(o.items) == 0 || s.closed() {
		return
	}
	it := o.items[0]
	ctx, cancel := context.WithTimeout(context.Background(), it.timeout)
	try := &outTry{cancel: cancel, offline: s.offline}
	o.busy = try
	go func() {
		defer cancel()
		eventID, err := it.send(ctx)
		s.post(func() { s.sendEnded(room, it, try, eventID, err) })
	}()
}

// closed says the account was left: nothing is tried any more.
func (s *Source) closed() bool { return s.statusContext != nil && s.statusContext.Err() != nil }

// sendEnded takes the outcome of a try, and goes on with the queue. UI thread.
func (s *Source) sendEnded(room string, it *outgoing, try *outTry, eventID string, err error) {
	r, ok := s.rooms[room]
	if !ok || r.out.busy != try {
		return // the room was left meanwhile
	}
	o := &r.out
	o.busy = nil
	if err != nil && !worthRetrying(err) {
		it.tries = outTries
	} else if err != nil && !try.dropped && !isNetworkError(err) {
		it.tries++
	}
	switch {
	case err == nil || it.echoed:
		o.remove(it)
		if err == nil {
			r.settleLocal(it.local, eventID)
			if it.sent != nil {
				it.sent(eventID)
			}
		}
	case it.tries >= outTries:
		o.remove(it)
		r.endUpload(it.local)
		r.failLocal(it.local, failureText(err))
		if o.failed == nil {
			o.failed = map[string]*outgoing{}
		}
		o.failed[it.local] = it
	case !try.dropped:
		var timer *time.Timer
		timer = time.AfterFunc(max(outWait(max(it.tries, 1)), retryAfter(err)), func() {
			s.post(func() {
				if o.wait == timer {
					o.wait = nil
					s.pumpSends(room)
				}
			})
		})
		o.wait = timer
	}
	if !try.dropped {
		s.noteConnection(err) // which may set every queue going (flushSends)
	}
	s.pumpSends(room)
}

func (o *outbox) remove(it *outgoing) {
	o.items = slices.DeleteFunc(o.items, func(x *outgoing) bool { return x == it })
}

// flushSends sets every queue going at once: the server is there again. A try
// begun while it was not may hang on the dead connection for a while: it is
// dropped and begun again. UI thread.
func (s *Source) flushSends() {
	for id, r := range s.rooms {
		o := &r.out
		if o.wait != nil {
			o.wait.Stop()
			o.wait = nil
		}
		if o.busy != nil && o.busy.offline && !o.busy.dropped {
			o.busy.dropped = true
			o.busy.cancel()
		}
		s.pumpSends(id)
	}
}

// retryAfter is the wait a server that is asked too often names, up to a minute.
func retryAfter(err error) time.Duration {
	var he mautrix.HTTPError
	if !errors.As(err, &he) || he.RespError == nil {
		return 0
	}
	ms, _ := he.RespError.ExtraData["retry_after_ms"].(float64)
	return min(time.Duration(ms)*time.Millisecond, time.Minute)
}

// sendEcho notes that the sync brought back a message sent from here.
func (r *room) sendEcho(local string) {
	for _, it := range r.out.items {
		if it.local == local {
			it.echoed = true
		}
	}
	delete(r.out.failed, local)
}
