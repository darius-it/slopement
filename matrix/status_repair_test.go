package matrix

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"slopement/model"
)

func statusUpdates(t *testing.T, s *Source) func() func() {
	t.Helper()
	updates := make(chan func(), 8)
	s.SetUpdate(func(fn func()) { updates <- fn })
	return func() func() {
		t.Helper()
		select {
		case fn := <-updates:
			return fn
		case <-time.After(3 * time.Second):
			t.Fatal("no model update")
			return nil
		}
	}
}

func TestExpiryPreservesUnseenSecondDeviceStatus(t *testing.T) {
	t.Run("new text", func(t *testing.T) {
		testExpiryPreservesRemoteStatus(t, "Newer from device B", false)
	})
	t.Run("same text, renewed expiry", func(t *testing.T) {
		testExpiryPreservesRemoteStatus(t, "Old", true)
	})
}

func testExpiryPreservesRemoteStatus(t *testing.T, remoteText string, renewed bool) {
	t.Helper()
	var reads atomic.Int32
	old := model.Status{Text: "Old", Until: time.Now().Add(-time.Second).Truncate(time.Millisecond)}
	serverUntil := old.Until
	var wantUntil time.Time
	if renewed {
		serverUntil = old.Until.Add(time.Hour)
		wantUntil = serverUntil
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/account_data/"+statusData) {
			fmt.Fprintf(w, `{"text":"Old","until":%d}`, serverUntil.UnixMilli())
			return
		}
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/presence/@me:example.org/status") {
			t.Errorf("expiry wrote without verifying the old status: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reads.Add(1)
		fmt.Fprintf(w, `{"presence":"online","status_msg":%q}`, remoteText)
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	next := statusUpdates(t, s)
	s.savedStatus = old
	s.setPresence(s.me.ID, "Me", model.Online, "Old", 0)
	if got := s.Me().Status; got.Text != "Old" || got.Set(time.Now()) {
		t.Fatalf("expired text should be hidden without an automatic write: %+v", got)
	}
	next()() // expiry timer
	next()() // direct read applied on model thread
	if got := s.Me().Status; got.Text != remoteText || !got.Until.Equal(wantUntil) || reads.Load() != 1 {
		t.Fatalf("expiry did not preserve device B's status: %+v (reads %d)", got, reads.Load())
	}
}

func TestExpiryReadFailureIsBoundedAndDoesNotWrite(t *testing.T) {
	old := model.Status{Text: "Old", Until: time.Now().Add(-time.Second).Truncate(time.Millisecond)}
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/presence/@me:example.org/status") {
			fmt.Fprint(w, `{"presence":"online","status_msg":"Old"}`)
			return
		}
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/account_data/"+statusData) {
			t.Errorf("unconfirmed expiry issued %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reads.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"errcode":"M_UNKNOWN","error":"unavailable"}`)
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	next := statusUpdates(t, s)
	s.savedStatus = old
	s.setPresence(s.me.ID, "Me", model.Online, "Old", 0)
	next()() // expiry timer
	for range 2 {
		next()() // failed read
		next()() // retry timer
	}
	next()() // last failure
	if reads.Load() != 3 || s.statusCheck != nil || s.Me().Status.Set(time.Now()) {
		t.Fatalf("expiry did not stop after three failures: reads=%d, check=%v, status=%+v", reads.Load(), s.statusCheck != nil, s.Me().Status)
	}
}

func TestExpiryReadCannotClearNewerLocalStatus(t *testing.T) {
	old := model.Status{Text: "Old", Until: time.Now().Add(-time.Second).Truncate(time.Millisecond)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/account_data/"+statusData):
			fmt.Fprintf(w, `{"text":"Old","until":%d}`, old.Until.UnixMilli())
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/presence/@me:example.org/status"):
			fmt.Fprint(w, `{"presence":"online","status_msg":"Old"}`)
		default:
			t.Errorf("obsolete expiry wrote: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	next := statusUpdates(t, s)
	s.savedStatus = old
	s.setPresence(s.me.ID, "Me", model.Online, "Old", 0)
	next()() // expiry timer
	delayed := next()
	s.onPresence(t.Context(), presenceEvent(s.me.ID, event.PresenceOnline, "New"))
	next()()
	delayed()
	if got := s.Me().Status.Text; got != "New" {
		t.Fatalf("outdated expiry read erased new status: %q", got)
	}
}

func TestOwnStatusReconciliationRetriesAfterFailure(t *testing.T) {
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet || r.URL.Path != ownPresencePath {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if reads.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"errcode":"M_UNKNOWN","error":"retry"}`)
			return
		}
		fmt.Fprint(w, `{"presence":"online","status_msg":"Remote status"}`)
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.statusContext = t.Context()
	s.setPresence(s.me.ID, "Me", model.Online, "Local status", 0)
	next := statusUpdates(t, s)
	s.onPresence(t.Context(), presenceEvent(s.me.ID, event.PresenceOnline, ""))
	next()() // ambiguous blank sync
	next()() // failed read
	if got := s.Me().Status.Text; got != "Local status" {
		t.Fatalf("failed read changed the status: %q", got)
	}
	next()() // retry, without another sync event
	next()() // readback
	if got := s.Me().Status.Text; got != "Remote status" || reads.Load() != 2 {
		t.Fatalf("follow-up did not reconcile status: %q (reads %d)", got, reads.Load())
	}
}
