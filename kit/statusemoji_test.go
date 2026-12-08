package kit

import (
	"testing"
	"time"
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
	if got.Emoji != "" || got.Text != "Heads down" {
		t.Errorf("status = %+v, want text only", got)
	}
}
