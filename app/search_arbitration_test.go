package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

func TestFindReplyCannotSupersedeExplicitLatest(t *testing.T) {
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, order := range []string{"pending receipt", "already acknowledged"} {
		t.Run(order, func(t *testing.T) {
			src := notificationFixture()
			target := src.events[25]
			s := &heldSearch{Source: src}
			a := New(s, nil)
			a.openInboxRoom(src.room.ID, openRoomPassively)
			tt := ui.NewTester(a.View, 390, 760)
			settle(tt)
			var receipt func()
			a.afterInput = func(f func()) { receipt = f }
			a.listState(src.room.ID).ScrollTo(35, ui.Start)
			settle(tt)
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Type("number 25")
			settle(tt)
			if len(s.replies) != 1 {
				t.Fatal("fixture must hold one Find response")
			}
			clickSearchControl(t, tt, "Jump to latest message")
			if receipt == nil || a.unreadLatest.target != src.events[89].ID || len(src.reads) != 0 {
				t.Fatal("fixture must hold a fresh frozen-tail receipt")
			}
			if order == "already acknowledged" {
				receipt()
			}
			s.replies[0]([]model.SearchHit{{Room: src.room.ID, Event: target.ID, Body: target.Body, Time: target.Time}}, true, "")
			if order == "pending receipt" {
				receipt()
			}
			settle(tt)
			if len(src.reads) != 1 || a.flash == target.ID || !tt.HasText(src.events[89].Body) {
				t.Fatalf("late Find overtook newer explicit latest: reads=%d historical highlight=%t tail visible=%t", len(src.reads), a.flash == target.ID, tt.HasText(src.events[89].Body))
			}
			clickSearchControl(t, tt, "Older match")
			if a.flash != target.ID || !tt.HasText(target.Body) || len(src.reads) != 1 {
				t.Fatal("an explicit Find navigation should still visit its exact match without another receipt")
			}
		})
	}
}

func TestSearchHitReturnsToResultsWhenRoomIsRemoved(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, width := range []int{390, 1280} {
		src := notificationFixture()
		source := threadSearchSource{notificationThreadSource{src}}
		a := New(source, nil)
		tt := ui.NewTester(a.View, width, 760)
		a.openSearch("number 25")
		settle(tt)
		who, _ := source.Person(src.events[25].Sender)
		clickSearchControl(t, tt, "Go to the message from "+who.Name)
		if !a.inSearchHit() || a.flash != src.events[25].ID || len(src.reads) != 0 {
			t.Fatalf("%d: fixture's passive visit did not land on its exact result", width)
		}
		src.ready = false
		src.Source.MarkUnread("!dm-alex") // publish the membership change before the next frame
		settle(tt)
		if a.pushed || a.view != viewSearch || !tt.HasText("Search messages") || len(src.reads) != 0 {
			t.Fatalf("%d: removed result room stayed open: pushed=%t search=%t reads=%d", width, a.pushed, a.view == viewSearch, len(src.reads))
		}
	}
}
