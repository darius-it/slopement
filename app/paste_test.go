package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Pasting a picture reads the clipboard after the frame, never inside it: on
// Linux the read runs an event loop of its own (#79). The picture waits in the
// room it was pasted into, beside what was already written there.
func TestPasteReadsTheClipboardAfterTheFrame(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, _, room := actApp(t)
	oldText, oldFiles, oldImage := readClipboardText, readClipboardFiles, readClipboardImage
	t.Cleanup(func() { readClipboardText, readClipboardFiles, readClipboardImage = oldText, oldFiles, oldImage })
	building, reads := false, 0
	read := func() {
		reads++
		if building {
			t.Error("the clipboard was read while the view was being built")
		}
	}
	text := ""
	readClipboardText = func() string { read(); return text }
	readClipboardFiles = func() ([]string, error) { read(); return nil, nil }
	readClipboardImage = func() []byte { read(); return pngPicture() }
	var queued []func()
	a.afterInput = func(f func()) { queued = append(queued, f) }
	run := func() {
		for len(queued) > 0 {
			f := queued[0]
			queued = queued[1:]
			f()
		}
	}

	tt := ui.NewTester(func(c *ui.Context) {
		building = true
		a.View(c)
		building = false
	}, 1100, 700)
	settle(tt)
	st := a.draft(room.ID)
	st.Text = "look at this"
	st.Focus()
	settle(tt)
	run()
	reads = 0

	paste := func() {
		tt.Key(ui.Super, ui.KeyV)
		tt.Frame()
		tt.Frame()
	}
	paste()
	if reads != 0 || len(queued) != 1 {
		t.Fatalf("in the frame: %d reads, %d queued", reads, len(queued))
	}
	// Another chat is opened before the clipboard answers.
	other := ""
	for _, r := range a.src.Rooms() {
		if r.ID != room.ID {
			other = r.ID
			break
		}
	}
	a.open(other)
	run()
	if len(a.files[room.ID]) != 1 || len(st.Files) != 1 || st.Text != "look at this" {
		t.Fatalf("waiting: %d files, %d chips, draft %q", len(a.files[room.ID]), len(st.Files), st.Text)
	}
	if len(a.files[other]) != 0 {
		t.Fatal("the picture went to the chat opened meanwhile")
	}

	// A clipboard with words on it is words: the field has pasted them.
	text = "words"
	a.pasteStep(room.ID)
	run()
	if len(a.files[room.ID]) != 1 {
		t.Fatal("a picture was added beside pasted text")
	}

	// The account is left before the clipboard answers.
	text = ""
	a.pasteStep(room.ID)
	a.detached = true
	run()
	if len(a.files[room.ID]) != 1 {
		t.Fatal("a paste landed in an account that was left")
	}
}
