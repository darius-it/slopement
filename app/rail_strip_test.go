package app

import (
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
	identity := button("Account menu")
	gear := button("Settings")
	if !slices.Contains(tt.Texts(), src.Me().Name) {
		t.Fatal("display name is missing from the account card")
	}
	if b, g := identity.Bounds, gear.Bounds; b.X >= kit.RailWidth || b.X+b.W > g.X ||
		b.Y > g.Y || b.Y+b.H < g.Y+g.H || b.H > 48 || b.Y+b.H > 300-kit.S4 {
		t.Fatalf("account controls are not in one compact sidebar row: %v %v", b, g)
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
	if first.Bounds.X < kit.RailWidth || first.Bounds.Y >= identity.Bounds.Y {
		t.Fatalf("Inbox is not at the top of the list sidebar: %+v", first.Bounds)
	}
	a.community = "!design"
	settle(tt)
	second := inbox()
	if first.Bounds != second.Bounds {
		t.Fatalf("Inbox moved between Chats and community: %v to %v", first.Bounds, second.Bounds)
	}
	snap(t, "rail-compact-account-strip", tt)

	if err := tt.Click(second.Name); err != nil || !a.unreadPopup.open || a.view != viewRoom {
		t.Fatalf("Inbox did not open: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if err := tt.Click("Settings"); err != nil || a.view != viewSettings {
		t.Fatalf("Settings did not open: %v", err)
	}
	settle(tt)
	if tt.HasText("Edit profile") || a.statusDraft.Open || a.prefs.classicRailAccount {
		t.Fatal("the gear opened the profile popup or changed Classic Rail")
	}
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
	path := filepath.Join(t.TempDir(), "ui.json")
	a.SetStatePath(path)
	a.nav, a.view, a.settings = kit.NavRail, viewSettings, "Appearance"
	tt := ui.NewTester(a.View, 1100, 1500)
	settle(tt)
	clickSwitch(t, tt, "Classic Rail account controls")
	if !a.prefs.classicRailAccount {
		t.Fatal("the appearance switch did not select classic controls")
	}
	a.saveState()
	<-a.stateWritten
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
	if err := view.Click("Account menu"); err != nil {
		t.Fatal(err)
	}
	settle(view)
	if !slices.Contains(view.Menu(), "View profile") || b.view != viewRoom || !b.prefs.classicRailAccount {
		t.Fatal("the classic avatar did not open its legacy menu independently")
	}
	view.Key(0, ui.KeyEscape)
	settle(view)
	if err := view.Click("Settings"); err != nil || b.view != viewSettings || !b.prefs.classicRailAccount {
		t.Fatalf("the classic gear did not open Settings independently: %v", err)
	}
}

func TestRailIdentityCoordinatesOpenSamePopup(t *testing.T) {
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		t.Run(mode, func(t *testing.T) {
			src := mock.New(time.Now())
			src.SetStatus(model.Status{Text: "Reading now", Until: time.Now().Add(time.Hour)})
			a := New(src, nil)
			a.nav, a.settings = kit.NavRail, "Appearance"
			tt := ui.NewTesterWith(a.View, 800, 300, ui.TesterOptions{Dark: dark})
			settle(tt)
			room, community := a.room, a.community
			avatar, avatarOK := tt.Find("Account menu")
			status, statusOK := tt.Find("Reading now")
			if !avatarOK || !statusOK || !slices.Contains(tt.Texts(), src.Me().Name) {
				t.Fatalf("missing visible parts of the identity: %v %v", avatar, status)
			}
			snap(t, "rail-identity-short-"+mode, tt)
			var popupBounds ui.Rect
			for _, part := range []struct {
				name string
				x, y float32
			}{
				{"avatar", avatar.X + 18, avatar.Y + avatar.H/2},
				{"name", status.X + 10, status.Y - kit.S2},
				{"status", status.X + 10, status.Y + status.H/2},
			} {
				tt.ClickAt(part.x, part.y)
				settle(tt)
				popup, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
				if !ok || !tt.HasText("Edit profile") || !tt.HasText("Edit status…") {
					t.Errorf("clicking the %s did not open the profile popup", part.name)
				}
				if part.name == "avatar" {
					popupBounds = popup.Bounds
				} else if ok && popup.Bounds != popupBounds {
					t.Errorf("clicking the %s moved the popup: %v to %v", part.name, popupBounds, popup.Bounds)
				}
				if a.view != viewRoom || a.nav != kit.NavRail || a.room != room || a.community != community ||
					a.settings != "Appearance" || a.prefs.classicRailAccount || a.statusDraft.Open {
					t.Errorf("clicking the %s navigated, edited status, or changed appearance", part.name)
				}
				tt.Key(0, ui.KeyEscape)
				settle(tt)
			}
		})
	}
}

func TestRailIdentitySingleTabStop(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	for i := 0; i < 45 && !tt.Focused("Account menu"); i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !tt.Focused("Account menu") {
		t.Fatal("Tab did not reach the identity")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Settings") {
		t.Fatal("Tab after the identity should go directly to the separate gear")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Account menu") {
		t.Fatal("Shift+Tab from the gear should go directly to the identity")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok {
		t.Fatal("Enter on the identity did not open the popup")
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
		identity, _ := tt.AccessByRole(ui.RoleButton, "Account menu")
		edit, ok := tt.AccessByRole(ui.RoleButton, "Edit profile")
		if !ok || edit.Bounds.Y+edit.Bounds.H > identity.Bounds.Y {
			t.Fatalf("the popup should fit above the footer: edit %v, identity %v", edit.Bounds, identity.Bounds)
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
			t.Fatal("Escape should dismiss the popup and leave focus on the identity")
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
