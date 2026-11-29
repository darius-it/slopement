package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// felt records the haptics a test would have felt.
func felt(t *testing.T) *[]string {
	t.Helper()
	got := &[]string{}
	oldLight, oldError := hapticLight, hapticError
	hapticLight = func() { *got = append(*got, "light") }
	hapticError = func() { *got = append(*got, "error") }
	t.Cleanup(func() { hapticLight, hapticError = oldLight, oldError })
	return got
}

// Picking a community up ticks once, however far it is then dragged.
func TestPickingACommunityUpTicks(t *testing.T) {
	got := felt(t)
	a := testApp()
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1300, 800)
	settle(tt)
	cms := a.communities()
	x1, y1 := centerOf(t, tt, cms[0].Name)
	x2, y2 := centerOf(t, tt, cms[1].Name)
	tt.Press(x1, y1)
	tt.Frame()
	if len(*got) != 0 {
		t.Fatalf("a press alone: %v", *got)
	}
	for i := 1; i <= 8; i++ {
		f := float32(i) / 8
		tt.Move(x1+(x2-x1)*f, y1+(y2-y1)*f)
		tt.Frame()
	}
	tt.Release(x2, y2)
	settle(tt)
	if len(*got) != 1 {
		t.Fatalf("a drag: %v", *got)
	}
}

// A recording ticks as it starts and as the user bins it, not when it is sent
// or dropped by leaving the chat.
func TestVoiceHaptics(t *testing.T) {
	got := felt(t)
	mic := &fakeMic{}
	a, _, room, tt := voiceApp(t, mic)
	a.startVoice(room.ID)
	mic.speak(2)
	settle(tt)
	if len(*got) != 1 {
		t.Fatalf("start: %v", *got)
	}
	if err := tt.Click("Cancel recording"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(*got) != 2 {
		t.Fatalf("cancel: %v", *got)
	}
	a.startVoice(room.ID)
	a.view = viewPeople
	settle(tt)
	if len(*got) != 3 { // only its start
		t.Fatalf("leaving: %v", *got)
	}
}

// A message that fails while its room is on screen is felt once; one that had
// failed before is not, and failing again after another try is.
func TestFailedSendHaptic(t *testing.T) {
	got := felt(t)
	a := testApp()
	me := a.src.Me().ID
	row := func(id string, failed bool) []trow {
		ev := model.Event{ID: id, Sender: me, Failed: failed}
		return []trow{{key: id, ev: &ev}}
	}
	a.failStep("r", row("old", true))
	a.failStep("r", row("old", true))
	if len(*got) != 0 {
		t.Fatalf("an old failure: %v", *got)
	}
	a.failStep("r", row("new", false))
	a.failStep("r", row("new", true))
	a.failStep("r", row("new", true))
	if len(*got) != 1 || (*got)[0] != "error" {
		t.Fatalf("a new failure: %v", *got)
	}
	a.failStep("r", row("new", false)) // tried again
	a.failStep("r", row("new", true))
	if len(*got) != 2 {
		t.Fatalf("failed again: %v", *got)
	}
}
