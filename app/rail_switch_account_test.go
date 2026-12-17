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
		save, ok := tt.AccessByRole(ui.RoleButton, "Save")
		if !tt.Focused("Status") || !ok || save.Bounds.Y+save.Bounds.H > panel.Bounds.Y+panel.Bounds.H {
			t.Fatal("account switching displaced status autofocus or clipped Save")
		}
		r := panel.Bounds
		tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 500)
		settle(tt)
		jump, ok := tt.AccessByRole(ui.RoleButton, "Switch account")
		if !ok || !jump.Focusable || jump.Bounds.H <= 0 || jump.Bounds.Y < r.Y || jump.Bounds.Y+jump.Bounds.H > r.Y+r.H {
			t.Fatalf("scrolling should bring Switch account fully into view: %v in %v", jump.Bounds, r)
		}
		colour, ok := tt.AccessByRole(ui.RoleButton, "Custom name colour")
		if !ok || jump.Bounds.Y < colour.Bounds.Y+colour.Bounds.H {
			t.Fatalf("Switch account should follow profile details: switch %v, name colour %v", jump.Bounds, colour.Bounds)
		}
		return jump.Bounds
	}
	jump := open()
	tt.Type("Keep this draft")
	snap(t, "rail-switch-account-entry-short", tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Add account"); ok {
		t.Fatal("saved account actions should appear only in the submenu")
	}
	tt.Move(jump.X+jump.W/2, jump.Y+jump.H/2)
	settle(tt)
	menu, ok := tt.AccessByRole(ui.RolePopup, "Saved accounts")
	if !ok || menu.Bounds.X < jump.X+jump.W || menu.Bounds.X+menu.Bounds.W > 800 || menu.Bounds.Y < 0 || menu.Bounds.Y+menu.Bounds.H > 300 {
		t.Fatalf("hover should reveal a submenu beside the trigger inside the short viewport: %v, trigger %v", menu.Bounds, jump)
	}
	if !tt.Focused("Status") {
		t.Fatal("hovering must not take focus from the status draft")
	}
	for x := jump.X + jump.W - 1; x < menu.Bounds.X+16; x++ {
		tt.Move(x, jump.Y+jump.H/2)
		tt.Advance(12 * time.Millisecond)
	}
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Saved accounts"); !ok {
		t.Fatal("submenu closed while crossing from the trigger to its panel")
	}
	snap(t, "rail-switch-account-picker-hover-short", tt)
	field, _ := tt.AccessByRole(ui.RoleTextField, "Status")
	tt.Move(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Saved accounts"); ok || !tt.Focused("Status") {
		t.Fatal("a hover-only submenu must close when the pointer leaves both surfaces")
	}
	tt.Move(jump.X+jump.W/2, jump.Y+jump.H/2)
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Saved accounts"); ok || !tt.Focused("Status") {
		t.Fatal("Escape should dismiss only the hovered submenu and leave Status focused")
	}
	tt.Type("!")
	if field, _ := tt.AccessByRole(ui.RoleTextField, "Status"); field.Value != "Keep this draft!" {
		t.Fatalf("immediate typing after Escape lost the draft or focus: %q", field.Value)
	}
	tt.ClickAt(jump.X+jump.W/2, jump.Y+jump.H/2)
	settle(tt)
	panel, _ := tt.AccessByRole(ui.RolePopup, "Saved accounts")
	row, ok := tt.AccessByRole(ui.RoleButton, "Switch to "+other)
	if !ok || row.Bounds.H <= 0 || row.Bounds.Y < panel.Bounds.Y || row.Bounds.Y+row.Bounds.H > panel.Bounds.Y+panel.Bounds.H || !tt.Focused("Switch to "+other) {
		t.Fatalf("Switch account did not reveal and focus the adjacent saved account row: %v in %v", row.Bounds, panel.Bounds)
	}
	current, hasCurrent := tt.AccessByRole(ui.RoleGroup, src.Me().ID+", current account")
	add, hasAdd := tt.AccessByRole(ui.RoleButton, "Add account")
	if !hasCurrent || !hasAdd || add.Bounds.Y < row.Bounds.Y+row.Bounds.H || add.Bounds.Y < current.Bounds.Y+current.Bounds.H || add.Bounds.X < panel.Bounds.X || add.Bounds.X+add.Bounds.W > panel.Bounds.X+panel.Bounds.W || add.Bounds.Y+add.Bounds.H > panel.Bounds.Y+panel.Bounds.H {
		t.Fatalf("Add account should appear below the saved rows inside the same submenu: add %v, current %v, switch %v, submenu %v", add.Bounds, current.Bounds, row.Bounds, panel.Bounds)
	}
	if field, _ := tt.AccessByRole(ui.RoleTextField, "Status"); field.Value != "Keep this draft!" || a.profileSheet.Open || switched != "" {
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
	profile, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
	r := profile.Bounds
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 500)
	settle(tt)
	clickRail(t, tt, "Manage accounts")
	if !tt.Focused("Add account") {
		t.Fatal("the single-account submenu should focus Add account")
	}
}

func TestRailAccountSubmenuKeyboardAndScroll(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	var entries []AccountEntry
	for _, host := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine"} {
		entries = append(entries, AccountEntry{User: "@kai:" + host + ".invalid"})
	}
	added := false
	a.SetAccounts(&Accounts{List: func() []AccountEntry { return entries }, Switch: func(string) { t.Fatal("unexpected switch") }, Add: func() { added = true }})
	tt := ui.NewTester(a.View, int(kit.CompactWidth), 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	for i := 0; i < 16 && !tt.Focused("Switch account"); i++ {
		tt.Key(0, ui.KeyTab)
		settle(tt)
	}
	if !tt.Focused("Switch account") {
		t.Fatal("the bottom account action should be reachable by tabbing forward from Status")
	}
	profile, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
	trigger, _ := tt.AccessByRole(ui.RoleButton, "Switch account")
	if trigger.Bounds.Y < profile.Bounds.Y || trigger.Bounds.Y+trigger.Bounds.H > profile.Bounds.Y+profile.Bounds.H {
		t.Fatalf("Tab should scroll the bottom action into view: %v inside %v", trigger.Bounds, profile.Bounds)
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)
	if !tt.Focused("Switch to @kai:one.invalid") {
		t.Fatal("Right arrow from the trigger should focus the first saved account")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Saved accounts"); ok || !tt.Focused("Switch account") {
		t.Fatalf("Escape should close the keyboard-opened submenu and restore focus to its trigger: menu open=%v, trigger focused=%v, status focused=%v, footer focused=%v", ok, tt.Focused("Switch account"), tt.Focused("Status"), tt.Focused("Account menu"))
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	menu, ok := tt.AccessByRole(ui.RolePopup, "Saved accounts")
	r := menu.Bounds
	if !ok || r.W <= 0 || r.H <= 0 || r.X+r.W > kit.CompactWidth || r.Y+r.H > 300 {
		t.Fatalf("a long account menu must fit at the shortest tested desktop size: %v", r)
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 500)
	settle(tt)
	add, ok := tt.AccessByRole(ui.RoleButton, "Add account")
	if !ok || add.Bounds.Y < r.Y || add.Bounds.Y+add.Bounds.H > r.Y+r.H {
		t.Fatalf("scrolling should bring Add account fully into view: %v in %v", add.Bounds, r)
	}
	clickRail(t, tt, "Add account")
	if !added {
		t.Fatal("Add account did not respond after scrolling")
	}
}
