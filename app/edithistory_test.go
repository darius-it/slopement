package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

type editHistorySource struct{ model.Source }

func (editHistorySource) MessageEdits(_, _ string, done func([]model.MessageVersion, string)) {
	done([]model.MessageVersion{{Body: "old words"}, {Body: "new words"}}, "")
}

func TestEditHistoryFromMessageMenu(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	src.tl = append(src.tl, model.Event{ID: "$edited", Room: room.ID, Sender: room.Partner,
		Kind: model.EventText, Body: "new words", Edited: true})
	a.src = editHistorySource{src}
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	msg, ok := tt.Find("new words")
	if !ok {
		t.Fatal("edited message is not visible")
	}
	tt.RightClickAt(msg.X+msg.W/2, msg.Y+msg.H/2)
	if err := tt.ChooseMenuItem("View edit history"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Edit history") || !tt.HasText("Original") || !tt.HasText("old words") {
		t.Fatal("edit history dialog did not show the original")
	}
	snap(t, "edit-history", tt)
}
