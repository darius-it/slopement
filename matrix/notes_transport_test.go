package matrix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"golang.org/x/net/http2"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/oauth"
	"slopement/model"
)

const personNotesPath = "/_matrix/client/v3/user/@me:example.org/account_data/" + personNotesData

func noteFixtureClient(t *testing.T, srv *httptest.Server, token string) *mautrix.Client {
	t.Helper()
	cli, err := mautrix.NewClient(srv.URL, "@me:example.org", token)
	if err != nil {
		t.Fatal(err)
	}
	return cli
}

func readNotesWithObserver(t *testing.T, cli *mautrix.Client) map[string]storedNote {
	t.Helper()
	var got map[string]storedNote
	if err := cli.GetAccountData(t.Context(), personNotesData, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPersonNotesRebasesAfterOAuthRefusal(t *testing.T) {
	t.Run("token already rotated", func(t *testing.T) { testPersonNotesOAuthRefusal(t, false) })
	t.Run("token needs refresh", func(t *testing.T) { testPersonNotesOAuthRefusal(t, true) })
}

func testPersonNotesOAuthRefusal(t *testing.T, refresh bool) {
	t.Helper()
	const tokenPath = "/fixture-token"
	firstPut := make(chan struct{})
	signalFirst := sync.OnceFunc(func() { close(firstPut) })
	release := make(chan struct{})
	initial := map[string]storedNote{notePerson: {Nick: "Old", Note: "Old note"}}
	stored := initial
	var mu sync.Mutex
	var trace []string
	var localPuts []map[string]storedNote
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == tokenPath && r.Method == http.MethodPost && refresh {
			mu.Lock()
			trace = append(trace, "POST token refresh")
			mu.Unlock()
			if r.Header.Get("Authorization") != "" || r.PostFormValue("grant_type") != "refresh_token" ||
				r.PostFormValue("refresh_token") != "fixture-refresh" || r.PostFormValue("client_id") != "fixture-client" {
				t.Error("incorrect OAuth refresh request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"new-fixture","refresh_token":"renewed-fixture","token_type":"Bearer","expires_in":3600}`)
			return
		}
		if r.URL.Path != personNotesPath || (r.Method != http.MethodGet && r.Method != http.MethodPut) {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var data map[string]storedNote
		if r.Method == http.MethodPut {
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data == nil {
				t.Errorf("PUT must contain a notes object: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		mu.Lock()
		trace = append(trace, r.Method+" "+token)
		switch r.Method {
		case http.MethodGet:
			data = stored
		case http.MethodPut:
			if token == "old-fixture" || token == "new-fixture" {
				localPuts = append(localPuts, data)
			}
			if token != "old-fixture" {
				stored = data
			}
			data = nil
		}
		mu.Unlock()
		if r.Method == http.MethodPut && token == "old-fixture" {
			signalFirst()
			select {
			case <-r.Context().Done():
				return
			case <-release:
			}
			mautrix.MUnknownToken.Write(w)
		} else if data != nil {
			_ = json.NewEncoder(w).Encode(data)
		} else {
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	defer srv.Close()
	releaseFirst := sync.OnceFunc(func() { close(release) })
	defer releaseFirst()
	cli := noteFixtureClient(t, srv, "old-fixture")
	cli.OAuthSetTokens("fixture-client", "fixture-refresh", "old-fixture", time.Now().Add(time.Hour))
	cli.DefaultHTTPBackoff = time.Millisecond // expose SDK replay without waiting on its default backoff
	var savedRenewal atomic.Bool
	cli.OAuthSetServerMetadata(&oauth.ServerMetadata{TokenEndpoint: srv.URL + tokenPath})
	cli.SaveNewToken = func(_ context.Context, refresh, access string, expiry time.Time) error {
		if refresh != "renewed-fixture" || access != "new-fixture" || !expiry.After(time.Now()) {
			t.Error("incorrect OAuth renewal passed to the account's token saver")
		}
		savedRenewal.Store(true)
		return nil
	}
	writer := noteFixtureClient(t, srv, "writer-fixture")
	src, posted := noteTestSource(t, cli)
	src.startPersonNotes(t.Context())
	awaitNoteTest(t, posted)()
	src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "Local nickname", SetNick: true})
	awaitNoteTest(t, firstPut)

	if refresh {
		cli.OAuthSetTokens("fixture-client", "fixture-refresh", "old-fixture", time.Now().Add(-time.Minute))
	} else {
		cli.OAuthSetTokens("fixture-client", "fixture-refresh", "new-fixture", time.Now().Add(time.Hour))
	}
	remote := map[string]storedNote{
		notePerson:      {Nick: "Old", Note: "Remote note"},
		otherNotePerson: {Nick: "Unrelated person"},
	}
	if err := writer.SetAccountData(t.Context(), personNotesData, remote); err != nil {
		t.Fatal(err)
	}
	src.onPersonNotes(t.Context(), nil) // old sync echo is only an invalidation
	releaseFirst()
	awaitNoteTest(t, posted)()

	wantFirst := map[string]storedNote{notePerson: {Nick: "Local nickname", Note: "Old note"}}
	want := maps.Clone(remote)
	want[notePerson] = storedNote{Nick: "Local nickname", Note: "Remote note"}
	observer := noteFixtureClient(t, srv, "observer-fixture")
	readback := readNotesWithObserver(t, observer)
	mu.Lock()
	defer mu.Unlock()
	wantTrace := []string{
		"GET old-fixture", "GET old-fixture", "PUT old-fixture", "PUT writer-fixture",
		"GET new-fixture", "PUT new-fixture", "GET new-fixture", "GET observer-fixture",
	}
	if refresh {
		wantTrace = slices.Insert(wantTrace, 4, "POST token refresh")
	}
	if savedRenewal.Load() != refresh {
		t.Error("wrong token-persistence outcome")
	}
	if !slices.Equal(trace, wantTrace) {
		t.Errorf("request order = %v; want %v", trace, wantTrace)
	}
	if len(localPuts) != 2 || !maps.Equal(localPuts[0], wantFirst) || !maps.Equal(localPuts[1], want) {
		t.Errorf("PUTs = %v; want first %v then %v", localPuts, wantFirst, want)
	}
	if !maps.Equal(readback, want) {
		t.Errorf("fresh observer read = %v; want %v", readback, want)
	}
}

func TestPersonNotesPutDoesNotFollowRedirects(t *testing.T) {
	for _, code := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			redirected := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/_matrix/client/v3/account/whoami" && r.Method == http.MethodGet:
					w.Header().Set("Location", "/fixture-whoami")
					w.WriteHeader(http.StatusFound)
				case r.URL.Path == "/fixture-whoami" && r.Method == http.MethodGet:
					_, _ = io.WriteString(w, `{"user_id":"@me:example.org"}`)
				case r.URL.Path == personNotesPath && r.Method == http.MethodGet:
					_, _ = io.WriteString(w, `{}`)
				case r.URL.Path == personNotesPath && r.Method == http.MethodPut:
					_, _ = io.Copy(io.Discard, r.Body)
					w.Header().Set("Location", "/unexpected-destination")
					w.WriteHeader(code)
				case r.URL.Path == "/unexpected-destination":
					redirected <- r.Method
					_, _ = io.WriteString(w, `{}`)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			cli := noteFixtureClient(t, srv, "local-fixture")
			src, posted := noteTestSource(t, cli)
			src.EditPersonNote(notePerson, model.PersonNoteEdit{Note: "Private fixture", SetNote: true})
			awaitNoteTest(t, posted)()
			select {
			case method := <-redirected:
				t.Fatalf("redirect sent %s to the unintended destination", method)
			default:
			}
			if len(src.PersonNotes()) != 0 {
				t.Fatal("unconfirmed local edit was not rolled back")
			}
			who, err := cli.Whoami(t.Context())
			if err != nil || who.UserID != cli.UserID {
				t.Fatalf("notes changed redirect handling for unrelated SDK requests: %v, %v", who, err)
			}
		})
	}
}

func TestPersonNotesPreflightDoesNotFollowRedirects(t *testing.T) {
	for _, missing := range []bool{false, true} {
		name := "valid but unrelated data"
		if missing {
			name = "unrelated Matrix 404"
		}
		t.Run(name, func(t *testing.T) {
			original := map[string]storedNote{
				notePerson:      {Nick: "Old name", Note: "Keep the note"},
				otherNotePerson: {Note: "Keep the other record"},
			}
			var gets, redirected, puts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && r.URL.Path == personNotesPath:
					if r.Header.Get("Authorization") == "Bearer local-test" && gets.Add(1) == 2 {
						w.Header().Set("Location", "/unrelated")
						w.WriteHeader(http.StatusFound)
						return
					}
					_ = json.NewEncoder(w).Encode(original)
				case r.Method == http.MethodGet && r.URL.Path == "/unrelated":
					redirected.Add(1)
					if missing {
						mautrix.MNotFound.Write(w)
					} else {
						_, _ = io.WriteString(w, `{}`)
					}
				case r.Method == http.MethodPut && r.URL.Path == personNotesPath:
					puts.Add(1)
					_, _ = io.WriteString(w, `{}`)
				default:
					t.Error("unexpected account data request")
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			src, posted := noteTestSource(t, noteFixtureClient(t, srv, "local-test"))
			src.startPersonNotes(t.Context())
			awaitNoteTest(t, posted)()
			src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "New name", SetNick: true})
			awaitNoteTest(t, posted)()
			if redirected.Load() != 0 || puts.Load() != 0 {
				t.Fatalf("unrelated GETs=%d PUTs=%d", redirected.Load(), puts.Load())
			}
			if got := src.PersonNotes()[notePerson]; got.Nick != "Old name" || got.Note != "Keep the note" {
				t.Fatalf("unconfirmed local edit displaced the confirmed note: %+v", got)
			}
		})
	}
}

func TestPersonNotesRetainsEditAfterGETConnectionCloses(t *testing.T) {
	t.Run("HTTP1 EOF", func(t *testing.T) { testPersonNotesInterruptedRead(t, false) })
	t.Run("HTTP2 stream reset", func(t *testing.T) { testPersonNotesInterruptedRead(t, true) })
}

func testPersonNotesInterruptedRead(t *testing.T, h2 bool) {
	t.Helper()
	brokenGet := make(chan struct{})
	release := make(chan struct{})
	type rejectedRead struct {
		response *http.Response
		err      error
	}
	readErr := make(chan rejectedRead, 1)
	var gets, puts atomic.Int32
	initial := map[string]storedNote{notePerson: {Nick: "Old", Note: "Old note"}}
	cli, writer := noteTestServerProtocol(t, h2, initial, func(w http.ResponseWriter, r *http.Request) bool {
		if gets.Add(1) != 2 { // startup read succeeds; the pre-save read loses its connection
			return true
		}
		close(brokenGet)
		select {
		case <-release:
		case <-r.Context().Done():
			return false
		}
		if h2 {
			if r.ProtoMajor != 2 {
				t.Error("fixture did not negotiate HTTP/2")
				return false
			}
			panic(http.ErrAbortHandler) // abort the actual stream before writing headers
		}
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return false
		}
		_ = conn.Close() // no response headers
		return false
	}, func(map[string]storedNote) { puts.Add(1) })
	releaseGet := sync.OnceFunc(func() { close(release) })
	defer releaseGet()
	if !h2 {
		cli.Client.Transport = &http.Transport{DisableKeepAlives: true} // no net/http reused-connection GET replay
	}
	cli.ResponseHook = func(req *http.Request, response *http.Response, err error, _ time.Duration) {
		if req.Method == http.MethodGet && err != nil {
			readErr <- rejectedRead{response, err}
		}
	}
	account, cancel := context.WithCancel(t.Context())
	defer cancel()
	src, posted := noteTestSource(t, cli)
	src.startPersonNotes(account)
	awaitNoteTest(t, posted)()
	run, end := src.syncContext(account)
	defer end()
	src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "Queued nickname", SetNick: true})
	awaitNoteTest(t, brokenGet)
	src.restartSync()
	if run.Err() == nil {
		t.Fatal("old /sync run was not canceled")
	}
	remote := map[string]storedNote{
		notePerson:      {Nick: "Old", Note: "Remote note"},
		otherNotePerson: {Nick: "Unrelated person", Note: "Unrelated note"},
	}
	if err := writer.SetAccountData(t.Context(), personNotesData, remote); err != nil {
		t.Fatal(err)
	}
	releaseGet()
	failure := awaitNoteTest(t, readErr)
	if failure.response != nil {
		t.Fatal("the interrupted stream sent response headers")
	}
	if h2 {
		var streamErr http2.StreamError
		if !errors.As(failure.err, &streamErr) || streamErr.Code != http2.ErrCodeInternal {
			t.Fatalf("expected an HTTP/2 stream reset, got %v", failure.err)
		}
	} else {
		var urlErr *url.Error
		if !errors.As(failure.err, &urlErr) || !errors.Is(failure.err, io.EOF) {
			t.Fatalf("expected a wrapped EOF before headers, got %v", failure.err)
		}
	}
	awaitNoteTest(t, posted)() // no new sync or edit prompts the retry
	want := maps.Clone(remote)
	want[notePerson] = storedNote{Nick: "Queued nickname", Note: "Remote note"}
	observer, err := mautrix.NewClient(writer.HomeserverURL.String(), writer.UserID, "observer-fixture")
	if err != nil {
		t.Fatal(err)
	}
	observer.Client.Transport = writer.Client.Transport
	if got := readNotesWithObserver(t, observer); !maps.Equal(got, want) || puts.Load() != 1 {
		t.Fatalf("lost queued edit after reconnect: GET = %v, PUT count = %d; want %v and one PUT", got, puts.Load(), want)
	}
}

