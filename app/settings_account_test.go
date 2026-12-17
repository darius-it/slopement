package app

import (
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
		edit    bool
	}{
		{"default Rail", kit.NavRail, 1100, false, false, false},
		{"Classic Rail", kit.NavRail, 1100, true, false, true},
		{"hidden Rail sidebar", kit.NavRail, 1100, false, true, true},
		{"Tabs", kit.NavTabs, 1100, false, false, true},
		{"One inbox", kit.NavInbox, 1100, false, false, true},
		{"compact Rail preference", kit.NavRail, 400, false, false, true},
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
			a.SetAccounts(&Accounts{Remove: func(user string) { removed = user }})
			tt := ui.NewTester(a.View, tc.width, 700)
			settle(tt)
			clickRail(t, tt, "Settings")
			if a.view != viewSettings || !tt.HasText(src.Me().ID) {
				t.Fatal("Account settings must identify the current sign-in")
			}
			if _, ok := tt.AccessByRole(ui.RoleHeading, "Profile"); ok != tc.edit || tt.HasText("Reading now") != tc.edit {
				t.Fatal("only fallback layouts should show the Profile group and status in Settings")
			}
			for _, label := range []string{"Set a status", "Change picture", "Save name", "Remove picture"} {
				if _, ok := tt.AccessByRole(ui.RoleButton, label); ok != tc.edit {
					t.Errorf("%s present = %v; want %v", label, ok, tc.edit)
				}
			}
			if _, ok := tt.AccessByRole(ui.RoleTextField, "Display name"); ok != tc.edit {
				t.Errorf("Display name editor present = %v; want %v", ok, tc.edit)
			}
			if !tc.edit {
				snap(t, "rail-settings-account", tt)
			}
			clickRail(t, tt, "Log out")
			if !a.removeAccount.Open || a.removing != src.Me().ID || removed != "" {
				t.Fatal("Log out should confirm the current account without removing it yet")
			}
		})
	}
}
