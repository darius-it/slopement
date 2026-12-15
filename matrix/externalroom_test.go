package matrix

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

func TestExternalRoomPinDoesNotSurviveRedaction(t *testing.T) {
	s, _ := testSynced()
	r := s.roomOf("!a")
	const pin = "$external"
	r.pinned = []string{pin}
	r.pinEvents = map[string]model.Event{pin: {ID: pin, Room: r.id, Body: "Jitsi: https://meet.example.org/example"}}
	if len(s.PinnedEvents(r.id)) != 1 {
		t.Fatal("fixture pin was not available")
	}
	s.onRedaction(context.Background(), &event.Event{RoomID: id.RoomID(r.id), Redacts: pin})
	if len(s.PinnedEvents(r.id)) != 0 {
		t.Fatal("redaction left the old external link available")
	}
}

func TestExternalRoomPinUsesEditOfOlderMessage(t *testing.T) {
	s, _ := testSynced()
	r := s.roomOf("!a")
	const pin = "$external"
	r.pinned = []string{pin}
	r.pinEvents = map[string]model.Event{pin: {ID: pin, Room: r.id, Body: "Jitsi: https://meet.example.org/old"}}
	r.editEvent(pin, "Jitsi: https://meet.example.org/new", "", 1000)
	got := s.PinnedEvents(r.id)
	if len(got) != 1 || got[0].Body != "Jitsi: https://meet.example.org/new" {
		t.Fatalf("pin = %+v, want the edited link", got)
	}
}

const (
	externalEventPath = "/_matrix/client/v3/rooms/!a/event/$external"
	externalPinsPath  = "/_matrix/client/v3/rooms/!a/state/m.room.pinned_events"
	externalStatePath = "/_matrix/client/v3/rooms/!a/state"
	externalBody      = "Jitsi: https://meet.example.org/authoritative"
)

func TestExternalRoomDeclarationSendsTheEntireURL(t *testing.T) {
	const url = "https://meet.example.org/a?key=end)."
	const body = "Jitsi: " + url
	got := contentOf(body)
	if got.Body != body || !strings.Contains(got.FormattedBody, `href="`+url+`"`) {
		t.Fatalf("sending the declaration changed its destination: %+v", got)
	}
}

func externalMessage(content, unsigned string) string {
	return `{"event_id":"$external","type":"m.room.message","sender":"@kai:example.org","room_id":"!a",` +
		`"origin_server_ts":1000,"content":` + content + `,"unsigned":` + unsigned + `}`
}

func externalPinSource(t *testing.T, handler http.HandlerFunc) (*Source, *room, <-chan func()) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s, _ := testSynced()
	var err error
	s.cli, err = mautrix.NewClient(srv.URL, "@me:example.org", "mock")
	if err != nil {
		t.Fatal(err)
	}
	updates := make(chan func(), 16)
	s.SetUpdate(func(fn func()) { updates <- fn })
	r := s.roomOf("!a")
	s.setPower(r.id, levels(50, nil, nil))
	return s, r, updates
}

func externalSyncPins(s *Source, pins ...id.EventID) {
	externalSyncPinState(s, "$pin-state", pins...)
}

func externalSyncPinState(s *Source, state id.EventID, pins ...id.EventID) {
	empty := ""
	s.onPinned(context.Background(), &event.Event{RoomID: "!a", ID: state, StateKey: &empty,
		Content: event.Content{Parsed: &event.PinnedEventsEventContent{Pinned: pins}}})
}

func externalPinState(stateID string, pins []id.EventID) []byte {
	empty := ""
	state, _ := json.Marshal([]event.Event{{ID: id.EventID(stateID), Type: event.StatePinnedEvents, StateKey: &empty,
		Content: event.Content{Parsed: &event.PinnedEventsEventContent{Pinned: pins}}}})
	return state
}

func awaitExternalUpdate(t *testing.T, updates <-chan func()) func() {
	t.Helper()
	select {
	case fn := <-updates:
		return fn
	case <-time.After(2 * time.Second):
		t.Fatal("missing UI update")
		return nil
	}
}