func TestPersonNotesReconcilesWithoutReplayingFailedWrite(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		getErr    *mautrix.RespError
		putStatus int
		committed bool
		wantTrace []string
	}{
		{"denied read", &mautrix.MForbidden, 0, false, []string{"GET", "GET", "GET"}},
		{"denied read with not-found code", &mautrix.RespError{ErrCode: "M_NOT_FOUND", StatusCode: http.StatusForbidden}, 0, false, []string{"GET", "GET", "GET"}},
		{"denied write", nil, http.StatusForbidden, false, []string{"GET", "GET", "PUT", "GET"}},
		{"repeated token refusal", nil, http.StatusUnauthorized, false, []string{"GET", "GET", "PUT", "GET", "PUT", "GET"}},
		{"accepted but unconfirmed", nil, http.StatusAccepted, false, []string{"GET", "GET", "PUT", "GET"}},
		{"lost response after commit", nil, 0, true, []string{"GET", "GET", "PUT", "GET"}},
		{"gateway failure after commit", nil, http.StatusBadGateway, true, []string{"GET", "GET", "PUT", "GET"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			const testToken = "Bearer local-fixture"
			initial := map[string]storedNote{notePerson: {Nick: "Old", Note: "Old note"}}
			remote := map[string]storedNote{notePerson: {Nick: "Local nickname", Note: "New remote note"}}
			stored := initial
			var mu sync.Mutex
			var trace []string
			var responseDropped bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path != personNotesPath || (r.Method != http.MethodGet && r.Method != http.MethodPut) {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				mu.Lock()
				defer mu.Unlock()
				local := r.Header.Get("Authorization") == testToken
				if local {
					trace = append(trace, r.Method)
				}
				if r.Method == http.MethodGet {
					if local && scenario.getErr != nil && len(trace) > 1 {
						scenario.getErr.Write(w)
					} else {
						_ = json.NewEncoder(w).Encode(stored)
					}
					return
				}
				var sent map[string]storedNote
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent == nil {
					t.Errorf("PUT must contain a notes object: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch scenario.putStatus {
				case http.StatusForbidden:
					mautrix.MForbidden.Write(w)
				case http.StatusUnauthorized:
					mautrix.MUnknownToken.Write(w)
				case http.StatusAccepted:
					w.WriteHeader(http.StatusAccepted)
					_, _ = io.WriteString(w, `{}`)
				default:
					if !scenario.committed {
						t.Error("sent a PUT without a successful preflight read")
					}
					// First PUT commits, then another client changes the note
					// before the connection closes without an acknowledgement.
					// If a second PUT arrives, let it overwrite the server state.
					stored = sent
					if !responseDropped {
						if sent[notePerson].Nick != remote[notePerson].Nick {
							t.Error("lost the local nickname in the committed PUT")
						}
						stored = remote
						responseDropped = true
						if scenario.putStatus == http.StatusBadGateway {
							w.WriteHeader(http.StatusBadGateway)
							return
						}
						conn, _, err := http.NewResponseController(w).Hijack()
						if err != nil {
							t.Error(err)
							return
						}
						_ = conn.Close()
					} else {
						_, _ = io.WriteString(w, `{}`)
					}
				}
			}))
			defer srv.Close()
			cli := noteFixtureClient(t, srv, "local-fixture")
			cli.DefaultHTTPRetries, cli.DefaultHTTPBackoff = 2, time.Millisecond
			src, posted := noteTestSource(t, cli)
			src.startPersonNotes(t.Context())
			awaitNoteTest(t, posted)()
			var reported []model.PersonNoteSaveFailure
			src.EditPersonNoteWithError(notePerson, model.PersonNoteEdit{Nick: "Local nickname", SetNick: true}, func(failure model.PersonNoteSaveFailure) {
				reported = append(reported, failure)
			})
			awaitNoteTest(t, posted)() // failure notification
			awaitNoteTest(t, posted)() // reconciliation, not a second write
			wantFailure := model.PersonNoteNotSaved
			if scenario.committed || scenario.putStatus == http.StatusAccepted {
				wantFailure = model.PersonNoteSaveUnconfirmed
			}
			if !slices.Equal(reported, []model.PersonNoteSaveFailure{wantFailure}) {
				t.Fatalf("reported outcomes = %v, want only %v", reported, wantFailure)
			}

			want := initial
			if scenario.committed {
				want = remote
			}
			if got := readNotesWithObserver(t, noteFixtureClient(t, srv, "observer-fixture")); !maps.Equal(got, want) {
				t.Errorf("fresh observer read = %v; want %v", got, want)
			}
			if got := src.PersonNotes()[notePerson]; got != (model.PersonNote{Nick: want[notePerson].Nick, Note: want[notePerson].Note}) {
				t.Errorf("reconciled UI = %v; want %v", got, want[notePerson])
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(trace, scenario.wantTrace) {
				t.Errorf("request order = %v; want %v", trace, scenario.wantTrace)
			}
		})
	}
}

