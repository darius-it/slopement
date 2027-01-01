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
	clickReadIntent(t, tt, "Alex Rivera")
	button := func(name string) ui.AccessInfo {
		t.Helper()
		item, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || !item.Focusable || !railBoundsInside(item, 800, 300) {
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
	composer, ok := tt.Find("Message")
	if !ok {
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, "Message ") {
				composer, ok = tt.Find(text)
				break
			}
		}
	}
	if !ok || gear.Bounds.X+gear.Bounds.W > composer.X || composer.Y+composer.H > 300 {
		t.Fatalf("account footer and composer are not in separate panes: identity=%+v gear=%+v composer=%+v", identity.Bounds, gear.Bounds, composer)
	}
	t.Logf("short footer: identity=%+v gear=%+v composer input=%+v", identity.Bounds, gear.Bounds, composer)
	inbox := func() ui.AccessInfo {
		t.Helper()
		var hits []ui.AccessInfo
		for _, el := range tt.AccessAll() {
			if el.Role == ui.RoleButton && strings.HasPrefix(el.Name, "Inbox, ") {
				hits = append(hits, el)
			}
		}
		if len(hits) != 1 || !railBoundsInside(hits[0], 800, 300) {
			t.Fatalf("expected one visible Inbox button, got %+v", hits)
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

	clickRailBounds(tt, second.Bounds)
	if !a.unreadPopup.open || a.view != viewRoom {
		t.Fatal("Inbox did not open")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	clickRailBounds(tt, gear.Bounds)
	if a.view != viewSettings {
		t.Fatal("Settings did not open")
	}
	settle(tt)
	if tt.HasText("Edit profile") || a.statusDraft.Open || a.prefs.classicRailAccount {
		t.Fatal("the gear opened the profile popup or changed Classic Rail")
	}
	for _, stage := range []string{"during Settings", "after Settings"} {
		if got := button("Settings").Bounds; got != gear.Bounds {
			t.Errorf("gear moved %s: %v to %v", stage, gear.Bounds, got)
		}
		if got := button("Account menu").Bounds; got != identity.Bounds {
			t.Errorf("account menu moved %s: %v to %v", stage, identity.Bounds, got)
		}
		if got := inbox().Bounds; got != second.Bounds {
			t.Errorf("Inbox moved %s: %v to %v", stage, second.Bounds, got)
		}
		if stage == "during Settings" {
			snap(t, "rail-settings-short", tt)
			appearance := button("Appearance").Bounds
			tt.Scroll(appearance.X+appearance.W/2, appearance.Y+appearance.H/2, 0, 500)
			settle(tt)
			clickRailBounds(tt, button("About").Bounds)
			if a.settings != "About" {
				t.Fatal("About must be reachable by scrolling categories in a short window")
			}
			clickRailBounds(tt, second.Bounds)
			if !a.unreadPopup.open || a.view != viewSettings {
				t.Fatal("Inbox at its original coordinates did not open over Settings")
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			clickRailBounds(tt, gear.Bounds)
			if a.view != viewRoom {
				t.Fatal("the original gear coordinates did not close Settings")
			}
		}
	}
}

func railBoundsInside(item ui.AccessInfo, width, height float32) bool {
	r := item.Bounds
	return !item.Offscreen && r.X >= 0 && r.Y >= 0 && r.W > 0 && r.H > 0 && r.X+r.W <= width && r.Y+r.H <= height
}

func clickRailBounds(tt *ui.Tester, r ui.Rect) {
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	settle(tt)
}

func TestRailFallbackControlsStayPutInSettings(t *testing.T) {
	for _, tc := range []struct {
		name   string
		hidden bool
	}{{"Classic", false}, {"hidden sidebar", true}} {
		t.Run(tc.name, func(t *testing.T) {
			const width, height = kit.CompactWidth, 300
			a := New(mock.New(time.Now()), nil)
			a.nav, a.prefs.classicRailAccount = kit.NavRail, !tc.hidden
			me := a.src.Me().ID
			var added bool
			a.SetAccounts(&Accounts{
				List:   func() []AccountEntry { return []AccountEntry{{User: me, Current: true}} },
				Add:    func() { added = true },
				Remove: func(string) { t.Fatal("unexpected logout") },
			})
			if tc.hidden {
				a.Actions().ToggleSidebar() // native View menu command
			}
			tt := ui.NewTester(a.View, width, height)
			settle(tt)
			bounds := func(name string) ui.Rect {
				t.Helper()
				for _, item := range tt.AccessAll() {
					if (item.Name == name || name == "Inbox" && strings.HasPrefix(item.Name, "Inbox, ")) && railBoundsInside(item, width, height) {
						return item.Bounds
					}
				}
				t.Fatalf("%s is not reachable", name)
				return ui.Rect{}
			}
			gear, identity, inbox := bounds("Settings"), bounds("Account menu"), bounds("Inbox")
			if gear.X+gear.W > kit.RailWidth || identity.X+identity.W > kit.RailWidth || (inbox.X < kit.RailWidth) != tc.hidden {
				t.Fatalf("fallback controls are misplaced: gear %v, identity %v, Inbox %v", gear, identity, inbox)
			}
			clickRailBounds(tt, gear)
			if a.view != viewSettings || bounds("Settings") != gear || bounds("Account menu") != identity || bounds("Inbox") != inbox {
				t.Fatal("opening Settings moved the fallback controls")
			}
			clickRailBounds(tt, identity)
			if !slices.Contains(tt.Menu(), "View profile") {
				t.Fatal("the original avatar coordinates did not open the fallback menu")
			}
			clickRail(t, tt, "Switch account")
			clickRail(t, tt, "Add account")
			if !added || a.view != viewSettings {
				t.Fatal("Add account was not reachable from the fallback menu in Settings")
			}
			clickRailBounds(tt, gear)
			if a.view != viewRoom || bounds("Settings") != gear || bounds("Account menu") != identity || bounds("Inbox") != inbox || a.sidebar == tc.hidden || a.prefs.classicRailAccount == tc.hidden {
				t.Fatal("closing Settings moved the fallback controls or changed the saved layout")
			}
		})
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
				if !ok || !tt.Focused("Status") || tt.HasText("Edit profile") {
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
	tt.Type("Typing right away")
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok || a.statusDraft.Open {
		t.Fatal("Enter on the identity should open only the anchored popup")
	}
	if !tt.Focused("Status") {
		t.Fatal("the status input did not take focus on keyboard activation")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if got := src.Me().Status.Text; got != "Typing right away" {
		t.Fatalf("immediate typing was lost: %q", got)
	}
	if !tt.Focused("Account menu") {
		t.Fatal("saving did not return focus to the opener")
	}
}

func TestRailProfilePopupSwitchesSavedAccount(t *testing.T) {
	src := mock.New(time.Now())
	src.SetStatus(model.Status{Text: "Reading now"})
	a := New(&railProfileSource{Source: src}, nil)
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
			for _, text := range []string{me.ID, "Reading now"} {
				if !slices.Contains(tt.Texts(), text) {
					t.Fatalf("the avatar popup does not immediately show %q", text)
				}
			}
		}
		open()
		identity, _ := tt.AccessByRole(ui.RoleButton, "Account menu")
		popup, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
		if !ok || popup.Bounds.Y < 0 || popup.Bounds.Y+popup.Bounds.H > identity.Bounds.Y-kit.S2 || popup.Bounds.X != identity.Bounds.X || !tt.Focused("Status") {
			t.Fatalf("the popup and focused status should fit above the footer: popup %v, identity %v", popup.Bounds, identity.Bounds)
		}
		t.Logf("short popup: popup=%+v above identity=%+v", popup.Bounds, identity.Bounds)
		mode := "light"
		if dark {
			mode = "dark"
		}
		snap(t, "rail-inline-profile-short-"+mode, tt)
		tt.SetSize(1100, 700)
		settle(tt)
		snap(t, "rail-inline-profile-wide-"+mode, tt)
		clickRail(t, tt, "Switch account")
		if !slices.Contains(tt.Texts(), "Current") || !slices.Contains(tt.Texts(), "@kai:example.net") {
			t.Fatal("the submenu must show the current marker and full account IDs")
		}
		snap(t, "rail-account-submenu-wide-"+mode, tt)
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
		logout, _ := tt.AccessByRole(ui.RoleButton, "Log out")
		switcher, _ := tt.AccessByRole(ui.RoleButton, "Switch account")
		if logout.Bounds.H == 0 || switcher.Bounds.Y+switcher.Bounds.H > logout.Bounds.Y {
			t.Fatal("Switch account must appear immediately before the bottom Log out action")
		}
		clickRail(t, tt, "Switch account")
		for _, user := range []string{"@kai:example.net", "@kai:example.org"} {
			if _, ok := tt.AccessByRole(ui.RoleButton, "Log out of "+user); ok {
				t.Fatal("the saved accounts submenu duplicates Log out")
			}
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		err = tt.Click("Log out")
		settle(tt)
		if err != nil || a.removing != src.Me().ID || !a.removeAccount.Open || removed != "" || switched != "" {
			t.Fatalf("Log out should only open confirmation for the chosen account: %q, %v", a.removing, err)
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		open()
		tt.SetSize(800, 300)
		settle(tt)
		profile, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
		r := profile.Bounds
		tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 500)
		settle(tt)
		clickRail(t, tt, "Switch account")
		short, _ := tt.AccessByRole(ui.RolePopup, "Saved accounts")
		account, _ := tt.AccessByRole(ui.RoleButton, "Switch to @kai:example.net")
		if account.Bounds.Y < short.Bounds.Y || account.Bounds.Y+account.Bounds.H > short.Bounds.Y+short.Bounds.H {
			t.Fatalf("the lower account is not fully visible: %v inside %v", account.Bounds, short.Bounds)
		}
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
	}
}
