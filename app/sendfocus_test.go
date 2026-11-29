package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Sending with the button leaves the user typing in the open room: nothing
// the app does on a send takes the keyboard away.
func TestSendButtonKeepsTyping(t *testing.T) {
	for _, w := range []int{390, 1200} {
		a := testApp()
		a.open("!dm-alex")
		a.pushed = true
		tt := ui.NewTester(a.View, w, 800)
		settle(tt)
		a.draft(a.room).Focus()
		settle(tt)
		tt.Type("first one")
		settle(tt)
		if err := tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		tt.Type("second")
		settle(tt)
		if got := a.draft(a.room).DraftText(); got != "second" {
			t.Errorf("width %d: the field holds %q after sending", w, got)
		}
	}
}