func TestPersonNotesDoesNotLogPrivateContent(t *testing.T) {
	const note = "private note log sentinel"
	cli, _ := noteTestServer(t, nil, nil, nil)
	var logs bytes.Buffer
	logger := zerolog.New(&logs)
	cli.Log = logger
	src, posted := noteTestSource(t, cli)
	src.startPersonNotes(logger.WithContext(t.Context()))
	awaitNoteTest(t, posted)()
	src.EditPersonNote(notePerson, model.PersonNoteEdit{Note: note, SetNote: true})
	awaitNoteTest(t, posted)()
	if src.PersonNotes()[notePerson].Note != note {
		t.Fatal("fixture note did not round-trip")
	}
	if strings.Contains(logs.String(), note) {
		t.Fatal("notes request exposed a private note to the account logger")
	}
}

func TestPersonNotesDoesNotRetryTruncatedDeniedRead(t *testing.T) {
	seen := make(chan struct{}, 1)
	cli, _ := noteTestServer(t, nil, func(w http.ResponseWriter, _ *http.Request) bool {
		w.Header().Set("Content-Length", "30")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"errcode":`)
		select {
		case seen <- struct{}{}:
		default:
		}
		return false
	}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	src, posted := noteTestSource(t, cli)
	src.startPersonNotes(ctx)
	awaitNoteTest(t, seen)
	select {
	case fn := <-posted:
		fn()
	case <-seen:
		t.Fatal("retried a GET with a definite HTTP 403 and a truncated body")
	case <-time.After(5 * time.Second):
		t.Fatal("denied GET did not settle")
	}
}
