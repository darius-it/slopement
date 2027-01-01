package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A status needs no emoji: editing one without keeps it empty, and the
// draft saves as text alone.
func TestStatusDraftWithoutEmoji(t *testing.T) {
	var d StatusDraft
	d.Edit(Status{Text: "Heads down"})
	if d.Emoji != "" {
		t.Fatalf("emoji = %q, want none", d.Emoji)
	}
	got := d.Status(time.Now())
	if got.Emoji != "" || got.Text != "Heads down" || !got.Until.IsZero() {
		t.Errorf("status = %+v, want text only and no deadline by default", got)
	}
}

func TestStatusEditorDropsDeadlineThatElapsesWhileEditing(t *testing.T) {
	now := time.Now()
	deadline := now.Add(time.Minute)
	var draft StatusDraft
	draft.Edit(Status{Text: "Almost finished", Until: deadline})
	var saved Status
	tt := ui.NewTester(func(c *ui.Context) {
		if StatusEditor(c, &draft, AvatarSpec{}, "You", now).Save {
			saved = draft.Status(now)
		}
	}, 800, 600)
	if !tt.Focused("Status") || draft.Text != "Almost finished" {
		t.Fatal("the active status did not load in the editor")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	const replacement = "New draft after the deadline"
	tt.Type(replacement)
	now = deadline
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if saved != (Status{Text: replacement}) || !saved.Set(now) || draft.Open {
		t.Fatalf("saving after the retained deadline: %+v, editor open=%t", saved, draft.Open)
	}
}
