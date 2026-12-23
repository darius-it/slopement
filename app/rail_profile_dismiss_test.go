package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
)

func TestRailProfileDismissesAfterNonFocusablePress(t *testing.T) {
	for _, exit := range []string{"Find", "window blur"} {
		t.Run(exit, func(t *testing.T) {
			src := mock.New(time.Now())
			a := New(src, nil)
			a.nav, a.room = kit.NavRail, "!crit"
			tt := ui.NewTester(a.View, 1100, 700)
			settle(tt)
			clickRail(t, tt, "Account menu")
			tt.Type("Unsaved status")
			clickRail(t, tt, "Clear after") // label, not the adjacent expiry button
			field, ok := tt.AccessByRole(ui.RoleTextField, "Status")
			if !ok || field.Focused || field.Value != "Unsaved status" {
				t.Fatalf("pressing the label should leave the draft open without focusing the field: %+v", field)
			}
			if exit == "Find" {
				tt.Key(ui.Cmd, ui.KeyF)
			} else {
				tt.SetFocused(false)
			}
			settle(tt)
			if exit == "Find" && !tt.Focused("Find in this chat") {
				t.Fatal("the Find shortcut did not focus its field")
			}
			if _, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); open {
				t.Fatalf("the popup stayed open on %s after pressing the label", exit)
			}
			if src.Me().Status.Text != "" {
				t.Fatal("dismissal saved the draft")
			}
		})
	}
}

func TestRailProfileFindUsesOnlyTheEffectiveChord(t *testing.T) {
	const room, popup = "!crit", "Your profile and accounts"
	a := New(mock.New(time.Now()), nil)
	a.nav, a.room = kit.NavRail, room
	a.workflowKeys = map[string]string{"find": "B"}
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Unsaved status")
	clickRail(t, tt, "Clear after")
	tt.Key(ui.Cmd, ui.KeyF)           // superseded Find
	tt.Key(ui.Cmd, ui.KeyK)           // Quick Switcher
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)  // Search all chats
	tt.Key(testWorkflowMods, ui.KeyL) // pane navigation
	tt.KeyRepeat(testWorkflowMods, ui.KeyB)
	settle(tt)
	if _, open := tt.AccessByRole(ui.RolePopup, popup); !open || a.find.Open || a.switcher.Open || a.view != viewRoom || a.room != room {
		t.Fatal("the profile passed an unrelated, superseded or repeated shortcut to the shell")
	}
	tt.Key(testWorkflowMods, ui.KeyB)
	settle(tt)
	find, _ := tt.AccessByRole(ui.RoleTextField, "Find in this chat")
	if _, open := tt.AccessByRole(ui.RolePopup, popup); open || !find.Focused {
		t.Fatalf("custom Find did not hand off focus: profile open=%v, find=%+v", open, find)
	}
}

