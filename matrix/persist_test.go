package matrix

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// cached is a Source over an account's cache, writing at once.
func cached(t *testing.T, a *Account, device id.DeviceID) *Source {
	t.Helper()
	s := NewSource(&Session{UserID: testUser, DeviceID: device})
	s.cli = &mautrix.Client{UserID: testUser, DeviceID: device}
	s.cache = a.Cache
	a.Cache.setKey([]byte("0123456789abcdef0123456789abcdef"))
	s.update = func(fn func()) { fn() }
	s.persistPending = true // no timer: the test persists by hand
	return s
}

func TestReadSyncDoesNotRestoreUnreadBadgeFromCache(t *testing.T) {
	openTest(t)
	ctx := context.Background()
	a, err := Open(ctx, testUser, testDevice)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	s := cached(t, a, testDevice)
	s.roomOf("!a").unread = 4
	s.token, s.tokenDirty = "before", true
	s.persistNow()
	a.Cache.flush()

	s = cached(t, a, testDevice)
	if !s.loadCache(ctx) || s.rooms["!a"].unread != 4 {
		t.Fatal("fixture did not restore the previous badge")
	}
	b := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: s}
	b.OnSync(func(_ context.Context, resp *mautrix.RespSync, _ string) bool {
		s.onSync(resp)
		return true
	})
	b.OnEventType(event.EventMessage, s.onMessage)
	var resp mautrix.RespSync
	if err := json.Unmarshal([]byte(`{
		"next_batch":"after",
		"rooms":{"join":{"!a":{
			"unread_notifications":{"notification_count":0,"highlight_count":0},
			"timeline":{"events":[{"type":"m.room.message","event_id":"$read","sender":"@sender:example.org",
			"origin_server_ts":1000,"content":{"msgtype":"m.text","body":"Already read"}}]}
		}}}
	}`), &resp); err != nil {
		t.Fatal(err)
	}
	if err := b.ProcessResponse(ctx, &resp, s.token); err != nil {
		t.Fatal(err)
	}
	s.persistNow()
	a.Cache.flush()

	resumed := cached(t, a, testDevice)
	if !resumed.loadCache(ctx) || resumed.token != "after" {
		t.Fatal("fixture did not restore the new sync token")
	}
	rooms := resumed.Rooms()
	if len(rooms) != 1 || rooms[0].Unread != 0 || rooms[0].Mentions != 0 || len(resumed.Timeline("!a")) != 1 {
		t.Fatalf("restored a stale badge or lost the message: %+v", rooms)
	}
}

func TestRoomUnreadFallbackRespectsReceiptScope(t *testing.T) {
	for _, tc := range []struct {
		name       string
		scope      event.ThreadID
		target     id.EventID
		withThread bool
		counts     *mautrix.UnreadNotificationCounts
		wantUnread int
		wantHits   int
	}{
		{name: "main leaves an older thread unread", scope: event.ReadReceiptThreadMain, target: "$main", withThread: true, wantUnread: 4, wantHits: 2},
		{name: "main cannot clear cached counts without visible threads", scope: event.ReadReceiptThreadMain, target: "$main", wantUnread: 4, wantHits: 2},
		{name: "thread cannot clear combined counts", scope: "$root", target: "$reply", withThread: true, wantUnread: 4, wantHits: 2},
		{name: "unthreaded still clears the combined fallback", target: "$main", withThread: true},
		{name: "explicit counts still win", scope: event.ReadReceiptThreadMain, target: "$main", counts: &mautrix.UnreadNotificationCounts{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			openTest(t)
			ctx := context.Background()
			a, err := Open(ctx, testUser, testDevice)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()

			s := cached(t, a, testDevice)
			r := s.roomOf("!a")
			if tc.withThread {
				s.onMessage(ctx, msgEvent("$reply", "!a", "@sender:example.org", 1000, &event.MessageEventContent{
					MsgType: event.MsgText, Body: "Thread reply",
					RelatesTo: &event.RelatesTo{Type: event.RelThread, EventID: "$root"},
				}))
			}
			s.onMessage(ctx, msgEvent("$main", "!a", "@sender:example.org", 2000, &event.MessageEventContent{
				MsgType: event.MsgText, Body: "Main timeline",
			}))
			r.unread, r.mentions = 4, 2 // server totals may include events outside the timeline cache
			s.token, s.tokenDirty = "before", true
			s.persistNow()
			a.Cache.flush()

			s = cached(t, a, testDevice)
			if !s.loadCache(ctx) || s.token != "before" || s.rooms["!a"].unread != 4 || s.rooms["!a"].mentions != 2 {
				t.Fatal("fixture did not restore the combined unread counts")
			}
			b := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: s}
			b.OnSync(func(_ context.Context, resp *mautrix.RespSync, _ string) bool {
				s.onSync(resp)
				return true
			})
			b.OnEventType(event.EphemeralEventReceipt, s.onReceipt)
			content := event.ReceiptEventContent{}
			content.Set(tc.target, event.ReceiptTypeReadPrivate, testUser, event.ReadReceipt{ThreadID: tc.scope})
			room := &mautrix.SyncJoinedRoom{UnreadNotifications: tc.counts}
			room.Ephemeral.Events = []*event.Event{{Type: event.EphemeralEventReceipt, Content: event.Content{Parsed: &content}}}
			resp := &mautrix.RespSync{NextBatch: "after", Rooms: mautrix.RespSyncRooms{Join: map[id.RoomID]*mautrix.SyncJoinedRoom{"!a": room}}}
			if err := b.ProcessResponse(ctx, resp, s.token); err != nil {
				t.Fatal(err)
			}
			check := func(s *Source) {
				t.Helper()
				rooms := s.Rooms()
				if len(rooms) != 1 || rooms[0].Unread != tc.wantUnread || rooms[0].Mentions != tc.wantHits {
					t.Fatalf("rooms = %+v; want %d unread, %d mentions", rooms, tc.wantUnread, tc.wantHits)
				}
			}
			check(s)
			s.persistNow()
			a.Cache.flush()
			resumed := cached(t, a, testDevice)
			if !resumed.loadCache(ctx) || resumed.token != "after" {
				t.Fatal("fixture did not restore the new sync token")
			}
			check(resumed)
		})
	}
}

