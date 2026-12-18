package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

// Keep the requested poll setting independent of observed account presence,
// as on a homeserver that still sees another device or the last active poll.
type railSyncPresenceSource struct {
	model.Source
	mode   model.SyncPresence
	writes int
}

func (s *railSyncPresenceSource) SyncPresence() model.SyncPresence { return s.mode }

func (s *railSyncPresenceSource) SetSyncPresence(mode model.SyncPresence) bool {
	s.mode = mode
	s.writes++
	return true
}

func TestRailSyncPresenceKeepsStatusDraftAndFocus(t *testing.T) {
	for _, theme := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		t.Run(theme.name, func(t *testing.T) {
			src := &railSyncPresenceSource{Source: mock.New(time.Now()), mode: model.SyncPresenceIdle}
			if src.Me().Presence == model.Away {
				t.Fatal("fixture must distinguish requested Unavailable from observed presence")
			}
			observed, status := src.Me().Presence, src.Me().Status
			a := New(src, nil)
			a.nav = kit.NavRail
			tt := ui.NewTesterWith(a.View, kit.CompactWidth, 300, ui.TesterOptions{Dark: theme.dark})
			settle(tt)
			clickRail(t, tt, "Account menu")
			if !tt.Focused("Status") {
				t.Fatal("opening the profile should focus Status")
			}
			tt.Type("Unsaved draft")
			if tt.HasText("Presence from this session") || tt.HasText("Passive doesn't advertise presence through sync") {
				t.Fatal("presence choices belong in a submenu, not in the profile popup")
			}
			row, ok := tt.AccessByRole(ui.RoleButton, "Presence")
			if !ok || row.Description != "Unavailable" {
				t.Fatalf("the Presence row should show the current mode: %+v", row)
			}
			clickRail(t, tt, "Presence")
			menu, ok := tt.AccessByRole(ui.RolePopup, "Presence from this session")
			if !ok {
				t.Fatal("clicking Presence should open its submenu")
			}
			panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
			if menu.Bounds.X < panel.Bounds.X+panel.Bounds.W {
				t.Fatalf("the submenu covers the profile controls: %v beside %v", menu.Bounds, panel.Bounds)
			}
			assertRailSyncPresenceChoice(t, tt, "Unavailable")
			if !tt.HasText("Passive doesn't advertise presence through sync") {
				t.Fatal("the submenu should say what Passive does")
			}
			for i, item := range []struct {
				label string
				mode  model.SyncPresence
			}{{"Active", model.SyncPresenceActive}, {"Unavailable", model.SyncPresenceIdle}, {"Passive", model.SyncPresencePassive}} {
				b, _ := tt.AccessByRole(ui.RoleToggleButton, item.label)
				r := b.Bounds
				if r.W <= 0 || r.H <= 0 {
					t.Fatalf("%s cannot be reached in the submenu: %v", item.label, r)
				}
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				settle(tt)
				if src.mode != item.mode || src.writes != i+1 {
					t.Fatalf("click %s: requested mode=%v, writes=%d", item.label, src.mode, src.writes)
				}
				assertRailSyncPresenceChoice(t, tt, item.label)
				if field, _ := tt.AccessByRole(ui.RoleTextField, "Status"); field.Value != "Unsaved draft" {
					t.Fatalf("%s disturbed the status editor: draft=%q", item.label, field.Value)
				}
				if me := src.Me(); me.Presence != observed || me.Status != status {
					t.Fatalf("%s changed observed presence or saved status", item.label)
				}
			}
			snap(t, "rail-presence-submenu-short-"+theme.name, tt)
		})
	}
}

func TestRailSyncPresenceKeyboard(t *testing.T) {
	src := &railSyncPresenceSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, kit.CompactWidth, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	for i := 0; i < 20 && !tt.Focused("Presence"); i++ {
		tt.Key(0, ui.KeyTab)
		settle(tt)
	}
	if !tt.Focused("Presence") {
		t.Fatal("Presence is not reachable by Tab")
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)
	assertRailSyncPresenceChoice(t, tt, "Active")
	for i := 0; i < 20 && !tt.Focused("Passive"); i++ {
		tt.Key(0, ui.KeyTab)
		settle(tt)
	}
	if !tt.Focused("Passive") {
		t.Fatal("Passive is not reachable by Tab")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	assertRailSyncPresenceChoice(t, tt, "Passive")
	if src.mode != model.SyncPresencePassive || src.writes != 1 {
		t.Fatal("Enter did not activate Passive")
	}
	tt.Key(0, ui.KeySpace)
	settle(tt)
	if src.writes != 1 {
		t.Fatal("activating the current mode should not request another sync change")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, open := tt.AccessByRole(ui.RolePopup, "Presence from this session"); open {
		t.Fatal("Escape should close the presence submenu")
	}
}

// Passing the pointer quickly from Presence to Name colour must leave one
// submenu open, not two stacked on each other.
func TestRailSideMenusNeverStack(t *testing.T) {
	src := &railSyncPresenceSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	centre := func(name string) (float32, float32) {
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("%s row is missing", name)
		}
		return b.Bounds.X + b.Bounds.W/2, b.Bounds.Y + b.Bounds.H/2
	}
	open := func() (n int) {
		for _, label := range []string{"Presence from this session", "Name colour"} {
			if _, ok := tt.AccessByRole(ui.RolePopup, label); ok {
				n++
			}
		}
		return n
	}
	for i := 0; i < 3; i++ {
		x, y := centre("Presence")
		tt.Move(x, y)
		settle(tt)
		x, y = centre("Name colour")
		tt.Move(x, y)
		settle(tt)
		if n := open(); n != 1 {
			t.Fatalf("pass %d: %d side menus open, want 1", i, n)
		}
	}
	if _, ok := tt.AccessByRole(ui.RolePopup, "Name colour"); !ok {
		t.Fatal("the menu under the pointer should be the open one")
	}
}

func TestRailSyncPresenceRequiresCapability(t *testing.T) {
	a := New(struct{ model.Source }{mock.New(time.Now())}, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	if _, ok := tt.AccessByRole(ui.RoleButton, "Presence"); ok || !tt.Focused("Status") {
		t.Fatal("a source without poll presence control should only open the existing editor")
	}
}

func assertRailSyncPresenceChoice(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	for _, label := range []string{"Active", "Unavailable", "Passive"} {
		count := 0
		for _, n := range tt.AccessAll() {
			if n.Role == ui.RoleToggleButton && n.Name == label {
				count++
				if n.Checked != (label == want) {
					t.Fatalf("%s checked=%v, want only %s checked", label, n.Checked, want)
				}
			}
		}
		if count != 1 {
			t.Fatalf("want one %s choice, got %d", label, count)
		}
	}
}
