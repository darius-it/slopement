package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
)

func TestRailSwitchAccountActionRevealsSavedAccounts(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	if _, ok := tt.AccessByRole(ui.RoleButton, "Switch account"); ok {
		t.Fatal("an account action is shown without a configured account list")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	const other = "@robin:other.invalid"
	var switched string
	var added bool
	a.SetAccounts(&Accounts{
		List: func() []AccountEntry {
			return []AccountEntry{{User: src.Me().ID, Current: true}, {User: other}}
		},
		Switch: func(user string) { switched = user },
		Add:    func() { added = true },
		Remove: func(string) { t.Fatal("unexpected removal") },
	})
	settle(tt)
	open := func() ui.Rect {
		t.Helper()
		clickRail(t, tt, "Account menu")
		panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
		jump, ok := tt.AccessByRole(ui.RoleButton, "Switch account")
		if !ok || !jump.Focusable || jump.Bounds.H <= 0 || jump.Bounds.Y < panel.Bounds.Y || jump.Bounds.Y+jump.Bounds.H > panel.Bounds.Y+panel.Bounds.H {
			t.Fatalf("Switch account is not fully visible near the identity: %v in %v", jump.Bounds, panel.Bounds)
		}
		save, ok := tt.AccessByRole(ui.RoleButton, "Save")
		if !tt.Focused("Status") || !ok || save.Bounds.Y+save.Bounds.H > panel.Bounds.Y+panel.Bounds.H {
			t.Fatal("account switching displaced status autofocus or clipped Save")
		}
		return jump.Bounds
	}
	jump := open()
	tt.Type("Keep this draft")
	snap(t, "rail-switch-account-entry-short", tt)
	tt.ClickAt(jump.X+jump.W/2, jump.Y+jump.H/2)
	settle(tt)
	panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
	row, ok := tt.AccessByRole(ui.RoleButton, "Switch to "+other)
	if !ok || row.Bounds.H <= 0 || row.Bounds.Y < panel.Bounds.Y || row.Bounds.Y+row.Bounds.H > panel.Bounds.Y+panel.Bounds.H || !tt.Focused("Switch to "+other) {
		t.Fatalf("Switch account did not reveal and focus the existing saved account row: %v in %v", row.Bounds, panel.Bounds)
	}
	if field, _ := tt.AccessByRole(ui.RoleTextField, "Status"); field.Value != "Keep this draft" || a.profileSheet.Open || switched != "" {
		t.Fatal("revealing saved accounts lost the draft, opened a second profile, or switched prematurely")
	}
	snap(t, "rail-switch-account-picker-short", tt)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if switched != other || added {
		t.Fatalf("Enter did not switch to the exact account: %q", switched)
	}
	jump = open()
	tt.ClickAt(jump.X+jump.W/2, jump.Y+jump.H/2)
	settle(tt)
	clickRail(t, tt, "Add account")
	if !added || switched != other {
		t.Fatal("Add account did not invoke its own callback")
	}
	a.accounts.List = func() []AccountEntry { return []AccountEntry{{User: src.Me().ID, Current: true}} }
	settle(tt)
	clickRail(t, tt, "Account menu")
	if _, ok := tt.AccessByRole(ui.RoleButton, "Switch account"); ok {
		t.Fatal("a single-account sign-in cannot switch accounts")
	}
	clickRail(t, tt, "Manage accounts")
	if !tt.Focused("Add account") {
		t.Fatal("a single-account sign-in should jump directly to Add account")
	}
}