func TestMegolmCacheDoesNotInventUnreadOnUnlock(t *testing.T) {
	for _, readBeforeRestart := range []bool{false, true} {
		name := "unconfirmed after restart"
		if readBeforeRestart {
			name = "read before restart"
		}
		t.Run(name, func(t *testing.T) {
			openTest(t)
			ctx := context.Background()
			a, err := Open(ctx, testUser, testDevice)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if a != nil {
					a.Close()
				}
			})
			s := cached(t, a, testDevice)
			f := newMegolmBadgeFixture(t, s)
			f.seed()
			e := f.locked("$cached", true, "@sender:example.org", "")
			zero := &mautrix.UnreadNotificationCounts{}
			f.response("seed", "live", false, zero, []*event.Event{e})
			f.badges(0, 0)
			if readBeforeRestart {
				f.response("live", "read", false, zero, nil, f.receipt("$cached", event.ReceiptTypeReadPrivate, ""))
			}
			s.persistNow()
			a.Cache.flush()
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
			a, err = Open(ctx, testUser, testDevice)
			if err != nil {
				t.Fatal(err)
			}
			resumed := cached(t, a, testDevice)
			if !resumed.loadCache(ctx) || resumed.token != s.token {
				t.Fatal("fixture did not resume the saved sync")
			}
			g := newMegolmBadgeFixture(t, resumed)
			g.in = f.in
			g.giveKey()
			g.decryptHeld("$cached")
			g.readable("$cached")
			g.badges(0, 0)

			// A genuinely new event after the saved token must count on
			// this room's very first incremental response. The cached
			// replay in the same response still contributes nothing.
			fresh := f.locked("$fresh", true, "@sender:example.org", "")
			g.response(s.token, "resumed", false, zero, []*event.Event{e, fresh})
			g.readable("$fresh")
			g.badges(1, 1)
		})
	}
}

func TestMegolmCachedPlaceholderDoesNotMakeFirstTimelineUnread(t *testing.T) {
	openTest(t)
	ctx := context.Background()
	a, err := Open(ctx, testUser, testDevice)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	s := cached(t, a, testDevice)
	s.roomOf(badgeRoomID.String()) // local room creation has not synced yet
	s.token, s.tokenDirty = "before-join", true
	s.Flush()

	resumed := cached(t, a, testDevice)
	if !resumed.loadCache(ctx) || resumed.token != "before-join" {
		t.Fatal("fixture did not resume the cached placeholder")
	}
	f := newMegolmBadgeFixture(t, resumed)
	f.giveKey()
	old := f.locked("$old", true, "@sender:example.org", "")
	f.response(resumed.token, "joined", false, &mautrix.UnreadNotificationCounts{}, []*event.Event{old})
	f.readable("$old")
	f.badges(0, 0)
}

