package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
	"slopement/picker"
)

func TestQuickReactionsPreferTheMostUsedEmoji(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	if got := a.quickReactions(); !reflect.DeepEqual(got, []string{"👍", "❤️", "😂"}) {
		t.Fatalf("by default: %v", got)
	}
	a.pick.UsedReaction("🔥")
	a.pick.UsedReaction("🎉")
	if got := a.quickReactions(); !reflect.DeepEqual(got, []string{"🎉", "🔥", "👍"}) {
		t.Fatalf("after two: %v", got)
	}
	a.pick.UsedReaction("👍")
	a.pick.UsedReaction("🔥")
	a.pick.UsedReaction("🎉")
	a.pick.UsedReaction("🚀")
	if got := a.quickReactions(); !reflect.DeepEqual(got, []string{"🎉", "🔥", "🚀"}) {
		t.Fatalf("frequency first, recency breaking ties: %v", got)
	}
	// Enough custom uses to outrank the leaders if incorrectly counted.
	for range 3 {
		a.pick.UsedReaction("mxc://x/wave")
	}
	if got := a.quickReactions(); !reflect.DeepEqual(got, []string{"🎉", "🔥", "🚀"}) {
		t.Fatalf("using a custom emoji changed the ranking: %v", got)
	}
	// Kept for the next run.
	b := New(mock.New(time.Now()), picker.New(nil))
	if got := b.quickReactions(); !reflect.DeepEqual(got, []string{"🎉", "🔥", "🚀"}) {
		t.Fatalf("ranking did not survive restart: %v", got)
	}
}

