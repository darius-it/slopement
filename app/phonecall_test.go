package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func TestPhoneCanJoinAnOngoingCall(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	a := testApp()
	a.open("!sync") // the mock's weekly-sync room has an ongoing call
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	if err := tt.Click("Join"); err != nil {
		t.Fatalf("the ongoing call is not joinable from the banner: %v", err)
	}
	settle(tt)
	if a.inCall != "!sync" || !tt.HasText("Leave call") {
		t.Fatal("joining did not show the call controls")
	}
	snap(t, "phone-call-controls", tt)
	if err := tt.Click("Leave call"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.inCall != "" || tt.HasText("Leave call") {
		t.Fatal("the call controls stayed after leaving")
	}
}

func TestPhoneCanReturnToACallFromChats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	a := testApp()
	a.open("!dm-alex")
	a.inCall = a.room
	a.callSess = &callSession{room: a.room, status: "Joining…"}
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.pushed || !tt.HasText("In a call · Alex Rivera") {
		t.Fatal("the call could no longer be reached from Chats")
	}
	snap(t, "phone-return-to-call", tt)
	if err := tt.Click("Return"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.pushed || !tt.HasText("Joining…") {
		t.Fatal("return did not reopen the ongoing session")
	}
	tt.SetSize(390, 238)
	settle(tt)
	r, ok := tt.Find("Cancel")
	if !ok || r.H < kit.TouchTarget || r.Y+r.H > 238 {
		t.Fatalf("call cancellation is out of reach in a short window: %+v", r)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.inCall != "" || a.callSess != nil {
		t.Fatal("cancellation did not end the pending call")
	}
}

func TestRotatingPhoneKeepsCallControlsAboveComposer(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	a := testApp()
	a.nav = kit.NavTabs
	a.open("!sync")
	a.draft(a.room).Text = "A draft that should still be here."
	tt := ui.NewTester(a.View, 410, 850)
	settle(tt)
	if err := tt.Click("Join"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// Landscape can use the wide shell even while the keyboard and system
	// bars leave too little height for a desktop-sized call panel.
	const keyboardTop = 303
	tt.SetSize(914, 411)
	tt.SetInsets(45, 48, 411-keyboardTop, 0)
	send, ok := tt.Find("Send")
	leave, _ := tt.Find("Leave call")
	// Allow subpixel rounding in the Tester's bounds.
	if !ok || send.H+0.01 < kit.TouchTarget || send.Y+send.H > keyboardTop || leave.H+0.01 < kit.TouchTarget || leave.Y+leave.H > send.Y {
		t.Fatalf("wide phone call and composer do not fit above the keyboard: leave %+v, send %+v", leave, send)
	}
	snap(t, "phone-landscape-call-keyboard", tt)
	tt.SetInsets(45, 48, 0, 0)
	restored, ok := tt.Find("Leave call")
	if !ok || restored.Y-leave.Y < kit.TouchTarget {
		t.Fatalf("the call panel did not grow back after closing the keyboard: before %+v, after %+v", leave, restored)
	}
	tt.SetInsets(0, 0, 0, 0)
	tt.SetSize(860, 283)
	settle(tt)
	input, ok := tt.Find("Message #weekly-sync")
	if !ok || input.Y+input.H > 283 {
		t.Fatalf("composer is clipped in landscape: %+v", input)
	}
	snap(t, "phone-landscape-call", tt)
	leave, ok = tt.Find("Leave call")
	if !ok || leave.H < kit.TouchTarget || leave.Y+leave.H > input.Y {
		t.Fatalf("hang-up is clipped by the landscape composer: leave %+v, input %+v", leave, input)
	}
	if err := tt.Click("Leave call"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.inCall != "" {
		t.Fatal("the landscape hang-up button did not leave the call")
	}
}

func TestPhoneKeepsCallAndComposerAboveKeyboard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	for _, kind := range []string{"preview", "joining"} {
		t.Run(kind, func(t *testing.T) {
			a := testApp()
			a.open("!sync")
			a.draft(a.room).Text = "A draft that should remain reachable."
			tt := ui.NewTester(a.View, 390, 500)
			settle(tt)
			label := "Leave call"
			if kind == "joining" {
				a.inCall = a.room
				a.callSess = &callSession{room: a.room, status: "Joining…"}
				label = "Cancel"
			} else if err := tt.Click("Join"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			const keyboardTop = 245
			tt.SetInsets(24, 0, 500-keyboardTop, 0)
			settle(tt)
			input, found := tt.Find("Message")
			if !found || input.H == 0 || input.Y+input.H > keyboardTop {
				t.Fatalf("composer is behind the keyboard: %+v", input)
			}
			control, found := tt.Find(label)
			if !found || control.H < kit.TouchTarget || control.Y+control.H > input.Y {
				t.Fatalf("call control is out of reach: %+v (composer %+v)", control, input)
			}
			if kind == "preview" && tt.HasText(a.src.Me().Name) {
				t.Fatal("the tall participant tile still crowds the call controls")
			}
			snap(t, "phone-call-keyboard-"+kind, tt)
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.inCall != "" {
				t.Fatal("could not leave the call while the keyboard was shown")
			}
		})
	}
}