func TestExternalRoomCanonicalStateRedactionClearsAction(t *testing.T) {
	for _, timing := range []string{"confirmed", "queued-with-known-id", "queued-with-unknown-id"} {
		t.Run(timing, func(t *testing.T) {
			s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
					_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
				case req.Method == http.MethodGet && req.URL.Path == externalStatePath && req.URL.RawQuery == "":
					_, _ = w.Write(externalPinState("$canonical", []id.EventID{"$external"}))
				default:
					http.NotFound(w, req)
				}
			})
			r.appendEvent(model.Event{ID: "$external", Room: r.id, Body: externalBody}, "", false)
			// A content-only read has no event ID; the canonical state read
			// needs to learn it even if it had not arrived via sync yet.
			if timing == "queued-with-known-id" {
				externalSyncPinState(s, "$canonical", "$external")
			} else {
				externalSyncPinState(s, "", "$external")
			}
			applyPowerUpdate(t, updates)
			applyPowerUpdate(t, updates) // ordinary pin worker finds the held message
			s.ConfirmedPin(r.id)
			completed := awaitExternalUpdate(t, updates)
			if timing == "confirmed" {
				completed()
				if _, ok := s.ConfirmedPin(r.id); !ok {
					t.Fatal("canonical pin was not confirmed")
				}
			}
			s.onRedaction(context.Background(), &event.Event{RoomID: "!a", Redacts: "$canonical"})
			applyPowerUpdate(t, updates)
			if timing != "confirmed" {
				completed()
			}
			if got, ok := s.ConfirmedPin(r.id); ok {
				t.Fatalf("redacted pinned-events state still authorizes %+v", got)
			}
			if got := s.PinnedEvents(r.id); len(got) != 0 {
				t.Errorf("state redaction left %d messages in the pin panel", len(got))
			}
			externalSyncPinState(s, "$canonical", "$external") // delayed pre-redaction state
			applyPowerUpdate(t, updates)
			if _, ok := s.ConfirmedPin(r.id); ok || len(s.PinnedEvents(r.id)) != 0 {
				t.Fatal("stale sync reintroduced redacted state")
			}
		})
	}
}

func TestExternalRoomDelayedSyncCannotUndoServerUnpin(t *testing.T) {
	var unpinned atomic.Bool
	var stateReads atomic.Int32
	s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
			_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
		case req.Method == http.MethodGet && req.URL.Path == externalStatePath && req.URL.RawQuery == "":
			stateReads.Add(1)
			if unpinned.Load() {
				_, _ = w.Write(externalPinState("$new", []id.EventID{}))
			} else {
				_, _ = w.Write(externalPinState("$old", []id.EventID{"$external"}))
			}
		case req.Method == http.MethodGet && strings.TrimSuffix(req.URL.Path, "/") == externalPinsPath && req.URL.RawQuery == "":
			_, _ = w.Write([]byte(`{"pinned":["$external"]}`))
		case req.Method == http.MethodPut && strings.TrimSuffix(req.URL.Path, "/") == externalPinsPath:
			var content map[string]json.RawMessage
			_ = json.NewDecoder(req.Body).Decode(&content)
			if got := string(content["pinned"]); got != "[]" {
				t.Errorf("last unpin sent pinned:%s, want []", got)
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"errcode":"M_BAD_JSON"}`))
				return
			}
			unpinned.Store(true)
			_, _ = w.Write([]byte(`{"event_id":"$new"}`))
		default:
			http.NotFound(w, req)
		}
	})
	r.appendEvent(model.Event{ID: "$external", Room: r.id, Body: externalBody}, "", false)
	externalSyncPinState(s, "$old", "$external")
	applyPowerUpdate(t, updates)
	applyPowerUpdate(t, updates)
	s.Pin(r.id, "$external", false)
	applyPowerUpdate(t, updates)
	if !unpinned.Load() || len(s.Pinned(r.id)) != 0 {
		t.Fatal("server unpin did not complete")
	}
	externalSyncPinState(s, "$old", "$external") // delayed sync from before the PUT
	applyPowerUpdate(t, updates)
	applyPowerUpdate(t, updates)
	s.ConfirmedPin(r.id)
	applyPowerUpdate(t, updates)
	if got, ok := s.ConfirmedPin(r.id); ok {
		t.Errorf("delayed sync restored the unpinned action: %+v", got)
	}
	if got := s.PinnedEvents(r.id); len(got) != 0 {
		t.Errorf("delayed sync left %d messages in the pin panel", len(got))
	}
	if got := stateReads.Load(); got != 1 {
		t.Errorf("made %d canonical state reads after matching the route, want 1", got)
	}
}

func TestExternalRoomPinPanelAdoptsCanonicalList(t *testing.T) {
	for _, tc := range []struct {
		name, state, want, wantState string
	}{
		{"updated pins", string(externalPinState("$new", []id.EventID{"$note", "$file"})), "$note,$file", "$new"},
		{"missing pin state", `[]`, "", ""},
		{"redacted pin state", `[{"event_id":"$old","type":"m.room.pinned_events","state_key":"","content":{},"unsigned":{"redacted_because":{"event_id":"$redaction"}}}]`, "", "$old"},
		{"stripped pin state", `[{"event_id":"$old","type":"m.room.pinned_events","state_key":"","content":{}}]`, "", "$old"},
		{"malformed list", `[{"event_id":"$new","type":"m.room.pinned_events","state_key":"","content":{"pinned":null}}]`, "$external", "$old"},
		{"malformed state", `null`, "$external", "$old"},
		{"unreadable state", "", "$external", "$old"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
					_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
				case req.Method == http.MethodGet && req.URL.Path == externalStatePath && tc.state != "":
					_, _ = w.Write([]byte(tc.state))
				default:
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"errcode":"M_FORBIDDEN"}`))
				}
			})
			for _, pid := range []string{"$external", "$note", "$file"} {
				r.appendEvent(model.Event{ID: pid, Room: r.id, Body: externalBody}, "", false)
			}
			externalSyncPinState(s, "$old", "$external")
			applyPowerUpdate(t, updates)
			applyPowerUpdate(t, updates) // ordinary pin worker checks the timeline
			s.ConfirmedPin(r.id)
			applyPowerUpdate(t, updates)
			if ids := strings.Join(s.Pinned(r.id), ","); ids != tc.want || r.pinStateID.String() != tc.wantState {
				t.Errorf("pin panel = %q from %q, want %q from %q", ids, r.pinStateID, tc.want, tc.wantState)
			}
			if _, ok := s.ConfirmedPin(r.id); ok {
				t.Fatal("a mismatched or unreadable state authorized the old shortcut")
			}
			// A changed list may ask which items are already in the timeline;
			// finish those callbacks on the reader thread before returning.
			if tc.name == "updated pins" && r.pinStateID.String() == tc.wantState {
				applyPowerUpdate(t, updates)
				applyPowerUpdate(t, updates)
			}
		})
	}
}

