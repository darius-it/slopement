package matrix

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix"

	"slopement/model"
)

func TestTenorPreviewUsesOnlyHomeserverCachedGIF(t *testing.T) {
	const cache = "mxc://example.org/gif"
	const share = "https://tenor.com/view/funny-cat-gif-26552422"
	const cdn = "https://media1.tenor.com/m/v6j3qu9ZmMIAAAAd/funny-cat.gif"
	for _, tc := range []struct{ name, url, image, mime, wantImage, wantGIF string }{
		{"cached GIF", share, cache, "image/gif", cache, cache},
		{"still", share, cache, "image/png", cache, ""},
		{"external image", share, cdn, "image/gif", "", ""},
		{"external still", share, "https://example.org/cat.png", "image/png", "", ""},
		{"invalid MXC", share, "mxc://example.org/not/an/id", "image/gif", "", ""},
		{"other site", "https://example.org/view/cat-1", cache, "image/gif", cache, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/_matrix/client/v1/media/preview_url" || r.URL.Query().Get("url") != tc.url {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{
					"og:title": "A cat", "og:url": cdn, "og:image": tc.image, "og:image:type": tc.mime,
				})
			}))
			defer srv.Close()
			cli, err := mautrix.NewClient(srv.URL, "@me:example.org", "mock")
			if err != nil {
				t.Fatal(err)
			}
			s := &Source{cli: cli}
			type result struct {
				p   model.Preview
				err error
			}
			got := make(chan result, 1)
			s.LinkPreview(tc.url, func(p model.Preview, err error) { got <- result{p, err} })
			select {
			case r := <-got:
				if r.err != nil || r.p.GIF != tc.wantGIF || r.p.Title != "A cat" || r.p.Image != tc.wantImage {
					t.Fatalf("preview = %+v, err = %v, want image %q and GIF %q", r.p, r.err, tc.wantImage, tc.wantGIF)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("preview did not return")
			}
		})
	}
}

func TestHomeserverPreviewMetadataRedirects(t *testing.T) {
	const link = "https://tenor.com/view/funny-cat-gif-26552422"
	for _, name := range []string{"same origin", "other origin"} {
		t.Run(name, func(t *testing.T) {
			var direct atomic.Int32
			metadata := func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"og:title":"A cat"}`))
			}
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				direct.Add(1)
				metadata(w)
			}))
			defer site.Close()
			hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer mock" {
					t.Error("expected an authenticated GET to the homeserver", r.URL)
					http.NotFound(w, r)
					return
				}
				switch r.URL.Path {
				case "/_matrix/client/v1/media/preview_url":
					if r.URL.Query().Get("url") != link {
						t.Error("preview query changed")
					}
					target := "/metadata"
					if name == "other origin" {
						target = site.URL + target
					}
					http.Redirect(w, r, target, http.StatusFound)
				case "/metadata":
					metadata(w)
				default:
					http.NotFound(w, r)
				}
			}))
			defer hs.Close()
			cli, err := mautrix.NewClient(hs.URL, "@me:example.org", "mock")
			if err != nil {
				t.Fatal(err)
			}
			s := &Source{cli: cli}
			type result struct {
				p   model.Preview
				err error
			}
			got := make(chan result, 1)
			s.LinkPreview(link, func(p model.Preview, err error) { got <- result{p, err} })
			select {
			case r := <-got:
				if name == "other origin" {
					if r.err == nil || r.p != (model.Preview{}) || direct.Load() != 0 {
						t.Fatalf("external metadata redirect: preview = %+v, err = %v, other origin hits = %d", r.p, r.err, direct.Load())
					}
				} else if r.err != nil || r.p.Title != "A cat" || direct.Load() != 0 {
					t.Fatalf("same-origin metadata redirect: preview = %+v, err = %v, other origin hits = %d", r.p, r.err, direct.Load())
				}
			case <-time.After(3 * time.Second):
				t.Fatal("preview did not return")
			}
		})
	}
}

func TestPreviewMediaDoesNotFollowExternalRedirect(t *testing.T) {
	var direct atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct.Add(1)
		_, _ = w.Write([]byte("should not be reached"))
	}))
	defer site.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_matrix/client/v1/media/download/example.org/gif" {
			t.Errorf("unexpected media request %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, site.URL+"/cat.gif", http.StatusFound)
	}))
	defer server.Close()
	cli, err := mautrix.NewClient(server.URL, "@me:example.org", "mock")
	if err != nil {
		t.Fatal(err)
	}
	s := &Source{cli: cli}
	for _, load := range []struct {
		name string
		read func(string, func([]byte, error))
	}{{"animation", s.LoadPreviewGIF}, {"fallback thumbnail", s.LoadPreviewImage}} {
		t.Run(load.name, func(t *testing.T) {
			got := make(chan error, 1)
			load.read("mxc://example.org/gif", func(_ []byte, err error) { got <- err })
			select {
			case err := <-got:
				if err == nil || direct.Load() != 0 {
					t.Fatalf("followed a redirect outside the homeserver: requests = %d, err = %v", direct.Load(), err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("download did not return")
			}
		})
	}
}

func TestTenorPreviewDownloadsFromAuthenticatedMedia(t *testing.T) {
	const uri = "mxc://example.org/cached-gif"
	const data = "GIF89a cached bytes"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_matrix/client/v1/media/download/example.org/cached-gif" ||
			r.Header.Get("Authorization") != "Bearer mock" {
			t.Error("expected an authenticated MXC download, got", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/gif")
		_, _ = w.Write([]byte(data))
	}))
	defer server.Close()
	cli, err := mautrix.NewClient(server.URL, "@me:example.org", "mock")
	if err != nil {
		t.Fatal(err)
	}
	s := &Source{cli: cli}
	type result struct {
		body string
		err  error
	}
	got := make(chan result, 1)
	s.LoadPreviewGIF(uri, func(data []byte, err error) { got <- result{string(data), err} })
	select {
	case r := <-got:
		if r.err != nil || r.body != data {
			t.Fatalf("bytes = %q, err = %v", r.body, r.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("download did not return")
	}
}
