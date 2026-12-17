package matrix

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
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
func TestSyncPresenceSynapse(t *testing.T) {
	base := os.Getenv("SLOPEMENT_TEST_SYNC_PRESENCE_SYNAPSE")
	if base == "" {
		t.Skip("requires a disposable loopback Synapse")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil {
		t.Fatal("use a disposable http://127.0.0.1 Synapse")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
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
	room, err := own.CreateRoom(ctx, &mautrix.ReqCreateRoom{Preset: "private_chat", Invite: []id.UserID{observer.UserID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := observer.JoinRoomByID(ctx, room.RoomID); err != nil {
		t.Fatal(err)
	}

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
	select {
	case expire := <-updates:
		expire() // run the status timer's callback on the model owner's thread
	case <-time.After(3 * time.Second):
		t.Fatal("status did not schedule expiration")
	}
	observe("custom status expired while passive", event.PresenceOffline, "", time.Second)

	// On this Synapse, sending from fully offline leaves it offline. But
	// passive sync doesn't erase a previous idle state, and sending from
	// that residual state can still advertise Online.
	s.SetSyncPresence(model.SyncPresenceIdle)
	waitPoll(event.PresenceUnavailable)
	observe("A idle before returning to passive", event.PresenceUnavailable, "", time.Second)
	s.SetSyncPresence(model.SyncPresencePassive)
	waitPoll(event.PresenceOffline)
	observe("A passive with residual idle state", event.PresenceUnavailable, "", 0)
	if _, err := own.SendText(ctx, room.RoomID, "A message while syncing passively"); err != nil {
		t.Fatal(err)
	}
	observe("sending while passive can still mark A online", event.PresenceOnline, "", time.Second)
}
