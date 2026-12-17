package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto"
	"maunium.net/go/mautrix/crypto/olm"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

const badgeRoomID id.RoomID = "!a"

type megolmBadgeFixture struct {
	*testing.T
	s   *Source
	b   *batchSyncer
	m   *crypto.OlmMachine
	out olm.OutboundGroupSession
	in  *crypto.InboundGroupSession
}

func newMegolmBadgeFixture(t *testing.T, s *Source) *megolmBadgeFixture {
	t.Helper()
	if s.cli == nil {
		var err error
		s.cli, err = mautrix.NewClient("http://127.0.0.1:1", id.UserID(s.me.ID), "test")
		if err != nil {
			t.Fatal(err)
		}
	}
	b := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: s}
	s.cli.Syncer = b
	m := crypto.NewOlmMachine(s.cli, nil, crypto.NewMemoryStore(nil), nil)
	m.DisableDecryptKeyFetching = true
	if err := m.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Destroy)
	b.OnSync(func(_ context.Context, resp *mautrix.RespSync, _ string) bool {
		s.onSync(resp)
		return true
	})
	// Decrypt actual ciphertext just as the crypto helper does, but control
	// key arrival explicitly rather than launching its key-request timers.
	b.OnEventType(event.EventEncrypted, func(ctx context.Context, evt *event.Event) {
		dec, err := m.DecryptMegolmEvent(ctx, evt)
		if errors.Is(err, crypto.ErrNoSessionFound) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		b.Dispatch(ctx, dec)
	})
	b.OnEventType(event.EventEncrypted, s.onEncrypted)
	b.OnEventType(event.EventMessage, s.onMessage)
	b.OnEventType(event.EphemeralEventReceipt, s.onReceipt)
	out, err := olm.NewOutboundGroupSession()
	if err != nil {
		t.Fatal(err)
	}
	in, err := crypto.NewInboundGroupSession("", "", badgeRoomID, out.Key(), 24*time.Hour, 100, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	in.KeySource = id.KeySourceBackup
	return &megolmBadgeFixture{T: t, s: s, b: b, m: m, out: out, in: in}
}

func (f *megolmBadgeFixture) giveKey() {
	f.Helper()
	if err := f.m.CryptoStore.PutGroupSession(context.Background(), f.in); err != nil {
		f.Fatal(err)
	}
}

func (f *megolmBadgeFixture) locked(evtID string, mention bool, sender id.UserID, thread id.EventID) *event.Event {
	f.Helper()
	content := event.MessageEventContent{MsgType: event.MsgText, Body: "Secret " + evtID}
	if mention {
		content.Mentions = &event.Mentions{UserIDs: []id.UserID{id.UserID(f.s.me.ID)}}
	}
	if thread != "" {
		content.RelatesTo = &event.RelatesTo{Type: event.RelThread, EventID: thread}
	}
	plain, err := json.Marshal(map[string]any{"room_id": badgeRoomID, "type": event.EventMessage, "content": content})
	if err != nil {
		f.Fatal(err)
	}
	ciphertext, err := f.out.Encrypt(plain)
	if err != nil {
		f.Fatal(err)
	}
	return &event.Event{ID: id.EventID(evtID), Sender: sender, Type: event.EventEncrypted, Timestamp: 1000,
		Content: event.Content{Parsed: &event.EncryptedEventContent{
			Algorithm: id.AlgorithmMegolmV1, SessionID: f.out.ID(), MegolmCiphertext: ciphertext,
		}}}
}

