package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/model"
	"slopement/model/mock"
)

func TestMockEditFromComposerAndMessageMenu(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	src := a.src.(*mock.Source)
	a.open("!dm-alex")
	src.Send("!dm-alex", "editable smoke test message", "")
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	tt.Key(0, ui.KeyUp)
	settle(tt)
	if !tt.HasText("Save") {
		t.Fatal("Up in the empty mock composer did not open the inline editor")
	}
	tt.Type("!")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	msg, ok := tt.Find("editable smoke test message!")
	if !ok {
		t.Fatal("Enter did not save the edited message")
	}
	tt.RightClickAt(msg.X+msg.W/2, msg.Y+msg.H/2)
	if err := tt.ChooseMenuItem("Edit"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Save") {
		t.Fatal("Edit from the message menu did not open the inline editor")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("Save") || !tt.HasText("editable smoke test message!") {
		t.Fatal("Escape did not cancel the edit")
	}
}

// ↑ in an empty composer edits the last message of yours that can be edited,
// passing over one still sending, one that failed, and other people's.
func TestEditLastPicksTheLastEditableOfMine(t *testing.T) {
	a, src, room := actApp(t)
	me := a.src.Me().ID
	src.timeline.tl = append(src.timeline.tl,
		model.Event{ID: "$mine-old", Room: room.ID, Sender: me, Kind: model.EventText, Body: "first"},
		model.Event{ID: "$mine-new", Room: room.ID, Sender: me, Kind: model.EventText, Body: "the last one"},
		model.Event{ID: "$theirs", Room: room.ID, Sender: "@kai:example.org", Kind: model.EventText, Body: "not mine"},
		model.Event{ID: "$sending", Room: room.ID, Sender: me, Kind: model.EventText, Body: "on its way", Pending: true},
		model.Event{ID: "$failed", Room: room.ID, Sender: me, Kind: model.EventText, Body: "nope", Failed: true},
	)
	a.editLast(room.ID)
	if a.edit == nil {
		t.Fatal("nothing is being edited")
	}
	st := &a.edit.st
	if st.Editing != "$mine-new" || st.Text != "the last one" {
		t.Fatalf("editing %q with %q", st.Editing, st.Text)
	}
}