func TestExternalRoomPinRequiresAuthoritativeEvent(t *testing.T) {
	s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
			_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
		case req.Method == http.MethodGet && req.URL.Path == externalStatePath && req.URL.RawQuery == "":
			pins := externalPinState("$pin-state", []id.EventID{"$external"})
			_, _ = w.Write(pins[:len(pins)-1])
			_, _ = w.Write([]byte(`,{"event_id":"$old-member","type":"m.room.member","state_key":"@kai:example.org","content":{"membership":"leave"}}]`))
		default:
			http.NotFound(w, req)
		}
	})
	s.cli.StateStore = mautrix.NewMemoryStateStore()
	if err := s.cli.StateStore.SetMembership(t.Context(), "!a", "@kai:example.org", event.MembershipJoin); err != nil {
		t.Fatal(err)
	}
	r.appendEvent(model.Event{ID: "$external", Room: r.id, Body: "Jitsi: https://meet.example.org/cached"}, "", false)
	externalSyncPins(s, "$external")
	applyPowerUpdate(t, updates)
	if got := s.PinnedEvents(r.id); len(got) != 1 || got[0].Body != "Jitsi: https://meet.example.org/cached" {
		t.Fatalf("ordinary pins should still use the cached timeline: %+v", got)
	}
	if got, ok := s.ConfirmedPin(r.id); ok {
		t.Fatalf("unconfirmed action used cached content: %+v", got)
	}
	deadline := time.After(2 * time.Second)
	for {
		if got, ok := s.ConfirmedPin(r.id); ok {
			if got.Body != externalBody {
				t.Fatalf("confirmation did not use homeserver event: %+v", got)
			}
			break
		}
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatal("homeserver event was not confirmed")
		}
	}
	if !s.cli.StateStore.IsInRoom(t.Context(), "!a", "@kai:example.org") {
		t.Fatal("the read-only pin check overwrote the live membership store")
	}
}

func TestExternalRoomLockedReplacementWithholdsAction(t *testing.T) {
	for _, sameAuthor := range []bool{true, false} {
		t.Run(fmt.Sprint("same author: ", sameAuthor), func(t *testing.T) {
			s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
					_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
				case req.Method == http.MethodGet && req.URL.Path == externalStatePath:
					_, _ = w.Write(externalPinState("$pin-state", []id.EventID{"$external"}))
				default:
					http.NotFound(w, req)
				}
			})
			r.appendEvent(model.Event{ID: "$external", Room: r.id, Sender: "@kai:example.org", Body: externalBody}, "", false)
			externalSyncPins(s, "$external")
			applyPowerUpdate(t, updates)
			applyPowerUpdate(t, updates)
			s.ConfirmedPin(r.id)
			applyPowerUpdate(t, updates)
			if _, ok := s.ConfirmedPin(r.id); !ok {
				t.Fatal("fixture declaration was not initially confirmed")
			}
			sender := id.UserID("@other:example.org")
			if sameAuthor {
				sender = "@kai:example.org"
			}
			s.onEncrypted(context.Background(), &event.Event{ID: "$locked-edit", RoomID: "!a", Sender: sender, Timestamp: 2000,
				Content: event.Content{Parsed: &event.EncryptedEventContent{Algorithm: id.AlgorithmMegolmV1,
					RelatesTo: (&event.RelatesTo{}).SetReplace("$external")}}})
			applyPowerUpdate(t, updates)
			if got, ok := s.ConfirmedPin(r.id); ok == sameAuthor {
				t.Fatalf("locked replacement from %s: action available=%v (%+v)", sender, ok, got)
			}
			// The ciphertext might not be an edit. Once resolved as another
			// event type, the unmodified declaration is available again.
			s.dropReadable(r.id, "$locked-edit")
			if _, ok := s.ConfirmedPin(r.id); !ok {
				t.Fatal("resolved non-edit still suppresses the action")
			}
		})
	}
}