func (f *megolmBadgeFixture) response(since, next string, limited bool, counts *mautrix.UnreadNotificationCounts, timeline []*event.Event, receipts ...*event.Event) {
	f.Helper()
	room := &mautrix.SyncJoinedRoom{UnreadNotifications: counts}
	room.Timeline.Events, room.Timeline.Limited = timeline, limited
	room.Ephemeral.Events = receipts
	resp := &mautrix.RespSync{NextBatch: next, Rooms: mautrix.RespSyncRooms{Join: map[id.RoomID]*mautrix.SyncJoinedRoom{badgeRoomID: room}}}
	// Decode wire JSON each time, including unsigned metadata and receipts.
	wire, err := json.Marshal(resp)
	if err != nil {
		f.Fatal(err)
	}
	resp = &mautrix.RespSync{}
	if err := json.Unmarshal(wire, resp); err != nil {
		f.Fatal(err)
	}
	if err := f.b.ProcessResponse(context.Background(), resp, since); err != nil {
		f.Fatal(err)
	}
}

func (f *megolmBadgeFixture) seed() {
	f.Helper()
	f.response("", "seed", false, &mautrix.UnreadNotificationCounts{}, []*event.Event{badgePlain("$root")})
}

func badgePlain(evtID string) *event.Event {
	// Later origin timestamp than every encrypted event; it says nothing
	// about order in the timeline returned by /sync.
	return msgEvent(evtID, badgeRoomID.String(), "@ada:example.org", 2000, &event.MessageEventContent{MsgType: event.MsgText, Body: evtID})
}

func (f *megolmBadgeFixture) receipt(evtID id.EventID, typ event.ReceiptType, thread event.ThreadID) *event.Event {
	content := event.ReceiptEventContent{}
	content.Set(evtID, typ, id.UserID(f.s.me.ID), event.ReadReceipt{ThreadID: thread, Timestamp: time.UnixMilli(10)})
	return &event.Event{Type: event.EphemeralEventReceipt, Content: event.Content{Parsed: &content}}
}

func (f *megolmBadgeFixture) decryptHeld(evtID string) *event.Event {
	f.Helper()
	snapshots := f.s.collectRaw()
	if len(snapshots) != 1 || snapshots[0].raw[evtID] == nil {
		f.Fatalf("test did not hold encrypted event %s", evtID)
	}
	dec, err := f.m.DecryptMegolmEvent(context.Background(), snapshots[0].raw[evtID].evt)
	if err != nil {
		f.Fatal(err)
	}
	f.s.applyDecrypted(snapshots[0], evtID, dec)
	return dec
}

func (f *megolmBadgeFixture) badges(unread, mentions int) {
	f.Helper()
	if r := f.s.rooms[badgeRoomID.String()]; r != nil {
		r.powerAsked = true // don't start an unrelated power-level fetch
	}
	m, ok := f.s.Room(badgeRoomID.String())
	rooms := f.s.Rooms()
	if !ok || m.Unread != unread || m.Mentions != mentions || len(rooms) != 1 || rooms[0].Unread != unread || rooms[0].Mentions != mentions {
		f.Fatalf("badge = %d unread / %d mentions; want %d / %d (aggregate %+v)", m.Unread, m.Mentions, unread, mentions, rooms)
	}
}

func (f *megolmBadgeFixture) readable(evtID string) {
	f.Helper()
	for _, e := range f.s.Timeline(badgeRoomID.String()) {
		if e.ID == evtID && e.Kind == model.EventText && e.Mentions {
			return
		}
	}
	f.Fatalf("%s did not decrypt to a mention in the timeline", evtID)
}

func TestLiveMegolmMentionSurvivesSyncCounts(t *testing.T) {
	for _, n := range []int{0, 5} {
		t.Run(map[int]string{0: "zero", 5: "nonzero"}[n], func(t *testing.T) {
			s, _ := testSynced()
			f := newMegolmBadgeFixture(t, s)
			f.seed()
			f.giveKey()
			e := f.locked("$mention", true, "@ada:example.org", "")
			counts := &mautrix.UnreadNotificationCounts{NotificationCount: n}
			f.response("seed", "live", false, counts, []*event.Event{e})
			f.readable("$mention")
			f.badges(max(1, n), 1)
			f.response("live", "repeat", false, counts, []*event.Event{e})
			f.response("repeat", "counts-only", false, counts, nil)
			f.badges(max(1, n), 1)
		})
	}
}

