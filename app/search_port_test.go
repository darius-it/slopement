package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func TestSearchBackDoesNotReplayLatestOrLoseItsScope(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, layout := range []struct {
		name  string
		width int
	}{
		{"desktop", 1280}, {"compact", 390},
	} {
		t.Run(layout.name, func(t *testing.T) {
			src := notificationFixture()
			src.room.Community = "!design"
			source := threadSearchSource{notificationThreadSource{src}}
			a := New(source, nil)
			a.nav = kit.NavTabs
			var receipt func()
			a.afterInput = func(f func()) { receipt = f }
			tt := ui.NewTester(a.View, layout.width, 800)
			settle(tt)
			const origin = "!dm-alex"
			clickReadIntent(t, tt, "Alex Rivera")
			if receipt == nil || len(src.reads) != 0 {
				t.Fatal("fixture did not hold an explicit latest read")
			}
			oldReceipt := receipt
			receipt = nil
			tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
			settle(tt)
			oldReceipt()
			tt.Type("number 25")
			settle(tt)
			who, _ := source.Person(src.events[25].Sender)
			clickReadIntent(t, tt, "Go to the message from "+who.Name)
			if !a.showingRoom(src.room.ID) || !tt.HasText(src.events[25].Body) || a.flash != src.events[25].ID || len(src.reads) != 0 {
				t.Fatalf("result did not passively visit its exact target: room %q flash %q reads %v", a.room, a.flash, src.reads)
			}
			tt.Key(0, ui.KeyBack)
			settle(tt)
			if a.view != viewSearch || !tt.HasText("Go to the message from "+who.Name) {
				t.Fatal("first Back did not restore Search with its result")
			}
			tt.Key(0, ui.KeyBack)
			settle(tt)
			if !a.showingRoom(origin) || a.community != "" || a.tab != 0 || a.phoneTab != 0 || len(src.reads) != 0 || receipt != nil {
				t.Fatalf("second Back changed the origin or acknowledged it: room %q scope %q tab %d phone tab %d reads %v queued=%t", a.room, a.community, a.tab, a.phoneTab, src.reads, receipt != nil)
			}
		})
	}
}
