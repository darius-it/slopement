package matrix

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"

	"slopement/model"
)

const notePerson, otherNotePerson = "@kai:example.org", "@ada:example.org"

func awaitNoteTest[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for notes request or UI callback")
		var zero T
		return zero
	}
}

// The handler replaces account data on PUT. Hooks can hold a response after
// the updated server state has already become visible to the other device.
func noteTestServer(t *testing.T, initial map[string]storedNote, onGet func(http.ResponseWriter, *http.Request) bool, onPut func(map[string]storedNote)) (*mautrix.Client, *mautrix.Client) {
	t.Helper()
	return noteTestServerProtocol(t, false, initial, onGet, onPut)
}

func noteTestServerProtocol(t *testing.T, h2 bool, initial map[string]storedNote, onGet func(http.ResponseWriter, *http.Request) bool, onPut func(map[string]storedNote)) (*mautrix.Client, *mautrix.Client) {
	t.Helper()
	var mu sync.Mutex
	stored := initial
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/_matrix/client/v3/user/@me:example.org/account_data/"+personNotesData {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			if onGet != nil && r.Header.Get("Authorization") == "Bearer local-device" && !onGet(w, r) {
				return
			}
			mu.Lock()
			notes := stored
			mu.Unlock()
			if notes == nil {
				mautrix.MNotFound.Write(w)
				return
			}
			_ = json.NewEncoder(w).Encode(notes)
		case http.MethodPut:
			var notes map[string]storedNote
			if err := json.NewDecoder(r.Body).Decode(&notes); err != nil || notes == nil {
				t.Errorf("PUT must include an account data object, got %v (%v)", notes, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			stored = notes
			mu.Unlock()
			if onPut != nil && r.Header.Get("Authorization") == "Bearer local-device" {
				onPut(notes)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	if h2 {
		srv.EnableHTTP2 = true
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	client := func(token string) *mautrix.Client {
		t.Helper()
		cli, err := mautrix.NewClient(srv.URL, "@me:example.org", token)
		if err != nil {
			t.Fatal(err)
		}
		if h2 {
			cli.Client.Transport = srv.Client().Transport
		}
		return cli
	}
	return client("local-device"), client("other-device")
}

func noteTestSource(t *testing.T, cli *mautrix.Client) (*Source, <-chan func()) {
	t.Helper()
	src := NewSource(&Session{UserID: cli.UserID, DeviceID: "LOCAL"})
	src.cli, src.noteSync.ctx = cli, t.Context()
	posted := make(chan func(), 16)
	src.SetUpdate(func(fn func()) { posted <- fn })
	return src, posted
}

func TestPersonNotes(t *testing.T) {
	cli, other := noteTestServer(t, nil, nil, nil)
	src, posted := noteTestSource(t, cli)
	src.queuePersonNotes(nil)
	awaitNoteTest(t, posted)()
	if len(src.PersonNotes()) != 0 {
		t.Fatal("account data is initially absent")
	}

	old := src.PersonNotes()
	src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "  Kai  ", SetNick: true})
	if got := src.PersonNotes()[notePerson]; got.Nick != "Kai" || len(old) != 0 {
		t.Fatalf("the nickname should be shown at once, trimmed, in a new map: %+v", got)
	}
	awaitNoteTest(t, posted)()

	reloaded, reloadPosted := noteTestSource(t, other)
	reloaded.queuePersonNotes(nil)
	awaitNoteTest(t, reloadPosted)()
	if got := reloaded.PersonNotes()[notePerson]; got.Nick != "Kai" {
		t.Fatalf("not back after restart: %+v", got)
	}

	src.EditPersonNote(notePerson, model.PersonNoteEdit{SetNick: true, SetNote: true})
	awaitNoteTest(t, posted)()
	if len(src.PersonNotes()) != 0 {
		t.Fatal("an emptied note stayed")
	}
	var readback map[string]storedNote
	if err := other.GetAccountData(t.Context(), personNotesData, &readback); err != nil || readback == nil || len(readback) != 0 {
		t.Fatalf("clear should persist a non-null empty object, got %v (%v)", readback, err)
	}
}

func TestQueuedPersonNotesRebaseAfterFirstPut(t *testing.T) {
	puts := make(chan map[string]storedNote, 3)
	firstDone := make(chan struct{})
	releaseFirst := sync.OnceFunc(func() { close(firstDone) })
	start := map[string]storedNote{notePerson: {Nick: "Before", Note: "Old note"}}
	cli, other := noteTestServer(t, start, nil, func(data map[string]storedNote) {
		puts <- data
		if data[notePerson].Nick == "First local nickname" && data[notePerson].Note == "Old note" {
			<-firstDone
		}
	})
	defer releaseFirst()
	src, posted := noteTestSource(t, cli)
	src.queuePersonNotes(nil)
	awaitNoteTest(t, posted)()

	src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "First local nickname", SetNick: true})
	first := awaitNoteTest(t, puts)
	// Before the first response is released, the second device observes the
	// committed nickname, changes the note and adds a different person.
	remote := maps.Clone(first)
	remote[notePerson] = storedNote{Nick: "First local nickname", Note: "New note from the other device"}
	remote[otherNotePerson] = storedNote{Nick: "Another person"}
	if err := other.SetAccountData(t.Context(), personNotesData, remote); err != nil {
		t.Fatal(err)
	}
	src.EditPersonNote(notePerson, model.PersonNoteEdit{SetNick: true})
	// A delivered old echo is not authoritative, even if it matches an edit.
	src.onPersonNotes(t.Context(), &event.Event{Type: personNotesType, Content: event.Content{VeryRaw: []byte(`{"@kai:example.org":{"nick":"First local nickname","note":"Old note"}}`)}})
	select {
	case got := <-puts:
		t.Fatalf("queued PUT overtook the first response: %v", got)
	case <-time.After(100 * time.Millisecond):
	}
	releaseFirst()
	want := maps.Clone(remote)
	want[notePerson] = storedNote{Note: "New note from the other device"}
	if got := awaitNoteTest(t, puts); !maps.Equal(got, want) {
		t.Fatalf("queued clear clobbered remote data: got %v, want %v", got, want)
	}
	awaitNoteTest(t, posted)()
	reloaded, reloadPosted := noteTestSource(t, other)
	reloaded.queuePersonNotes(nil)
	awaitNoteTest(t, reloadPosted)()
	for _, s := range []*Source{src, reloaded} {
		if got := s.PersonNotes(); len(got) != 2 || got[notePerson] != (model.PersonNote{Note: want[notePerson].Note}) || got[otherNotePerson].Nick != "Another person" {
			t.Fatalf("confirmed notes: got %v, want %v", got, want)
		}
	}
}

