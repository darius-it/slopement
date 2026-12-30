package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// queueServer is a homeserver as a second client sees it: the messages it took,
// in order. A transaction ID it has seen is answered with the event it already
// made, as the specification has it.
type queueServer struct {
	mu       sync.Mutex
	took     []string // what it took, in order
	types    []string
	replies  map[string]string
	threads  map[string]string
	seen     map[string]string // room and transaction → event
	asked    int
	uploads  int
	refused  map[string]int  // body → how many times to refuse it
	trouble  int             // answer 502 this many times
	lose     map[string]bool // take it, and break the connection off
	hold     map[string]chan struct{}
	contents []map[string]any
}

func (f *queueServer) refuse(body string, times int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refused[body] = times
}

func (f *queueServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	raw, _ := io.ReadAll(req.Body)
	if strings.Contains(req.URL.Path, "/upload") {
		f.mu.Lock()
		f.uploads++
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"content_uri":"mxc://x/up"}`))
		return
	}
	if !strings.Contains(req.URL.Path, "/send/") {
		http.NotFound(w, req)
		return
	}
	var c map[string]any
	_ = json.Unmarshal(raw, &c)
	body, _ := c["body"].(string)
	f.mu.Lock()
	hold := f.hold[body]
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	if f.trouble > 0 {
		f.trouble--
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if f.refused[body] > 0 {
		f.refused[body]--
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errcode":"M_FORBIDDEN","error":"no"}`))
		return
	}
	ev, again := f.seen[req.URL.Path]
	if !again {
		ev = "$" + path.Base(req.URL.Path)
		f.seen[req.URL.Path] = ev
		f.took = append(f.took, body)
		f.types = append(f.types, path.Base(path.Dir(req.URL.Path)))
		f.contents = append(f.contents, c)
		if rel, ok := c["m.relates_to"].(map[string]any); ok {
			if in, ok := rel["m.in_reply_to"].(map[string]any); ok {
				f.replies[body], _ = in["event_id"].(string)
			}
			if rel["rel_type"] == "m.thread" {
				f.threads[body], _ = rel["event_id"].(string)
			}
		}
	}
	if f.lose[body] {
		delete(f.lose, body)
		panic(http.ErrAbortHandler) // taken, and the answer never arrives
	}
	_, _ = w.Write([]byte(`{"event_id":"` + ev + `"}`))
}

func (f *queueServer) want(t *testing.T, want ...string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.took, want) {
		t.Fatalf("the server has %q, want %q", f.took, want)
	}
}

// line is the network: cut, nothing goes through.
type line struct {
	mu  sync.Mutex
	cut bool
}

func (l *line) set(cut bool) { l.mu.Lock(); l.cut = cut; l.mu.Unlock() }

func (l *line) RoundTrip(req *http.Request) (*http.Response, error) {
	l.mu.Lock()
	cut := l.cut
	l.mu.Unlock()
	if cut {
		return nil, &net.OpError{Op: "dial", Err: syscall.ENETUNREACH}
	}
	return http.DefaultTransport.RoundTrip(req)
}

// queueTest is a source with a room, its server, and a UI thread: everything
// that touches the source's state runs under one lock, as in the app.
type queueTest struct {
	t      *testing.T
	s      *Source
	r      *room
	server *queueServer
	line   *line
	mu     sync.Mutex
	posts  chan func()
}

func newQueueTest(t *testing.T) *queueTest {
	t.Helper()
	old := outWait
	outWait = func(int) time.Duration { return 10 * time.Millisecond }
	q := &queueTest{t: t, line: &line{}, posts: make(chan func(), 1000), server: &queueServer{
		seen: map[string]string{}, refused: map[string]int{}, replies: map[string]string{}, threads: map[string]string{},
		lose: map[string]bool{}, hold: map[string]chan struct{}{}}}
	srv := httptest.NewUnstartedServer(q.server)
	srv.Config.ErrorLog = nil
	srv.Start()
	q.s, _ = testSynced()
	q.s.update = func(f func()) { q.posts <- f }
	q.s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "t")
	q.s.cli.Client = &http.Client{Transport: q.line}
	q.r = q.s.roomOf("!r")
	ctx, leave := context.WithCancel(context.Background())
	q.s.statusContext = ctx
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case f := <-q.posts:
				q.ui(f)
			case <-stop:
				return
			}
		}
	}()
	t.Cleanup(func() {
		leave()
		srv.Close()
		close(stop)
		<-done
		outWait = old
	})
	return q
}

