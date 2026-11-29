package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/model"
)

// A picture and a file on their way show how far they are, on phones and wide
// windows (snapshots with SNAP_DIR).
func TestUploadProgressShows(t *testing.T) {
	a := testApp()
	me := a.src.Me().ID
	now := time.Now()
	a.src = timeline{a.src, []model.Event{
		{ID: "1", Sender: me, Kind: model.EventMedia, Body: "photo.png", Time: now, Pending: true, Uploading: true, Uploaded: 0.3,
			Media: []model.Media{{Kind: model.MediaImage, Name: "photo.png", Mime: "image/png", W: 400, H: 300}}},
		{ID: "2", Sender: me, Kind: model.EventMedia, Body: "notes.pdf", Time: now, Pending: true, Uploading: true, Uploaded: 0.42,
			Media: []model.Media{{Kind: model.MediaFile, Name: "notes.pdf", Size: 1 << 20}}},
	}}
	a.open("!dm-alex")
	for name, w := range map[string]int{"upload-progress": 900, "upload-progress-phone": 390} {
		a.pushed = true
		tt := ui.NewTester(a.View, w, 700)
		settle(tt)
		snap(t, name, tt)
		if _, ok := tt.Find("Uploading notes.pdf, 42%"); !ok {
			t.Fatalf("%s: no progress on the file (texts: %v)", name, tt.Texts())
		}
	}
}