func TestPersonNotesRejectStalePublicationAndRetryReadback(t *testing.T) {
	puts := make(chan map[string]storedNote, 3)
	failedReadback := make(chan struct{}, 1)
	getGate := make(chan struct{})
	releaseGet := sync.OnceFunc(func() { close(getGate) })
	var mu sync.Mutex
	var failOnce, holdGet bool
	start := map[string]storedNote{notePerson: {Nick: "Old nickname", Note: "Old note"}}
	cli, other := noteTestServer(t, start, func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		hold, fail := holdGet, failOnce
		holdGet, failOnce = false, false
		mu.Unlock()
		if hold {
			select {
			case <-getGate:
			case <-r.Context().Done():
				return false
			}
		}
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"errcode":"M_UNKNOWN"}`))
			failedReadback <- struct{}{}
		}
		return !fail
	}, func(data map[string]storedNote) {
		mu.Lock()
		failOnce = true
		mu.Unlock()
		puts <- data
	})
	defer releaseGet()
	src, posted := noteTestSource(t, cli)
	src.queuePersonNotes(nil)
	awaitNoteTest(t, posted)()

	remote := map[string]storedNote{notePerson: {Nick: "Old nickname", Note: "New remote note"}}
	if err := other.SetAccountData(t.Context(), personNotesData, remote); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	holdGet = true // keep the response out of the synchronous batch's UI callback
	mu.Unlock()
	// Process the sole event with an advancing sync token. Leave the fresh
	// authoritative read queued on the UI dispatcher, not held at the server.
	b := &batchSyncer{DefaultSyncer: mautrix.NewDefaultSyncer(), src: src}
	b.OnEventType(personNotesType, src.onPersonNotes)
	resp := &mautrix.RespSync{NextBatch: "next"}
	resp.AccountData.Events = []*event.Event{{Type: personNotesType, Content: event.Content{VeryRaw: []byte(`{"@kai:example.org":{"nick":"Old nickname","note":"Old note"}}`)}}}
	if err := b.ProcessResponse(t.Context(), resp, "before"); err != nil {
		t.Fatal(err)
	}
	awaitNoteTest(t, posted)() // connection status
	awaitNoteTest(t, posted)() // publish the batch token
	if src.token != "next" {
		t.Fatalf("the only notes event must advance the batch token, got %q", src.token)
	}
	releaseGet()
	stale := awaitNoteTest(t, posted) // GET completed with the remote note but old nickname
	src.EditPersonNote(notePerson, model.PersonNoteEdit{Nick: "New local nickname", SetNick: true})
	stale()
	if got := src.PersonNotes()[notePerson].Nick; got != "New local nickname" {
		t.Fatalf("stale GET replaced the optimistic nickname: %q", got)
	}
	want := storedNote{Nick: "New local nickname", Note: "New remote note"}
	if got := awaitNoteTest(t, puts)[notePerson]; got != want {
		t.Fatalf("wrote %+v, want %+v", got, want)
	}
	awaitNoteTest(t, failedReadback)
	// No further sync notification or save. The worker must retry the GET,
	// not the PUT. The value from the other device must finally be published.
	for src.PersonNotes()[notePerson] != (model.PersonNote{Nick: want.Nick, Note: want.Note}) {
		awaitNoteTest(t, posted)()
	}
	select {
	case got := <-puts:
		t.Fatalf("a failed readback triggered another PUT: %v", got)
	default:
	}
}