func TestExternalRoomWithUnresolvedSecondPinKeepsOrdinaryPins(t *testing.T) {
	missing := make(chan struct{}, 1)
	s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet && req.URL.Path == "/_matrix/client/v3/rooms/!a/event/$missing" {
			missing <- struct{}{}
		}
		http.NotFound(w, req)
	})
	r.appendEvent(model.Event{ID: "$external", Room: r.id, Body: externalBody}, "", false)
	externalSyncPins(s, "$external", "$missing")
	applyPowerUpdate(t, updates) // state delivered
	applyPowerUpdate(t, updates) // first pin held
	applyPowerUpdate(t, updates) // missing pin requested
	select {
	case <-missing:
	case <-time.After(2 * time.Second):
		t.Fatal("missing pin was not requested")
	}
	if got := s.PinnedEvents(r.id); len(got) != 1 || got[0].ID != "$external" {
		t.Fatalf("ordinary pin should remain visible: %+v", got)
	}
	if got, ok := s.ConfirmedPin(r.id); ok || r.pinConfirmation != nil {
		t.Fatalf("a partially resolved list produced an action candidate: %+v", got)
	}
}

func TestExternalRoomFetchedPinHidesOnLocalRedact(t *testing.T) {
	redacted := make(chan struct{}, 1)
	s, r, _ := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPut && strings.HasPrefix(req.URL.Path, "/_matrix/client/v3/rooms/!a/redact/$external/") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"event_id":"$redaction"}`))
			redacted <- struct{}{}
			return
		}
		http.NotFound(w, req)
	})
	r.pinned = []string{"$external"}
	r.pinEvents = map[string]model.Event{"$external": {ID: "$external", Room: r.id, Body: externalBody}}
	s.Redact(r.id, "$external")
	if got := s.PinnedEvents(r.id); len(got) != 0 {
		t.Fatalf("locally redacted pin still shown before sync: %+v", got)
	}
	select {
	case <-redacted:
	case <-time.After(2 * time.Second):
		t.Fatal("redaction was not sent")
	}
}

func TestExternalRoomRefusedMutationRechecksDeclaration(t *testing.T) {
	for _, mutation := range []string{"edit", "redact"} {
		for _, remote := range []string{"unchanged", "edited", "redacted"} {
			t.Run(mutation+"/"+remote, func(t *testing.T) {
				started, release := make(chan struct{}), make(chan struct{})
				var once sync.Once
				defer once.Do(func() { close(release) })
				var reads atomic.Int32
				s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					switch {
					case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
						reads.Add(1)
						_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
					case req.Method == http.MethodGet && req.URL.Path == externalStatePath:
						_, _ = w.Write(externalPinState("$pin-state", []id.EventID{"$external"}))
					case req.Method == http.MethodPut && (strings.Contains(req.URL.Path, "/redact/$external/") || strings.Contains(req.URL.Path, "/send/m.room.message/")):
						close(started)
						<-release
						w.WriteHeader(http.StatusForbidden)
						_, _ = w.Write([]byte(`{"errcode":"M_FORBIDDEN"}`))
					default:
						http.NotFound(w, req)
					}
				})
				r.appendEvent(model.Event{ID: "$external", Room: r.id, Sender: "@kai:example.org", Body: externalBody}, "", false)
				externalSyncPins(s, "$external")
				applyPowerUpdate(t, updates)
				applyPowerUpdate(t, updates)
				s.ConfirmedPin(r.id)
				applyPowerUpdate(t, updates)
				if _, ok := s.ConfirmedPin(r.id); !ok {
					t.Fatal("fixture declaration was not initially confirmed")
				}
				if mutation == "edit" {
					s.Edit(r.id, "$external", "optimistic")
					if got := s.PinnedEvents(r.id); len(got) != 1 || got[0].Body != "optimistic" {
						t.Fatalf("ordinary pin didn't show optimistic edit: %+v", got)
					}
				} else {
					s.Redact(r.id, "$external")
					if got := s.PinnedEvents(r.id); len(got) != 0 {
						t.Fatalf("ordinary pin didn't hide optimistically: %+v", got)
					}
				}
				if _, ok := s.ConfirmedPin(r.id); ok {
					t.Fatal("action stayed visible during local mutation")
				}
				select {
				case <-started:
				case <-time.After(2 * time.Second):
					t.Fatal("mutation did not reach server")
				}
				switch remote {
				case "edited":
					s.onMessage(context.Background(), &event.Event{ID: "$authoritative-edit", RoomID: "!a", Sender: "@kai:example.org", Timestamp: 2000,
						Content: event.Content{Parsed: &event.MessageEventContent{MsgType: event.MsgText, Body: "* authoritative edit",
							NewContent: &event.MessageEventContent{MsgType: event.MsgText, Body: "authoritative edit"},
							RelatesTo:  (&event.RelatesTo{}).SetReplace("$external")}}})
					applyPowerUpdate(t, updates)
				case "redacted":
					s.onRedaction(context.Background(), &event.Event{RoomID: "!a", Redacts: "$external"})
					applyPowerUpdate(t, updates)
				}
				once.Do(func() { close(release) })
				applyPowerUpdate(t, updates) // refusal delivered to the UI
				pins := s.PinnedEvents(r.id)
				switch remote {
				case "unchanged":
					if len(pins) != 1 || pins[0].Body != externalBody || pins[0].Edited {
						t.Fatalf("refusal didn't restore unchanged pin: %+v", pins)
					}
					if _, ok := s.ConfirmedPin(r.id); ok {
						t.Fatal("refusal restored action before rechecking the declaration")
					}
					for reads.Load() != 2 || r.confirmedPin.ID == "" {
						applyPowerUpdate(t, updates)
					}
					if got, ok := s.ConfirmedPin(r.id); !ok || got.Body != externalBody {
						t.Fatalf("unchanged declaration was not re-confirmed: %+v", got)
					}
				case "edited":
					if len(pins) != 1 || pins[0].Body != "authoritative edit" || !pins[0].Edited {
						t.Fatalf("refusal suppressed intervening server edit: %+v", pins)
					}
				case "redacted":
					if len(pins) != 0 {
						t.Fatalf("refusal restored server-redacted event: %+v", pins)
					}
				}
				if _, ok := s.ConfirmedPin(r.id); ok && remote != "unchanged" {
					t.Fatal("refusal restored a changed declaration")
				}
			})
		}
	}
}

func TestExternalRoomPinRejectsUnsafeEventResponses(t *testing.T) {
	const text = `{"msgtype":"m.text","body":"` + externalBody + `"}`
	for name, response := range map[string]string{
		"bundled edit": externalMessage(text, `{"m.relations":{"m.replace":{"event_id":"$new"}}}`),
		"replacement event": externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`",`+
			`"m.relates_to":{"rel_type":"m.replace","event_id":"$other"}}`, `{}`),
		"redacted":    externalMessage(text, `{"redacted_because":{"event_id":"$redaction"}}`),
		"unsupported": externalMessage(`{"msgtype":"m.unsupported","body":"`+externalBody+`"}`, `{}`),
		"wrong room":  strings.Replace(externalMessage(text, `{}`), `"!a"`, `"!b"`, 1),
		"wrong ID":    strings.Replace(externalMessage(text, `{}`), `"$external"`, `"$wrong"`, 1),
		"ordinary":    externalMessage(`{"msgtype":"m.text","body":"A normal pin"}`, `{}`),
		"invalid URL": externalMessage(`{"msgtype":"m.text","body":"Jitsi: https://meet.example.org/a https://meet.example.org/b"}`, `{}`),
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet || req.URL.Path != externalEventPath {
					t.Errorf("ordinary or invalid pin prompted another request: %s %s", req.Method, req.URL)
					http.NotFound(w, req)
					return
				}
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(response))
			})
			// A clean-looking cache and then a clean-looking sync cannot override
			// the negative confirmation from the event endpoint.
			ev := &event.Event{ID: "$external", RoomID: "!a", Sender: "@kai:example.org",
				Content: event.Content{Parsed: &event.MessageEventContent{MsgType: event.MsgText, Body: externalBody}}}
			s.onMessage(context.Background(), ev)
			applyPowerUpdate(t, updates)
			externalSyncPins(s, "$external")
			applyPowerUpdate(t, updates)
			applyPowerUpdate(t, updates) // ordinary pin worker checks what is held
			s.ConfirmedPin(r.id)
			applyPowerUpdate(t, updates) // confirmation finished
			s.onMessage(context.Background(), ev)
			applyPowerUpdate(t, updates)
			for range 10 {
				if got, ok := s.ConfirmedPin(r.id); ok {
					t.Fatalf("confirmed unchecked event: %+v", got)
				}
			}
			if n := calls.Load(); n != 1 {
				t.Fatalf("made %d event requests, want exactly one", n)
			}
		})
	}
}

