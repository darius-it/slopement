package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestSettingsAccountProfileEditorsFollowLayout(t *testing.T) {
	for _, tc := range []struct {
		name    string
		nav     kit.NavLayout
		width   int
		classic bool
		hidden  bool
	}{
		{"Classic Rail", kit.NavRail, 1100, true, false},
		{"hidden Rail sidebar", kit.NavRail, 1100, false, true},
		{"Tabs", kit.NavTabs, 1100, false, false},
		{"One inbox", kit.NavInbox, 1100, false, false},
		{"compact Rail preference", kit.NavRail, 400, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := mock.New(time.Now())
			base.SetStatus(model.Status{Text: "Reading now"})
			src := &railProfileSource{Source: base, name: "Robin Original", picture: "mxc://example.invalid/picture"}
			a := New(src, nil)
			a.nav, a.prefs.classicRailAccount = tc.nav, tc.classic
			a.sidebar = !tc.hidden
			if tc.width < kit.CompactWidth {
				a.pushed = false // start on the tab bar, not inside the first chat
			}
			var removed string
			a.SetAccounts(&Accounts{
				List:   func() []AccountEntry { return []AccountEntry{{User: src.Me().ID, Current: true}} },
				Remove: func(user string) { removed = user },
			})
			tt := ui.NewTester(a.View, tc.width, 700)
			settle(tt)
			clickRail(t, tt, "Settings")
			if a.view != viewSettings || !tt.HasText(src.Me().ID) {
				t.Fatal("Account settings must identify the current sign-in")
			}
			if _, ok := tt.Find("Account"); !ok {
				t.Fatal("Account settings must remain available in this layout")
			}
			if _, ok := tt.AccessByRole(ui.RoleHeading, "Profile"); !ok {
				t.Fatal("fallback layouts should show the Profile group in Settings")
			}
			for _, label := range []string{"Set a status", "Change picture", "Save name", "Remove picture"} {
				if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
					t.Errorf("missing %s", label)
				}
			}
			if _, ok := tt.AccessByRole(ui.RoleTextField, "Display name"); !ok {
				t.Error("missing Display name editor")
			}
			clickRail(t, tt, "Log out")
			if !a.removeAccount.Open || a.removing != src.Me().ID || removed != "" {
				t.Fatal("Log out should confirm the current account without removing it yet")
			}
		})
	}
}

func TestCompactAccountSettingsAddAccount(t *testing.T) {
	const width, height = 390, 640
	a := New(mock.New(time.Now()), nil)
	a.nav, a.pushed = kit.NavRail, false
	var added, removed int
	a.SetAccounts(&Accounts{Remove: func(string) { removed++ }})
	tt := ui.NewTester(a.View, width, height)
	settle(tt)
	clickRail(t, tt, "Settings")
	clickRail(t, tt, "Account")
	if _, ok := tt.AccessByRole(ui.RoleButton, "Add account"); ok {
		t.Fatal("Add account should not appear without a callback")
	}
	clickRail(t, tt, "Log out")
	if !a.removeAccount.Open || removed != 0 {
		t.Fatal("Log out must ask for confirmation")
	}
	clickRail(t, tt, "Cancel")
	if a.removeAccount.Open || removed != 0 || a.view != viewSettings || a.settings != "Account" {
		t.Fatal("Cancel did not leave the account signed in on its Settings page")
	}
	a.accounts.Add = func() { added++ }
	settle(tt)
	add, ok := tt.AccessByRole(ui.RoleButton, "Add account")
	if !ok || !railBoundsInside(add, width, height) || added != 0 {
		t.Fatalf("configured Add account is not a visible, idle action: %+v", add)
	}
	clickRailBounds(tt, add.Bounds)
	if added != 1 || removed != 0 || a.removeAccount.Open {
		t.Fatal("Add account did not invoke just its sign-in callback once")
	}
}

func TestDesktopAccountSettingsAddAccountWhenMenuIsMissing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		nav    kit.NavLayout
		hidden bool
		want   bool
	}{
		{"hidden Tabs", kit.NavTabs, true, true},
		{"hidden One inbox", kit.NavInbox, true, true},
		{"hidden Rail keeps its menu", kit.NavRail, true, false},
		{"visible Tabs keeps its menu", kit.NavTabs, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := New(mock.New(time.Now()), nil)
			a.nav, a.sidebar = tc.nav, !tc.hidden
			var added int
			a.SetAccounts(&Accounts{
				List: func() []AccountEntry { return []AccountEntry{{User: a.src.Me().ID, Current: true}} },
				Add:  func() { added++ },
			})
			const width, height = 1100, 640
			tt := ui.NewTester(a.View, width, height)
			a.Actions().Settings() // the native menu command also works without a sidebar
			settle(tt)
			clickRail(t, tt, "Account")
			add, ok := tt.AccessByRole(ui.RoleButton, "Add account")
			if ok != tc.want {
				t.Fatalf("Add account visibility = %t, want %t", ok, tc.want)
			}
			if ok {
				if !railBoundsInside(add, width, height) {
					t.Fatalf("Add account is clipped: %v", add.Bounds)
				}
				clickRailBounds(tt, add.Bounds)
				if added != 1 {
					t.Fatalf("Add account called sign-in %d times", added)
				}
			}
		})
	}
}

func TestSettingsMigratesRememberedRailAccountPage(t *testing.T) {
	src := mock.New(time.Now())
	old := New(src, nil)
	old.nav, old.settings = kit.NavRail, "Account"
	state, err := json.Marshal(old.state())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ui.json")
	writeState(path, state)

	a := New(src, nil)
	a.SetStatePath(path)
	// The profile can manage the current account even without a saved account list.
	a.SetAccounts(&Accounts{
		Add:    func() { t.Fatal("unexpected add account") },
		Remove: func(string) { t.Fatal("unexpected logout") },
	})
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Settings")
	if _, ok := tt.AccessByRole(ui.RoleButton, "Account"); ok {
		t.Error("default Rail still has the redundant Account category")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Add account"); ok {
		t.Error("default Rail should keep Add account in the profile submenu")
	}
	if _, ok := tt.AccessByRole(ui.RoleHeading, "Theme"); !ok || a.settings != "Appearance" {
		t.Errorf("remembered Account did not land on a populated Appearance page: %q", a.settings)
	}
	snap(t, "rail-settings-appearance", tt)
	a.SaveState()
	reopened := New(src, nil)
	reopened.SetStatePath(path)
	if reopened.settings != "Appearance" {
		t.Errorf("migrated selection was not saved: %q", reopened.settings)
	}

	clickRail(t, tt, "Account menu")
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok || !tt.Focused("Status") {
		t.Fatal("the same profile editor must be reachable while Settings is open")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.view != viewRoom {
		t.Fatal("Back landed on the obsolete Account page instead of the previous chat")
	}
}
