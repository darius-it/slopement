package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model"
	"slopement/model/mock"
)

func TestMockReactionAuthorsOnHoverAndKeyboardFocus(t *testing.T) {
	for _, width := range []int{1200, 390} {
		name := "desktop"
		if width == 390 {
			name = "narrow"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			now := time.Now()
			src := mock.New(now)
			a := New(src, nil)
			a.open("!dm-alex")
			a.pushed = true
			tt := ui.NewTester(a.View, width, 950)
			settle(tt)
			who := "Alex Rivera — " + now.Add(-8*time.Minute).Local().Format("02.01.06, 15:04")
			shown := func() bool {
				bounds, ok := tt.Find(who) // exact tooltip text, not the chip's accessible label
				return ok && bounds.W > 0 && bounds.H > 0
			}
			var chip ui.AccessInfo
			for _, item := range tt.AccessAll() {
				if item.Role == ui.RoleButton && !item.Offscreen && strings.HasPrefix(item.Name, "❤️ 1") {
					chip = item
					break
				}
			}
			if chip.Name == "" {
				t.Fatal("mock heart reaction is not visible")
			}
			if shown() {
				t.Fatal("details shown before hover")
			}
			tt.Move(chip.Bounds.X+chip.Bounds.W/2, chip.Bounds.Y+chip.Bounds.H/2)
			settle(tt)
			if !shown() {
				t.Fatalf("hover did not reveal Alex's name and time; reaction label: %q", chip.Name)
			}
			snap(t, "mock-reaction-authors-"+name, tt)
			tt.Move(1, 1)
			settle(tt)
			if shown() {
				t.Fatal("details stayed visible after the pointer left")
			}
			for i := 0; i < 100 && !tt.Focused(chip.Name); i++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused(chip.Name) || !shown() {
				t.Fatal("tabbing to the reaction did not reveal the author")
			}
			tt.Key(0, ui.KeyTab)
			settle(tt)
			if shown() {
				t.Fatal("details stayed visible after keyboard focus left")
			}
		})
	}
}

func TestReactionTooltipShowsNamesAndTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	when := time.Date(2026, time.January, 2, 9, 5, 0, 0, time.Local)
	const details = "Alex Rivera — 02.01.26, 09:05\nsomebody"
	src.tl = append(src.tl, model.Event{ID: "$reacted", Room: room.ID, Kind: model.EventText, Body: "a reaction example",
		Sender: room.Partner, Time: when, Reactions: []model.Reaction{{Key: "👍", Count: 2, People: []model.ReactionPerson{
			{Sender: room.Partner, Timestamp: when.UnixMilli()}, {Sender: "@somebody:example.org"},
		}}}})
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	var found bool
	for _, item := range tt.AccessAll() {
		if item.Offscreen || !strings.HasPrefix(item.Name, "👍 2:") {
			continue
		}
		if !strings.Contains(item.Name, "Alex Rivera — 02.01.26, 09:05") {
			t.Fatalf("reaction label lacks names or time: %q", item.Name)
		}
		tt.Move(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
		found = true
		break
	}
	if !found {
		t.Fatal("reaction details were not available")
	}
	settle(tt)
	if _, ok := tt.Find(details); !ok {
		t.Fatal("hover did not reveal the reaction details")
	}
	snap(t, "reaction-details", tt)
}
