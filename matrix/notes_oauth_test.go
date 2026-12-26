package matrix

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/oauth"
	"slopement/model"
)

func TestPersonNotesRefreshBeforePUT(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		failures int
		close    bool
		terminal bool
	}{
		{name: "temporary refusal", failures: 2},
		{name: "refresh EOF", failures: 1, close: true},
		{name: "terminal grant refusal", terminal: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			const tokenPath = "/fixture-refresh"
			initial := map[string]storedNote{notePerson: {Nick: "Old", Note: "Old note"}}
			remote := map[string]storedNote{
				notePerson:      {Nick: "Old", Note: "Remote note"},
				otherNotePerson: {Nick: "Unrelated person", Note: "Unrelated note"},
			}
			stored := initial
			var mu sync.Mutex
			var trace []string
			var refreshAt []time.Time
			var localPuts []map[string]storedNote
			refreshStarted := make(chan struct{})
			release := make(chan struct{})
			releaseRefresh := sync.OnceFunc(func() { close(release) })
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "POST " + tokenPath:
					if r.Header.Get("Authorization") != "" || r.PostFormValue("grant_type") != "refresh_token" ||
						r.PostFormValue("client_id") != "fixture-client" || r.PostFormValue("refresh_token") != "fixture-refresh" {
						t.Error("unexpected OAuth refresh request")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					mu.Lock()
					trace = append(trace, "refresh")
					refreshAt = append(refreshAt, time.Now())
					attempt := len(refreshAt)
					mu.Unlock()
					if attempt == 1 {
						close(refreshStarted)
						select {
						case <-release:
						case <-r.Context().Done():
							return
						}
					}
					switch {
					case scenario.terminal:
						w.WriteHeader(http.StatusBadRequest)
						_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
					case attempt > scenario.failures:
						_, _ = io.WriteString(w, `{"access_token":"fresh-fixture","refresh_token":"renewed-fixture","token_type":"Bearer","expires_in":3600}`)
					case scenario.close:
						conn, _, err := http.NewResponseController(w).Hijack()
						if err != nil {
							t.Error(err)
							return
						}
						_ = conn.Close()
					default:
						w.WriteHeader(http.StatusServiceUnavailable)
						_, _ = io.WriteString(w, `{"error":"temporarily_unavailable"}`)
					}
				case "GET " + personNotesPath, "PUT " + personNotesPath:
					device := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
					mu.Lock()
					defer mu.Unlock()
					trace = append(trace, r.Method+" "+device)
					if r.Method == http.MethodGet {
						_ = json.NewEncoder(w).Encode(stored)
						return
					}
					var data map[string]storedNote
					if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data == nil {
						t.Error("invalid notes PUT")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if device != "writer-fixture" {
						localPuts = append(localPuts, data)
						if device != "fresh-fixture" {
							mautrix.MUnknownToken.Write(w)
							return
						}
					}
					stored = data
					_, _ = io.WriteString(w, `{}`)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			defer releaseRefresh()
			cli := noteFixtureClient(t, srv, "old-fixture")
			cli.Client.Transport = &http.Transport{DisableKeepAlives: true}
			cli.DefaultHTTPRetries, cli.DefaultHTTPBackoff = 1, time.Millisecond
			cli.OAuthSetServerMetadata(&oauth.ServerMetadata{TokenEndpoint: srv.URL + tokenPath})
			cli.OAuthSetTokens("fixture-client", "fixture-refresh", "old-fixture", time.Now().Add(time.Hour))
			var renewals atomic.Int32
			cli.SaveNewToken = func(context.Context, string, string, time.Time) error { renewals.Add(1); return nil }
			var gets int
			cli.ResponseHook = func(req *http.Request, res *http.Response, _ error, _ time.Duration) {
				if req.URL.Path == personNotesPath && req.Method == http.MethodGet && res != nil && res.StatusCode == http.StatusOK {
					gets++
					if gets == 2 { // expire only after the successful pre-save GET
						cli.OAuthSetTokens("fixture-client", "fixture-refresh", "old-fixture", time.Now().Add(-time.Minute))
					}
				}
			}
			src, posted := noteTestSource(t, cli)
			src.startPersonNotes(t.Context())
			awaitNoteTest(t, posted)()
			var reported []model.PersonNoteSaveFailure
			src.EditPersonNoteWithError(notePerson, model.PersonNoteEdit{Nick: "Queued nickname", SetNick: true}, func(failure model.PersonNoteSaveFailure) {
				reported = append(reported, failure)
			})
			awaitNoteTest(t, refreshStarted)
			writer := noteFixtureClient(t, srv, "writer-fixture")
			if err := writer.SetAccountData(t.Context(), personNotesData, remote); err != nil {
				t.Fatal(err)
			}
			releaseRefresh()
			awaitNoteTest(t, posted)() // no new sync invalidation
			if scenario.terminal {
				awaitNoteTest(t, posted)()
				if !slices.Equal(reported, []model.PersonNoteSaveFailure{model.PersonNoteNotSaved}) {
					t.Fatalf("terminal refusal reported %v, want one definite failure", reported)
				}
			} else if len(reported) != 0 {
				t.Fatal("reported an error while still retrying a temporary refusal")
			}
			got := readNotesWithObserver(t, noteFixtureClient(t, srv, "observer-fixture"))
			mu.Lock()
			defer mu.Unlock()
			wantTrace := []string{"GET old-fixture", "GET old-fixture", "refresh", "PUT writer-fixture"}
			if scenario.terminal {
				// No rebased save; one separate reconciliation read may also
				// fail preparation. The optimistic value must not linger.
				wantTrace = append(wantTrace, "refresh", "GET observer-fixture")
				if !slices.Equal(trace, wantTrace) || len(localPuts) != 0 || renewals.Load() != 0 || !maps.Equal(got, remote) {
					t.Fatalf("terminal refusal did not settle: trace %v, PUTs %d, observer %v", trace, len(localPuts), got)
				}
				if src.PersonNotes()[notePerson].Nick != "Old" {
					t.Fatal("unconfirmed nickname was not rolled back")
				}
				return
			}
			want := maps.Clone(remote)
			want[notePerson] = storedNote{Nick: "Queued nickname", Note: "Remote note"}
			if !maps.Equal(got, want) || len(localPuts) != 1 || !maps.Equal(localPuts[0], want) || renewals.Load() != 1 {
				t.Fatalf("observer read = %v, local PUTs = %v; want %v with one rebased PUT; trace %v", got, localPuts, want, trace)
			}
			for range scenario.failures {
				wantTrace = append(wantTrace, "refresh")
			}
			wantTrace = append(wantTrace, "GET fresh-fixture", "PUT fresh-fixture", "GET fresh-fixture", "GET observer-fixture")
			if !slices.Equal(trace, wantTrace) {
				t.Errorf("request order = %v; want %v", trace, wantTrace)
			}
			for i := 1; i < len(refreshAt); i++ {
				if delay := refreshAt[i].Sub(refreshAt[i-1]); delay < (250*time.Millisecond)<<(i-1) {
					t.Errorf("refresh attempt %d did not back off: %v", i+1, delay)
				}
			}
		})
	}
}

func TestPersonNotesRetryBackoffCapsAndCancels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var backoff time.Duration
		for _, millis := range []int{250, 500, 1000, 2000, 4000, 4000} {
			want := time.Duration(millis) * time.Millisecond
			backoff = nextPersonNotesRetry(backoff)
			before := time.Now()
			if !waitPersonNotesRetry(ctx, backoff) || time.Since(before) != want {
				t.Fatalf("retry waited %v, want %v", time.Since(before), want)
			}
		}
		stopped := make(chan bool, 1)
		go func() { stopped <- waitPersonNotesRetry(ctx, backoff) }()
		synctest.Wait()
		before := time.Now()
		cancel()
		if <-stopped || time.Since(before) != 0 {
			t.Fatal("account cancellation did not end the backoff immediately")
		}
	})
}
