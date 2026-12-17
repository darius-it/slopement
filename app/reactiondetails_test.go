package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

func TestReactionTooltipShowsNamesAndTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	when := time.Now().Add(-time.Hour).Truncate(time.Minute)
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
		if !strings.Contains(item.Name, "Alex Rivera") || !strings.Contains(item.Name, when.Format("15:04")) {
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
	if !tt.HasText("Alex Rivera — " + fullTime(when, a.now)) {
		t.Fatal("hover did not reveal the reaction details")
	}
	snap(t, "reaction-details", tt)
}
