package matrix

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"

	"slopement/model"
)

func TestSyncPresenceChangesWithoutWritingStatus(t *testing.T) {
	type poll struct{ mode, since string }
	polls := make(chan poll)
	processing := make(chan string)
	releaseResponse := make(chan struct{})
	applied := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/_matrix/client/v3/user/@me:test/filter":
			fmt.Fprint(w, `{"filter_id":"1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/_matrix/client/v3/sync":
			select {
			case polls <- poll{r.URL.Query().Get("set_presence"), r.URL.Query().Get("since")}:
			case <-r.Context().Done():
				return
			}
			fmt.Fprintf(w, `{"next_batch":%q}`, r.URL.Query().Get("since")+"-next")
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	cli, err := mautrix.NewClient(srv.URL, "@me:test", "token")
	if err != nil {
		t.Fatal(err)
	}
	cli.Store = &tokenStore{SyncStore: mautrix.NewMemorySyncStore(), token: "start"}
	s, _ := testSynced()
	s.cli = cli
	s.bindSyncPresence()
	s.me.Presence = model.Offline
	api := model.SyncPresenceControl(s)
	ctx, cancel := context.WithCancel(t.Context())
	cli.Syncer.(*mautrix.DefaultSyncer).OnSync(func(run context.Context, response *mautrix.RespSync, since string) bool {
		select {
		case processing <- since:
		case <-ctx.Done():
			return false
		}
		select {
		case <-releaseResponse:
		case <-ctx.Done():
			return false
		}
		if err := run.Err(); err != nil {
			t.Errorf("presence selection cancelled accepted response %q: %v", response.NextBatch, err)
			return false
		}
		applied <- response.NextBatch
		return true
	})
	done := make(chan struct{})
	go func() { defer close(done); s.syncLoop(ctx) }()
	defer func() { cancel(); <-done }()
	wantPoll := func(mode, since string) {
		t.Helper()
		select {
		case got := <-polls:
			if got != (poll{mode, since}) {
				t.Fatalf("poll = %+v, want %q since %q", got, mode, since)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("missing %q poll", mode)
		}
	}
	wantPoll("online", "start")
	since := "start"
	for _, selection := range []struct {
		mode model.SyncPresence
		wire string
	}{
		{model.SyncPresenceIdle, "unavailable"},
		{model.SyncPresencePassive, "offline"},
		{model.SyncPresenceActive, "online"},
	} {
		select {
		case got := <-processing:
			if got != since {
				t.Fatalf("processing since %q, want %q", got, since)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("accepted response did not enter processing")
		}
		if !api.SetSyncPresence(selection.mode) || api.SyncPresence() != selection.mode {
			t.Fatalf("selection %v not accepted locally", selection.mode)
		}
		releaseResponse <- struct{}{}
		since += "-next"
		wantPoll(selection.wire, since)
		select {
		case token := <-applied:
			if token != since {
				t.Fatalf("applied response %q before next poll, want %q", token, since)
			}
		default:
			t.Fatal("next poll began without applying the accepted response")
		}
	}
	if api.SetSyncPresence(model.SyncPresence(99)) || api.SyncPresence() != model.SyncPresenceActive {
		t.Fatal("invalid mode replaced the active selection")
	}
	if s.Me().Presence != model.Offline {
		t.Fatal("local selection changed observed account presence")
	}
}

func TestStatusWritesRespectSyncPresence(t *testing.T) {
	for _, tc := range []struct {
		mode model.SyncPresence
		wire event.Presence
	}{
		{model.SyncPresenceIdle, event.PresenceUnavailable},
		{model.SyncPresencePassive, event.PresenceOffline},
	} {
		t.Run(string(tc.wire), func(t *testing.T) {
			writes := make(chan mautrix.ReqPresence, 2)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodPut && r.URL.Path == "/_matrix/client/v3/presence/@me:example.org/status":
					var body mautrix.ReqPresence
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					writes <- body
				case r.Method == http.MethodPut && r.URL.Path == "/_matrix/client/v3/user/@me:example.org/account_data/"+statusData:
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
				fmt.Fprint(w, `{}`)
			}))
			defer srv.Close()
			s, _ := testSynced()
			var err error
			s.cli, err = mautrix.NewClient(srv.URL, "@me:example.org", "token")
			if err != nil {
				t.Fatal(err)
			}
			s.me.Presence = model.Online // another device may be online
			s.statusContext = t.Context()
			next := statusUpdates(t, s)
			s.SetSyncPresence(tc.mode)
			await := func(msg string) {
				t.Helper()
				select {
				case body := <-writes:
					if body.Presence != tc.wire || body.StatusMsg != msg {
						t.Fatalf("status write = %+v, want %q/%q", body, tc.wire, msg)
					}
				case <-time.After(3 * time.Second):
					t.Fatal("missing custom status write")
				}
			}
			s.SetStatus(model.Status{Text: "Having lunch"})
			await("Having lunch")
			next()() // finish the save on the model thread
			s.SetStatus(model.Status{})
			await("")
			next()()
		})
	}
}
