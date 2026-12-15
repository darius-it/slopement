package matrix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func levels(eventsDefault int, users map[id.UserID]int, events map[string]int) *event.PowerLevelsEventContent {
	pl := &event.PowerLevelsEventContent{EventsDefault: eventsDefault, Users: users}
	if len(events) > 0 {
		pl.Events = map[string]int{}
		for k, v := range events {
			pl.Events[k] = v
		}
	}
	return pl
}

// A message needs the room's level for m.room.message, or events_default
// without one, from a user whose level is at least that (0 when not listed).
func TestCanPost(t *testing.T) {
	me := "@me:example.org"
	for name, tc := range map[string]struct {
		pl   *event.PowerLevelsEventContent
		want bool
	}{
		"unknown levels: the server decides": {nil, true},
		"an ordinary room":                   {levels(0, nil, nil), true},
		"announcements, a plain member":      {levels(50, map[id.UserID]int{"@mod:example.org": 50}, nil), false},
		"announcements, a moderator":         {levels(50, map[id.UserID]int{id.UserID(me): 50}, nil), true},
		"messages set to 100 specifically":   {levels(0, nil, map[string]int{"m.room.message": 100}), false},
		"messages open though others not":    {levels(100, nil, map[string]int{"m.room.message": 0}), true},
		"the user's own level is lower":      {levels(10, map[id.UserID]int{id.UserID(me): 5}, nil), false},
	} {
		if got := canPost(tc.pl, me, event.EventMessage); got != tc.want {
			t.Errorf("%s: canPost = %v, want %v", name, got, tc.want)
		}
	}
}

// The levels the sync brings make the room read-only, and a change back
// makes it writable again.
func TestPowerLevelsMakeARoomReadOnly(t *testing.T) {
	s, _ := testSynced()
	s.roomOf("!a")
	if r, _ := s.Room("!a"); r.ReadOnly {
		t.Fatal("a room with no levels known is read-only")
	}
	s.setPower("!a", levels(50, map[id.UserID]int{"@admin:example.org": 100}, nil))
	if r, _ := s.Room("!a"); !r.ReadOnly {
		t.Fatal("not read-only with events_default 50 and the user at 0")
	}
	if rooms := s.Rooms(); len(rooms) != 1 || !rooms[0].ReadOnly {
		t.Fatalf("the list does not say it: %+v", rooms)
	}
	s.setPower("!a", levels(0, nil, nil))
	if r, _ := s.Room("!a"); r.ReadOnly {
		t.Fatal("still read-only after the levels opened")
	}
}

// The first time a room is shown its levels are asked of the server (a sync
// resumed from the cache does not repeat state), once.
func TestPowerLevelsAskedOnce(t *testing.T) {
	asked := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		asked <- struct{}{}
		_, _ = w.Write([]byte(`{"events_default":50,"users":{"@admin:example.org":100}}`))
	}))
	defer srv.Close()
	s, _ := testSynced()
	cli, _ := mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.cli = cli
	updates := make(chan func(), 1)
	s.SetUpdate(func(fn func()) { updates <- fn })
	s.roomOf("!a")
	s.Room("!a")
	s.Room("!a")
	applyPowerUpdate(t, updates)
	if r, _ := s.Room("!a"); !r.ReadOnly {
		t.Fatal("the room did not become read-only")
	}
	if len(asked) != 1 {
		t.Fatalf("asked %d times", len(asked))
	}
}

// A refusal to fetch leaves the room writable (the server decides) and asks
// again next time.
func TestPowerLevelsFailureLeavesRoomWritable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"errcode":"M_UNKNOWN","error":"x"}`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	s, _ := testSynced()
	cli, _ := mautrix.NewClient(srv.URL, "@me:example.org", "token")
	s.cli = cli
	updates := make(chan func(), 1)
	s.SetUpdate(func(fn func()) { updates <- fn })
	s.roomOf("!a")
	s.Room("!a")
	applyPowerUpdate(t, updates)
	if s.rooms["!a"].powerAsked {
		t.Fatal("failed power levels request was not cleared")
	}
	if r, _ := s.Room("!a"); r.ReadOnly {
		t.Fatal("a failed ask made the room read-only")
	}
}

func TestPowerLevelsFirstRoomWaitsForWindow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"events_default":50}`))
	}))
	defer srv.Close()
	s := NewSource(&Session{UserID: "@me:example.org"})
	var err error
	s.cli, err = mautrix.NewClient(srv.URL, "@me:example.org", "mock")
	if err != nil {
		t.Fatal(err)
	}
	r := s.roomOf("!a")
	s.Room(r.id) // app.New can choose a cached room before Attach installs the dispatcher
	if r.powerAsked {
		t.Fatal("early lookup could lose the result without a window update dispatcher")
	}
	updates := make(chan func(), 1)
	s.SetUpdate(func(fn func()) { updates <- fn })
	s.Room(r.id)
	applyPowerUpdate(t, updates)
	if got, _ := s.Room(r.id); !got.PostingRestricted || !got.ReadOnly {
		t.Fatalf("cached room did not learn its posting permissions: %+v", got)
	}
}

func TestPowerLevelsRoomV12CreatorsKeepComposer(t *testing.T) {
	for _, creator := range []string{"@me:example.org", "@other:example.org"} {
		for _, fromSync := range []bool{true, false} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || strings.TrimSuffix(req.URL.Path, "/") != "/_matrix/client/v3/rooms/!a/state/m.room.power_levels" {
					http.NotFound(w, req)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"events_default":50}`))
			}))
			t.Cleanup(srv.Close)
			s, _ := testSynced()
			s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "mock")
			s.cli.StateStore = mautrix.NewMemoryStateStore()
			key := ""
			createContent := &event.CreateEventContent{RoomVersion: "12"}
			if creator != s.me.ID {
				createContent.AdditionalCreators = []id.UserID{id.UserID(s.me.ID)}
			}
			create := &event.Event{Type: event.StateCreate, StateKey: &key, RoomID: "!a", Sender: id.UserID(creator),
				Content: event.Content{Parsed: createContent}}
			if err := s.cli.StateStore.SetCreate(context.Background(), create); err != nil {
				t.Fatal(err)
			}
			updates := make(chan func(), 1)
			s.SetUpdate(func(fn func()) { updates <- fn })
			s.roomOf("!a")
			if fromSync {
				s.onPowerLevels(context.Background(), &event.Event{RoomID: "!a", StateKey: &key,
					Content: event.Content{Parsed: levels(50, nil, nil)}})
			} else {
				s.Room("!a") // resumed room did not replay the create event
			}
			applyPowerUpdate(t, updates)
			if r, _ := s.Room("!a"); !r.PostingRestricted || r.ReadOnly {
				t.Errorf("fromSync=%v creator=%s lost v12 creator power: %+v", fromSync, creator, r)
			}
		}
	}
}

func applyPowerUpdate(t *testing.T, updates <-chan func()) {
	t.Helper()
	select {
	case fn := <-updates:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the power levels update")
	}
}
