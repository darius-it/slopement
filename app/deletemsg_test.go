package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// Saving an edit with nothing left in it asks to delete the message: Cancel
// goes back to the edit, Delete takes the message with the reason given, and
// what was being written in the composer survives both.
func TestEmptiedEditAsksToDelete(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"wide", 1100, 700}, {"phone", 390, 844}} {
		t.Run(size.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			a, src, room := actApp(t)
			ev := model.Event{ID: "$mine", Room: room.ID, Sender: a.src.Me().ID, Kind: model.EventText, Body: "x"}
			src.tl = append(src.tl, ev)
			a.draft(room.ID).Text = "half a new message"
			tt := ui.NewTester(a.View, size.w, size.h)
			settle(tt)
			a.messageChoice(room.ID, ev, kit.MsgEdit)
			settle(tt)
			field := func() *kit.ComposerState {
				if a.edit != nil {
					return &a.edit.st
				}
				return a.draft(room.ID)
			}
			save := "Save"
			if a.narrow {
				save = "Send"
			}
			ask := func() {
				t.Helper()
				tt.Key(0, ui.KeyBackspace)
				settle(tt)
				if err := tt.Click(save); err != nil {
					t.Fatal(err)
				}
				settle(tt)
				if !tt.HasText("Delete this message?") {
					t.Fatal("an emptied edit did not ask to delete the message")
				}
			}
			ask()
			snap(t, size.name+"-delete-message", tt)
			if err := tt.Click("Cancel"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if tt.HasText("Delete this message?") || field().Editing != "$mine" || len(src.redacts)+len(src.edits) != 0 {
				t.Fatalf("after Cancel: editing %q, deleted %v, edited %v", field().Editing, src.redacts, src.edits)
			}

			a.editStep(room.ID, field())
			settle(tt)
			if err := tt.Click("Reason (optional)"); err != nil {
				t.Fatal(err)
			}
			tt.Type("wrong room")
			settle(tt)
			if err := tt.Click("Delete"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if len(src.redacts) != 1 || src.redacts[0] != "$mine|wrong room" || len(src.edits) != 0 {
				t.Fatalf("deleted %v, edited %v", src.redacts, src.edits)
			}
			if st := a.draft(room.ID); a.edit != nil || st.Editing != "" || st.Text != "half a new message" {
				t.Fatalf("after deleting: editing %q, draft %q", st.Editing, st.Text)
			}
		})
	}
}
