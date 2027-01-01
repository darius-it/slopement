package matrix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"maunium.net/go/mautrix"

	"slopement/model"
)

// A message older than what the app holds is found once it is paged in: how
// an encrypted room's old messages become searchable. PageBack pages until
// the start, reporting each page and the end.
func TestPageBackMakesOldMessagesSearchable(t *testing.T) {
	var pages int
	srv := historyServer(t, &pages)
	defer srv.Close()
	s, _ := testSynced()
	cli, err := mautrix.NewClient(srv.URL, "@me:example.org", "token")
	if err != nil {
		t.Fatal(err)
	}
	s.cli = cli
	updates := searchUpdates(s)
	r := s.roomOf("!a")
	r.encrypted = true
	r.appendEvent(model.Event{ID: "$c", Sender: "@ada:example.org", Kind: model.EventText, Body: "newest", Time: time.UnixMilli(5000)}, "Ada", false)

	q := model.ParseSearch("first")
	if len(s.localHits(q)) != 0 {
		t.Fatal("the old message was found before it was loaded")
	}

	finished := false
	s.PageBack(context.Background(), "!a", 5, func(done, _ bool) { finished = done })
	for !finished {
		applySearchUpdate(t, updates)
	}
	hits := s.localHits(q)
	if len(hits) != 1 || hits[0].Event != "$a" {
		t.Fatalf("after paging back: %+v", hits)
	}
	// And only that room, when asked for one.
	other := s.roomOf("!b")
	other.appendEvent(model.Event{ID: "$o", Sender: "@ada:example.org", Kind: model.EventText, Body: "first thing elsewhere", Time: time.UnixMilli(6000)}, "Ada", false)
	q.Room = "!a"
	if h := s.localHits(q); len(h) != 1 || h[0].Room != "!a" {
		t.Fatalf("a room-limited search: %+v", h)
	}
	q.Room = ""
	if h := s.localHits(q); len(h) != 2 {
		t.Fatalf("an unlimited search: %+v", h)
	}
}

func TestPageBackCancelDoesNotReserveAnotherPage(t *testing.T) {
	requests, release := make(chan string, 4), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_matrix/client/v3/rooms/!a/messages" {
			http.NotFound(w, r)
			return
		}
		from := r.URL.Query().Get("from")
		requests <- from
		if from == "first" {
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"start":"first","end":"second","chunk":[]}`))
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "fixture")
	r := s.roomOf("!a")
	r.back = "first"
	updates := searchUpdates(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.PageBack(ctx, "!a", 3, func(bool, bool) { t.Error("canceled batch published progress") })
	applySearchUpdate(t, updates) // reserve the first page
	var from string
	select {
	case from = <-requests:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("did not fetch the reserved page")
	}
	cancel()
	close(release)
	applySearchUpdate(t, updates) // commit the reserved page to the cache
	applySearchUpdate(t, updates) // finish reading its progress on the UI thread
	if from != "first" || r.backBusy || r.back != "second" {
		t.Fatalf("reserved page did not finish cleanly (from %q, next %q, busy %v)", from, r.back, r.backBusy)
	}
	// A fresh owner's batch can reserve the next page. Only it is allowed
	// to report any progress; the old worker must not reserve another page.
	finished := false
	s.PageBack(context.Background(), "!a", 1, func(done, _ bool) { finished = done })
	for !finished {
		applySearchUpdate(t, updates)
	}
	if next := <-requests; next != "second" || len(requests) != 0 {
		t.Fatalf("unexpected continuation: %q with %d extra requests", next, len(requests))
	}
}
