package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
	"slopement/picker"
)

func TestGripDoesNotReachIntoTheCallPreview(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	a.nav = kit.NavRail
	tt := ui.NewTesterWith(a.View, 1300, 1000, ui.TesterOptions{Dark: true})
	settle(tt)
	a.open("!crit")
	settle(tt)
	room, _ := a.src.Room("!crit")
	a.joinCall(room)
	a.callHeight = 440
	settle(tt)

	grip, ok := tt.Find("Resize the call")
	if !ok {
		t.Fatal("no grip under the call")
	}
	x := grip.X + grip.W/2
	t.Logf("grip box: y=%.0f h=%.0f", grip.Y, grip.H)
	for _, above := range []float32{2, 6, 10, 16, 24, 32, 44, 60, 90} {
		y := grip.Y - above // above the grip: inside the call box
		a.callHeight = 440
		tt.Move(x, y)
		cur := tt.Cursor()
		tt.Press(x, y)
		for i := 1; i <= 5; i++ {
			tt.Move(x, y+float32(i)*8)
		}
		tt.Release(x, y+40)
		settle(tt)
		moved := a.callHeight != 440
		t.Logf("%.0f px above the grip: cursor %v, height changed %v", above, cur, moved)
		if moved || cur == ui.CursorResizeNS {
			t.Errorf("the grip takes presses %.0f px above itself, inside the call box", above)
		}
	}
}
