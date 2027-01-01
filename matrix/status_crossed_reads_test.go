package matrix

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"slopement/model"
)

// Keep the exact independent interleaving: the clear is confirmed by a
// presence response whose preceding metadata GET missed an entire renewal.
func TestStatusClearBetweenResourceReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := model.Status{Text: "Working", Until: time.Now().Add(time.Hour)}
		renewed := model.Status{Text: old.Text, Until: old.Until.Add(time.Hour)}
		server := statusServer{t: t, text: old.Text, data: storedStatusOf(old), writes: make(chan string, 4)}
		confirmStarted, confirmRelease := make(chan struct{}), make(chan struct{})
		hold := true
		s, updates := queuedStatusSource(t, func(r *http.Request) (*http.Response, error) {
			if hold && r.Method == http.MethodGet && r.URL.Path == ownPresencePath {
				hold = false
				close(confirmStarted)
				<-confirmRelease
			}
			return server.do(r)
		})
		syncedStatusText(s, updates, old.Text)
		syncedStatusData(t, s, updates, old)
		server.text = ""
		syncedStatusText(s, updates, "")
		<-confirmStarted // the metadata response has already been read
		server.text, server.data = renewed.Text, storedStatusOf(renewed)
		server.text = "" // clear leaves private metadata behind
		close(confirmRelease)
		drainStatusUpdates(updates)
		if !s.statusCleared || s.Me().Status.Text != "" {
			t.Fatalf("clear not confirmed: %+v", s.Me().Status)
		}
		server.text = old.Text // a client that only writes presence reuses the text
		syncedStatusText(s, updates, old.Text)
		drainStatusUpdates(updates)
		syncedStatusData(t, s, updates, renewed) // delayed account-data event
		drainStatusUpdates(updates)
		if got := s.Me().Status; got.Text != old.Text || !got.Until.IsZero() {
			t.Fatalf("same text after confirmed clear inherited obsolete expiry: got=%+v; old=%s; obsolete=%s; writes=%d", got, old.Until, renewed.Until, len(server.writes))
		}
		if len(server.writes) != 0 {
			t.Fatalf("unexpected writes: %d", len(server.writes))
		}
	})
}
