package matrix

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

func TestNotificationThumbnailDoesNotFetchOriginal(t *testing.T) {
	png := pngBytes(8, 8)
	for _, missing := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, "/thumbnail/example.org/avatar") {
				t.Errorf("unexpected request: %s", r.URL.Path)
				http.NotFound(w, r)
				return
			}
			if r.URL.Query().Get("width") != "96" || r.URL.Query().Get("height") != "96" {
				t.Errorf("thumbnail query: %s", r.URL.RawQuery)
			}
			if missing {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		}))
		t.Cleanup(srv.Close)
		s, _ := testSynced()
		s.cli, _ = mautrix.NewClient(srv.URL, id.UserID(s.me.ID), "token")
		done := make(chan []byte, 1)
		s.NotificationThumbnail("mxc://example.org/avatar", func(data []byte) { done <- data })
		select {
		case got := <-done:
			if missing && len(got) != 0 || !missing && !bytes.Equal(got, png) {
				t.Fatalf("missing=%v: returned %d bytes", missing, len(got))
			}
		case <-time.After(3 * time.Second):
			t.Fatal("thumbnail did not finish")
		}
	}
}
