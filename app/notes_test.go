package app

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"

	"slopement/kit"
	"slopement/matrix"
	"slopement/model"
	"slopement/model/mock"
	"slopement/picker"
)

// A nickname replaces the display name wherever the person is named — the chat
// list, the chat, People — and goes with "Remove"; the note shows in their
// card. Both are kept by the source.
func TestPrivateNicknameAndNote(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	a.nav = kit.NavRail
	a.open("!dm-alex")
	tt := ui.NewTesterWith(a.View, 1300, 900, ui.TesterOptions{Dark: true})
	settle(tt)
	if !tt.HasText("Alex Rivera") {
		t.Fatal("the display name is not shown to begin with")
	}

	m.EditPersonNote("@alex:example.com", model.PersonNoteEdit{Nick: "Lex", Note: "met at the conference", SetNick: true, SetNote: true})
	settle(tt)
	if !tt.HasText("Lex") {
		t.Fatal("the nickname is not shown")
	}
	if tt.HasText("Alex Rivera") {
		t.Fatal("the display name still shows beside a nickname")
	}
	spec := a.profile("@alex:example.com")
	if spec.Nickname != "Lex" || spec.Note != "met at the conference" || spec.Name != "Alex Rivera" || !spec.Noteable {
		t.Fatalf("the card: %+v", spec)
	}

	// A nickname wins over "show usernames" too.
	a.prefs.usernames = true
	settle(tt)
	if !tt.HasText("Lex") || tt.HasText("alex") && !tt.HasText("Lex") {
		t.Fatal("the nickname lost to the username setting")
	}
	a.prefs.usernames = false

	// Removed: the display name is back.
	m.EditPersonNote("@alex:example.com", model.PersonNoteEdit{SetNick: true, SetNote: true})
	settle(tt)
	if !tt.HasText("Alex Rivera") || tt.HasText("Lex") {
		t.Fatal("removing the nickname did not bring the name back")
	}
}