func TestQuickReactionsKeepLegacyRecentsAsTies(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	config, err := os.UserConfigDir() // under HOME on a Mac
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "slopement")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "picker.json"), []byte(`{"recent_reactions":["🚀","🔥"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(mock.New(time.Now()), picker.New(nil))
	if got := a.quickReactions(); !reflect.DeepEqual(got, []string{"🚀", "🔥", "👍"}) {
		t.Fatalf("legacy order was lost: %v", got)
	}
	a.pick.UsedReaction("🔥")
	a.pick.UsedReaction("🎉")
	b := New(mock.New(time.Now()), picker.New(nil))
	if got := b.quickReactions(); !reflect.DeepEqual(got, []string{"🔥", "🎉", "🚀"}) {
		t.Fatalf("legacy ranking was not updated and saved: %v", got)
	}
}

func TestPickerReactionDoesNotCountTakingOneBack(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	room := "!crit"
	events := m.Timeline(room)
	last := events[len(events)-1].ID
	m.React(room, last, "🔥") // same user added it from another device
	a.reactTo = last
	a.react(room, a.reactTo, "🔥")
	if got := a.quickReactions(); !reflect.DeepEqual(got, []string{"👍", "❤️", "😂"}) {
		t.Fatalf("a reaction removed from the picker changed the ranking: %v", got)
	}
	a.react(room, a.reactTo, "🔥")
	if got := a.quickReactions(); got[0] != "🔥" {
		t.Fatalf("reaction newly added from the picker was not counted: %v", got)
	}
}

func TestQuickReactionToolbarShowsFrequencyOrder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, _, room := actApp(t)
	a.pick = picker.New(nil)
	for _, key := range []string{"🎉", "🔥", "🎉", "🔥", "🎉", "🚀"} {
		a.pick.UsedReaction(key)
	}
	for _, theme := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		t.Run(theme.name, func(t *testing.T) {
			a.open(room.ID)
			tt := ui.NewTesterWith(a.View, 1100, 700, ui.TesterOptions{Dark: theme.dark})
			settle(tt)
			msg, ok := tt.Find("message number 28")
			if !ok {
				t.Fatal("the test message is not drawn")
			}
			tt.Move(msg.X+msg.W/2, msg.Y+msg.H/2)
			settle(tt)
			last := float32(-1)
			for _, key := range []string{"🎉", "🔥", "🚀"} {
				button, ok := tt.AccessByRole(ui.RoleButton, "React "+key)
				if !ok || button.Bounds.X <= last || button.Bounds.W <= 0 || button.Bounds.Y < 0 {
					t.Fatalf("quick reaction %s not shown in order: %+v", key, button.Bounds)
				}
				last = button.Bounds.X
			}
			snap(t, "quick-reactions-"+theme.name, tt)
		})
	}
}

func TestToolbarReactionCountsOnlyAnAddition(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	room, msg := "!crit", m.Timeline("!crit")[0]
	m.React(room, msg.ID, "🔥")
	// Cache a real row value backed by the mock's live reaction slice.
	msg = m.Timeline(room)[0]
	a.messageAct(room, msg, nil, kit.MessageAction{React: "🔥"})
	if got := a.quickReactions(); got[0] != "👍" {
		t.Fatalf("taking a reaction back changed the ranking: %v", got)
	}
	a.messageAct(room, m.Timeline(room)[0], nil, kit.MessageAction{React: "🔥"})
	if got := a.quickReactions(); got[0] != "🔥" {
		t.Fatalf("adding a reaction did not count: %v", got)
	}
}

func TestQuickToolbarTogglesMockReactionAndPersistsOnlyAdds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	a := New(m, picker.New(nil))
	a.open("!dm-alex")
	// Alex's heart is already present. Seed a competing emoji to detect a
	// removal incorrectly changing recency, even across a picker restart.
	a.pick.UsedReaction("❤️")
	a.pick.UsedReaction("🔥")
	tt := ui.NewTester(a.View, 1200, 950)
	settle(tt)
	msg, ok := tt.Find("yes!! 10:00 works")
	if !ok {
		t.Fatal("mock message missing")
	}
	hover := func() {
		tt.Move(msg.X+msg.W/2, msg.Y+msg.H/2)
		settle(tt)
	}
	hover()
	if err := tt.Click("React ❤️"); err != nil {
		t.Fatal(err)
	}
	hover()
	if got := m.Timeline("!dm-alex")[2].Reactions[0]; !got.Mine || got.Count != 2 || len(got.People) != 2 || got.People[1].Sender != m.Me().ID {
		t.Errorf("adding through the toolbar did not include the current reactor: %+v", got)
	}
	remove, ok := tt.AccessByRole(ui.RoleButton, "Remove reaction ❤️")
	if !ok || !remove.Checked {
		t.Fatal("selected quick reaction doesn't advertise removal or its pressed state")
	}
	snap(t, "mock-quick-reaction-selected", tt)
	if got := picker.New(nil).TopReactions(2); !reflect.DeepEqual(got, []string{"❤️", "🔥"}) {
		t.Fatalf("addition did not lead the reopened ranking: %v", got)
	}
	a.pick.UsedReaction("🔥") // tie again, with fire most recent
	tt.Move(remove.Bounds.X+remove.Bounds.W/2, remove.Bounds.Y+remove.Bounds.H/2)
	settle(tt)
	if err := tt.Click(remove.Name); err != nil {
		t.Fatal(err)
	}
	if got := m.Timeline("!dm-alex")[2].Reactions[0]; got.Mine || got.Count != 1 || len(got.People) != 1 || got.People[0].Sender != "@alex:example.com" {
		t.Fatalf("taking back a reaction should leave only the other author: %+v", got)
	}
	reopened := New(m, picker.New(nil))
	if got := reopened.quickReactions(); !reflect.DeepEqual(got, []string{"🔥", "❤️", "👍"}) {
		t.Fatalf("reopened ranking did not preserve additions only: %v", got)
	}
}

type reactionOutsideTimeline struct{ *mock.Source }

func (s reactionOutsideTimeline) Timeline(string) []model.Event { return nil }

func TestPickerCountsAnAdditionOutsideTheVisibleTimeline(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(reactionOutsideTimeline{m}, picker.New(nil))
	a.reactTo = m.Timeline("!crit")[0].ID
	a.react("!crit", a.reactTo, "🔥")
	if got := a.quickReactions(); got[0] != "🔥" {
		t.Fatalf("reaction accepted by the source was not counted: %v", got)
	}
}
