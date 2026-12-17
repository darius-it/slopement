package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestRailAccountStripAndInboxPlacement(t *testing.T) {
	src := mock.New(time.Now())
	src.SetStatus(model.Status{Text: "Reading now", Until: time.Now().Add(time.Hour)})
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	button := func(name string) ui.AccessInfo {
		t.Helper()
		item, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || !item.Focusable {
			t.Fatalf("missing focusable %q", name)
		}
		return item
	}
	status := button("Edit your status: Reading now")
	avatar, ok := tt.Find("Account menu")
	if !ok {
		t.Fatal("missing account menu")
	}
	gear := button("Settings")
	if !slices.Contains(tt.Texts(), src.Me().Name) {
		t.Fatal("display name is missing from the account card")
	}
	if status.Bounds.H < 24 || status.Bounds.Y+status.Bounds.H > 294 {
		t.Fatalf("status needs a usable target and space below it: %+v", status.Bounds)
	}
	if avatar.X >= kit.RailWidth || !(avatar.X < status.Bounds.X && status.Bounds.X < gear.Bounds.X) ||
		avatar.Y < gear.Bounds.Y-1 || avatar.Y > gear.Bounds.Y+1 || status.Bounds.H > 36 || status.Bounds.Y+status.Bounds.H > 300 {
		t.Fatalf("account controls are not in one compact sidebar row: %v %v %v", avatar, status.Bounds, gear.Bounds)
	}
	inbox := func() ui.AccessInfo {
		t.Helper()
		var hits []ui.AccessInfo
		for _, el := range tt.AccessAll() {
			if el.Role == ui.RoleButton && strings.HasPrefix(el.Name, "Inbox, ") {
				hits = append(hits, el)
			}
		}
		if len(hits) != 1 {
			t.Fatalf("found %d Inbox buttons", len(hits))
		}
		return hits[0]
	}
	first := inbox()
	if first.Bounds.X < kit.RailWidth || first.Bounds.Y >= status.Bounds.Y {
		t.Fatalf("Inbox is not at the top of the list sidebar: %+v", first.Bounds)
	}
	a.community = "!design"
	settle(tt)
	second := inbox()
	if first.Bounds != second.Bounds {
		t.Fatalf("Inbox moved between Chats and community: %v to %v", first.Bounds, second.Bounds)
	}
	snap(t, "rail-compact-account-strip", tt)
	for i := 0; i < 45 && !tt.Focused(status.Name); i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !tt.Focused(status.Name) {
		t.Fatal("Tab navigation could not reach the status")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if !a.statusDraft.Open || a.statusDraft.Text != "Reading now" {
		t.Fatal("keyboard activation did not open the current status for editing")
	}
	a.statusDraft.Open = false
	settle(tt)
	if err := tt.Click(second.Name); err != nil || a.view != viewUnreadInbox {
		t.Fatalf("Inbox did not open: %v", err)
	}
	a.view = viewRoom
	settle(tt)
	if err := tt.Click("Settings"); err != nil || a.view != viewSettings {
		t.Fatalf("Settings did not open: %v", err)
	}
	settle(tt)
	if button("Settings").Bounds.X >= kit.RailWidth {
		t.Fatal("Settings did not fall back to the rail when the list was hidden")
	}
	if err := tt.Click("Settings"); err != nil || a.view != viewRoom {
		t.Fatalf("Settings did not close: %v", err)
	}
}

func TestClassicRailAccountSettingSurvivesRestart(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav, a.view, a.settings = kit.NavRail, viewSettings, "Appearance"
	tt := ui.NewTester(a.View, 1100, 1500)
	settle(tt)
	clickSwitch(t, tt, "Classic Rail account controls")
	if !a.prefs.classicRailAccount {
		t.Fatal("the appearance switch did not select classic controls")
	}
	state, err := json.Marshal(a.state())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ui.json")
	writeState(path, state)
	b := New(mock.New(time.Now()), nil)
	b.SetStatePath(path)
	view := ui.NewTester(b.View, 1100, 700)
	settle(view)
	for _, label := range []string{"Account menu", "Settings"} {
		r, ok := view.Find(label)
		if !ok || r.X+r.W > kit.RailWidth {
			t.Fatalf("%s is not back in the spaces rail: %+v", label, r)
		}
	}
	if slices.Contains(view.Texts(), "Set a status") {
		t.Fatal("the account card is still visible in classic mode")
	}
}
