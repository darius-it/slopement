package kit

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type viewerRig struct {
	tt    *ui.Tester
	open  bool
	at    int
	items []MediaSpec
}

func newViewerRig(t *testing.T, w, h int) *viewerRig {
	t.Helper()
	r := &viewerRig{items: []MediaSpec{
		{ID: "a", Kind: MediaImage, W: 400, H: 300, Progress: -1, Label: "First"},
		{ID: "b", Kind: MediaImage, W: 400, H: 300, Progress: -1, Label: "Second"},
		{ID: "c", Kind: MediaImage, W: 400, H: 300, Progress: -1, Label: "Third"},
	}}
	// A flat picture, so that snapshots show where it is.
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 220, G: 120, B: 40, A: 255}), image.Point{}, draw.Src)
	// A green stripe down its left edge.
	draw.Draw(img, image.Rect(0, 0, 20, 300), image.NewUniform(color.RGBA{G: 200, A: 255}), image.Point{}, draw.Src)
	var enc bytes.Buffer
	if err := png.Encode(&enc, img); err != nil {
		t.Fatal(err)
	}
	still, err := ui.DecodeBitmapScaled(enc.Bytes(), 400)
	if err != nil {
		t.Fatal(err)
	}
	for i := range r.items {
		r.items[i].Still = still
	}
	viewZoom.Scale, viewZoom.ID, viewWasOpen = 0, "", false
	viewPressed, viewFrom = tileOrigin{}, tileOrigin{}
	r.tt = ui.NewTester(func(c *ui.Context) {
		Apply(c)
		ui.Column(c).Padding(20).Children(func() {
			if MediaPreview(c, r.items[0], 200, 160, nil).Clicked() {
				r.open, r.at = true, 0
			}
		})
		MediaViewer(c, &r.open, r.items, &r.at)
	}, w, h)
	r.tt.Frame()
	return r
}

// run lets d pass, a frame at a time.
func (r *viewerRig) run(d time.Duration) {
	for ; d > 0; d -= 16 * time.Millisecond {
		r.tt.Advance(16 * time.Millisecond)
		r.tt.Frame()
	}
}

func (r *viewerRig) drag(x, y, dx, dy float32, step time.Duration) {
	r.tt.FingerDown(x, y)
	r.run(48 * time.Millisecond)
	for i := 1; i <= 8; i++ {
		r.tt.FingerMove(x+dx*float32(i)/8, y+dy*float32(i)/8)
		r.tt.Advance(step)
		r.tt.Frame()
	}
	r.tt.FingerUp(x+dx, y+dy)
	r.tt.Frame()
}

func (r *viewerRig) snap(t *testing.T, name string) {
	dir := os.Getenv("SNAP_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		return
	}
	defer f.Close()
	if err := png.Encode(f, r.tt.Image()); err != nil {
		t.Log(err)
	}
}

// A finger swipes between pictures; a short pull, or one past the first or
// last, goes back.
func TestViewerSwipesBetweenPictures(t *testing.T) {
	defer SetPhoneOS(SetPhoneOS(true))
	r := newViewerRig(t, 400, 800)
	r.open = true
	r.run(500 * time.Millisecond)
	for _, tc := range []struct {
		name string
		dx   float32
		step time.Duration
		want int
	}{
		{"back from the first", 250, 16 * time.Millisecond, 0},
		{"short and slow", -60, 120 * time.Millisecond, 0},
		{"next", -250, 16 * time.Millisecond, 1},
		{"next again", -250, 16 * time.Millisecond, 2},
		{"past the last", -250, 16 * time.Millisecond, 2},
		{"previous", 250, 16 * time.Millisecond, 1},
	} {
		r.drag(200, 420, tc.dx, 0, tc.step)
		r.run(time.Second)
		if r.at != tc.want || !r.open {
			t.Fatalf("%s: at %d (open %v), want %d", tc.name, r.at, r.open, tc.want)
		}
	}
	// Among several, a flick down still takes the picture away.
	r.drag(200, 420, 0, 330, 16*time.Millisecond)
	r.run(time.Second)
	if r.open || r.at != 1 {
		t.Fatalf("flick down: open %v at %d", r.open, r.at)
	}
}

