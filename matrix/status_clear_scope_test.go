package matrix

import (
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"slopement/model"
)

func TestStatusStartupBlankDoesNotInferRemoteDeadline(t *testing.T) {
	for _, text := range []string{"Old", "Distinct new text"} {
		t.Run(text, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old := model.Status{Text: "Old", Until: time.Now().Add(time.Hour)}
				server := statusServer{t: t, data: storedStatusOf(old), writes: make(chan string, 4)}
				s, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
					if r.Method == http.MethodGet && r.URL.Path != ownStatusPath && r.URL.Path != ownPresencePath {
						return statusResponse(r, struct{}{}) // unrelated startup account data
					}
					return server.do(r)
				})
				s.fetchAccountData(t.Context())
				drainStatusUpdates(updates)
				go s.fetchPresence(t.Context())
				drainStatusUpdates(updates)
				if got := s.Me().Status; got.Text != "" || got.Set(time.Now()) {
					t.Fatalf("startup did not honor blank presence: %+v", got)
				}
				fresh := model.Status{Text: text, Until: old.Until.Add(time.Hour)}
				server.text, server.data = fresh.Text, storedStatusOf(fresh)
				syncedStatusText(s, updates, fresh.Text)
				drainStatusUpdates(updates)
				syncedStatusData(t, s, updates, fresh)
				drainStatusUpdates(updates)
				if got := s.Me().Status; got.Text != text || !got.Until.IsZero() || len(server.writes) != 0 {
					t.Fatalf("startup should show only the confirmed public text: status=%+v writes=%d", got, len(server.writes))
				}
			})
		})
	}
}

func TestStatusOlderSyncAfterClearAndRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := statusServer{t: t, text: "Before clear", writes: make(chan string, 8)}
		s, updates := queuedStatusSource(t, server.do)
		apply := func(text string) {
			syncedStatusText(s, updates, text)
			drainStatusUpdates(updates)
		}
		apply(server.text)
		server.text = ""
		apply("")
		if got := s.Me().Status; got != (model.Status{}) {
			t.Fatalf("clear did not settle: %+v", got)
		}

		server.text = "Current confirmed text"
		apply("First older snapshot")
		if got := s.Me().Status.Text; got != server.text {
			t.Fatalf("first sync did not trigger readback: %q", got)
		}
		syncedStatusText(s, updates, "Second older snapshot")
		if got := s.Me().Status.Text; got != server.text {
			t.Fatalf("older snapshot was published before readback: %q", got)
		}
		drainStatusUpdates(updates)
		if got := s.Me().Status.Text; got != server.text {
			t.Fatalf("second older snapshot replaced confirmed status: %q", got)
		}

		server.text = "Later remote edit"
		apply(server.text)
		if got := s.Me().Status.Text; got != server.text || len(server.writes) != 0 {
			t.Fatalf("later edit: local=%q, remote=%q, PUTs=%d", got, server.text, len(server.writes))
		}
	})
}

func TestStatusAfterClearMetadataAckAloneDoesNotEstablishDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := model.Status{Text: "Working", Until: time.Now().Add(time.Hour)}
		server := statusServer{t: t, text: old.Text, data: storedStatusOf(old), writes: make(chan string, 4)}
		lost := false
		s, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
			if lost && r.URL.Path == ownPresencePath {
				return nil, io.ErrUnexpectedEOF
			}
			return server.do(r)
		})
		syncedStatusText(s, updates, old.Text)
		syncedStatusData(t, s, updates, old)
		server.text = ""
		syncedStatusText(s, updates, "")
		drainStatusUpdates(updates)
		server.text = old.Text // a distinct presence-only status after the clear
		syncedStatusText(s, updates, old.Text)
		drainStatusUpdates(updates)
		if got := s.Me().Status; got.Text != old.Text || !got.Until.IsZero() {
			t.Fatalf("replacement should start untimed: %+v", got)
		}
		lost = true
		edit := model.Status{Text: old.Text, Until: old.Until.Add(time.Hour)}
		s.SetStatus(edit)
		drainStatusUpdates(updates)
		if got := s.Me().Status; got.Text != old.Text || !got.Until.IsZero() || server.data != storedStatusOf(edit) {
			t.Fatalf("acknowledging only metadata must not time the earlier presence-only status: local=%+v, metadata=%+v", got, server.data)
		}
		for range 2 {
			time.Sleep(time.Second)
			drainStatusUpdates(updates)
		}
		if s.statusCheck != nil || len(server.writes) != 1 {
			t.Fatalf("readback retries did not settle or resent a PUT: writes=%d", len(server.writes))
		}
	})
}