func TestLiveMegolmMentionIsCountedWhenKeyArrives(t *testing.T) {
	for _, tc := range []struct {
		name   string
		counts *mautrix.UnreadNotificationCounts
		locked int
	}{
		{name: "server says zero", counts: &mautrix.UnreadNotificationCounts{}},
		{name: "server omits counts", locked: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := testSynced()
			f := newMegolmBadgeFixture(t, s)
			f.seed()
			e := f.locked("$mention", true, "@ada:example.org", "")
			f.response("seed", "live", false, tc.counts, []*event.Event{e})
			f.badges(tc.locked, 0)
			f.giveKey()
			dec := f.decryptHeld("$mention")
			f.readable("$mention")
			f.badges(1, 1)
			f.b.Dispatch(context.Background(), dec)
			f.response("live", "counts-only", false, tc.counts, nil)
			f.badges(1, 1)
		})
	}
}

func TestLiveMegolmMentionCanUnlockThroughOverlappingHistory(t *testing.T) {
	s, _ := testSynced()
	f := newMegolmBadgeFixture(t, s)
	f.seed()
	e := f.locked("$mention", true, "@ada:example.org", "")
	f.response("seed", "live", false, &mautrix.UnreadNotificationCounts{}, []*event.Event{e})
	f.giveKey()
	snapshots := s.collectRaw()
	dec, err := f.m.DecryptMegolmEvent(context.Background(), snapshots[0].raw["$mention"].evt)
	if err != nil {
		t.Fatal(err)
	}
	// Gap filling can overlap an ID already received in a live sync.
	// The event's original arrival, not the decrypt path, qualified it.
	dec.Mautrix.EventSource |= sourceHistory
	s.historyEvent2(context.Background(), dec)
	f.readable("$mention")
	f.badges(1, 1)
}

func TestMegolmHistoryDoesNotAcquireLocalBadges(t *testing.T) {
	for _, tc := range []struct {
		name, since                                      string
		seed, limited, delayed, page, omitted, localRoom bool
	}{
		{name: "initial sync"},
		{name: "initial sync unlock", delayed: true},
		{name: "initial sync without counts", omitted: true},
		{name: "newly joined room", since: "seed"},
		{name: "newly joined room with local placeholder", since: "seed", localRoom: true},
		{name: "limited timeline", since: "seed", seed: true, limited: true},
		{name: "limited timeline unlock", since: "seed", seed: true, limited: true, delayed: true},
		{name: "limited timeline without counts", since: "seed", seed: true, limited: true, delayed: true, omitted: true},
		{name: "paged history unlock", seed: true, page: true, delayed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := testSynced()
			f := newMegolmBadgeFixture(t, s)
			if tc.seed {
				f.seed()
			}
			if tc.localRoom {
				s.roomOf(badgeRoomID.String()) // e.g. a newly created DM before its first sync
			}
			if !tc.delayed {
				f.giveKey()
			}
			e := f.locked("$history", true, "@ada:example.org", "")
			if tc.page {
				// /messages supplies an unparsed event to historyEvent.
				wire, err := json.Marshal(e)
				if err != nil {
					t.Fatal(err)
				}
				paged := &event.Event{}
				if err := json.Unmarshal(wire, paged); err != nil {
					t.Fatal(err)
				}
				s.historyEvent(context.Background(), badgeRoomID.String(), paged)
			} else {
				var counts *mautrix.UnreadNotificationCounts
				if !tc.omitted {
					counts = &mautrix.UnreadNotificationCounts{}
				}
				f.response(tc.since, "history", tc.limited, counts, []*event.Event{e})
			}
			f.badges(0, 0)
			if tc.delayed {
				f.giveKey()
				f.decryptHeld("$history")
			}
			f.readable("$history")
			f.response("history", "echo", false, &mautrix.UnreadNotificationCounts{}, []*event.Event{e})
			f.badges(0, 0)
		})
	}
}

