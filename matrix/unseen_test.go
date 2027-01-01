package matrix

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// unseenFixture runs whole sync responses, as the server words them, with a
// notification count of zero throughout: a room set to mentions only.
type unseenFixture struct {
	*testing.T
	s    *Source
	b    *batchSyncer
	next string
}

func newUnseenFixture(t *testing.T) *unseenFixture {
	t.Helper()
	s, _ := testSynced()
	return &unseenFixture{T: t, s: s, b: unseenSyncer(s)}
}

func unseenSyncer(s *Source) *batchSyncer {
	b := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: s}
	b.OnSync(func(_ context.Context, resp *mautrix.RespSync, _ string) bool { s.onSync(resp); return true })
	b.OnEventType(event.EventMessage, s.onMessage)
	b.OnEventType(event.EventEncrypted, s.onEncrypted)
	b.OnEventType(event.EventReaction, s.onReaction)
	b.OnEventType(event.EventRedaction, s.onRedaction)
	b.OnEventType(event.StateMember, s.onMember)
	b.OnEventType(event.EphemeralEventReceipt, s.onReceipt)
	return b
}

func (f *unseenFixture) sync(timeline, ephemeral string) {
	f.Helper()
	wire := `{"next_batch":"n` + f.next + `","rooms":{"join":{"!a":{` +
		`"unread_notifications":{"notification_count":0,"highlight_count":0},` +
		`"timeline":{"events":[` + timeline + `]},"ephemeral":{"events":[` + ephemeral + `]}}}}}`
	var resp mautrix.RespSync
	if err := json.Unmarshal([]byte(wire), &resp); err != nil {
		f.Fatal(err)
	}
	if err := f.b.ProcessResponse(context.Background(), &resp, f.next); err != nil {
		f.Fatal(err)
	}
	f.next = resp.NextBatch
}

func (f *unseenFixture) want(unseen bool, when string) {
	f.Helper()
	r, ok := f.s.Room("!a")
	if !ok || r.Unseen != unseen || r.Unread != 0 {
		f.Fatalf("%s: unseen=%v count=%d, want unseen=%v and no count", when, r.Unseen, r.Unread, unseen)
	}
}

const (
	unseenMe  = "@me:example.org"
	unseenAda = "@ada:example.org"
)

func wireText(evtID, sender, thread string) string {
	rel := ""
	if thread != "" {
		rel = `,"m.relates_to":{"rel_type":"m.thread","event_id":"` + thread + `"}`
	}
	return `{"type":"m.room.message","event_id":"` + evtID + `","sender":"` + sender +
		`","origin_server_ts":1000,"content":{"msgtype":"m.text","body":"hi"` + rel + `}}`
}

func wireReceipt(evtID, thread string) string {
	scope := ""
	if thread != "" {
		scope = `,"thread_id":"` + thread + `"`
	}
	return `{"type":"m.receipt","content":{"` + evtID + `":{"m.read.private":{"` + unseenMe + `":{"ts":2000` + scope + `}}}}}`
}

func TestUnseenMessageShowsWithoutANotificationCount(t *testing.T) {
	f := newUnseenFixture(t)
	f.sync(wireText("$1", unseenAda, ""), wireReceipt("$1", ""))
	f.want(false, "read before the start")
	f.sync(wireText("$2", unseenAda, ""), "")
	f.want(true, "a new message")
	f.sync("", "")
	f.want(true, "a sync later")
	f.sync("", wireReceipt("$1", ""))
	f.want(true, "a late receipt for an older message")
	f.sync("", wireReceipt("$2", ""))
	f.want(false, "read on another device")

	f.sync(wireText("$3", unseenAda, ""), "")
	f.s.MarkRead("!a")
	f.s.cli, _ = mautrix.NewClient("http://127.0.0.1:1", unseenMe, "test")
	f.want(true, "a mark without a session does nothing")
	f.s.MarkRead("!a")
	f.want(false, "read here")
}

// Element reads the main timeline and each thread apart.
func TestUnseenFollowsThreadedReceipts(t *testing.T) {
	f := newUnseenFixture(t)
	f.sync(wireText("$root", unseenAda, ""), wireReceipt("$root", "main"))
	f.want(false, "main read")
	f.sync(wireText("$reply", unseenAda, "$root")+","+wireText("$main", unseenAda, ""), "")
	f.sync("", wireReceipt("$main", "main"))
	f.want(true, "the thread's reply is still new")
	f.sync("", wireReceipt("$reply", "$root"))
	f.want(false, "thread read too")
}

