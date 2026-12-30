package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Deleting back into a shortcode and pressing Tab at once completes what the
// field says now, in the message's own editor and in the composer. (The two
// keys arriving before a frame is built is kit's TestSuggestionsFollowAnEdit.)
func TestDeleteThenTabCompletesTheRemainingShortcode(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		width       int
		compact     bool
	}{{"inline", "Edit message", 1200, false}, {"compact", "Message", 390, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a, src := mockMessageEditApp(t, "editable sample")
			tt := ui.NewTester(a.View, tc.width, 800)
			settle(tt)
			chooseMessageEdit(t, tt, "editable sample", tc.compact)
			wantKeyboardFocus(t, tt, tc.field)
			tt.Type(" :smile:")
			tt.Key(0, ui.KeyBackspace)
			tt.Key(0, ui.KeyTab)
			settle(tt)
			st := a.draft(editEmojiRoom)
			if !tc.compact {
				st = &a.edit.st
			}
			if want := "editable sample 😄 "; st.Text != want {
				t.Fatalf("field = %q, want %q", st.Text, want)
			}
			tl := src.Timeline(editEmojiRoom)
			if got := tl[len(tl)-1].Body; got != "editable sample" {
				t.Fatalf("picking an emoji saved the edit: %q", got)
			}
		})
	}
}