func TestExternalRoomPinRetriesTransientFailures(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusForbidden, http.StatusNotFound} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var attempts []time.Time
				_, _ = retryPinRead(context.Background(), func(ctx context.Context) (bool, error) {
					attempts = append(attempts, time.Now())
					return false, mautrix.HTTPError{Response: &http.Response{StatusCode: status}}
				})
				if status != http.StatusServiceUnavailable {
					if len(attempts) != 1 {
						t.Fatalf("permanent failure retried %d times", len(attempts)-1)
					}
				} else if len(attempts) != 3 || attempts[1].Sub(attempts[0]) != time.Second || attempts[2].Sub(attempts[1]) != 2*time.Second {
					t.Fatalf("unexpected retry attempt times: %v", attempts)
				}
			})
		})
	}
}

type pinTestTransport func(*http.Request) (*http.Response, error)

func (f pinTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestExternalRoomTransientReadsRecoverAfterCooldown(t *testing.T) {
	for _, read := range []string{"list", "event", "event body deadline", "canonical state", "ordinary pin"} {
		t.Run(read, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, _ := testSynced()
				s.cli, _ = mautrix.NewClient("https://matrix.example.org", "@me:example.org", "mock")
				s.setPower("!a", levels(50, nil, nil))
				r := s.rooms["!a"]
				if read != "ordinary pin" {
					r.appendEvent(model.Event{ID: "$external", Room: r.id, Body: externalBody}, "", false)
				}
				calls := 0
				served := false
				s.cli.Client = &http.Client{Transport: pinTestTransport(func(req *http.Request) (*http.Response, error) {
					status, body := http.StatusOK, ""
					var kind string
					switch strings.TrimSuffix(req.URL.Path, "/") {
					case externalPinsPath:
						kind, body = "list", `{"pinned":["$external"]}`
					case externalStatePath:
						kind, body = "canonical state", string(externalPinState("$pin-state", []id.EventID{"$external"}))
					case externalEventPath:
						kind, body = "event", externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)
						if read == "ordinary pin" || read == "event body deadline" {
							kind = read
						}
					}
					if req.Method != http.MethodGet || req.URL.RawQuery != "" || kind == "" {
						t.Errorf("unexpected request: %s %s", req.Method, req.URL)
						status, body = http.StatusNotFound, `{}`
					}
					if kind == read {
						calls++
						if !served {
							if read == "event body deadline" {
								reader, writer := io.Pipe()
								_ = writer.CloseWithError(context.DeadlineExceeded)
								return &http.Response{StatusCode: http.StatusOK, Body: reader}, nil
							}
							status, body = http.StatusServiceUnavailable, `{"errcode":"M_UNKNOWN"}`
						}
					}
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}
				updates := make(chan func(), 8)
				s.SetUpdate(func(fn func()) { updates <- fn })
				drain := func() {
					for {
						synctest.Wait()
						select {
						case fn := <-updates:
							fn()
						default:
							return
						}
					}
				}
				refresh := func() {
					s.RefreshPins(r.id)
					drain()
					if read != "ordinary pin" {
						s.ConfirmedPin(r.id)
						drain()
					}
				}
				refresh()
				time.Sleep(time.Second)
				drain()
				time.Sleep(2 * time.Second)
				drain()
				for range 5 {
					refresh() // repeat draws must not restart an exhausted burst
				}
				if calls != 3 {
					t.Errorf("made %d attempts before cooldown, want 3", calls)
				}
				served = true
				time.Sleep(2 * time.Minute)
				if calls > 3 {
					t.Errorf("retried without demand: %d requests", calls)
				}
				refresh() // as when reopening the room or redrawing on reconnect
				if read == "ordinary pin" {
					if got := s.PinnedEvents(r.id); len(got) != 1 || got[0].Body != externalBody {
						t.Fatalf("ordinary pin did not recover: %+v", got)
					}
				} else if got, ok := s.ConfirmedPin(r.id); !ok || got.Body != externalBody {
					t.Fatalf("declaration did not recover: %+v", got)
				}
				if calls != 4 {
					t.Errorf("made %d requests after recovery, want exactly 4", calls)
				}
			})
		})
	}
}