func (q *queueTest) ui(f func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	f()
}

func (q *queueTest) wait(what string, ok func() bool) {
	q.t.Helper()
	waitFor(q.t, what, func() (yes bool) { q.ui(func() { yes = ok() }); return })
}

func (q *queueTest) send(words ...string) {
	for _, w := range words {
		q.ui(func() { q.s.Send("!r", w, "") })
	}
}

func (q *queueTest) allSent(n int) func() bool {
	return func() bool {
		for _, e := range q.r.events {
			if e.Pending || e.Failed {
				return false
			}
		}
		return len(q.r.events) == n
	}
}

// Messages written without a connection wait, and go out by themselves in the
// order they were written, with the ones written as it comes back behind them;
// the connection going again in the middle changes nothing.
func TestQueuedMessagesGoOutInOrder(t *testing.T) {
	q := newQueueTest(t)
	q.line.set(true)
	q.send("one", "two", "three")
	q.wait("the connection to be down", q.s.Offline)
	q.ui(func() {
		for _, e := range q.r.events {
			if !e.Pending || e.Failed {
				t.Errorf("%s is not waiting: %+v", e.Body, e)
			}
		}
	})
	q.server.want(t)

	gate := make(chan struct{})
	q.server.mu.Lock()
	q.server.hold["two"] = gate
	q.server.mu.Unlock()
	q.line.set(false)
	q.ui(func() { q.s.setOffline(false) })
	q.send("four")
	q.wait("the first to go", func() bool { return !q.r.events[0].Pending })
	q.line.set(true) // again, with two on its way
	close(gate)
	time.Sleep(30 * time.Millisecond)
	q.line.set(false)
	q.wait("all to be sent", q.allSent(4))
	q.server.want(t, "one", "two", "three", "four")
}

// A message the server took, whose answer was lost, is not sent twice.
func TestLostAnswerSendsOnce(t *testing.T) {
	q := newQueueTest(t)
	q.server.lose["one"] = true
	q.send("one", "two")
	q.wait("both to be sent", q.allSent(2))
	q.server.want(t, "one", "two")
	if q.server.asked != 3 {
		t.Fatalf("the server was asked %d times, want 3: the lost one twice", q.server.asked)
	}
}

// The sync can bring a message back before its answer: it is sent then, and
// not tried again.
func TestEchoBeforeTheAnswerEndsTheSend(t *testing.T) {
	q := newQueueTest(t)
	q.line.set(true)
	q.send("one")
	q.wait("the connection to be down", q.s.Offline)
	q.wait("a moment between two tries", func() bool {
		if q.r.out.busy != nil {
			return false
		}
		return q.r.adoptEcho(strings.TrimPrefix(q.r.events[0].ID, localPrefix), "$echo")
	})
	q.line.set(false)
	q.send("two")
	q.wait("both to be there", q.allSent(2))
	q.server.want(t, "two")
	if q.r.events[0].ID != "$echo" {
		t.Fatalf("the echoed message is %+v", q.r.events[0])
	}
}

// A refused message is marked and lets the others by. Discarded, it is gone,
// and does not come back when the connection does.
func TestRefusedMessageIsDiscarded(t *testing.T) {
	q := newQueueTest(t)
	q.server.refuse("two", 1)
	q.send("one", "two", "three")
	q.wait("the third to be sent", func() bool { return len(q.r.events) == 3 && !q.r.events[2].Pending })
	q.ui(func() {
		if e := q.r.events[1]; !e.Failed || !strings.HasPrefix(e.Error, "Not sent: ") {
			t.Errorf("the refused message: %+v", e)
		}
		q.s.Discard("!r", "$other") // not a failed one: nothing happens
		q.s.Discard("!r", q.r.events[1].ID)
		if len(q.r.events) != 2 {
			t.Errorf("%d messages after discarding", len(q.r.events))
		}
		q.s.setOffline(true)
		q.s.setOffline(false)
	})
	q.send("four")
	q.wait("the fourth to be sent", q.allSent(3))
	q.server.want(t, "one", "three", "four")
}

// A server in trouble is asked again, but not for ever: the message is marked
// in the end, and the next one has its turn.
func TestServerTroubleEndsInAFailure(t *testing.T) {
	q := newQueueTest(t)
	q.server.trouble = 2
	q.send("one")
	q.wait("it to be sent after all", q.allSent(1))
	q.server.trouble = outTries
	q.send("two", "three")
	q.wait("the third to be sent", func() bool { return len(q.r.events) == 3 && !q.r.events[2].Pending })
	if !q.r.events[1].Failed {
		t.Fatalf("%+v", q.r.events[1])
	}
	q.server.want(t, "one", "three")
}

