package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

type heldSearch struct {
	model.Source
	queries []model.SearchQuery
	replies []func([]model.SearchHit, bool, string)
	pages   []func(bool, bool)
}

func (s *heldSearch) Search(_ context.Context, q model.SearchQuery, reply func([]model.SearchHit, bool, string)) {
	s.queries = append(s.queries, q)
	s.replies = append(s.replies, reply)
}

func (s *heldSearch) PageBack(_ context.Context, _ string, _ int, progress func(bool, bool)) {
	s.pages = append(s.pages, progress)
}

func clickSearchControl(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

func holdSearchDebounce(t *testing.T) {
	old := searchDebounce
	searchDebounce = time.Hour
	t.Cleanup(func() { searchDebounce = old })
}

func TestSearchFindRejectRepliesWhileDebouncingNewText(t *testing.T) {
	holdSearchDebounce(t)
	for _, local := range []bool{false, true} {
		name := "Search"
		if local {
			name = "Find"
		}
		t.Run(name, func(t *testing.T) {
			a := testApp()
			s := &heldSearch{Source: a.src}
			a.src = s
			a.open("!dm-alex")
			tt := ui.NewTester(a.View, 1100, 680)
			settle(tt)
			var due *time.Time
			var text *string
			var hits *[]model.SearchHit
			if local {
				tt.Key(ui.Cmd, ui.KeyF)
				due, text, hits = &a.find.dueAt, &a.find.Text, &a.find.Hits
			} else {
				tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
				due, text, hits = &a.srch.dueAt, &a.srch.Text, &a.srch.Hits
			}
			settle(tt)
			tt.Type("first")
			settle(tt)
			*due = time.Time{}
			tt.Frame()
			if len(s.replies) != 1 || s.queries[0].Words != "first" {
				t.Fatalf("first query did not start: %v", s.queries)
			}
			tt.Type(" newer")
			if *text != "first newer" || len(s.replies) != 1 {
				t.Fatalf("replacement should still be debouncing: %q, %v", *text, s.queries)
			}
			s.replies[0]([]model.SearchHit{{Room: a.room, Event: "$obsolete", Body: "stale result"}}, true, "")
			if len(*hits) != 0 || a.find.Cur == "$obsolete" {
				t.Fatal("an obsolete reply became a result while the replacement was debouncing")
			}
			*due = time.Time{}
			tt.Frame()
			if len(s.replies) != 2 || s.queries[1].Words != "first newer" {
				t.Fatalf("replacement did not start: %v", s.queries)
			}
		})
	}
}

func TestSearchDueDebounceDoesNotRunOnFilterChange(t *testing.T) {
	holdSearchDebounce(t)
	a := testApp()
	s := &heldSearch{Source: a.src}
	a.src = s
	a.openSearch("first")
	tt := ui.NewTester(a.View, 1100, 680)
	settle(tt)
	r, ok := tt.Find("Link")
	if !ok {
		t.Fatal("no Link chip")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	a.srch.dueAt = time.Time{}
	tt.Release(x, y)
	if a.srch.Text != "first has:link" || len(s.queries) != 0 {
		t.Fatalf("new filter %q, dispatched %v", a.srch.Text, s.queries)
	}
}

func TestSearchDueDebounceDoesNotRunWhenOpeningPeople(t *testing.T) {
	holdSearchDebounce(t)
	a := testApp()
	s := &heldSearch{Source: a.src}
	a.src = s
	a.openSearch("pending")
	tt := ui.NewTester(a.View, 1100, 680)
	settle(tt)
	r, ok := tt.Find("People")
	if !ok {
		t.Fatal("no People button")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	a.srch.dueAt = time.Time{}
	tt.Release(x, y)
	settle(tt)
	if a.view != viewPeople || len(s.queries) != 0 {
		t.Fatalf("leaving search for People: view %d, dispatched %v", a.view, s.queries)
	}
}

func TestSearchFindDueDebounceDoesNotRunOnDismiss(t *testing.T) {
	holdSearchDebounce(t)
	for _, how := range []string{"wide close search", "compact header search", "compact system search", "wide close find", "compact header room", "compact system room"} {
		t.Run(how, func(t *testing.T) {
			a := testApp()
			s := &heldSearch{Source: a.src}
			a.src = s
			a.open("!dm-alex")
			w := 390
			if how[:4] == "wide" {
				w = 1100
			}
			tt := ui.NewTester(a.View, w, 680)
			settle(tt)
			var due *time.Time
			if how == "wide close find" || how == "compact header room" || how == "compact system room" {
				tt.Key(ui.Cmd, ui.KeyF)
				due = &a.find.dueAt
			} else {
				tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
				due = &a.srch.dueAt
			}
			settle(tt)
			tt.Type("pending")
			if len(s.queries) != 0 {
				t.Fatal("query ran before the deadline")
			}
			label := "Back"
			if w == 1100 {
				label = "Close search"
				if how == "wide close find" {
					label = "Close find"
				}
			}
			if how == "compact system room" || how == "compact system search" {
				*due = time.Time{}
				tt.Key(0, ui.KeyBack)
			} else {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no %q control", label)
				}
				x, y := r.X+r.W/2, r.Y+r.H/2
				tt.Press(x, y)
				*due = time.Time{}
				tt.Release(x, y)
			}
			settle(tt)
			if len(s.queries) != 0 || len(s.pages) != 0 {
				t.Fatalf("dismissal dispatched work: %v, %d paging jobs", s.queries, len(s.pages))
			}
			if a.view == viewSearch || how == "wide close find" && a.find.Open || label == "Back" && how[len(how)-4:] == "room" && a.pushed {
				t.Fatal("the input did not leave the surface")
			}
		})
	}
}

func TestSearchFindRejectRepliesFromPreviousVisit(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, tc := range []struct {
		name  string
		mods  ui.Modifiers
		close string
	}{
		{"Search", ui.Cmd | ui.Shift, "Close search"},
		{"Find", ui.Cmd, "Close find"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			s := &heldSearch{Source: a.src}
			a.src = s
			a.open("!dm-alex")
			tt := ui.NewTester(a.View, 1100, 680)
			settle(tt)
			for i := range 2 {
				tt.Key(tc.mods, ui.KeyF)
				settle(tt)
				tt.Type("same")
				settle(tt)
				if len(s.replies) != i+1 {
					t.Fatalf("visit %d did not start its query: %v", i+1, s.queries)
				}
				if i == 0 {
					clickSearchControl(t, tt, tc.close)
				}
			}
			s.replies[0]([]model.SearchHit{{Room: a.room, Event: "$obsolete", Body: "stale result"}}, true, "")
			if len(a.srch.Hits) != 0 || len(a.find.Hits) != 0 {
				t.Error("a reply from the closed visit overwrote the open one")
			}
			if tc.name == "Find" {
				s.pages[0](true, false)
				settle(tt)
				if !a.find.Paging || len(s.queries) != 2 {
					t.Error("old Find page completion changed the new visit")
				}
			}
		})
	}
}

func TestSearchDoesNotContinueOldHistoryCrawl(t *testing.T) {
	old := searchDebounce
	searchDebounce = 0
	t.Cleanup(func() { searchDebounce = old })
	for _, leave := range []bool{false, true} {
		name := "edit"
		if leave {
			name = "leave"
		}
		t.Run(name, func(t *testing.T) {
			a := testApp()
			s := &heldSearch{Source: &crawlSource{Source: a.src}}
			a.src = s
			a.openSearch("first")
			tt := ui.NewTester(a.View, 1100, 680)
			settle(tt)
			clickSearchControl(t, tt, "Search further back")
			if len(s.pages) != 1 {
				t.Fatal("fixture did not start the first room")
			}
			if leave {
				clickSearchControl(t, tt, "Close search")
			} else {
				clickSearchControl(t, tt, "Search messages")
				tt.Type(" newer")
				settle(tt)
			}
			requests := len(s.queries)
			s.pages[0](true, true)
			settle(tt)
			if len(s.pages) != 1 || len(s.queries) != requests {
				t.Fatalf("abandoned crawl continued: %d rooms, queries %v", len(s.pages), s.queries)
			}
		})
	}
}
