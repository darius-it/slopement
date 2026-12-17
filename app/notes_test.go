package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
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

	m.SetPersonNote("@alex:example.com", model.PersonNote{Nick: "Lex", Note: "met at the conference"})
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
	m.SetPersonNote("@alex:example.com", model.PersonNote{})
	settle(tt)
	if !tt.HasText("Alex Rivera") || tt.HasText("Lex") {
		t.Fatal("removing the nickname did not bring the name back")
	}
}

func TestProfileClearsNicknameWithoutRemovingNote(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	const id = "@alex:example.com"
	m.SetPersonNote(id, model.PersonNote{Nick: "Lex", Note: "Likes green tea"})
	a := New(m, nil)
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	clickProfileHeader(t, tt, "Lex", 352)
	settle(tt)
	snap(t, "profile-personal-details", tt)
	if err := tt.Click("Edit nickname"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("Nickname and note") || !tt.HasText("Name colour") || !tt.HasText("Likes green tea") {
		t.Fatal("editing a nickname should keep the same profile visible, including the saved note")
	}
	snap(t, "edit-personal-details", tt)
	if err := tt.Click("Clear nickname"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := m.PersonNotes()[id]; got.Nick != "Lex" {
		t.Fatalf("clearing a draft changed the saved nickname: %+v", got)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := m.PersonNotes()[id]; got != (model.PersonNote{Note: "Likes green tea"}) {
		t.Fatalf("clearing the nickname changed the note: %+v", got)
	}
}

func TestProfileSheetEditsNoteInPlace(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	const id = "@alex:example.com"
	m.SetPersonNote(id, model.PersonNote{Nick: "Lex"})
	a := New(m, nil)
	a.profileOpen, a.profileSheet.Open = id, true
	tt := ui.NewTesterWith(a.View, 390, 665, ui.TesterOptions{Dark: true})
	settle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("Add note")
	if !tt.HasText("Name colour") || !a.profileSheet.Open {
		t.Fatal("editing should leave the profile sheet open")
	}
	tt.Type("  likes tea  ")
	settle(tt)
	snap(t, "compact-profile-edit-note", tt)
	click("Save")
	want := model.PersonNote{Nick: "Lex", Note: "likes tea"}
	if got := m.PersonNotes()[id]; got != want {
		t.Fatalf("saved %+v, want %+v", got, want)
	}
	click("Edit note")
	click("Clear note")
	click("Cancel")
	if got := m.PersonNotes()[id]; got != want || !tt.HasText("likes tea") {
		t.Fatalf("canceling changed the note: %+v", got)
	}
	if !a.profileSheet.Open {
		t.Fatal("canceling closed the profile sheet")
	}
}