func TestUnseenClearsWhenTheUserAnswers(t *testing.T) {
	f := newUnseenFixture(t)
	f.sync(wireText("$1", unseenAda, ""), "")
	f.want(true, "never read")
	f.sync(wireText("$2", unseenMe, ""), "")
	f.want(false, "answered from another device")
	f.sync(wireText("$3", unseenAda, "")+","+wireText("$4", unseenMe, "$1"), "")
	f.want(true, "an answer in a thread does not read the room")
}

func TestUnseenIgnoresWhatIsNoMessage(t *testing.T) {
	f := newUnseenFixture(t)
	f.sync(wireText("$1", unseenAda, ""), wireReceipt("$1", ""))
	f.sync(`{"type":"m.room.member","event_id":"$join","sender":"@bo:example.org","state_key":"@bo:example.org","origin_server_ts":1500,"content":{"membership":"join"}}`, "")
	f.sync(`{"type":"m.reaction","event_id":"$re","sender":"`+unseenAda+`","origin_server_ts":1600,"content":{"m.relates_to":{"rel_type":"m.annotation","event_id":"$1","key":"👍"}}}`, "")
	f.want(false, "a join and a reaction")
	f.sync(wireText("$2", unseenAda, ""), wireReceipt("$re", ""))
	f.want(true, "a receipt on the reaction before it")
	f.sync(`{"type":"m.room.redaction","event_id":"$del","sender":"`+unseenAda+`","redacts":"$2","origin_server_ts":1700,"content":{"redacts":"$2"}}`, "")
	f.want(false, "the message was deleted")
}

func TestUnseenCountsLockedMessages(t *testing.T) {
	f := newUnseenFixture(t)
	f.sync(wireText("$root", unseenAda, ""), wireReceipt("$root", ""))
	locked := func(evtID, rel string) string {
		return `{"type":"m.room.encrypted","event_id":"` + evtID + `","sender":"` + unseenAda +
			`","origin_server_ts":1000,"content":{"algorithm":"m.megolm.v1.aes-sha2","session_id":"s","ciphertext":"AAAA"` + rel + `}}`
	}
	f.sync(locked("$in-thread", `,"m.relates_to":{"rel_type":"m.thread","event_id":"$root"}`), "")
	f.want(true, "waiting for its key")
	f.sync("", wireReceipt("$in-thread", "main"))
	f.want(true, "its thread is known before its key")
	f.sync("", wireReceipt("$in-thread", "$root"))
	f.want(false, "read elsewhere")
}

// After a restart: what was unread stays so, and a receipt for an event this
// run has not seen is placed by the server's time for it.
func TestUnseenSurvivesRestart(t *testing.T) {
	f := newUnseenFixture(t)
	f.sync(wireText("$1", unseenAda, ""), "")
	b, err := json.Marshal(f.s.rooms["!a"].record())
	if err != nil {
		t.Fatal(err)
	}
	var rec roomRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	ts := "500"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"type":"m.reaction","event_id":"$x","room_id":"!a","sender":"` + unseenAda + `","origin_server_ts":` + ts + `,"content":{}}`))
	}))
	defer srv.Close()

	g := newUnseenFixture(t)
	g.next = "resumed"
	updates := make(chan func(), 16)
	g.s.rooms["!a"] = rec.room()
	g.s.cli, _ = mautrix.NewClient(srv.URL, id.UserID(unseenMe), "test")
	g.want(true, "restored")

	g.s.update = func(fn func()) { updates <- fn }
	drain := func(wantLookup bool) {
		deadline := time.After(5 * time.Second)
		for n := 0; ; n++ {
			select {
			case fn := <-updates:
				fn()
				if r, _ := g.s.Room("!a"); wantLookup && !r.Unseen {
					return
				}
			case <-time.After(300 * time.Millisecond):
				if !wantLookup {
					return
				}
			case <-deadline:
				t.Fatal("the receipt was not placed")
			}
		}
	}
	g.sync("", wireReceipt("$x", ""))
	drain(false)
	g.want(true, "the receipt's event is older than the message")
	ts = "1500"
	g.sync("", wireReceipt("$x", ""))
	drain(true)
	g.want(false, "the receipt's event is newer than the message")
}
