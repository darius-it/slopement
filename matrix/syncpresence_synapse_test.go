package matrix

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// Use a disposable Synapse with tracked presence and dummy registration
// enabled and raised rc_presence.per_user limits. For example, set
// SLOPEMENT_TEST_SYNC_PRESENCE_SYNAPSE=http://127.0.0.1:18786.
// The test works with default timeouts; setting presence.sync_online_timeout
// to 8s makes it faster. It creates two accounts, three devices and a room.
func synapsePresenceFixture(t *testing.T) (context.Context, *mautrix.Client, *mautrix.Client, func() *mautrix.Client, id.RoomID) {
	t.Helper()
	base := os.Getenv("SLOPEMENT_TEST_SYNC_PRESENCE_SYNAPSE")
	if base == "" {
		t.Skip("requires a disposable loopback Synapse")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil {
		t.Fatal("use a disposable http://127.0.0.1 Synapse")
	}
	t.Cleanup(Isolate(t.TempDir()))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	newClient := func() *mautrix.Client {
		t.Helper()
		cli, err := mautrix.NewClient(base, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return cli
	}
	const password = "disposable-loopback-test"
	register := func(prefix string) *mautrix.Client {
		t.Helper()
		cli := newClient()
		r, err := cli.RegisterDummy(ctx, &mautrix.ReqRegister[any]{
			Username: fmt.Sprintf("%s%d", prefix, time.Now().UnixNano()), Password: password,
		})
		if err != nil {
			t.Fatal(err)
		}
		cli.UserID, cli.DeviceID, cli.AccessToken = r.UserID, r.DeviceID, r.AccessToken
		return cli
	}
	own, observer := register("presence"), register("observer")
	loginAgain := func() *mautrix.Client {
		t.Helper()
		second := newClient()
		if _, err := second.Login(ctx, &mautrix.ReqLogin{Type: mautrix.AuthTypePassword,
			Identifier: mautrix.UserIdentifier{Type: mautrix.IdentifierTypeUser, User: string(own.UserID)},
			Password:   password, StoreCredentials: true,
		}); err != nil {
			t.Fatal(err)
		}
		if own.UserID == observer.UserID || second.UserID != own.UserID ||
			second.DeviceID == "" || second.DeviceID == own.DeviceID || second.AccessToken == own.AccessToken {
			t.Fatal("test requires two distinct authenticated devices and an independent observer account")
		}
		return second
	}
	room, err := own.CreateRoom(ctx, &mautrix.ReqCreateRoom{Preset: "private_chat", Invite: []id.UserID{observer.UserID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := observer.JoinRoomByID(ctx, room.RoomID); err != nil {
		t.Fatal(err)
	}
	return ctx, own, observer, loginAgain, room.RoomID
}

func TestSyncPresenceSynapse(t *testing.T) {
	ctx, own, observer, loginAgain, room := synapsePresenceFixture(t)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	second := loginAgain()

	const status = "Existing custom status"
	if err := own.SetPresence(ctx, mautrix.ReqPresence{Presence: event.PresenceOnline, StatusMsg: status}); err != nil {
		t.Fatal(err)
	}
	polls := make(chan event.Presence, 32)
	own.ResponseHook = func(req *http.Request, resp *http.Response, err error, _ time.Duration) {
		if err == nil && resp != nil && resp.StatusCode == http.StatusOK && strings.HasSuffix(req.URL.Path, "/v3/sync") {
			select {
			case polls <- event.Presence(req.URL.Query().Get("set_presence")):
			case <-ctx.Done():
			}
		}
	}
	s := NewSource(&Session{UserID: own.UserID, DeviceID: own.DeviceID})
	s.cli = own
	s.statusContext = ctx
	s.bindSyncPresence()
	updates := make(chan func(), 4)
	s.SetUpdate(func(fn func()) { updates <- fn })
	done := make(chan struct{})
	go func() { defer close(done); s.syncLoop(ctx) }()
	defer func() { cancel(); <-done }()
	waitPoll := func(want event.Presence) {
		t.Helper()
		deadline := time.After(6 * time.Second)
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case mode := <-polls:
				if mode == want {
					return
				}
			case now := <-tick.C:
				// Wake a normal long poll with real sync data instead of
				// cancelling it or sending an action that bumps presence.
				if err := own.SetAccountData(ctx, "com.slopement.test_poll", map[string]int64{"tick": now.UnixNano()}); err != nil {
					t.Fatal(err)
				}
			case <-deadline:
				t.Fatalf("no successful /sync with set_presence=%s", want)
			}
		}
	}
	observe := func(label string, want event.Presence, msg string, within time.Duration) {
		t.Helper()
		start := time.Now()
		for {
			p, err := observer.GetPresence(ctx, own.UserID)
			if err != nil {
				t.Fatal(err)
			}
			if p.Presence == want && p.StatusMsg == msg {
				t.Logf("%s: observer sees %s/%q after %s", label, p.Presence, p.StatusMsg, time.Since(start).Round(time.Millisecond))
				return
			}
			if time.Since(start) >= within {
				t.Fatalf("%s: observer sees %s/%q, want %s/%q", label, p.Presence, p.StatusMsg, want, msg)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	waitPoll(event.PresenceOnline)
	observe("A active", event.PresenceOnline, status, 0)
	s.SetSyncPresence(model.SyncPresenceIdle)
	waitPoll(event.PresenceUnavailable)
	observe("A idle after being active", event.PresenceUnavailable, status, time.Second)
	if _, err := second.SyncRequest(ctx, 0, "", "", false, event.PresenceOnline); err != nil {
		t.Fatal(err)
	}
	observe("A idle, B active", event.PresenceOnline, status, 0)
	s.SetSyncPresence(model.SyncPresencePassive)
	waitPoll(event.PresenceOffline)
	observe("A passive, B recently active", event.PresenceOnline, status, 0)
	observe("A passive, B times out", event.PresenceOffline, status, 45*time.Second)

	s.SetSyncPresence(model.SyncPresenceActive)
	waitPoll(event.PresenceOnline)
	observe("A active again", event.PresenceOnline, status, 0)
	s.SetSyncPresence(model.SyncPresencePassive)
	waitPoll(event.PresenceOffline)
	observe("A passive immediately after active", event.PresenceOnline, status, 0)
	observe("A passive after timeout", event.PresenceOffline, status, 60*time.Second)

	s.SetStatus(model.Status{Text: "Short break", Until: time.Now().Add(time.Second)})
	observe("custom status saved while passive", event.PresenceOffline, "Short break", time.Second)
	for _, step := range []string{"save", "timer", "readback"} {
		select {
		case expire := <-updates:
			expire() // run the timer and readback on the model owner's thread
		case <-time.After(3 * time.Second):
			t.Fatalf("status expiry %s did not complete", step)
		}
	}
	if got := s.Me().Status; got.Text != "Short break" || got.Set(time.Now()) {
		t.Fatalf("expiry did not hide the status locally: %+v", got)
	}
	observe("local expiry did not clear public status", event.PresenceOffline, "Short break", 0)
	s.SetStatus(model.Status{})
	observe("explicit clear while passive", event.PresenceOffline, "", time.Second)

	// On this Synapse, sending from fully offline leaves it offline. But
	// passive sync doesn't erase a previous idle state, and sending from
	// that residual state can still advertise Online.
	s.SetSyncPresence(model.SyncPresenceIdle)
	waitPoll(event.PresenceUnavailable)
	observe("A idle before returning to passive", event.PresenceUnavailable, "", time.Second)
	s.SetSyncPresence(model.SyncPresencePassive)
	waitPoll(event.PresenceOffline)
	observe("A passive with residual idle state", event.PresenceUnavailable, "", 0)
	if _, err := own.SendText(ctx, room, "A message while syncing passively"); err != nil {
		t.Fatal(err)
	}
	observe("sending while passive can still mark A online", event.PresenceOnline, "", time.Second)
}

func TestCustomStatusSecondLoginSynapse(t *testing.T) {
	ctx, own, observer, loginAgain, _ := synapsePresenceFixture(t)
	const text = "Working across devices"
	until := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	s := NewSource(&Session{UserID: own.UserID, DeviceID: own.DeviceID})
	s.cli = own
	s.statusContext = ctx
	s.SetStatus(model.Status{Text: text, Until: until})
	var saved storedStatus
	observe := func() string {
		t.Helper()
		p, err := observer.GetPresence(ctx, own.UserID)
		if err != nil {
			t.Fatal(err)
		}
		return p.StatusMsg
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		err := own.GetAccountData(ctx, statusData, &saved)
		if err == nil && saved == (storedStatus{Text: text, Until: until.UnixMilli()}) && observe() == text {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("A's save did not reach account data and observer: %v, %+v", err, saved)
		}
		time.Sleep(20 * time.Millisecond)
	}
	second := loginAgain()
	if got := observe(); got != text {
		t.Fatalf("B's login changed server status to %q", got)
	}
	b := NewSource(&Session{UserID: second.UserID, DeviceID: second.DeviceID})
	b.cli = second
	updates := make(chan func(), 4)
	b.SetUpdate(func(fn func()) { updates <- fn })
	apply := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("no status update")
		}
	}
	syncer := mautrix.NewDefaultSyncer()
	syncer.OnEventType(event.EphemeralEventPresence, b.onPresence)
	syncer.OnEventType(statusType, b.onStatusData)
	initial, err := second.SyncRequest(ctx, 0, "", "", false, event.PresenceOnline)
	if err != nil {
		t.Fatal(err)
	}
	b.beginBatch()
	if err := syncer.ProcessResponse(ctx, initial, ""); err != nil {
		t.Fatal(err)
	}
	b.endBatch(initial.NextBatch, nil)
	apply()
	if got := observe(); got != text {
		t.Fatalf("B's initial sync changed server status to %q", got)
	}
	if got := b.Me().Status; got.Text != text || !got.Until.Equal(until) {
		t.Fatalf("initial sync displayed %+v while observer still sees %q", got, text)
	}
	t.Log("A's save reached the observer and B's actual login and initial sync preserved it")

	// A Matrix client can clear the presence status without touching Slopement's
	// private expiry metadata. B must honor it now; a fresh session must not
	// republish the old status merely because the metadata is still present.
	if err := own.SetPresence(ctx, mautrix.ReqPresence{Presence: event.PresenceOnline}); err != nil {
		t.Fatal(err)
	}
	if got := observe(); got != "" {
		t.Fatalf("observer did not see A's clear: %q", got)
	}
	fresh := NewSource(&Session{UserID: second.UserID, DeviceID: second.DeviceID})
	fresh.cli = second
	fresh.SetUpdate(func(fn func()) { fn() })
	fresh.fetchAccountData(ctx)
	fresh.fetchPresence(ctx)
	if got := fresh.Me().Status.Text; got != "" {
		t.Fatalf("restarting B revived A's intentional clear: %q", got)
	}
	if got := observe(); got != "" {
		t.Fatalf("observer sees %q after B learned of the clear", got)
	}
	next, err := second.SyncRequest(ctx, 0, initial.NextBatch, "", false, event.PresenceOnline)
	if err != nil {
		t.Fatal(err)
	}
	b.beginBatch()
	if err := syncer.ProcessResponse(ctx, next, initial.NextBatch); err != nil {
		t.Fatal(err)
	}
	b.endBatch(next.NextBatch, nil)
	apply()
	apply() // confirm the blank sync event with the real presence endpoint
	if got := b.Me().Status.Text; got != "" {
		t.Fatalf("B still shows %q after A cleared", got)
	}
	var afterClear storedStatus
	if err := second.GetAccountData(ctx, statusData, &afterClear); err != nil || afterClear != saved {
		t.Fatalf("presence clear unexpectedly changed account data: %+v, %v", afterClear, err)
	}

	t.Log("the observer and both B sessions stayed blank after A's intentional clear")
}

func TestStatusAfterClearSynapse(t *testing.T) {
	ctx, own, observer, loginAgain, _ := synapsePresenceFixture(t)
	second := loginAgain()
	const text = "Working across devices"
	until := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	if err := own.SetAccountData(ctx, statusData, storedStatusOf(model.Status{Text: text, Until: until})); err != nil {
		t.Fatal(err)
	}
	if err := own.SetPresence(ctx, mautrix.ReqPresence{Presence: event.PresenceOnline}); err != nil {
		t.Fatal(err)
	}
	var writes atomic.Int32
	second.RequestHook = func(req *http.Request) {
		if req.Method == http.MethodPut {
			writes.Add(1)
		}
	}
	b := NewSource(&Session{UserID: second.UserID, DeviceID: second.DeviceID})
	b.cli, b.statusContext = second, ctx
	updates := make(chan func(), 16)
	b.SetUpdate(func(fn func()) { updates <- fn })
	applyUntil := func(ready func() bool) {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for !ready() {
			select {
			case fn := <-updates:
				fn()
			case <-timer.C:
				t.Fatalf("status work did not settle: %+v", b.Me().Status)
			}
		}
	}
	b.fetchAccountData(ctx)
	applyUntil(func() bool { return b.statusDataSeen })
	go b.fetchPresence(ctx)
	applyUntil(func() bool { return b.statusCleared })
	if b.Me().Status.Text != "" || writes.Load() != 0 {
		t.Fatalf("startup restored cleared presence: %+v, PUTs=%d", b.Me().Status, writes.Load())
	}

	syncer := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: b}
	syncer.OnEventType(event.EphemeralEventPresence, b.onPresence)
	syncer.OnEventType(statusType, b.onStatusData)
	var since string
	syncOnce := func() {
		t.Helper()
		resp, err := second.SyncRequest(ctx, 0, since, "", false, event.PresenceOnline)
		if err != nil {
			t.Fatal(err)
		}
		if err := syncer.ProcessResponse(ctx, resp, since); err != nil {
			t.Fatal(err)
		}
		since = resp.NextBatch
		applyUntil(func() bool { return b.token == since && b.statusCheck == nil })
	}
	syncOnce()
	renewed := model.Status{Text: text, Until: until.Add(time.Hour)}
	if err := own.SetAccountData(ctx, statusData, storedStatusOf(renewed)); err != nil {
		t.Fatal(err)
	}
	if err := own.SetPresence(ctx, mautrix.ReqPresence{Presence: event.PresenceOnline, StatusMsg: text}); err != nil {
		t.Fatal(err)
	}
	syncOnce()
	p, err := observer.GetPresence(ctx, own.UserID)
	if err != nil || p == nil || p.StatusMsg != text {
		t.Fatalf("independent observer did not see A's status: %v, %+v", err, p)
	}
	if got := b.Me().Status; got.Text != text || !got.Until.IsZero() || writes.Load() != 0 {
		t.Fatalf("B must show the remote text without inferring its expiry: %+v, PUTs=%d", got, writes.Load())
	}
	var saved storedStatus
	if err := second.GetAccountData(ctx, statusData, &saved); err != nil || saved != storedStatusOf(renewed) {
		t.Fatalf("B altered A's expiry metadata: %+v, %v", saved, err)
	}
	t.Log("A renewed after B started on blank presence; B showed the text without a deadline and sent no PUTs")

	b.SetStatus(renewed)
	applyUntil(func() bool { return b.statusEdit == nil && b.statusCheck == nil })
	if got := b.Me().Status; got != renewed || writes.Load() != 2 {
		t.Fatalf("B's explicit timed save did not retain the deadline: %+v, PUTs=%d", got, writes.Load())
	}
	b.SetStatus(model.Status{})
	applyUntil(func() bool { return b.statusEdit == nil && b.statusCheck == nil })
	p, err = observer.GetPresence(ctx, own.UserID)
	if err != nil || p == nil || p.StatusMsg != "" || writes.Load() != 4 {
		t.Fatalf("B's explicit Clear did not remove public text: %v, %+v, PUTs=%d", err, p, writes.Load())
	}
	var cleared map[string]any
	if err := second.GetAccountData(ctx, statusData, &cleared); err != nil || cleared == nil || len(cleared) != 0 {
		t.Fatalf("B's explicit Clear did not reset expiry metadata: %+v, %v", cleared, err)
	}
}

// Sync tokens can be processed in order even when a GET has seen further
// ahead than the next accepted sync response.
func TestStatusOlderAcceptedSyncAfterClearSynapse(t *testing.T) {
	ctx, own, observer, loginAgain, _ := synapsePresenceFixture(t)
	second := loginAgain()
	var writes atomic.Int32
	second.RequestHook = func(req *http.Request) {
		if req.Method == http.MethodPut {
			writes.Add(1)
		}
	}
	s := NewSource(&Session{UserID: second.UserID, DeviceID: second.DeviceID})
	s.cli, s.statusContext = second, ctx
	updates := make(chan func(), 16)
	s.SetUpdate(func(fn func()) { updates <- fn })
	syncer := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: s}
	syncer.OnEventType(event.EphemeralEventPresence, s.onPresence)
	syncer.OnEventType(statusType, s.onStatusData)
	var applied string
	snapshot := func(since, want string) *mautrix.RespSync {
		t.Helper()
		resp, err := second.SyncRequest(ctx, 0, since, "", false, event.PresenceOnline)
		if err != nil {
			t.Fatal(err)
		}
		for _, evt := range resp.Presence.Events {
			msg, _ := evt.Content.Raw["status_msg"].(string)
			if evt.Sender == own.UserID && msg == want {
				return resp
			}
		}
		t.Fatalf("Synapse snapshot did not contain status %q", want)
		return nil
	}
	apply := func(resp *mautrix.RespSync) {
		t.Helper()
		if err := syncer.ProcessResponse(ctx, resp, applied); err != nil {
			t.Fatal(err)
		}
		applied = resp.NextBatch
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for s.token != applied || s.statusCheck != nil {
			select {
			case fn := <-updates:
				fn()
			case <-timer.C:
				t.Fatalf("snapshot/read did not settle: %+v", s.Me().Status)
			}
		}
	}
	set := func(text string) {
		t.Helper()
		if err := own.SetPresence(ctx, mautrix.ReqPresence{Presence: event.PresenceOnline, StatusMsg: text}); err != nil {
			t.Fatal(err)
		}
	}
	assertStatus := func(stage, want string) {
		t.Helper()
		p, err := observer.GetPresence(ctx, own.UserID)
		if err != nil || p == nil || p.StatusMsg != want {
			t.Fatalf("%s: observer did not see %q: %v, %+v", stage, want, err, p)
		}
		if got := s.Me().Status; got != (model.Status{Text: p.StatusMsg}) || writes.Load() != 0 {
			t.Fatalf("%s: local=%+v, observer=%q, PUTs=%d", stage, got, p.StatusMsg, writes.Load())
		}
	}

	set("Before clear")
	apply(snapshot("", "Before clear"))
	set("")
	apply(snapshot(applied, ""))
	assertStatus("confirmed clear", "")
	set("First older snapshot")
	first := snapshot(applied, "First older snapshot")
	set("Second older snapshot")
	secondSnapshot := snapshot(first.NextBatch, "Second older snapshot")
	set("Current confirmed text")
	apply(first)
	assertStatus("first older sync", "Current confirmed text")
	apply(secondSnapshot)
	assertStatus("second older sync", "Current confirmed text")

	later := model.Status{Text: "Later remote edit", Until: time.Now().Add(time.Hour)}
	if err := own.SetAccountData(ctx, statusData, storedStatusOf(later)); err != nil {
		t.Fatal(err)
	}
	set(later.Text)
	apply(snapshot(applied, later.Text))
	assertStatus("later remote edit with unversioned expiry", later.Text)
	var saved storedStatus
	if err := second.GetAccountData(ctx, statusData, &saved); err != nil || saved != storedStatusOf(later) {
		t.Fatalf("readback altered the remote expiry: %+v, %v", saved, err)
	}
}
