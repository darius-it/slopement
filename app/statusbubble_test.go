package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
	"slopement/picker"
)

func TestRailStatusFooter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	a.nav = kit.NavRail
	tt := ui.NewTesterWith(a.View, 1300, 900, ui.TesterOptions{Dark: true})
	openEditor := func() {
		t.Helper()
		clickRail(t, tt, "Account menu")
		if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok || !tt.Focused("Status") || a.statusDraft.Open {
			t.Fatal("account footer did not focus the inline status editor")
		}
	}
	openEditor()
	tt.Type("Out for lunch")
	settle(tt)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := m.Me().Status; got.Text != "Out for lunch" || !got.Until.IsZero() || a.statusDraft.Open || !tt.HasText("Out for lunch") {
		t.Fatalf("the footer did not reflect the saved status: %+v", got)
	}
	openEditor()
	if err := tt.Click("Clear status"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := m.Me().Status; got != (model.Status{}) || a.statusDraft.Open || !tt.HasText("Set a status") || tt.HasText("Out for lunch") {
		t.Fatalf("the footer did not reflect the cleared status: %+v", got)
	}
	if _, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !open || !tt.Focused("Status") {
		t.Fatal("clearing status should leave the Rail popup open and focused")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)

	m.SetStatus(model.Status{Text: "Heads down until five", Until: time.Now().Add(time.Hour)})
	settle(tt)
	if !tt.HasText("Heads down until five") {
		t.Fatal("the footer didn't show a text-only status")
	}
	snap(t, "app-rail-status-chats", tt)
	openEditor()
	tt.Type("!")
	before := m.Me().Status
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if m.Me().Status != before || !tt.Focused("Account menu") {
		t.Fatal("Escape should discard the status draft and restore focus")
	}

	a.community = "!design"
	tt.SetSize(800, 300)
	settle(tt)
	if !tt.HasText("Heads down until five") || !tt.HasText("Design Collective") {
		t.Fatal("the short community layout lost either the footer or the list")
	}
	footer, ok := tt.AccessByRole(ui.RoleButton, "Account menu")
	if !ok || !footer.Focusable || footer.Bounds.Y+footer.Bounds.H > 300-kit.S4 || footer.Bounds.H > 48 {
		t.Fatalf("the footer must stay inside the short window: %+v", footer)
	}
	snap(t, "app-rail-status-community-short", tt)
	beforeRoom, ok := tt.Find("weekly-sync")
	if !ok || beforeRoom.H >= 16 {
		t.Fatalf("the scroll fixture needs a clipped room: %+v", beforeRoom)
	}
	tt.Scroll(160, 200, 0, 320)
	settle(tt)
	room, ok := tt.Find("weekly-sync")
	if !ok || room.Y+room.H > footer.Bounds.Y || room.Y >= beforeRoom.Y || room.H <= beforeRoom.H {
		t.Fatalf("the list didn't scroll the lower room above the footer: %v to %v", beforeRoom, room)
	}
	after, _ := tt.AccessByRole(ui.RoleButton, footer.Name)
	if after.Bounds != footer.Bounds {
		t.Fatalf("scrolling the rooms moved the footer: %v to %v", footer.Bounds, after.Bounds)
	}

	m.SetStatus(model.Status{Text: "Expired status", Until: time.Now().Add(-time.Hour)})
	settle(tt)
	if !tt.HasText("Set a status") || tt.HasText("Expired status") {
		t.Fatal("the expired status did not return to the empty footer")
	}
	m.SetStatus(model.Status{})
	a.sidebar = false
	tt.SetSize(800, 540)
	settle(tt)
	if tt.HasText("Set a status") {
		t.Fatal("the footer should not cover the room when the sidebar is hidden")
	}
	if err := tt.Click("Account menu"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Set status…"); err != nil {
		t.Fatal(err)
	}
	if !a.statusDraft.Open || a.statusDraft.Text != "" {
		t.Fatal("the account menu didn't open an empty editor with the sidebar hidden")
	}
	clickRail(t, tt, "Clear status")
	if a.statusDraft.Open {
		t.Fatal("the standalone editor should still close after Clear status")
	}
}

func TestRailStatusFooterKeepsTextBesideLongEmojiPrefix(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	st := model.Status{Emoji: strings.Repeat("🎧", 32), Text: "Reading now", Until: time.Now().Add(time.Hour)}
	m.SetStatus(st)
	a := New(m, picker.New(nil))
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 540)
	settle(tt)
	footer, ok := tt.AccessByRole(ui.RoleButton, "Account menu")
	if !ok || !strings.Contains(footer.Description, st.Emoji+" "+st.Text+" · Until ") {
		t.Fatalf("the accessible description should include the original status and expiry: %q", footer.Description)
	}
	text, ok := tt.Find(st.Text)
	if !ok || text.W < 96 || text.X+text.W > footer.Bounds.X+footer.Bounds.W {
		t.Fatalf("the emoji squeezed the status text out of the footer: text %+v, footer %+v", text, footer.Bounds)
	}
	if _, ok := tt.Find(st.Emoji); ok {
		t.Fatal("the full emoji run still spills from the Rail account avatar")
	}
	snap(t, "app-rail-status-long-emoji", tt)
	tt.Move(text.X+text.W/2, text.Y+text.H/2)
	settle(tt)
	if !tt.HasText(footer.Description) {
		t.Fatal("hovering the status did not reveal its full text and expiry")
	}
	if err := tt.Click(footer.Name); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	clickRail(t, tt, "Save")
	if got := m.Me().Status; got != st {
		t.Fatalf("the editor should save the original status, not its abbreviated display: %+v", got)
	}
}
