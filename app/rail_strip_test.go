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
	if err := tt.Click(second.Name); err != nil || !a.unreadPopup.open || a.view != viewRoom {
		t.Fatalf("Inbox did not open: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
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

func TestRailAccountNameOpensProfileSettings(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav, a.settings = kit.NavRail, "Appearance"
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	name := "Edit profile: " + src.Me().Name
	item, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok || !item.Focusable || item.Bounds.H < 24 {
		t.Fatalf("display name needs a keyboard-reachable profile button: %+v", item)
	}
	status, ok := tt.AccessByRole(ui.RoleButton, "Set a status")
	if !ok || status.Bounds.Y != item.Bounds.Y+item.Bounds.H ||
		status.Bounds.Y+status.Bounds.H != 700-kit.S4-1 {
		t.Fatalf("profile and status should stack on the composer's bottom inset: %v %v", item.Bounds, status.Bounds)
	}
	for i := 0; i < 45 && !tt.Focused(name); i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !tt.Focused(name) {
		t.Fatal("Tab did not reach the display name")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if a.view != viewSettings || a.settings != "Account" || !tt.HasText("Profile") {
		t.Fatal("the display name did not open the profile in Settings → Account")
	}
}

func TestRailProfilePopupSwitchesSavedAccount(t *testing.T) {
	src := mock.New(time.Now())
	src.SetStatus(model.Status{Text: "Reading now"})
	a := New(src, nil)
	a.nav = kit.NavRail
	me := src.Me()
	var switched, removed string
	var added bool
	a.SetAccounts(&Accounts{
		List: func() []AccountEntry {
			return []AccountEntry{{User: me.ID, Current: true},
				{User: "@kai:example.org"}, {User: "@kai:example.net"}}
		},
		Switch: func(user string) { switched = user },
		Add:    func() { added = true },
		Remove: func(user string) { removed = user },
	})
	for _, dark := range []bool{false, true} {
		tt := ui.NewTesterWith(a.View, 800, 300, ui.TesterOptions{Dark: dark})
		settle(tt)
		open := func() {
			t.Helper()
			if err := tt.Click("Account menu"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			for _, text := range []string{me.ID, "Edit profile", "Reading now", "@kai:example.org", "@kai:example.net", "Current"} {
				if !slices.Contains(tt.Texts(), text) {
					t.Fatalf("the avatar popup does not immediately show %q", text)
				}
			}
		}
		open()
		avatar, _ := tt.AccessByRole(ui.RoleButton, "Account menu")
		edit, ok := tt.AccessByRole(ui.RoleButton, "Edit profile")
		if !ok || edit.Bounds.Y+edit.Bounds.H > avatar.Bounds.Y {
			t.Fatalf("the popup should fit above the footer: edit %v, avatar %v", edit.Bounds, avatar.Bounds)
		}
		mode := "light"
		if dark {
			mode = "dark"
		}
		snap(t, "rail-account-popup-short-"+mode, tt)
		tt.SetSize(1100, 700)
		settle(tt)
		snap(t, "rail-account-popup-wide-"+mode, tt)
		row, _ := tt.AccessByRole(ui.RoleButton, "Switch to @kai:example.org")
		tt.Move(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
		settle(tt)
		err := tt.Click("Switch to @kai:example.org")
		settle(tt)
		if err != nil || switched != "@kai:example.org" {
			item, _ := tt.AccessByRole(ui.RoleButton, "Switch to @kai:example.org")
			t.Fatalf("one click should switch to the exact saved account: %q, %v; row=%+v", switched, err, item)
		}
		switched = ""
		open()
		err = tt.Click("Log out of @kai:example.net")
		settle(tt)
		if err != nil || a.removing != "@kai:example.net" || !a.removeAccount.Open || removed != "" || switched != "" {
			t.Fatalf("Log out should only open confirmation for the chosen account: %q, %v", a.removing, err)
		}
		a.removing, a.removeAccount.Open = "", false
		settle(tt)
		open()
		tt.SetSize(800, 300)
		settle(tt)
		for i := 0; i < 20 && !tt.Focused("Switch to @kai:example.net"); i++ {
			tt.Key(0, ui.KeyTab)
			tt.Frame()
		}
		if !tt.Focused("Switch to @kai:example.net") {
			t.Fatal("the saved account is not reachable with Tab")
		}
		tt.Key(0, ui.KeyEnter)
		settle(tt)
		if switched != "@kai:example.net" || tt.HasText("@kai:example.net") || added || removed != "" {
			t.Fatalf("wrong switch or popup not dismissed: switched=%q added=%v removed=%q", switched, added, removed)
		}
		switched = ""
		open()
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		if tt.HasText("@kai:example.net") || !tt.Focused("Account menu") {
			t.Fatal("Escape should dismiss the popup and leave focus on the avatar")
		}
		open()
		if err := tt.Click("Edit status…"); err != nil || !a.statusDraft.Open || a.statusDraft.Text != "Reading now" {
			t.Fatalf("popup status did not open the prefilled editor: %v", err)
		}
		a.statusDraft.Open = false
		settle(tt)
		open()
		if err := tt.Click("Edit profile"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if a.view != viewSettings || a.settings != "Account" || tt.HasText("@kai:example.net") {
			t.Fatal("Edit profile did not dismiss the popup and open the account settings")
		}
		a.view = viewRoom
		settle(tt)
		open()
		err = tt.Click("View profile")
		settle(tt)
		if err != nil || a.profileOpen != me.ID || !a.profileSheet.Open {
			t.Fatalf("the profile picture should still open the full profile: %v", err)
		}
		a.profileSheet.Open = false
	}
}