func TestTimelineProfileShowsAndEditsPrivateNote(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	const person = "@alex:example.com"
	m.EditPersonNote(person, model.PersonNoteEdit{Note: "Private note fixture", SetNote: true})
	a := New(m, nil)
	a.open("!dm-alex")
	for i, ev := range m.Timeline("!dm-alex") {
		if i > 0 && ev.Sender == person && m.Timeline("!dm-alex")[i-1].Sender != person {
			a.profileMsg = ev.ID
			break
		}
	}
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	if !tt.HasText("Your note") || !tt.HasText("Private note fixture") {
		t.Fatal("saved note is missing from timeline profile")
	}
	if err := tt.Click("Edit nickname and note"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.profileMsg != "" || !a.noteEd.Sheet.Open || a.noteEd.ID != person || a.noteEd.Note != "Private note fixture" {
		t.Fatal("timeline profile did not hand off to the populated note editor")
	}
	snap(t, "nickname-and-note-desktop", tt)
	tt.Key(0, ui.KeyEscape)
	if a.noteEd.Sheet.Open {
		t.Fatal("Escape did not close the note editor")
	}
	if _, ok := tt.AccessByRole(ui.RoleHeading, "Nickname and note"); ok {
		t.Fatal("closed editor was still accessible during its exit")
	}
	settle(tt)
	if tt.HasText("Nickname and note") || m.PersonNotes()[person].Note != "Private note fixture" {
		t.Fatal("the editor remained visible or Escape changed the saved note")
	}
}

// The editor saves both, and the card button opens it.
func TestNoteEditorSaves(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	a.nav = kit.NavRail
	tt := ui.NewTesterWith(a.View, 1300, 900, ui.TesterOptions{Dark: true})
	settle(tt)
	a.openNoteEditor("@mira:matrix.org")
	settle(tt)
	if !tt.HasText("Nickname and note") {
		t.Fatal("the editor did not open")
	}
	a.noteEd.Nick, a.noteEd.Note = "  Mimi ", " likes tea "
	settle(tt)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	n := m.PersonNotes()["@mira:matrix.org"]
	if n.Nick != "Mimi" || n.Note != "likes tea" {
		t.Fatalf("saved %+v", n)
	}
	if a.noteEd.Sheet.Open {
		t.Fatal("the editor stayed open")
	}
}

func TestNoteEditorPreservesOtherDeviceField(t *testing.T) {
	for _, tc := range []struct {
		name, field, typed, saved string
	}{
		{"edit nickname", "Nickname", "  Changed on this device  ", "Changed on this device"},
		{"edit note", "Note", "  Changed on this device  ", "Changed on this device"},
		{"clear nickname", "Nickname", "", ""},
		{"remove both", "", "", ""},
		{"denied save", "Note", "unsaved fixture", ""},
		{"unconfirmed save", "Note", "saved without a reply", "saved without a reply"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer matrix.Isolate(t.TempDir())()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			const self, person, other = "@me:example.org", "@alex:example.org", "@other:example.org"
			const dataType = "com.slopement.person_notes"
			type wireNote struct {
				Nick string `json:"nick,omitempty"`
				Note string `json:"note,omitempty"`
			}
			initial := wireNote{Nick: "Original nickname", Note: "Original note"}
			stored := map[string]wireNote{person: initial}
			var mu sync.Mutex
			puts := make(chan map[string]wireNote, 4)
			denied := tc.name == "denied save"
			unconfirmed := tc.name == "unconfirmed save"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				mu.Lock()
				defer mu.Unlock()
				switch r.Method + " " + r.URL.Path {
				case "POST /_matrix/client/v3/keys/query":
					_, _ = w.Write([]byte(`{"device_keys":{}}`))
				case "POST /_matrix/client/v3/keys/upload":
					_, _ = w.Write([]byte(`{"one_time_key_counts":{"signed_curve25519":50}}`))
				case "GET /_matrix/client/v3/user/" + self + "/account_data/" + dataType:
					_ = json.NewEncoder(w).Encode(stored)
				case "PUT /_matrix/client/v3/user/" + self + "/account_data/" + dataType:
					if denied && r.Header.Get("Authorization") == "Bearer local-device" {
						mautrix.MForbidden.WithMessage("private error text from the server").Write(w)
						return
					}
					var data map[string]wireNote
					if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					stored = data
					if unconfirmed && r.Header.Get("Authorization") == "Bearer local-device" {
						w.WriteHeader(http.StatusBadGateway)
						_, _ = w.Write([]byte(`{"errcode":"M_UNKNOWN","error":"private error text from the server"}`))
						puts <- data
						return
					}
					_, _ = w.Write([]byte(`{}`))
					if r.Header.Get("Authorization") == "Bearer local-device" {
						puts <- data
					}
				case "GET /_matrix/client/v3/sync":
					resp := map[string]any{"next_batch": "later"}
					since := r.URL.Query().Get("since")
					if since == "" {
						resp["next_batch"] = "initial"
					}
					if since != "later" {
						resp["account_data"] = map[string]any{"events": []any{map[string]any{"type": dataType, "content": stored}}}
					}
					_ = json.NewEncoder(w).Encode(resp)
				default:
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"errcode":"M_NOT_FOUND"}`))
				}
			}))
			defer srv.Close()
			newClient := func(device string) *mautrix.Client {
				t.Helper()
				cli, err := mautrix.NewClient(srv.URL, self, device+"-device")
				if err != nil {
					t.Fatal(err)
				}
				return cli
			}
			local := newClient("local")
			local.DeviceID = "LOCAL"
			acc, err := matrix.Open(ctx, local.UserID, local.DeviceID)
			if err != nil {
				t.Fatal(err)
			}
			defer acc.Close()
			src, err := matrix.NewSynced(ctx, acc, local)
			if err != nil {
				t.Fatal(err)
			}
			posted := make(chan func(), 32)
			src.SetUpdate(func(fn func()) { posted <- fn })
			var since string
			syncOnce := func() {
				t.Helper()
				resp, err := local.SyncRequest(ctx, 0, since, "", false, event.PresenceOnline)
				if err != nil {
					t.Fatal(err)
				}
				if err := local.Syncer.ProcessResponse(ctx, resp, since); err != nil {
					t.Fatal(err)
				}
				since = resp.NextBatch
			}
			syncOnce()
			old := model.PersonNote{Nick: initial.Nick, Note: initial.Note}
			for src.PersonNotes()[person] != old {
				select {
				case fn := <-posted:
					fn()
				case <-ctx.Done():
					t.Fatal("initial private details never reached the source")
				}
			}

			a := New(src, nil)
			a.openNoteEditor(person)
			tt := ui.NewTester(a.View, 1200, 800)
			settle(tt)
			if tc.name == "edit note" {
				snap(t, "nickname-and-note-loopback", tt)
			}
			remote := initial
			if tc.field == "Nickname" {
				remote.Note = "New note from other device"
			} else {
				remote.Nick = "New nickname from other device"
			}
			second := newClient("other")
			second.DeviceID = "OTHER"
			remoteData := map[string]wireNote{person: remote, other: {Note: "A different person's note"}}
			if err := second.SetAccountData(ctx, dataType, remoteData); err != nil {
				t.Fatal(err)
			}
			syncOnce() // hold this batch's UI callbacks until after Save
			if got := src.PersonNotes()[person]; got != old {
				t.Fatalf("test requires stale UI, got %+v", got)
			}
			action := "Remove"
			if tc.field != "" {
				edited, ok := tt.AccessByRole(ui.RoleTextField, tc.field)
				if !ok {
					t.Fatalf("missing %s editor", tc.field)
				}
				r := edited.Bounds
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				tt.Key(ui.Cmd, ui.KeyA)
				if tc.typed == "" {
					tt.Key(0, ui.KeyBackspace)
				} else {
					tt.Type(tc.typed)
				}
				settle(tt)
				action = "Save"
			}
			if err := tt.Click(action); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.noteEd.Sheet.Open {
				t.Fatalf("%s did not close the editor", action)
			}
			if denied {
				for src.PersonNotes()[person].Note != remote.Note {
					select {
					case fn := <-posted:
						fn()
					case <-ctx.Done():
						t.Fatal("denied edit did not reconcile")
					}
				}
				settle(tt)
				verifyNoteSaveToast(t, tt, "Couldn't save the nickname or note.", "nickname-and-note-save-denied")
				observer := newClient("observer")
				var got map[string]wireNote
				if err := observer.GetAccountData(ctx, dataType, &got); err != nil || !maps.Equal(got, remoteData) {
					t.Fatalf("denied save changed the server: %v, %v", got, err)
				}
				return
			}
			want := maps.Clone(remoteData)
			switch tc.field {
			case "Nickname":
				remote.Nick = tc.saved
				want[person] = remote
			case "Note":
				remote.Note = tc.saved
				want[person] = remote
			default:
				delete(want, person)
			}
			select {
			case got := <-puts:
				if !maps.Equal(got, want) {
					t.Fatalf("%s wrote the wrong account data: got %v, want %v", action, got, want)
				}
			case <-ctx.Done():
				t.Fatalf("%s did not reach the server", action)
			}
			var readback map[string]wireNote
			if err := second.GetAccountData(ctx, dataType, &readback); err != nil || !maps.Equal(readback, want) {
				t.Fatalf("other device read back %v (%v), want %v", readback, err, want)
			}
			wantNotes := make(map[string]model.PersonNote, len(want))
			for id, n := range want {
				wantNotes[id] = model.PersonNote{Nick: n.Nick, Note: n.Note}
			}
			for !maps.Equal(src.PersonNotes(), wantNotes) {
				select {
				case fn := <-posted:
					fn()
				case <-ctx.Done():
					t.Fatalf("source showed %v after saving, want %v", src.PersonNotes(), wantNotes)
				}
			}
			if unconfirmed {
				settle(tt)
				verifyNoteSaveToast(t, tt, "Couldn't confirm whether the nickname or note was saved.", "nickname-and-note-save-unconfirmed")
			}
		})
	}
}

func verifyNoteSaveToast(t *testing.T, tt *ui.Tester, text, snapshot string) {
	t.Helper()
	// Let the newly mounted toast finish its entry before checking its bounds.
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	r, ok := tt.Find(text)
	view := tt.Image().Bounds()
	if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(view.Dx()) || r.Y+r.H > float32(view.Dy()) {
		t.Fatalf("save notice %q not in view: bounds %v, viewport %v", text, r, view)
	}
	if tt.HasText("private error text from the server") {
		t.Fatal("save notice exposed the server error")
	}
	snap(t, snapshot, tt)
}
