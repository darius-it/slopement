package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

type railProfileSource struct {
	model.Source
	name, picture   string
	picked          model.File
	saves, removals int
}

func (s *railProfileSource) Me() model.Person {
	p := s.Source.Me()
	if s.name != "" {
		p.Name = s.name
	}
	p.Avatar = s.picture
	return p
}

func (s *railProfileSource) SetDisplayName(name string, done func(string)) {
	s.name = name
	s.saves++
	done("")
}

func (s *railProfileSource) SetAvatar(f model.File, done func(string)) {
	s.picked = f
	s.picture = "mxc://example.invalid/picture"
	done("")
}

func (s *railProfileSource) RemoveAvatar(done func(string)) {
	s.picture = ""
	s.removals++
	done("")
}

func clickRail(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

func TestRailPopupEditsNameInPlace(t *testing.T) {
	src := &railProfileSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav, a.settings = kit.NavRail, "Appearance"
	room := a.room
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Unsaved status")
	clickRail(t, tt, "Change display name")
	if !tt.Focused("Display name") {
		t.Fatal("clicking the name should focus its inline input")
	}
	snap(t, "rail-inline-profile-name-edit", tt)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("  Robin Quinn  ")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if src.name != "Robin Quinn" || src.saves != 1 {
		t.Fatalf("unexpected display name changes: %q (%d)", src.name, src.saves)
	}
	if a.room != room || a.view != viewRoom || a.settings != "Appearance" || a.statusDraft.Open || a.profileSheet.Open {
		t.Fatal("editing the name opened another surface or navigated away")
	}
	clickRail(t, tt, "Save")
	if src.Me().Status.Text != "Unsaved status" {
		t.Fatal("the inline name editor lost the status draft")
	}
}

func TestRailPopupEditsAvatarInPlace(t *testing.T) {
	src := &railProfileSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavRail
	var dialogTitle string
	var choose func(string)
	path := filepath.Join(t.TempDir(), "profile.png")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	a.pickFileFn = func(title, _ string, done func(string)) {
		dialogTitle, choose = title, done
	}
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Change picture")
	if dialogTitle != "Choose a profile picture" || choose == nil || src.picked.Name != "" {
		t.Fatalf("the avatar did not open the picture picker: %q", dialogTitle)
	}
	choose(path)
	settle(tt)
	if src.picked.Name != "profile.png" || string(src.picked.Data) != "fixture" || a.profileSheet.Open || a.view != viewRoom {
		t.Fatalf("the picker did not set the picture in place: %+v", src.picked)
	}
	clickRail(t, tt, "Remove picture")
	if src.picture != "" || src.removals != 1 {
		t.Fatal("the remove control did not remove the picture")
	}
}

func TestRailPopupWithoutProfileCapability(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleButton && (el.Name == "Change display name" || el.Name == "Change picture" || el.Name == "Remove picture") {
			t.Fatalf("unsupported profile control: %q", el.Name)
		}
	}
	if !tt.Focused("Status") {
		t.Fatal("the status field must still work without model.Profile")
	}
}

func TestRailPopupRestoresViewProfileAction(t *testing.T) {
	for _, editable := range []bool{false, true} {
		src := model.Source(mock.New(time.Now()))
		if editable {
			src = &railProfileSource{Source: src}
		}
		a := New(src, nil)
		a.nav = kit.NavRail
		room := a.room
		tt := ui.NewTester(a.View, 800, 300)
		settle(tt)
		clickRail(t, tt, "Account menu")
		if !tt.Focused("Status") {
			t.Fatal("View profile displaced status autofocus")
		}
		clickRail(t, tt, "View profile")
		if _, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); open || !a.profileSheet.Open || a.profileOpen != src.Me().ID || a.view != viewRoom || a.room != room {
			t.Fatal("View profile did not replace the popup with the existing own profile card")
		}
	}
}

// Model Matrix's optimistic rename and hold its completion on the UI test
// thread. An older failure would otherwise roll a newer rename back.
type delayedRailProfileSource struct {
	railProfileSource
	complete func(string)
}

func (s *delayedRailProfileSource) SetDisplayName(name string, done func(string)) {
	prev := s.name
	s.name = name
	s.saves++
	s.complete = func(err string) {
		if err != "" {
			s.name = prev
		}
		s.complete = nil
		done(err)
	}
}

