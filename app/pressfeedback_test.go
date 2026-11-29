package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// What a finger presses answers while it is held: the phone's tabs, which
// have no hover to fall back on, draw differently under a press (snapshots
// with SNAP_DIR).
func TestPhoneTabAnswersThePress(t *testing.T) {
	a := testApp()
	a.pushed = false
	tt := ui.NewTester(a.View, 400, 800)
	settle(tt)
	tab, ok := tt.Find("People")
	if !ok {
		t.Fatalf("no People tab (texts: %v)", tt.Texts())
	}
	// Beside the icon, where only the tab's own background is.
	x, y := tab.X+tab.W/2-30, tab.Y+tab.H/2
	before := tt.Image().At(int(x), int(y))
	tt.FingerDown(x, y)
	settle(tt)
	tt.Advance(300 * time.Millisecond) // the color's fade
	settle(tt)
	snap(t, "phone-tab-pressed", tt)
	if after := tt.Image().At(int(x), int(y)); after == before {
		t.Errorf("the pressed tab looks as it did: %v", after)
	}
	tt.FingerUp(x, y)
}