func TestRailProfileFindYieldsToIMEAndExpiryMenu(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.nav, a.room = kit.NavRail, "!crit"
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Compose("に", 1)
	tt.Key(ui.Cmd, ui.KeyF)
	if a.find.Open || !tt.Focused("Status") {
		t.Fatal("Find interrupted status composition")
	}
	tt.Type("日本語")
	status, _ := tt.AccessByRole(ui.RoleTextField, "Status")
	if !status.Focused || status.Value != "日本語" {
		t.Fatalf("composition did not commit into Status: %+v", status)
	}
	clickRail(t, tt, "Status expiry")
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	if a.find.Open || !tt.Focused("Status expiry") {
		t.Fatal("Find interrupted the active expiry menu")
	}
	if _, ok := tt.AccessByRole(ui.RoleOption, "Don't clear"); !ok {
		t.Fatal("expiry menu closed instead of retaining its options")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok {
		t.Fatal("one Escape should close only the expiry menu")
	}
	clickRail(t, tt, "Clear after")
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	if find, _ := tt.AccessByRole(ui.RoleTextField, "Find in this chat"); !find.Focused || a.src.Me().Status.Text != "" {
		t.Fatal("Find did not regain priority once the menu closed, or saved the draft")
	}
}

func TestRailProfileFindYieldsToHoveredAccountMenu(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav, a.room = kit.NavRail, "!crit"
	a.SetAccounts(&Accounts{
		List: func() []AccountEntry { return []AccountEntry{{User: src.Me().ID, Current: true}} },
		Add:  func() { t.Fatal("unexpected Add account") },
	})
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Keep this draft")
	trigger, _ := tt.Find("Manage accounts")
	tt.Move(trigger.X+trigger.W/2, trigger.Y+trigger.H/2)
	settle(tt)
	const menu = "Saved accounts"
	if _, open := tt.AccessByRole(ui.RolePopup, menu); !open || !tt.Focused("Status") {
		t.Fatal("fixture needs a hovered submenu with Status still focused")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	if _, open := tt.AccessByRole(ui.RolePopup, menu); !open || a.find.Open || !tt.Focused("Status") {
		t.Fatal("Find interrupted the hovered submenu")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, open := tt.AccessByRole(ui.RolePopup, menu); open || !tt.Focused("Status") {
		t.Fatal("Escape did not return to the status draft")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	if find, _ := tt.AccessByRole(ui.RoleTextField, "Find in this chat"); !find.Focused {
		t.Fatal("Find did not regain priority after the submenu closed")
	}
}

func TestRailProfilePictureChooserKeepsDraft(t *testing.T) {
	for _, order := range []string{"completion before reactivation", "reactivation before completion", "cancel without blur", "open failure"} {
		t.Run(order, func(t *testing.T) {
			const popup, room, composer = "Your profile and accounts", "!crit", "Message #design-crit"
			src := &railProfileSource{Source: mock.New(time.Now())}
			a := New(src, nil)
			a.nav, a.room = kit.NavRail, room
			opened, answer, update := fakeRailPictureDialog(t, a)
			tt := ui.NewTester(a.View, 1100, 700)
			// The surface gets keyboard focus events; Attach separately
			// queues the native window focus/blur callbacks on the UI thread.
			activate := func(focused bool) {
				tt.SetFocused(focused)
				a.windowFocusChanged(focused)
				settle(tt)
			}
			activate(true)
			clickRail(t, tt, "Account menu")
			panel, _ := tt.AccessByRole(ui.RolePopup, popup)
			tt.Type("Keep this draft")
			tt.Key(0, ui.KeyLeft)
			clickRail(t, tt, "Change picture")
			opened()
			if order == "completion before reactivation" || order == "reactivation before completion" {
				activate(false)
				if _, open := tt.AccessByRole(ui.RolePopup, popup); !open {
					t.Fatal("the chooser's blur dismissed the status editor")
				}
			}
			if order == "reactivation before completion" {
				activate(true)
			}
			result := pictureDialogResult{} // canceled without choosing a file
			if order == "open failure" {
				result.err = errors.New("test chooser could not open")
			}
			answer(result)
			update()
			settle(tt)
			if order == "completion before reactivation" {
				if _, open := tt.AccessByRole(ui.RolePopup, popup); !open {
					t.Fatal("completion while inactive dismissed the profile")
				}
				activate(true)
				snap(t, "rail-profile-chooser-return", tt)
			}
			if after, open := tt.AccessByRole(ui.RolePopup, popup); !open || after.Bounds != panel.Bounds {
				t.Fatalf("chooser did not return to the same anchored popup: %v → %v", panel.Bounds, after.Bounds)
			}
			tt.Type("!")
			if field, _ := tt.AccessByRole(ui.RoleTextField, "Status"); !field.Focused || field.Value != "Keep this draf!t" {
				t.Fatalf("canceling the chooser lost the status draft, caret or keyboard: %+v", field)
			}
			if a.draft(room).Text != "" || src.picked.Name != "" || a.toast != "" {
				t.Fatal("cancellation typed in the composer, uploaded a picture, or reported an error")
			}
			activate(false) // the next blur belongs to another window
			if _, open := tt.AccessByRole(ui.RolePopup, popup); open {
				t.Fatal("the canceled chooser shielded a later, unrelated window blur")
			}
			activate(true)
			if !tt.Focused(composer) || src.Me().Status.Text != "" {
				t.Fatal("ordinary reactivation did not return to the composer or saved the draft")
			}
		})
	}
}

func TestRailProfileRenameCompletionDoesNotCloseReopenedEditor(t *testing.T) {
	src := &delayedRailProfileSource{railProfileSource: railProfileSource{Source: mock.New(time.Now()), name: "Robin Original"}}
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Change display name")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Pending rename")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if src.complete == nil || src.saves != 1 {
		t.Fatal("the first rename is not pending")
	}
	tt.SetFocused(false)
	settle(tt)
	if _, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); open {
		t.Fatal("a pending rename blocked ordinary dismissal")
	}
	tt.SetFocused(true)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("New status draft")
	clickRail(t, tt, "Change display name")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("New name draft")
	tt.Key(0, ui.KeyLeft)
	src.complete("")
	settle(tt)
	tt.Type("!")
	name, _ := tt.AccessByRole(ui.RoleTextField, "Display name")
	status, _ := tt.AccessByRole(ui.RoleTextField, "Status")
	if !name.Focused || name.Value != "New name draf!t" || status.Value != "New status draft" || src.saves != 1 {
		t.Fatalf("old rename affected the reopened editor: name=%q focused=%v status=%q saves=%d", name.Value, name.Focused, status.Value, src.saves)
	}
}

func TestRailProfileDismissesOnFocusDeparture(t *testing.T) {
	const popup = "Your profile and accounts"
	const room, composer = "!crit", "Message #design-crit"
	for _, input := range []string{"outside click", "Tab to Settings", "Find shortcut", "window keyboard loss"} {
		t.Run(input, func(t *testing.T) {
			src := mock.New(time.Now())
			a := New(src, nil)
			a.nav, a.room = kit.NavRail, room
			tt := ui.NewTester(a.View, 1100, 700)
			settle(tt)
			clickRail(t, tt, "Account menu")
			if !tt.Focused("Status") {
				t.Fatal("opening the profile did not focus Status")
			}
			tt.Type("Unsaved status")
			settle(tt)
			if status, _ := tt.AccessByRole(ui.RoleTextField, "Status"); status.Value != "Unsaved status" {
				t.Fatalf("typing did not reach Status: %q", status.Value)
			}
			var target string
			switch input {
			case "outside click":
				target = composer
				clickRail(t, tt, target)
			case "Tab to Settings":
				snap(t, "rail-profile-focus-open", tt)
				target = "Settings"
				for i := 0; i < 20 && !tt.Focused(target); i++ {
					tt.Key(0, ui.KeyTab)
					settle(tt)
				}
			case "Find shortcut":
				target = "Find in this chat"
				tt.Key(ui.Cmd, ui.KeyF)
				settle(tt)
			case "window keyboard loss":
				tt.SetFocused(false)
				settle(tt)
			}
			if target != "" && !tt.Focused(target) {
				t.Fatalf("%s did not move focus to %s", input, target)
			}
			if _, open := tt.AccessByRole(ui.RolePopup, popup); open {
				t.Fatalf("profile stayed open after %s", input)
			}
			if input == "Tab to Settings" {
				snap(t, "rail-profile-focus-dismissed", tt)
			}
			if a.view != viewRoom || a.room != room || a.draft(room).Text != "" || src.Me().Status.Text != "" {
				t.Fatal("dismissal activated a control, navigated, or changed a draft outside the profile")
			}
			if input == "outside click" {
				tt.Type("Composer keeps focus")
				settle(tt)
				if a.draft(room).Text != "Composer keeps focus" {
					t.Fatal("dismissal prevented typing in the composer")
				}
			}
			if input == "window keyboard loss" {
				tt.SetFocused(true)
				settle(tt)
				if _, open := tt.AccessByRole(ui.RolePopup, popup); open {
					t.Fatal("returning to the window reopened the popup")
				}
			}
		})
	}
}
