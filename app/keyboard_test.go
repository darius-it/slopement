package app

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
	"slopement/picker"
)

func keyboardTestRoom(t *testing.T, layout kit.NavLayout) (*App, *ui.Tester) {
	t.Helper()
	a := New(mock.New(time.Now()), nil)
	a.nav = layout
	a.sidebar = true
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	return a, tt
}

func wantKeyboardFocus(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if !tt.Focused(name) {
		t.Fatalf("keyboard focus did not reach %q", name)
	}
}

var testWorkflowMods = func() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Ctrl | ui.Super
	}
	return ui.Ctrl | ui.Super | ui.Shift
}()

func pressWorkflowChords(tt *ui.Tester, check func(ui.Key)) {
	for _, key := range []ui.Key{ui.KeyH, ui.KeyL, ui.KeyJ, ui.KeyK, ui.KeyG} {
		tt.Key(testWorkflowMods, key)
		if check != nil {
			check(key)
		}
	}
}

func TestKeyboardPaneCycle(t *testing.T) {
	for _, layout := range []kit.NavLayout{kit.NavRail, kit.NavTabs, kit.NavInbox} {
		t.Run(kit.NavLayouts[layout].Name, func(t *testing.T) {
			a, tt := keyboardTestRoom(t, layout)
			wantKeyboardFocus(t, tt, "Message Alex Rivera")
			tt.Type("keep this draft")
			tt.Key(testWorkflowMods, ui.KeyL)
			wantKeyboardFocus(t, tt, "Chat list")
			tt.Key(testWorkflowMods, ui.KeyL)
			wantKeyboardFocus(t, tt, "Timeline")
			if layout == kit.NavRail {
				snap(t, "keyboard-timeline-focus", tt)
			}
			tt.Key(testWorkflowMods, ui.KeyH)
			wantKeyboardFocus(t, tt, "Chat list")
			tt.Key(testWorkflowMods, ui.KeyH)
			wantKeyboardFocus(t, tt, "Message Alex Rivera")
			tt.Type("!")
			if got := a.draft(a.room).DraftText(); got != "keep this draft!" {
				t.Fatalf("draft changed during focus cycle: %q", got)
			}
		})
	}
}

func TestKeyboardNoModeOrFunctionKeys(t *testing.T) {
	a, tt := keyboardTestRoom(t, kit.NavRail)
	for _, key := range []ui.Key{ui.KeyF1, ui.KeyF6, ui.KeyF8} {
		tt.Key(0, key)
		tt.Key(ui.Shift, key)
	}
	tt.TypeKey(0, ui.KeyH, "h")
	tt.TypeKey(0, ui.KeyJ, "j")
	tt.TypeKey(0, ui.KeyK, "k")
	tt.TypeKey(0, ui.KeyL, "l")
	wantKeyboardFocus(t, tt, "Message Alex Rivera")
	if a.room != "!dm-alex" || a.keyboardHelp || a.draft(a.room).DraftText() != "hjkl" {
		t.Fatal("bare letters or retired function keys interfered with the composer")
	}
	tt.Key(testWorkflowMods, ui.KeyL)
	wantKeyboardFocus(t, tt, "Chat list")
	tt.Key(ui.Cmd, ui.KeyK)
	if !a.switcher.Open {
		t.Fatal("the existing Quick Switcher chord no longer opens the switcher")
	}
}

func workflowTestSuperKey() string {
	switch runtime.GOOS {
	case "darwin":
		return "Cmd"
	case "windows":
		return "Win+Shift"
	default:
		return "Super+Shift"
	}
}