func TestMegolmMentionUsesOwnReceiptOrderAndScope(t *testing.T) {
	for _, tc := range []struct {
		name  string
		typ   event.ReceiptType
		scope event.ThreadID
		root  id.EventID
		after bool
		want  int
	}{
		{name: "older private receipt", typ: event.ReceiptTypeReadPrivate, want: 1},
		{name: "newer public receipt", typ: event.ReceiptTypeRead, after: true},
		{name: "newer unthreaded receipt covers thread", typ: event.ReceiptTypeReadPrivate, root: "$root", after: true},
		{name: "newer main receipt leaves thread unread", typ: event.ReceiptTypeReadPrivate, scope: event.ReadReceiptThreadMain, root: "$root", after: true, want: 1},
		{name: "newer main receipt covers main", typ: event.ReceiptTypeRead, scope: event.ReadReceiptThreadMain, after: true},
		{name: "newer thread receipt covers thread", typ: event.ReceiptTypeRead, scope: "$root", root: "$root", after: true},
		{name: "newer other thread receipt leaves thread unread", typ: event.ReceiptTypeReadPrivate, scope: "$other", root: "$root", after: true, want: 1},
		{name: "newer thread receipt leaves main unread", typ: event.ReceiptTypeReadPrivate, scope: "$root", after: true, want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, timing := range []string{"immediate", "delayed"} {
				t.Run(timing, func(t *testing.T) {
					s, _ := testSynced()
					f := newMegolmBadgeFixture(t, s)
					f.seed()
					e := f.locked("$mention", true, "@ada:example.org", tc.root)
					at := badgePlain("$receipt")
					if tc.scope != "" && tc.scope != event.ReadReceiptThreadMain {
						at.Content.AsMessage().RelatesTo = &event.RelatesTo{Type: event.RelThread, EventID: tc.scope}
					}
					order := []*event.Event{at, e}
					if tc.after {
						order = []*event.Event{e, at}
					}
					if timing == "immediate" {
						f.giveKey()
					}
					counts := &mautrix.UnreadNotificationCounts{}
					f.response("seed", "live", false, counts, order, f.receipt("$receipt", tc.typ, tc.scope))
					if timing == "delayed" {
						f.badges(0, 0)
						f.giveKey()
						f.decryptHeld("$mention")
					}
					f.readable("$mention")
					f.badges(tc.want, tc.want)
					f.response("live", "repeat", false, counts, []*event.Event{e})
					f.badges(tc.want, tc.want)
				})
			}
		})
	}
}

func TestMegolmOpaqueAndNonMentionEventsDoNotInflateServerCounts(t *testing.T) {
	s, _ := testSynced()
	f := newMegolmBadgeFixture(t, s)
	f.seed()
	zero := &mautrix.UnreadNotificationCounts{}
	e := f.locked("$ordinary", false, "@ada:example.org", "")
	f.response("seed", "live", false, zero, []*event.Event{e})
	f.badges(0, 0)
	f.giveKey()
	f.decryptHeld("$ordinary")
	f.badges(0, 0)
	e = f.locked("$own", true, id.UserID(s.me.ID), "")
	f.response("live", "own", false, zero, []*event.Event{e})
	f.readable("$own")
	f.badges(0, 0)
}

func TestMegolmMentionDoesNotDuplicatePlaintextHighlight(t *testing.T) {
	s, _ := testSynced()
	f := newMegolmBadgeFixture(t, s)
	f.seed()
	f.giveKey()
	e := f.locked("$visible", true, "@ada:example.org", "")
	// v0.33 can send this optional cleartext copy along with ciphertext.
	e.Content.AsEncrypted().Mentions = &event.Mentions{UserIDs: []id.UserID{id.UserID(s.me.ID)}}
	f.response("seed", "live", false, &mautrix.UnreadNotificationCounts{NotificationCount: 3, HighlightCount: 1}, []*event.Event{e})
	f.readable("$visible")
	f.badges(3, 1)
}