// A double click zooms on a spring: part way there a moment later.
func TestViewerDoubleClickGlides(t *testing.T) {
	r := newViewerRig(t, 1000, 800)
	r.open = true
	r.run(500 * time.Millisecond)
	for i := 0; i < 2; i++ {
		r.tt.Press(500, 430)
		r.tt.Frame()
		r.tt.Release(500, 430)
		r.tt.Frame()
	}
	if viewZoom.Scale != 2.5 || !viewZoom.glide {
		t.Fatalf("scale %v glide %v", viewZoom.Scale, viewZoom.glide)
	}
	r.snap(t, "viewer-zooming")
}

// A zoomed picture pulled past its edge follows less far and comes back to it;
// flung, it carries on after the pointer lets go.
func TestViewerPanGivesAndCarries(t *testing.T) {
	r := newViewerRig(t, 1000, 800)
	r.open = true
	r.run(500 * time.Millisecond)
	r.tt.Pinch(500, 430, 4)
	r.tt.Frame()
	drag := func(dx float32, step time.Duration, held func()) {
		r.tt.Press(500, 430)
		r.tt.Frame()
		for i := 1; i <= 8; i++ {
			r.tt.Move(500+dx*float32(i)/8, 430)
			r.tt.Advance(step)
			r.tt.Frame()
		}
		if held != nil {
			held()
		}
		r.tt.Release(500+dx, 430)
		r.tt.Frame()
		r.run(time.Second)
	}
	drag(100, 200*time.Millisecond, nil)
	slow := viewZoom.X
	viewZoom.X, viewZoom.glide = 0, false
	r.tt.Frame()
	drag(100, 8*time.Millisecond, nil)
	if viewZoom.X <= slow+20 {
		t.Errorf("a fling ended at %v, a slow drag at %v: nothing carried on", viewZoom.X, slow)
	}
	viewZoom.X, viewZoom.glide = 0, false
	r.tt.Frame()
	var pulled float32
	const far = 2000 // well past the edge
	drag(far, 16*time.Millisecond, func() { pulled = viewZoom.X })
	edge := viewZoom.X
	if !(edge < pulled && pulled < far) {
		t.Errorf("pulled %d to %v, came back to %v", far, pulled, edge)
	}
	if !r.open {
		t.Fatal("a drag closed the viewer")
	}
}

// A zoomed picture pans all the way to its edge: pulled right as far as it
// goes, its left edge is at the window's.
func TestViewerPansToTheEdge(t *testing.T) {
	r := newViewerRig(t, 1000, 800)
	r.open = true
	r.run(500 * time.Millisecond)
	r.tt.Pinch(500, 430, 4)
	r.tt.Frame()
	r.tt.Scroll(500, 430, -5000, 0)
	r.run(500 * time.Millisecond)
	r.snap(t, "viewer-left-edge")
	red, green, _, _ := r.tt.Image().At(40, 430).RGBA()
	if green>>8 < 150 || red>>8 > 80 {
		t.Errorf("at the window's left: red %d green %d, want the picture's left stripe", red>>8, green>>8)
	}
}

// The viewer comes out of the tile pressed and goes back into it before it is
// gone.
func TestViewerGrowsFromItsTile(t *testing.T) {
	r := newViewerRig(t, 1000, 800)
	if err := r.tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	r.run(48 * time.Millisecond)
	if !r.open || viewFrom.ID != "a" {
		t.Fatalf("open %v, from %q", r.open, viewFrom.ID)
	}
	r.snap(t, "viewer-growing")
	r.run(48 * time.Millisecond)
	r.snap(t, "viewer-growing-later")
	r.run(time.Second)
	r.snap(t, "viewer-grown")
	if err := r.tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	r.run(48 * time.Millisecond)
	if !r.open {
		t.Fatal("gone before it flew back")
	}
	r.run(time.Second)
	if r.open {
		t.Fatal("never closed")
	}
	// Escape goes the same way.
	if err := r.tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	r.run(time.Second)
	r.tt.Key(0, ui.KeyEscape)
	r.run(time.Second)
	if r.open {
		t.Fatal("Escape did not close it")
	}
}
