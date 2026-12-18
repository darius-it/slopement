package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
)

// TestDemoChatRenders draws the mock account's busiest DM (replies, a
// mention, reactions, a GIF) in both themes, to look at the timeline's
// spacing and emphasis with SNAP_DIR set.
func TestDemoChatRenders(t *testing.T) {
	for _, theme := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		t.Run(theme.name, func(t *testing.T) {
			src := mock.New(time.Now())
			src.Realistic(time.Now())
			a := New(src, nil)
			a.nav = kit.NavRail
			a.open("!dm-alex")
			tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Dark: theme.dark})
			settle(tt)
			if len(a.rowPanics) != 0 {
				t.Fatalf("rows panicked: %v", a.rowPanics)
			}
			snap(t, "demo-chat-"+theme.name, tt)
		})
	}
}
