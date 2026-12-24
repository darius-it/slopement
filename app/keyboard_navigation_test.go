package app

import (
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
	"slopement/picker"
)

type threadEditSource struct{ actSource }

func (*threadEditSource) SendInThread(string, string, string) {}

func TestSwitcherDismissesWithRoomOptionsTooltip(t *testing.T) {
	for _, how := range []string{"Escape", "shortcut", "backdrop"} {
		t.Run(how, func(t *testing.T) {
			a, _ := keyboardTestRoom(t, kit.NavRail)
			tt := ui.NewTester(a.View, 1600, 800)
			settle(tt)
			if err := tt.Click("Room options"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if err := tt.Click("Close the panel"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.panel != panelNone {
				t.Fatal("Room info did not close")
			}
			tt.Key(ui.Cmd, ui.KeyK)
			settle(tt)
			if !a.switcher.Open || !tt.Focused("Jump to") {
				t.Fatal("switcher did not open above the tooltip")
			}
			switch how {
			case "Escape":
				tt.Key(0, ui.KeyEscape)
			case "shortcut":
				tt.Key(ui.Cmd, ui.KeyK)
			case "backdrop":
				tt.ClickAt(8, 64)
			}
			settle(tt)
			if a.switcher.Open || tt.Focused("Jump to") {
				t.Fatal("first dismissal did not close the switcher")
			}
		})
	}
}

func TestKeyboardSwitcherAfterClosingThreadEditor(t *testing.T) {
	a, ts, _ := thrApp(t)
	a.src = &threadEditSource{actSource{timeline: ts.timeline}}
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1600, 800)
	settle(tt)
	openThread := func() {
		t.Helper()
		if err := tt.Click("Open the thread: 2 replies"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	openThread()
	ev := ts.tl[len(ts.tl)-1]
	msg, ok := tt.Find(ev.Body)
	if !ok {
		t.Fatal("threaded reply is missing")
	}
	tt.RightClickAt(msg.X+msg.W/2, msg.Y+msg.H/2)
	if err := tt.ChooseMenuItem("Edit"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	wantKeyboardFocus(t, tt, "Edit message")
	tt.Type(" still unsaved")
	text := a.edit.st.Text
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if a.switcher.Open || !tt.Focused("Edit message") {
		t.Fatal("switcher interrupted the mounted editor")
	}
	if err := tt.Click("Close the panel"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, ok := tt.Find("Edit message"); ok || a.panel != panelNone {
		t.Fatal("thread editor did not unmount")
	}
	tt.Move(0, 0)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	if !a.switcher.Open || !tt.Focused("Jump to") {
		t.Fatal("unmounted thread editor blocked the switcher")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.switcher.Open {
		t.Fatal("Escape did not close the switcher")
	}
	openThread()
	if a.edit == nil || a.edit.st.Text != text {
		t.Fatal("closing and reopening the thread lost the unsaved edit")
	}
}

func TestKeyboardSwitcherWorksAfterLeavingComposer(t *testing.T) {
	for _, surface := range []string{"picker", "edit"} {
		t.Run(surface, func(t *testing.T) {
			a, src, r := actApp(t)
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			a.pick = picker.New(nil)
			a.openPeople()
			tt := ui.NewTester(a.View, 1100, 780)
			settle(tt)
			ev := model.Event{ID: "$mine", Room: r.ID, Sender: a.src.Me().ID, Kind: model.EventText, Body: "original"}
			src.timeline.tl = append(src.timeline.tl, ev)
			a.open(r.ID)
			settle(tt)
			if surface == "picker" {
				if err := tt.Click("Emoji"); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				wantKeyboardFocus(t, tt, "Find the perfect emoji")
			} else {
				tt.Key(0, ui.KeyUp)
				settle(tt)
				wantKeyboardFocus(t, tt, "Edit message")
			}
			if runtime.GOOS == "darwin" {
				tt.Key(ui.Cmd, ui.KeyBracketLeft)
			} else {
				tt.Key(ui.Alt, ui.KeyLeft)
			}
			settle(tt)
			if a.view != viewPeople {
				t.Fatal("Back did not return to People")
			}
			tt.Key(ui.Cmd, ui.KeyK)
			settle(tt)
			if !a.switcher.Open {
				t.Fatal("an unmounted composer surface blocked the switcher")
			}
		})
	}
}

func TestKeyboardHelpMatchesCompactBindings(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.open("!dm-alex")
	tt := ui.NewTester(a.View, 700, 780)
	settle(tt)
	if !a.narrow {
		t.Fatal("need the compact layout")
	}
	tt.Key(ui.Cmd, ui.KeyI)
	settle(tt)
	if a.unreadPopup.open || a.view != viewRoom {
		t.Fatal("the fixture unexpectedly dispatched the wide Inbox shortcut")
	}
	tt.Key(testWorkflowMods, ui.KeyG)
	settle(tt)
	if !a.keyboardHelp || !tt.HasText("Quick switcher") {
		t.Fatal("the compact shortcut reference did not open")
	}
	for _, label := range []string{"Unread inbox", "Unread Inbox (alternate): " + inboxAlias.label(), "Next pane", "Pinned messages"} {
		if tt.HasText(label) {
			t.Fatalf("compact reference advertised an unavailable shortcut: %s", label)
		}
	}
}