func TestExternalRoomStaleConfirmationIsDiscarded(t *testing.T) {
	for _, revoke := range []string{"unpin", "limited sync", "remote edit", "redacted echo", "local edit", "local redact"} {
		t.Run(revoke, func(t *testing.T) {
			requests := make(chan string, 4)
			s, r, updates := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case req.Method == http.MethodGet && req.URL.Path == externalEventPath:
					requests <- "event"
					_, _ = w.Write([]byte(externalMessage(`{"msgtype":"m.text","body":"`+externalBody+`"}`, `{}`)))
				case req.Method == http.MethodGet && req.URL.Path == externalStatePath && req.URL.RawQuery == "":
					_, _ = w.Write(externalPinState("$pin-state", []id.EventID{"$external"}))
				case req.Method == http.MethodGet && strings.TrimSuffix(req.URL.Path, "/") == externalPinsPath:
					requests <- "state"
					_, _ = w.Write([]byte(`{"pinned":[]}`))
				case req.Method == http.MethodPut && (strings.Contains(req.URL.Path, "/redact/$external/") || strings.Contains(req.URL.Path, "/send/m.room.message/")):
					requests <- "write"
					_, _ = w.Write([]byte(`{"event_id":"$written"}`))
				default:
					http.NotFound(w, req)
				}
			})
			await := func(want string) {
				t.Helper()
				select {
				case got := <-requests:
					if got != want {
						t.Fatalf("request = %q, want %q", got, want)
					}
				case <-time.After(2 * time.Second):
					t.Fatalf("no %s request", want)
				}
			}
			takeUpdate := func() func() {
				t.Helper()
				select {
				case fn := <-updates:
					return fn
				case <-time.After(2 * time.Second):
					t.Fatal("missing UI update")
					return nil
				}
			}

			r.appendEvent(model.Event{ID: "$external", Room: r.id, Body: externalBody}, "", false)
			externalSyncPins(s, "$external")
			applyPowerUpdate(t, updates)
			applyPowerUpdate(t, updates) // cached event available to ordinary pins
			s.ConfirmedPin(r.id)
			await("event")
			stale := takeUpdate() // event confirmed in the worker, not yet applied
			switch revoke {
			case "unpin":
				externalSyncPins(s)
				applyPowerUpdate(t, updates)
			case "limited sync":
				s.onSync(&mautrix.RespSync{Rooms: mautrix.RespSyncRooms{Join: map[id.RoomID]*mautrix.SyncJoinedRoom{
					"!a": {Timeline: mautrix.SyncTimeline{Limited: true}},
				}}})
				applyPowerUpdate(t, updates)
			case "remote edit":
				s.onMessage(context.Background(), &event.Event{ID: "$edit", RoomID: "!a", Content: event.Content{
					Parsed: &event.MessageEventContent{MsgType: event.MsgText, Body: "* changed",
						NewContent: &event.MessageEventContent{MsgType: event.MsgText, Body: "changed"},
						RelatesTo:  (&event.RelatesTo{}).SetReplace("$external")}}})
				applyPowerUpdate(t, updates)
			case "local edit":
				s.Edit(r.id, "$external", "changed")
				await("write")
			case "redacted echo":
				s.onMessage(context.Background(), &event.Event{ID: "$external", RoomID: "!a",
					Unsigned: event.Unsigned{RedactedBecause: &event.Event{ID: "$redaction"}}})
				applyPowerUpdate(t, updates)
			case "local redact":
				s.Redact(r.id, "$external")
				await("write")
			}
			stale()
			if got, ok := s.ConfirmedPin(r.id); ok || r.confirmedPin.ID != "" {
				t.Fatalf("stale worker restored the action: %+v", got)
			}
			if revoke == "limited sync" {
				if got := s.PinnedEvents(r.id); len(got) != 1 {
					t.Fatalf("gap discarded ordinary pin UI: %+v", got)
				}
				s.RefreshPins(r.id)
				await("state")
				applyPowerUpdate(t, updates)
				if len(s.PinnedEvents(r.id)) != 0 {
					t.Fatal("refresh after the gap did not learn the unpin")
				}
			}
		})
	}
}