func TestMegolmReceiptWithUnknownOrderDoesNotInventAMention(t *testing.T) {
	for _, timing := range []string{"same response", "still locked"} {
		t.Run(timing, func(t *testing.T) {
			s, _ := testSynced()
			f := newMegolmBadgeFixture(t, s)
			f.seed()
			e := f.locked("$mention", true, "@ada:example.org", "")
			zero := &mautrix.UnreadNotificationCounts{}
			// The target might be older than the loaded window, or a newer
			// event we haven't seen. 0/0 isn't a cursor.
			rr := f.receipt("$not-held", event.ReceiptTypeReadPrivate, "")
			if timing == "same response" {
				f.giveKey()
				f.response("seed", "live", false, zero, []*event.Event{e}, rr)
			} else {
				f.response("seed", "live", false, zero, []*event.Event{e})
				f.response("live", "unknown-receipt", false, zero, nil, rr)
				f.giveKey()
				f.decryptHeld("$mention")
			}
			f.readable("$mention")
			f.badges(0, 0)
		})
	}
}

func TestMegolmGapDefersUnconfirmedLateMention(t *testing.T) {
	s, _ := testSynced()
	f := newMegolmBadgeFixture(t, s)
	f.seed()
	e := f.locked("$mention", true, "@ada:example.org", "")
	zero := &mautrix.UnreadNotificationCounts{}
	f.response("seed", "live", false, zero, []*event.Event{e})
	f.response("live", "gap", true, zero, []*event.Event{badgePlain("$after-gap")})
	f.giveKey()
	f.decryptHeld("$mention")
	f.readable("$mention")
	f.badges(0, 0)
}

func TestMegolmUnorderedReceiptDoesNotClearProvenBadge(t *testing.T) {
	s, _ := testSynced()
	f := newMegolmBadgeFixture(t, s)
	f.seed()
	f.giveKey()
	e := f.locked("$mention", true, "@ada:example.org", "")
	zero := &mautrix.UnreadNotificationCounts{}
	f.response("seed", "live", false, zero, []*event.Event{e})
	f.badges(1, 1)
	f.response("live", "unknown-receipt", false, zero, nil, f.receipt("$not-held", event.ReceiptTypeRead, ""))
	f.badges(1, 1)
}

func TestMegolmReadWhileLockedDoesNotReappear(t *testing.T) {
	for _, path := range []string{"local marker while locked", "local marker after unlock", "other device while locked"} {
		t.Run(path, func(t *testing.T) {
			s, _ := testSynced()
			f := newMegolmBadgeFixture(t, s)
			f.seed()
			e := f.locked("$mention", true, "@ada:example.org", "")
			zero := &mautrix.UnreadNotificationCounts{}
			f.response("seed", "live", false, zero, []*event.Event{e})
			if path == "local marker after unlock" {
				f.giveKey()
				f.decryptHeld("$mention")
				f.badges(1, 1)
			}
			if path == "other device while locked" {
				// An own receipt-only sync still covers the held ID.
				f.response("live", "read", false, zero, nil, f.receipt("$mention", event.ReceiptTypeReadPrivate, ""))
			} else {
				seen := make(chan map[string]string, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodPost || r.URL.Path != "/_matrix/client/v3/rooms/!a/read_markers" {
						t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
						return
					}
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					seen <- body
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{}`))
				}))
				defer server.Close()
				cli, err := mautrix.NewClient(server.URL, id.UserID(s.me.ID), "test")
				if err != nil {
					t.Fatal(err)
				}
				cli.Syncer = f.b
				s.cli = cli
				s.MarkRead(badgeRoomID.String())
				select {
				case body := <-seen:
					if len(body) != 2 || body["m.fully_read"] != "$mention" || body["m.read.private"] != "$mention" {
						t.Fatalf("unexpected read marker: %v", body)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("expected local read marker")
				}
			}
			if path != "local marker after unlock" {
				f.giveKey()
				f.decryptHeld("$mention")
			}
			f.readable("$mention")
			f.response("live", "echo", false, zero, []*event.Event{e})
			f.badges(0, 0)
		})
	}
}
