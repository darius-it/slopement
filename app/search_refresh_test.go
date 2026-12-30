package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

func TestSearchFailedRefreshKeepsHitsAndScroll(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, width := range []int{390, 1100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := testApp()
			s := &heldSearch{Source: &crawlSource{Source: a.src}}
			a.src = s
			a.openSearch("lunch")
			tt := ui.NewTester(a.View, width, 650)
			settle(tt)
			var hits []model.SearchHit
			for i := range 30 {
				hits = append(hits, model.SearchHit{Room: "!enc1", Event: fmt.Sprintf("$%d", i), Sender: a.src.Me().ID,
					Body: fmt.Sprintf("lunch result %02d", i), Time: time.Unix(int64(4000-i), 0)})
			}
			s.replies[0](hits, true, "")
			settle(tt)
			x := float32(width - 100)
			tt.Scroll(x, 320, 0, 520)
			settle(tt)
			label := "lunch result 15"
			before, ok := tt.Find(label)
			if !ok || before.H <= 0 || before.Y < 100 || before.Y+before.H > 650 {
				t.Fatalf("fixture did not scroll the result into view: %+v", before)
			}
			snap(t, fmt.Sprintf("search-results-%d", width), tt)
			// The real history progress callback causes a refresh. Scroll to
			// reach the footer, then return to the previous scroll point.
			tt.Scroll(x, 320, 0, 2000)
			settle(tt)
			clickSearchControl(t, tt, "Search further back")
			tt.Scroll(x, 320, 0, -2000)
			tt.Scroll(x, 320, 0, 520)
			settle(tt)
			before, ok = tt.Find(label)
			if !ok || before.H <= 0 || before.Y < 100 || before.Y+before.H > 650 {
				t.Fatalf("fixture did not return to the result: %+v", before)
			}
			s.pages[0](false, true)
			settle(tt)
			if len(s.replies) != 2 || s.queries[1].Words != "lunch" {
				t.Fatalf("no same-query refresh: %v", s.queries)
			}
			assertRetained := func(stage string) {
				t.Helper()
				got, ok := tt.Find(label)
				if len(a.srch.Hits) != len(hits) || !ok || got != before {
					t.Errorf("%s: %d hits, result at %+v, wanted %d hits at %+v", stage, len(a.srch.Hits), got, len(hits), before)
				}
			}
			s.replies[1](hits[:1], false, "")
			settle(tt)
			assertRetained("partial")
			s.replies[1](hits[:1], true, "The server could not be searched")
			settle(tt)
			assertRetained("failure")
			if !tt.HasText("The server could not be searched") {
				t.Error("failure was not reported")
			}
			s.pages[0](true, false)
			settle(tt)
			s.replies[2](hits[1:3], true, "")
			settle(tt)
			if len(a.srch.Hits) != 2 || a.srch.Hits[0].Event != hits[1].Event {
				t.Fatal("successful refresh did not replace the old results")
			}
		})
	}
}

func TestFindFailedRefreshKeepsCurrentMatch(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	a := testApp()
	r, tl := longTimeline(a, 45)
	s := &heldSearch{Source: timeline{a.src, tl}}
	a.src = s
	a.open(r.ID)
	tt := ui.NewTester(a.View, 1100, 650)
	settle(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	settle(tt)
	tt.Type("message")
	settle(tt)
	hits := []model.SearchHit{
		{Room: r.ID, Event: tl[30].ID, Body: tl[30].Body, Time: tl[30].Time},
		{Room: r.ID, Event: tl[10].ID, Body: tl[10].Body, Time: tl[10].Time},
	}
	s.replies[0](hits, true, "")
	settle(tt)
	clickSearchControl(t, tt, "Older match")
	before, ok := tt.Find(tl[10].Body)
	if !ok || !tt.HasText("2 of 2") {
		t.Fatal("fixture did not select the second match")
	}
	s.pages[0](false, true)
	settle(tt)
	for _, final := range []bool{false, true} {
		err := ""
		if final {
			err = "The server could not be searched"
		}
		s.replies[1](hits[:1], final, err)
		settle(tt)
		got, ok := tt.Find(tl[10].Body)
		if !tt.HasText("2 of 2") || a.find.Cur != hits[1].Event || !ok || before != got {
			t.Errorf("final=%v: current match %q at %+v, wanted %q at %+v", final, a.find.Cur, got, hits[1].Event, before)
		}
	}
}
