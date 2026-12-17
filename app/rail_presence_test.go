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
			assertRailSyncPresenceChoice(t, tt, "Unavailable")
			panel, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
			if !ok {
				t.Fatal("profile popup is missing")
			}
			p := panel.Bounds
			tt.Scroll(p.X+p.W/2, p.Y+p.H/2, 0, 110)
			settle(tt)
			for i, item := range []struct {
				label string
				mode  model.SyncPresence
			}{{"Active", model.SyncPresenceActive}, {"Unavailable", model.SyncPresenceIdle}, {"Passive", model.SyncPresencePassive}} {
				b, _ := tt.AccessByRole(ui.RoleToggleButton, item.label)
				r := b.Bounds
				if r.W <= 0 || r.H <= 0 || r.X < p.X || r.Y < p.Y || r.X+r.W > p.X+p.W || r.Y+r.H > p.Y+p.H {
					t.Fatalf("%s cannot be reached in the short popup: %v within %v", item.label, r, p)
				}
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				settle(tt)
				if src.mode != item.mode || src.writes != i+1 {
					t.Fatalf("click %s: requested mode=%v, writes=%d", item.label, src.mode, src.writes)
				}
				assertRailSyncPresenceChoice(t, tt, item.label)
				if field, _ := tt.AccessByRole(ui.RoleTextField, "Status"); !tt.Focused("Status") || field.Value != "Unsaved draft" {
					t.Fatalf("%s disturbed the status editor: draft=%q", item.label, field.Value)
				}
				if me := src.Me(); me.Presence != observed || me.Status != status {
					t.Fatalf("%s changed observed presence or saved status", item.label)
				}
			}
			if tt.HasText("Passive doesn't advertise presence through sync") {
				t.Fatal("presence help should not be visible by default")
			}
			snap(t, "rail-sync-presence-short-"+theme.name, tt)
			h, ok := tt.AccessByRole(ui.RoleButton, "About presence")
			if !ok || !h.Focusable || h.Description == "" {
				t.Fatal("presence help is missing its accessible explanation")
			}
			r := h.Bounds
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			settle(tt)
			if !tt.HasText("Passive doesn't advertise presence through sync") || !tt.Focused("Status") {
				t.Fatal("hover should explain Passive without taking focus")
			}
			clickRail(t, tt, "About presence")
			if !tt.HasText("Passive doesn't advertise presence through sync") {
				t.Fatal("clicking About presence did not explain Passive")
			}
			help, open := tt.AccessByRole(ui.RolePopup, "Presence help")
			if !open {
				t.Fatal("click should open persistent presence help, not just leave the tooltip visible")
			}
			if help.Bounds.X < p.X+p.W {
				t.Fatalf("presence help covers the profile controls: %v beside %v", help.Bounds, p)
			}
			snap(t, "rail-sync-presence-help-short-"+theme.name, tt)
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			if _, open := tt.AccessByRole(ui.RolePopup, "Presence help"); open || !tt.HasText("Presence from this session") {
				t.Fatal("Escape should dismiss only presence help")
			}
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
	assertRailSyncPresenceChoice(t, tt, "Active")
	for i := 0; i < 20 && !tt.Focused("About presence"); i++ {
		tt.Key(0, ui.KeyTab)
		settle(tt)
	}
	if !tt.Focused("About presence") || !tt.HasText("Passive doesn't advertise presence through sync") {
		t.Fatal("keyboard focus should reveal the presence explanation")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if _, open := tt.AccessByRole(ui.RolePopup, "Presence help"); !open {
		t.Fatal("Enter should open presence help")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !tt.Focused("About presence") {
		t.Fatal("Escape should dismiss presence help without disturbing keyboard focus")
	}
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
	if !tt.Focused("Passive") || src.mode != model.SyncPresencePassive || src.writes != 1 {
		t.Fatal("Enter did not activate Passive and preserve keyboard focus")
	}
	tt.Key(0, ui.KeySpace)
	settle(tt)
	assertRailSyncPresenceChoice(t, tt, "Passive")
	if src.writes != 1 {
		t.Fatal("activating the current mode should not request another sync change")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	clickRail(t, tt, "Account menu")
	assertRailSyncPresenceChoice(t, tt, "Passive")
}

func TestRailSyncPresenceRequiresCapability(t *testing.T) {
	a := New(struct{ model.Source }{mock.New(time.Now())}, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	if tt.HasText("Presence from this session") || !tt.Focused("Status") {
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