func TestExternalRoomPinWritesKeepSubmissionOrder(t *testing.T) {
	firstRead, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	writes := make(chan []id.EventID, 2)
	secondRead := make(chan struct{}, 2)
	var mu sync.Mutex
	current := []id.EventID{"$before"}
	reads := 0
	s, r, _ := externalPinSource(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != externalPinsPath && req.URL.Path != externalPinsPath+"/" {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case http.MethodGet:
			mu.Lock()
			read, prior := reads, current
			reads++
			mu.Unlock()
			if read == 0 {
				close(firstRead)
				<-release
			} else {
				secondRead <- struct{}{}
			}
			_ = json.NewEncoder(w).Encode(event.PinnedEventsEventContent{Pinned: prior})
		case http.MethodPut:
			var next event.PinnedEventsEventContent
			if err := json.NewDecoder(req.Body).Decode(&next); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			current = next.Pinned
			mu.Unlock()
			_, _ = w.Write([]byte(`{"event_id":"$ok"}`))
			writes <- next.Pinned
		default:
			http.NotFound(w, req)
		}
	})
	s.Pin(r.id, "$first", true)
	select {
	case <-firstRead:
	case <-time.After(2 * time.Second):
		t.Fatal("first pin did not read state")
	}
	s.Pin(r.id, "$second", true)
	select {
	case <-secondRead:
		t.Fatal("second mutation read stale state before the first write")
	case <-time.After(100 * time.Millisecond):
	}
	releaseOnce.Do(func() { close(release) })
	for _, want := range [][]id.EventID{{"$before", "$first"}, {"$before", "$first", "$second"}} {
		select {
		case got := <-writes:
			if !slices.Equal(got, want) {
				t.Fatalf("wrote %v, want %v", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("pin state was not written")
		}
	}
}

func TestExternalRoomPostingRestrictionAppliesToModerators(t *testing.T) {
	s, _ := testSynced()
	s.setPower("!a", levels(50, map[id.UserID]int{id.UserID(s.me.ID): 100}, nil))
	if r, _ := s.Room("!a"); !r.PostingRestricted || r.ReadOnly {
		t.Fatalf("moderator should be able to post while ordinary members cannot: %+v", r)
	}
	pl := levels(50, nil, nil)
	pl.UsersDefault = 50
	s.setPower("!a", pl)
	if r, _ := s.Room("!a"); r.PostingRestricted || r.ReadOnly {
		t.Fatalf("default member level can post: %+v", r)
	}
}

func TestExternalRoomPostingRestrictionFollowsEncryption(t *testing.T) {
	for _, encryptedFirst := range []bool{false, true} {
		for _, moderator := range []bool{false, true} {
			s, _ := testSynced()
			var users map[id.UserID]int
			if moderator {
				users = map[id.UserID]int{id.UserID(s.me.ID): 100}
			}
			empty := ""
			encrypt := func() {
				s.onEncryption(context.Background(), &event.Event{RoomID: "!a", StateKey: &empty})
			}
			if encryptedFirst {
				encrypt()
			}
			s.setPower("!a", levels(0, users, map[string]int{"m.room.encrypted": 50}))
			if !encryptedFirst {
				if got, _ := s.Room("!a"); got.PostingRestricted || got.ReadOnly {
					t.Fatalf("unencrypted room is open to everyone: %+v", got)
				}
				encrypt()
			}
			if got, _ := s.Room("!a"); got.PostingRestricted || got.ReadOnly == moderator {
				t.Errorf("encrypted-only restriction, encryptedFirst=%v moderator=%v: %+v", encryptedFirst, moderator, got)
			}
			s.setPower("!a", levels(0, users, map[string]int{"m.room.message": 50}))
			if got, _ := s.Room("!a"); got.PostingRestricted || got.ReadOnly {
				t.Errorf("the actual encrypted event type is open to everyone: %+v", got)
			}
			s.setPower("!a", levels(50, users, nil))
			if got, _ := s.Room("!a"); !got.PostingRestricted || got.ReadOnly == moderator {
				t.Errorf("both message types restricted, encryptedFirst=%v moderator=%v: %+v", encryptedFirst, moderator, got)
			}
		}
	}
}

func TestExternalRoomIgnoresNonCanonicalState(t *testing.T) {
	nonempty := "not-empty"
	for _, key := range []*string{nil, &nonempty} {
		s, _ := testSynced()
		r := s.roomOf("!a")
		s.onPinned(context.Background(), &event.Event{RoomID: "!a", StateKey: key,
			Content: event.Content{Parsed: &event.PinnedEventsEventContent{Pinned: []id.EventID{"$external"}}}})
		s.onPowerLevels(context.Background(), &event.Event{RoomID: "!a", StateKey: key,
			Content: event.Content{Parsed: levels(50, nil, nil)}})
		if got, _ := s.Room("!a"); len(s.Pinned("!a")) != 0 || got.PostingRestricted || r.pinsAsked || r.powerAsked {
			t.Fatalf("noncanonical state was accepted: %+v, pinsAsked=%v powerAsked=%v", got, r.pinsAsked, r.powerAsked)
		}
	}
}

func TestExternalRoomOldPinLookupDoesNotUndoSyncUnpin(t *testing.T) {
	requested := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.Contains(r.URL.Path, "/state/m.room.pinned_events") {
			http.NotFound(w, r)
			return
		}
		select {
		case <-requested:
			_, _ = w.Write([]byte(`{"pinned":[]}`))
		default:
			close(requested)
			<-release
			_, _ = w.Write([]byte(`{"pinned":["$external"]}`))
		}
	}))
	defer srv.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	s, _ := testSynced()
	s.cli, _ = mautrix.NewClient(srv.URL, "@me:example.org", "mock")
	ui := make(chan func(), 8)
	s.SetUpdate(func(fn func()) { ui <- fn })
	r := s.roomOf("!a")
	r.pinned = []string{"$external"}
	r.pinEvents = map[string]model.Event{"$external": {ID: "$external", Room: r.id, Body: "Jitsi: https://meet.example.org/old"}}
	s.RefreshPins(r.id)
	select {
	case <-requested:
	case <-time.After(2 * time.Second):
		t.Fatal("state lookup did not start")
	}
	empty := ""
	s.onPinned(context.Background(), &event.Event{
		RoomID: id.RoomID(r.id), StateKey: &empty, Content: event.Content{Parsed: &event.PinnedEventsEventContent{}},
	})
	(<-ui)()
	close(release)
	// The empty sync list has no missing messages. The next update can only
	// be the older lookup, which must actually finish before the test passes.
	select {
	case fn := <-ui:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("state lookup did not complete")
	}
	if len(s.PinnedEvents(r.id)) != 0 {
		t.Fatal("an older pin lookup restored a link the sync unpinned")
	}
}