// A room that is stuck does not hold up another.
func TestStuckRoomLeavesTheOthers(t *testing.T) {
	q := newQueueTest(t)
	gate := make(chan struct{})
	q.server.hold["stuck"] = gate
	q.send("stuck", "behind it")
	var other *room
	q.ui(func() { other = q.s.roomOf("!other"); q.s.Send("!other", "free", "") })
	q.wait("the other room's", func() bool { return len(other.events) == 1 && !other.events[0].Pending })
	q.server.want(t, "free")
	close(gate)
	q.wait("the rest", q.allSent(2))
	q.server.want(t, "free", "stuck", "behind it")
}

// A reply and a message of a thread keep where they belong through the wait.
func TestQueueKeepsReplyAndThread(t *testing.T) {
	q := newQueueTest(t)
	q.line.set(true)
	q.ui(func() { q.s.Send("!r", "a reply", "$quoted"); q.s.SendInThread("!r", "$root", "in the thread") })
	q.wait("the connection to be down", q.s.Offline)
	q.line.set(false)
	q.wait("both to be sent", q.allSent(2))
	if q.server.replies["a reply"] != "$quoted" || q.server.threads["in the thread"] != "$root" {
		t.Fatalf("replies %v, threads %v", q.server.replies, q.server.threads)
	}
}

// A file whose message was lost on the way goes up once, and what was written
// after it comes after it.
func TestQueuedFileUploadsOnce(t *testing.T) {
	q := newQueueTest(t)
	q.server.lose["a.png"] = true
	q.ui(func() { q.s.SendFile("!r", model.File{Name: "a.png", Data: pngBytes(4, 4)}, "") })
	q.send("after the picture")
	q.wait("both to be sent", q.allSent(2))
	q.server.want(t, "a.png", "after the picture")
	if q.server.uploads != 1 {
		t.Fatalf("uploaded %d times", q.server.uploads)
	}
}

// Leaving the account ends the tries.
func TestLeavingStopsTheQueue(t *testing.T) {
	q := newQueueTest(t)
	q.line.set(true)
	q.send("one")
	q.wait("the connection to be down", q.s.Offline)
	ctx, leave := context.WithCancel(context.Background())
	leave()
	q.ui(func() { q.s.statusContext = ctx })
	time.Sleep(30 * time.Millisecond) // a try under way ends
	q.line.set(false)
	time.Sleep(50 * time.Millisecond)
	q.server.want(t)
}

// lockedCrypto encrypts only once its keys can be shared.
type lockedCrypto struct {
	mautrix.CryptoHelper
	mu    sync.Mutex
	fails int
}

func (l *lockedCrypto) Encrypt(_ context.Context, _ id.RoomID, _ event.Type, _ any) (*event.EncryptedEventContent, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails > 0 {
		l.fails--
		return nil, errors.Join(errors.New("sharing the key"), &net.OpError{Op: "read", Err: syscall.ECONNRESET})
	}
	return &event.EncryptedEventContent{Algorithm: id.AlgorithmMegolmV1}, nil
}

// An encrypted room's message waits until it can be encrypted: no try of it,
// nor of a file queued before the room was encrypted, goes out in the clear.
func TestQueueNeverFallsBackToPlaintext(t *testing.T) {
	q := newQueueTest(t)
	q.s.cli.Crypto = &lockedCrypto{fails: 3}
	q.s.cli.StateStore = mautrix.NewMemoryStateStore()
	_ = q.s.cli.StateStore.SetEncryptionEvent(context.Background(), "!r", &event.EncryptionEventContent{Algorithm: id.AlgorithmMegolmV1})
	q.send("secret")
	q.ui(func() { q.s.SendFile("!r", model.File{Name: "a.png", Data: pngBytes(4, 4)}, "") })
	q.wait("both to be sent", q.allSent(2))
	if !slices.Equal(q.server.types, []string{"m.room.encrypted", "m.room.encrypted"}) {
		t.Fatalf("sent as %v", q.server.types)
	}
	for _, c := range q.server.contents {
		if c["body"] != nil || c["url"] != nil {
			t.Fatalf("in the clear: %v", c)
		}
	}
}