func TestKeyboardHelp(t *testing.T) {
	_, tt := keyboardTestRoom(t, kit.NavRail)
	tt.Key(testWorkflowMods, ui.KeyG)
	settle(tt)
	for _, text := range []string{"Keyboard shortcuts", "Next pane", "Previous unread chat", "Ctrl+" + workflowTestSuperKey() + "+K"} {
		if !tt.HasText(text) {
			t.Fatalf("shortcut reference is missing %q", text)
		}
	}
	snap(t, "keyboard-shortcuts", tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("Keyboard shortcuts") {
		t.Fatal("Escape did not close the shortcut reference")
	}
	wantKeyboardFocus(t, tt, "Message Alex Rivera")
}

func TestKeyboardTimelineScrollsWithSidebarHidden(t *testing.T) {
	src := mock.New(time.Now())
	src.AddBulk(180, 0, 0, 0)
	a := New(src, nil)
	a.sidebar = false
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	ls := a.listState("!crit")
	before, _ := ls.Visible()
	tt.Key(testWorkflowMods, ui.KeyL)
	wantKeyboardFocus(t, tt, "Timeline")
	tt.Key(0, ui.KeyPageUp)
	settle(tt)
	if after, _ := ls.Visible(); after >= before {
		t.Fatalf("Page Up did not scroll toward older messages: %d -> %d", before, after)
	}
	tt.Key(testWorkflowMods, ui.KeyL)
	wantKeyboardFocus(t, tt, "Message #design-crit")
}

func TestKeyboardWorkflowYieldsToOverlays(t *testing.T) {
	t.Run("unread inbox", func(t *testing.T) {
		a, tt := keyboardTestRoom(t, kit.NavRail)
		tt.Key(ui.Cmd, ui.KeyI)
		settle(tt)
		pressWorkflowChords(tt, func(key ui.Key) {
			if _, ok := tt.AccessByRole(ui.RoleDialog, "Unread Inbox"); !ok || a.room != "!dm-alex" || a.keyboardHelp {
				t.Fatalf("%v escaped the Inbox dialog", key)
			}
		})
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		wantKeyboardFocus(t, tt, "Message Alex Rivera")
		if a.room != "!dm-alex" {
			t.Fatal("navigation replayed on dismissal")
		}
	})
	t.Run("emoji picker", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		a := New(mock.New(time.Now()), picker.New(nil))
		a.open("!dm-alex")
		tt := ui.NewTester(a.View, 1100, 780)
		settle(tt)
		if err := tt.Click("Emoji"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		wantKeyboardFocus(t, tt, "Find the perfect emoji")
		pressWorkflowChords(tt, func(key ui.Key) {
			wantKeyboardFocus(t, tt, "Find the perfect emoji")
		})
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		if a.picker.Open || a.room != "!dm-alex" || a.keyboardHelp {
			t.Fatal("picker did not dismiss cleanly")
		}
	})
	t.Run("emoji suggestions", func(t *testing.T) {
		a, tt := keyboardTestRoom(t, kit.NavRail)
		tt.Type(":fire")
		if _, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !ok {
			t.Fatal("emoji suggestions did not open")
		}
		pressWorkflowChords(tt, func(key ui.Key) {
			wantKeyboardFocus(t, tt, "Message Alex Rivera")
		})
		tt.Key(0, ui.KeyTab)
		if got := a.draft(a.room).DraftText(); got == ":fire" || got == "" || got[0] == ':' {
			t.Fatalf("Tab did not take the emoji suggestion: %q", got)
		}
	})
	t.Run("profile popover", func(t *testing.T) {
		a, tt := keyboardTestRoom(t, kit.NavRail)
		if err := tt.Click("Account menu"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		wantKeyboardFocus(t, tt, "Status")
		pressWorkflowChords(tt, func(key ui.Key) {
			wantKeyboardFocus(t, tt, "Status")
		})
		if a.room != "!dm-alex" {
			t.Fatal("a key switched rooms behind the profile popover")
		}
	})
	t.Run("attachment menu", func(t *testing.T) {
		a, tt := keyboardTestRoom(t, kit.NavRail)
		if err := tt.Click("Attach or create"); err != nil {
			t.Fatal(err)
		}
		pressWorkflowChords(tt, nil)
		if err := tt.ChooseMenuItem("Create poll"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !a.pollSheet.Open || a.keyboardHelp || a.room != "!dm-alex" {
			t.Fatal("workflow shortcuts interrupted the attachment menu")
		}
	})
	t.Run("IME composition", func(t *testing.T) {
		a, tt := keyboardTestRoom(t, kit.NavRail)
		tt.Compose("に", 1)
		pressWorkflowChords(tt, func(key ui.Key) {
			wantKeyboardFocus(t, tt, "Message Alex Rivera")
		})
		tt.Type("日本語")
		if got := a.draft(a.room).DraftText(); got != "日本語" {
			t.Fatalf("composition did not commit in the original composer: %q", got)
		}
		tt.Key(testWorkflowMods, ui.KeyL)
		wantKeyboardFocus(t, tt, "Chat list")
	})
}

func TestKeyboardUnreadRoomCycle(t *testing.T) {
	for _, test := range []struct {
		name     string
		key      ui.Key
		room     string
		composer string
	}{
		{"next", ui.KeyJ, "!matrixdev", "Message #matrix-dev"},
		{"previous wraps", ui.KeyK, "!dm-mira", "Message Mira"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := mock.New(time.Now())
			for _, room := range src.Rooms() {
				src.MarkRead(room.ID)
			}
			for _, id := range []string{"!dm-mira", "!matrixdev", "!matrix"} {
				src.MarkUnread(id)
			}
			src.Mute("!matrix", time.Time{})
			a := New(src, nil)
			a.open("!dm-alex")
			tt := ui.NewTester(a.View, 1100, 780)
			settle(tt)
			tt.Type("a draft for Alex")
			tt.Key(testWorkflowMods, test.key)
			if a.room != test.room {
				t.Fatalf("unread shortcut reached %q, want %q", a.room, test.room)
			}
			wantKeyboardFocus(t, tt, test.composer)
			if a.draft("!dm-alex").DraftText() != "a draft for Alex" || a.draft(test.room).DraftText() != "" {
				t.Fatal("unread navigation moved the draft to a different room")
			}
			tt.KeyRepeat(testWorkflowMods, test.key)
			if a.room != test.room {
				t.Fatal("holding the key opened and read another unread room")
			}
		})
	}
}

func TestKeyboardUnreadRoomUsesSavedMarkerInMutedRoom(t *testing.T) {
	src := mock.New(time.Now())
	for _, room := range src.Rooms() {
		src.MarkRead(room.ID)
	}
	src.Mute("!dm-mira", time.Time{})
	a := New(src, nil)
	a.open("!dm-alex")
	ev := src.Timeline("!dm-mira")[0]
	a.messageUnread = map[string]unreadBookmark{ev.Room: {Event: ev.ID, Time: ev.Time}}
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	tt.Key(testWorkflowMods, ui.KeyJ)
	settle(tt)
	if a.room != ev.Room || a.unreadReviewRoom != ev.Room || !tt.HasText("Marked unread on this device") {
		t.Fatalf("shortcut did not present the exact saved marker in the muted room: room=%q review=%q", a.room, a.unreadReviewRoom)
	}
}

func TestKeyboardSettingsRebindAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui.json")
	a := New(mock.New(time.Now()), nil)
	a.SetStatePath(path)
	a.sidebar = true
	a.open("!dm-alex")
	a.Actions().Settings()
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	click := func(tt *ui.Tester, label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click(tt, "Keyboard shortcuts")
	prefix := "Ctrl+" + workflowTestSuperKey() + "+"
	snap(t, "keyboard-settings", tt)
	click(tt, "Change Next pane")
	tt.Key(ui.Cmd, ui.KeyK)
	if !tt.HasText("Use a shortcut with "+prefix[:len(prefix)-1]+".") || a.switcher.Open {
		t.Fatal("rebinding did not reject the Quick Switcher chord without opening it")
	}
	tt.Key(testWorkflowMods, ui.KeyF)
	if !tt.HasText("Other keys are reserved.") {
		t.Fatal("rebinding accepted a reserved key")
	}
	tt.Key(testWorkflowMods, ui.KeyJ)
	if !tt.HasText("Already used by Next unread chat.") {
		t.Fatal("rebinding did not reject a duplicate")
	}
	tt.Key(testWorkflowMods, ui.KeyU)
	settle(tt)
	if !tt.HasText(prefix + "U") {
		t.Fatal("settings does not show the new effective chord")
	}
	click(tt, "Change Keyboard shortcuts")
	tt.Key(testWorkflowMods, ui.KeyY)
	settle(tt)
	if a.Actions().KeyboardHelpKeys != prefix+"Y" {
		t.Fatal("native Help menu hint did not update when rebinding Help")
	}
	a.SaveState()

	b := New(mock.New(time.Now()), nil)
	b.SetStatePath(path)
	fresh := ui.NewTester(b.View, 1100, 780)
	settle(fresh)
	clickReadIntent(t, fresh, "Alex Rivera")
	wantKeyboardFocus(t, fresh, "Message Alex Rivera")
	fresh.Key(testWorkflowMods, ui.KeyL)
	wantKeyboardFocus(t, fresh, "Message Alex Rivera")
	fresh.Key(testWorkflowMods, ui.KeyU)
	wantKeyboardFocus(t, fresh, "Chat list")
	fresh.Key(testWorkflowMods, ui.KeyG)
	if b.keyboardHelp {
		t.Fatal("old Help binding still opens the reference")
	}
	fresh.Key(testWorkflowMods, ui.KeyY)
	if !fresh.HasText(prefix+"U") || !fresh.HasText(prefix+"Y") {
		t.Fatal("Help does not show the restored chord")
	}
	click(fresh, "Customize shortcuts")
	click(fresh, "Reset shortcuts")
	b.SaveState()
	c := New(mock.New(time.Now()), nil)
	c.SetStatePath(path)
	if len(c.workflowKeys) != 0 || c.Actions().KeyboardHelpKeys != prefix+"G" {
		t.Fatal("reset did not persist the defaults")
	}
	click(fresh, "Close settings")
	fresh.Key(testWorkflowMods, ui.KeyL)
	wantKeyboardFocus(t, fresh, "Chat list")
}

func TestKeyboardCaptureDoesNotRunSearch(t *testing.T) {
	a, tt := keyboardTestRoom(t, kit.NavRail)
	a.Actions().Settings()
	settle(tt)
	for _, label := range []string{"Keyboard shortcuts", "Change Next pane"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if a.view != viewSettings || !tt.HasText("Use a shortcut with "+workflowModifierLabel()+".") {
		t.Fatal("the global Search binding ran instead of reaching shortcut capture")
	}
}

func TestKeyboardEditDoesNotInterruptFindComposition(t *testing.T) {
	a, tt := keyboardTestRoom(t, kit.NavRail)
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	wantKeyboardFocus(t, tt, "Find in this chat")
	tt.Compose("に", 1)
	tt.Key(ui.Cmd, ui.KeyComma)
	settle(tt)
	wantKeyboardFocus(t, tt, "Find in this chat")
	tt.Type("日本語")
	if a.find.Text != "日本語" || a.view != viewRoom {
		t.Fatal("the candidate did not commit to Find")
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	settle(tt)
	if a.view != viewSettings {
		t.Fatal("the shortcut remained unavailable after commit")
	}
}

func TestKeyboardSwitcherChordDoesNotInterruptItsOwnComposition(t *testing.T) {
	a, tt := keyboardTestRoom(t, kit.NavRail)
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	wantKeyboardFocus(t, tt, "Jump to")
	tt.Compose("に", 1)
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	wantKeyboardFocus(t, tt, "Jump to")
	tt.Type("日本語")
	if a.switcher.Query != "日本語" {
		t.Fatal("the candidate did not commit to the switcher")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if a.switcher.Open {
		t.Fatal("the shortcut remained unavailable after commit")
	}
}

func TestKeyboardHelpAndNavigationFromUnfocusedPeople(t *testing.T) {
	a, tt := keyboardTestRoom(t, kit.NavRail)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	settle(tt)
	if a.view != viewPeople {
		t.Fatal("fixture did not navigate to People")
	}
	tt.Key(testWorkflowMods, ui.KeyG)
	settle(tt)
	if !a.keyboardHelp {
		t.Fatal("Help shortcut stopped working when the old composer unmounted")
	}
}

func TestKeyboardRetainsHardwareDefaultsOnPhone(t *testing.T) {
	prev := kit.SetPhoneOS(true)
	t.Cleanup(func() { kit.SetPhoneOS(prev) })
	a := New(mock.New(time.Now()), nil)
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 400, 800)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if !a.switcher.Open {
		t.Fatal("hardware shortcut no longer opens the switcher on phones")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	if !a.find.Open {
		t.Fatal("hardware shortcut no longer opens Find on phones")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	settle(tt)
	if a.view != viewSearch {
		t.Fatal("hardware shortcut no longer opens Search on phones")
	}
}

func TestKeyboardBuiltinsUseTheAccountBindings(t *testing.T) {
	for _, tc := range []struct {
		label    string
		mods     ui.Modifiers
		key      ui.Key
		isOpen   func(*App, *ui.Tester) bool
		isToggle bool
	}{
		{"Quick switcher", ui.Cmd, ui.KeyK, func(a *App, _ *ui.Tester) bool { return a.switcher.Open }, true},
		{"Unread inbox", ui.Cmd, ui.KeyI, func(a *App, _ *ui.Tester) bool { return a.unreadPopup.open }, true},
		{"People", ui.Cmd | ui.Shift, ui.KeyP, func(a *App, _ *ui.Tester) bool { return a.view == viewPeople }, false},
		{"Search all chats", ui.Cmd | ui.Shift, ui.KeyF, func(a *App, _ *ui.Tester) bool { return a.view == viewSearch }, false},
		{"Find in this chat", ui.Cmd, ui.KeyF, func(a *App, tt *ui.Tester) bool { return a.find.Open && tt.Focused("Find in this chat") }, false},
		{"Pinned messages", ui.Cmd, ui.KeyP, func(a *App, _ *ui.Tester) bool { return a.panel == panelPins }, true},
		{"Settings", ui.Cmd, ui.KeyComma, func(a *App, _ *ui.Tester) bool { return a.view == viewSettings }, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			click := func(tt *ui.Tester, label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				settle(tt)
			}
			path := filepath.Join(t.TempDir(), "ui.json")
			a := New(mock.New(time.Now()), nil)
			a.SetStatePath(path)
			a.open("!dm-alex")
			a.Actions().Settings()
			tt := ui.NewTester(a.View, 1100, 780)
			settle(tt)
			click(tt, "Keyboard shortcuts")
			click(tt, "Change "+tc.label)
			tt.Key(testWorkflowMods, ui.KeyU)
			settle(tt)
			// The change must schedule a write on its own, not only on clean close.
			if a.stateWritten == nil {
				t.Fatal("rebinding did not schedule a save")
			}
			<-a.stateWritten
			b := New(mock.New(time.Now()), nil)
			b.SetStatePath(path)
			fresh := ui.NewTester(b.View, 1100, 780)
			settle(fresh)
			clickReadIntent(t, fresh, "Alex Rivera")
			wantKeyboardFocus(t, fresh, "Message Alex Rivera")
			fresh.Type("Keep my draft")
			fresh.Key(tc.mods, tc.key)
			settle(fresh)
			if tc.isOpen(b, fresh) {
				t.Fatal("old primary chord still invoked the action")
			}
			fresh.Key(testWorkflowMods, ui.KeyU)
			settle(fresh)
			if !tc.isOpen(b, fresh) || b.draft("!dm-alex").DraftText() != "Keep my draft" {
				t.Fatal("rebound chord did not invoke the action with the draft intact")
			}
			if tc.isToggle {
				fresh.KeyRepeat(testWorkflowMods, ui.KeyU)
				settle(fresh)
				if !tc.isOpen(b, fresh) {
					t.Fatal("auto-repeat toggled the action")
				}
				fresh.Key(testWorkflowMods, ui.KeyU)
				settle(fresh)
				if tc.isOpen(b, fresh) {
					t.Fatal("a second press did not close the action")
				}
			}
			if tc.label == "Unread inbox" {
				fresh.Key(ui.Cmd|ui.Shift, ui.KeyO)
				settle(fresh)
				if !tc.isOpen(b, fresh) {
					t.Fatal("the alternate Inbox binding was lost")
				}
			}
			if tc.label == "People" {
				b.open("!dm-alex")
				settle(fresh)
				fresh.Key(ui.Cmd, ui.KeyN)
				if !tc.isOpen(b, fresh) {
					t.Fatal("the New Message binding was lost")
				}
			}
		})
	}
}

func TestKeyboardPinsChordClosesTheNondockedPinsDialog(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 760, 780)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyP)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); !ok || a.panel != panelPins {
		t.Fatal("fixture did not open Pins as a dialog")
	}
	tt.Key(ui.Cmd, ui.KeyP)
	settle(tt)
	if a.panel != panelNone {
		t.Fatal("pressing Pins again did not close its dialog")
	}
}

func TestKeyboardPerActionResetKeepsOtherBindings(t *testing.T) {
	a, tt := keyboardTestRoom(t, kit.NavRail)
	a.SetStatePath(filepath.Join(t.TempDir(), "ui.json"))
	a.Actions().Settings()
	settle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("Keyboard shortcuts")
	click("Change Quick switcher")
	tt.Key(testWorkflowMods, ui.KeyU)
	click("Change Settings")
	tt.Key(testWorkflowMods, ui.KeyY)
	click("Change Quick switcher")
	tt.Key(0, ui.KeyTab)
	wantKeyboardFocus(t, tt, "Use default")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	wantKeyboardFocus(t, tt, "Change Quick switcher")
	a.SaveState()
	b := New(mock.New(time.Now()), nil)
	b.SetStatePath(a.statePath)
	fresh := ui.NewTester(b.View, 1100, 780)
	settle(fresh)
	fresh.Key(testWorkflowMods, ui.KeyU)
	if b.switcher.Open {
		t.Fatal("the reset chord survived reopening the account")
	}
	fresh.Key(ui.Cmd, ui.KeyK)
	if !b.switcher.Open {
		t.Fatal("default Switcher chord was not restored")
	}
	fresh.Key(ui.Cmd, ui.KeyK)
	fresh.Key(testWorkflowMods, ui.KeyY)
	if b.switcher.Open || b.view != viewSettings {
		t.Fatal("resetting Switcher also lost the Settings override")
	}
}

func TestKeyboardSettingsRejectsInvalidStoredOverrides(t *testing.T) {
	keys := restoreWorkflowKeys(map[string]string{
		"nextPane": "U", "previousPane": "U", "nextUnread": "K", "previousUnread": "F1", "help": "Y", "unknown": "A",
	})
	if len(keys) != 2 || keys["nextPane"] != "U" || keys["help"] != "Y" {
		t.Fatalf("invalid or colliding local overrides survived: %v", keys)
	}
}
