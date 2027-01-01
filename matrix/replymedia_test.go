package matrix

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/attachment"
	"maunium.net/go/mautrix/event"

	"slopement/model"
)

func TestReplyThumbnailUsesOnlyAuthenticatedRendition(t *testing.T) {
	const (
		thumbnail = "/_matrix/client/v1/media/thumbnail/media.invalid/photo"
		original  = "/_matrix/client/v1/media/download/media.invalid/photo"
	)
	picture := pngBytes(8, 8)
	for _, name := range []string{"missing", "external redirect", "redirect to original", "large original", "oversized rendition", "rate limit", "unavailable", "unauthorized"} {
		t.Run(name, func(t *testing.T) {
			var renditions, originals, external atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				external.Add(1)
				_, _ = w.Write(picture)
			}))
			defer other.Close()
			hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("expected authenticated GET")
					http.NotFound(w, r)
					return
				}
				switch r.URL.Path {
				case thumbnail:
					renditions.Add(1)
					q := r.URL.Query()
					if q.Get("width") != "96" || q.Get("height") != "96" || q.Get("method") != "crop" || q.Get("animated") == "true" {
						t.Errorf("unexpected rendition query %s", q.Encode())
					}
					switch name {
					case "missing":
						http.NotFound(w, r)
					case "external redirect":
						http.Redirect(w, r, other.URL+"/photo", http.StatusFound)
					case "redirect to original":
						http.Redirect(w, r, original, http.StatusFound)
					case "oversized rendition":
						w.WriteHeader(http.StatusOK)
						w.(http.Flusher).Flush() // no Content-Length
						_, _ = w.Write(make([]byte, 1025))
					case "rate limit":
						w.WriteHeader(http.StatusTooManyRequests)
					case "unavailable":
						w.WriteHeader(http.StatusServiceUnavailable)
					case "unauthorized":
						w.WriteHeader(http.StatusUnauthorized)
					default:
						_, _ = w.Write(picture)
					}
				case original:
					originals.Add(1)
					http.Redirect(w, r, other.URL+"/photo", http.StatusFound)
				default:
					t.Errorf("unexpected media path %q", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer hs.Close()
			s := replyThumbnailSource(t, hs.URL)
			m := model.Media{URL: "mxc://media.invalid/photo", Size: 9 << 20, Square: 96}
			data, err := awaitReplyThumbnail(t, s, m)
			if renditions.Load() != 1 || originals.Load() != 0 || external.Load() != 0 {
				t.Fatalf("requests: thumbnail=%d original=%d other origin=%d; want 1, 0, 0", renditions.Load(), originals.Load(), external.Load())
			}
			if name == "large original" {
				if err != nil || !bytes.Equal(data, picture) {
					t.Fatalf("large original lost its available small rendition: %d bytes, %v", len(data), err)
				}
			} else if err == nil || len(data) != 0 {
				t.Fatalf("unsafe or unavailable rendition returned %d bytes, err=%v", len(data), err)
			} else {
				temporary := name == "rate limit" || name == "unavailable" || name == "unauthorized"
				if errors.Is(err, model.ErrReplyThumbnailUnavailable) == temporary {
					t.Fatalf("wrong retry classification for %s: %v", name, err)
				}
			}
		})
	}
}

func TestReplyThumbnailEncryptedOriginalStaysBounded(t *testing.T) {
	const original = "/_matrix/client/v1/media/download/media.invalid/photo"
	picture := pngBytes(8, 8)
	file := event.EncryptedFileInfo{EncryptedFile: *attachment.NewEncryptedFile(), URL: "mxc://media.invalid/photo"}
	ciphertext := file.Encrypt(picture)
	secret, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"decrypt", "declared oversize", "oversized response", "redirect"} {
		t.Run(name, func(t *testing.T) {
			var requests, external atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				external.Add(1)
				_, _ = w.Write(ciphertext)
			}))
			defer other.Close()
			hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != original || r.Header.Get("Authorization") != "Bearer test-token" {
					t.Errorf("expected authenticated original download: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				switch name {
				case "redirect":
					http.Redirect(w, r, other.URL+"/photo", http.StatusFound)
				case "oversized response":
					_, _ = w.Write(make([]byte, 1025))
				default:
					_, _ = w.Write(ciphertext)
				}
			}))
			defer hs.Close()
			m := model.Media{URL: string(file.URL), Secret: string(secret)}
			if name == "declared oversize" {
				m.Size = 1025
			}
			data, err := awaitReplyThumbnail(t, replyThumbnailSource(t, hs.URL), m)
			wantRequests := int32(1)
			if name == "declared oversize" {
				wantRequests = 0
			}
			if requests.Load() != wantRequests || external.Load() != 0 {
				t.Fatalf("requests=%d (want %d), other origin=%d (want 0)", requests.Load(), wantRequests, external.Load())
			}
			if name == "decrypt" {
				if err != nil || !bytes.Equal(data, picture) {
					t.Fatalf("bounded encrypted picture not decrypted: %d bytes, %v", len(data), err)
				}
			} else if err == nil || len(data) != 0 {
				t.Fatalf("unsafe encrypted request returned %d bytes, err=%v", len(data), err)
			}
		})
	}
}

func replyThumbnailSource(t *testing.T, baseURL string) *Source {
	t.Helper()
	cli, err := mautrix.NewClient(baseURL, "@test:example.invalid", "test-token")
	if err != nil {
		t.Fatal(err)
	}
	return &Source{cli: cli}
}

func awaitReplyThumbnail(t *testing.T, s *Source, m model.Media) ([]byte, error) {
	t.Helper()
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	s.LoadReplyThumbnail(m, 1024, func(data []byte, err error) { done <- result{data, err} })
	select {
	case r := <-done:
		return r.data, r.err
	case <-time.After(3 * time.Second):
		t.Fatal("thumbnail did not complete")
		return nil, nil
	}
}