// What a run learned is what the next run starts with: rooms, timelines,
// the encrypted events still waiting, the people, the DMs — and the token.
func TestCacheRoundTrip(t *testing.T) {
	openTest(t)
	ctx := context.Background()
	a, err := Open(ctx, testUser, testDevice)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	s := cached(t, a, testDevice)
	s.rooms["!dm"] = &room{id: "!dm", name: "kai", dm: true, partner: "@kai:example.org", members: 2, hasSummary: true}
	s.markDirty("!dm")
	r := s.roomOf("!a")
	r.name, r.space, r.favourite = "Balls", true, true
	r.children = []spaceChild{{room: "!b", order: "x"}}
	r.appendEvent(model.Event{ID: "$1", Sender: "@kai:example.org", Body: "hi", Kind: model.EventText}, "kai", false)
	r.appendEvent(model.Event{ID: localPrefix + "9", Pending: true, Body: "never sent"}, "You", true)
	r.react("$1", "$r1", "@me:example.org", "👍", 0)
	enc := &event.Event{ID: "$enc", RoomID: "!a", Sender: "@kai:example.org", Type: event.EventEncrypted,
		Content: event.Content{Parsed: &event.EncryptedEventContent{SessionID: "sess", Algorithm: id.AlgorithmMegolmV1}}}
	r.raw = map[string]*rawEvent{"$enc": {evt: enc, tile: undecryptable(enc)}}
	s.people["@kai:example.org"] = &model.Person{ID: "@kai:example.org", Name: "kai", Presence: model.Online, Contact: true}
	s.direct["!dm"] = true
	s.token, s.tokenDirty = "s123", true
	s.persistNow()
	a.Cache.flush()

	// Decrypted messages must not sit on disk in the clear.
	var stored []byte
	if err := a.Cache.db.QueryRow(`SELECT data FROM rooms WHERE id='!a'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("Balls")) || bytes.Contains(stored, []byte(`"hi"`)) {
		t.Fatal("the cache holds a room in the clear")
	}

	s2 := cached(t, a, testDevice)
	if !s2.loadCache(ctx) {
		t.Fatal("nothing to resume from")
	}
	if s2.token != "s123" {
		t.Fatalf("token = %q", s2.token)
	}
	got := s2.rooms["!a"]
	if got == nil || got.name != "Balls" || !got.space || !got.favourite || len(got.children) != 1 || got.children[0].order != "x" {
		t.Fatalf("room = %+v", got)
	}
	if len(got.events) != 1 || got.events[0].ID != "$1" {
		t.Fatalf("events = %+v (the unsent one must not persist)", got.events)
	}
	if len(got.reactions) == 0 {
		t.Fatalf("reactions lost: %+v", got.reactions)
	}
	if raw := got.raw["$enc"]; raw == nil || raw.evt.Content.AsEncrypted() == nil || raw.evt.Content.AsEncrypted().SessionID != "sess" {
		t.Fatalf("raw = %+v", got.raw)
	}
	if s2.encrypted != 1 {
		t.Fatalf("encrypted = %d", s2.encrypted)
	}
	if dm := s2.rooms["!dm"]; dm == nil || !dm.dm || !dm.hasSummary || dm.members != 2 {
		t.Fatalf("dm = %+v", dm)
	}
	if p := s2.people["@kai:example.org"]; p == nil || p.Name != "kai" || p.Presence != model.Offline {
		t.Fatalf("person = %+v", p)
	}
	if !s2.direct["!dm"] {
		t.Fatal("direct lost")
	}
	if _, err := json.Marshal(got.record()); err != nil {
		t.Fatal(err)
	}
}

func TestReactionCacheKeepsConfirmedAddsAndRemovals(t *testing.T) {
	openTest(t)
	ctx := context.Background()
	open := func() *Account {
		t.Helper()
		a, err := Open(ctx, testUser, testDevice)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = a.Close() })
		return a
	}
	fake := &recordServer{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer srv.Close()
	bind := func(a *Account) (*Source, chan func()) {
		t.Helper()
		s := cached(t, a, testDevice)
		cli, err := mautrix.NewClient(srv.URL, testUser, "token")
		if err != nil {
			t.Fatal(err)
		}
		cli.DeviceID = testDevice
		s.cli = cli
		posted := make(chan func(), 4)
		s.update = func(fn func()) { posted <- fn }
		return s, posted
	}
	a := open()
	s, posted := bind(a)
	r := s.roomOf("!a")
	r.appendEvent(model.Event{ID: "$m", Sender: "@kai:example.org", Body: "hi"}, "Kai", false)
	r.react("$m", "$other", "@kai:example.org", "🔥", at(1).UnixMilli())
	s.token, s.tokenDirty = "before", true
	if !s.React("!a", "$m", "🔥") {
		t.Fatal("reaction did not start")
	}
	s.Flush() // checkpoint before applying the send response
	snap, ok := a.Cache.load(ctx, testDevice)
	if !ok || snap.rooms["!a"] == nil {
		t.Fatal("missing pending checkpoint")
	}
	var record roomRecord
	if err := json.Unmarshal(snap.rooms["!a"], &record); err != nil {
		t.Fatal(err)
	}
	if got := record.Reactions["$m"]; len(got) != 1 || got["$other"].Sender != "@kai:example.org" {
		t.Errorf("unconfirmed local reaction survived checkpoint: %+v", got)
	}
	// Simulate a checkpoint written by an earlier build that included
	// the unconfirmed optimistic reaction.
	record.Reactions = r.reactions
	if got := record.room().reactionList("$m", testUser); len(got) != 1 || got[0].Mine || got[0].Count != 1 {
		t.Errorf("legacy checkpoint restored an unconfirmed reaction: %+v", got)
	}
	select {
	case fn := <-posted:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("no send response")
	}
	if !r.hasReaction("$ok") {
		t.Fatal("reaction was not confirmed")
	}
	s.Flush()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a = open()
	s, _ = bind(a)
	if !s.loadCache(ctx) || s.rooms["!a"].myReaction("$m", testUser, "🔥") != "$ok" {
		t.Fatal("confirmed server ID did not survive reopening the account")
	}
	if s.React("!a", "$m", "🔥") {
		t.Fatal("removal reported as addition")
	}
	waitFor(t, "redaction of the confirmed ID", func() bool { _, ok := fake.find("/redact/$ok"); return ok })
	s.Flush()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	s, _ = bind(open())
	if !s.loadCache(ctx) {
		t.Fatal("missing removal checkpoint")
	}
	if got := reactionsOf(s, "$m")["🔥"]; got.Mine || got.Count != 1 || len(got.People) != 1 || got.People[0].Sender != "@kai:example.org" || got.People[0].Timestamp != at(1).UnixMilli() {
		t.Fatalf("reopening should show only the other author and their original time: %+v", got)
	}
}

// A cache of another device, or of another build, is not trusted: the
// sync starts from nothing.
func TestCacheNotTrusted(t *testing.T) {
	openTest(t)
	ctx := context.Background()
	a, err := Open(ctx, testUser, testDevice)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s := cached(t, a, testDevice)
	s.roomOf("!a")
	s.token, s.tokenDirty = "s1", true
	s.persistNow()
	a.Cache.flush()

	if other := cached(t, a, "OTHERDEV"); other.loadCache(ctx) {
		t.Fatal("another device's cache was resumed")
	}
	// Dropped for good, not just ignored.
	if again := cached(t, a, testDevice); again.loadCache(ctx) {
		t.Fatal("the cache survived being refused")
	}
}

// Leaving a room removes it from the cache; joining it again brings it
// back; the token moves with the state.
func TestCacheLeaveAndRejoin(t *testing.T) {
	openTest(t)
	ctx := context.Background()
	a, err := Open(ctx, testUser, testDevice)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s := cached(t, a, testDevice)
	s.roomOf("!a")
	s.roomOf("!b")
	s.endBatch("s1", nil)
	s.persistNow()
	a.Cache.flush()

	s.endBatch("s2", []string{"!a"})
	s.persistNow()
	a.Cache.flush()
	s2 := cached(t, a, testDevice)
	if !s2.loadCache(ctx) || s2.token != "s2" || s2.rooms["!a"] != nil || s2.rooms["!b"] == nil {
		t.Fatalf("after leaving: token=%q rooms=%v", s2.token, s2.rooms)
	}

	s.roomOf("!a") // joined again
	s.endBatch("s3", []string{"!a"})
	s.roomOf("!a")
	s.persistNow()
	a.Cache.flush()
	s3 := cached(t, a, testDevice)
	if !s3.loadCache(ctx) || s3.rooms["!a"] == nil {
		t.Fatalf("rejoined room lost: %v", s3.rooms)
	}
}