func TestRailProfileNameSaveSurvivesDismissAndSharesSettingsGuard(t *testing.T) {
	for _, start := range []string{"Rail", "Settings"} {
		t.Run(start, func(t *testing.T) {
			src := &delayedRailProfileSource{railProfileSource: railProfileSource{Source: mock.New(time.Now()), name: "Robin Original"}}
			a := New(src, nil)
			a.nav = kit.NavRail
			tt := ui.NewTester(a.View, 1100, 700)
			settle(tt)
			openRail := func() {
				clickRail(t, tt, "Account menu")
				clickRail(t, tt, "Change display name")
			}
			submit := func(name string) {
				t.Helper()
				field, ok := tt.AccessByRole(ui.RoleTextField, "Display name")
				if !ok {
					t.Fatal("missing Display name input")
				}
				tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(name)
				tt.Key(0, ui.KeyEnter)
				settle(tt)
			}
			if start == "Rail" {
				openRail()
			} else {
				clickRail(t, tt, "Settings")
			}
			submit("Optimistic name")
			if src.saves != 1 || src.Me().Name != "Optimistic name" || src.complete == nil {
				t.Fatalf("first write should be visible and in flight: saves=%d name=%q focused=%v", src.saves, src.Me().Name, tt.Focused("Display name"))
			}
			fail := src.complete
			if start == "Rail" {
				tt.Key(0, ui.KeyEscape)
				settle(tt)
			} else {
				clickRail(t, tt, "Settings")
			}
			openRail()
			submit("Second Rail name")
			if src.saves != 1 {
				t.Fatal("reopened Rail editor started a concurrent name write")
			}
			clickRail(t, tt, "Settings")
			submit("Second Settings name")
			if src.saves != 1 {
				t.Fatal("Settings started a concurrent name write")
			}
			fail("Could not change your name")
			settle(tt)
			if src.Me().Name != "Robin Original" {
				t.Fatal("the failed write did not roll back the optimistic name")
			}
			clickRail(t, tt, "Save name")
			if src.saves != 2 || src.Me().Name != "Second Settings name" || src.complete == nil {
				t.Fatal("the failed write did not release the guard for retry")
			}
			src.complete("")
			settle(tt)
			clickRail(t, tt, "Settings")
			openRail()
			if src.Me().Name != "Second Settings name" || src.saves != 2 {
				t.Fatal("the successful write was lost or repeated")
			}
		})
	}
}

func TestRailPopupSavesEmojiOnlyStatus(t *testing.T) {
	src := mock.New(time.Now())
	src.SetStatus(model.Status{Emoji: "🎧"})
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Status expiry")
	snap(t, "rail-inline-profile-expiry-short", tt)
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if err := tt.Click("Status"); err != nil || !tt.Focused("Status") {
		t.Fatalf("status did not take focus: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if got := src.Me().Status; got.Emoji != "🎧" || got.Text != "" || got.Until.IsZero() {
		t.Fatalf("the emoji-only custom status was not saved: %+v", got)
	}
}

func TestRailPopupKeepsExistingStatusExpiry(t *testing.T) {
	src := mock.New(time.Now())
	until := time.Now().Add(50 * time.Minute).Truncate(time.Second)
	src.SetStatus(model.Status{Text: "Working", Emoji: "🎧", Until: until})
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	if !tt.Focused("Status") {
		t.Fatal("the existing status is not focused")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Still working")
	clickRail(t, tt, "Save")
	if got := src.Me().Status; got.Text != "Still working" || got.Emoji != "🎧" || !got.Until.Equal(until) {
		t.Fatalf("editing status text changed its emoji or expiry: %+v, expected expiry %v", got, until)
	}
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Status expiry")
	clickRail(t, tt, "30 minutes")
	before := time.Now().Add(30 * time.Minute)
	clickRail(t, tt, "Save")
	if got := src.Me().Status.Until; got.Before(before) || got.After(time.Now().Add(30*time.Minute)) {
		t.Fatalf("did not save the new duration: %v", got)
	}
}

func TestRailPopupStatusEmojiDoesNotDismissEditor(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Listening")
	clickRail(t, tt, "Status emoji")
	if !tt.Focused("Find the perfect emoji") {
		t.Fatal("the emoji picker did not open")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok || !tt.Focused("Status emoji") {
		t.Fatalf("Escape should dismiss only the emoji picker and return to its button: popup=%v emoji button=%v status=%v anchor=%v search=%v", ok, tt.Focused("Status emoji"), tt.Focused("Status"), tt.Focused("Account menu"), tt.Focused("Find the perfect emoji"))
	}
	clickRail(t, tt, "Status emoji")
	tt.Type("headphone")
	settle(tt)
	clickRail(t, tt, "🎧")
	clickRail(t, tt, "Save")
	if got := src.Me().Status; got.Text != "Listening" || got.Emoji != "🎧" {
		t.Fatalf("emoji selection lost the status or the selection: %+v", got)
	}
}
func TestRailPopupShortWindowDoesNotCoverFooterOrDimChat(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	before := tt.Image().RGBAAt(775, 140)
	clickRail(t, tt, "Account menu")
	if after := tt.Image().RGBAAt(775, 140); before != after {
		t.Fatalf("the popup dimmed the chat: %v → %v", before, after)
	}
	panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
	save, _ := tt.AccessByRole(ui.RoleButton, "Save")
	if save.Bounds.H < 28 || save.Bounds.Y+save.Bounds.H > panel.Bounds.Y+panel.Bounds.H {
		t.Fatalf("the short editor clipped Save: panel=%+v save=%+v", panel.Bounds, save.Bounds)
	}
	tt.Type("Discard me")
	// A press elsewhere should dismiss the popup without a blocking backdrop.
	clickRail(t, tt, "Settings")
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); ok || a.view != viewSettings || src.Me().Status.Text != "" {
		t.Fatal("the outside click did not dismiss without saving and open Settings")
	}
	clickRail(t, tt, "Settings")
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); ok {
		t.Fatal("returning to the sidebar reopened the popup")
	}
}
