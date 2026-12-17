package matrix

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"maunium.net/go/mautrix"

	"slopement/model"
)

func TestMessageEditsShowsOriginalAndOnlyValidReplacements(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/event/") {
			fmt.Fprint(w, `{"event_id":"$original","type":"m.room.message","sender":"@ada:example.org","origin_server_ts":1000,"content":{"msgtype":"m.text","body":"> a real quote\n\nfirst"}}`)
			return
		}
		if !strings.Contains(r.URL.Path, "/relations/") {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("from") == "older" {
			fmt.Fprint(w, `{"chunk":[{"event_id":"$second","type":"m.room.message","sender":"@ada:example.org","origin_server_ts":2000,"content":{"m.relates_to":{"rel_type":"m.replace","event_id":"$original"},"m.new_content":{"msgtype":"m.text","body":"second"}}}]}`)
			return
		}
		fmt.Fprint(w, `{"next_batch":"older","chunk":[{"event_id":"$wrong","type":"m.room.message","sender":"@another:example.org","origin_server_ts":4000,"content":{"m.relates_to":{"rel_type":"m.replace","event_id":"$original"},"m.new_content":{"msgtype":"m.text","body":"not the author"}}},{"event_id":"$third","type":"m.room.message","sender":"@ada:example.org","origin_server_ts":3000,"content":{"m.relates_to":{"rel_type":"m.replace","event_id":"$original"},"m.new_content":{"msgtype":"m.text","body":"third"}}}]}`)
	}))
	defer srv.Close()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "token")
	done := make(chan struct {
		versions []model.MessageVersion
		note     string
	}, 1)
	s.MessageEdits("!room:example.org", "$original", func(versions []model.MessageVersion, note string) {
		done <- struct {
			versions []model.MessageVersion
			note     string
		}{versions, note}
	})
	select {
	case result := <-done:
		v := result.versions
		if result.note != "" || len(v) != 3 || v[0].Body != "> a real quote\n\nfirst" || v[1].Body != "second" || v[2].Body != "third" {
			t.Fatalf("edit history: %+v, note: %q", v, result.note)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not receive the edit history")
	}
}
