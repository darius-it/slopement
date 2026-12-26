package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

const wideImageW, wideImageH = 2048, 128

var wideImageLeft = color.RGBA{R: 225, G: 50, B: 60, A: 255}
var wideImageRight = color.RGBA{R: 35, G: 105, B: 225, A: 255}

type wideImageSource struct {
	model.Source
	file  model.File
	event model.Event
}

func (s *wideImageSource) SendFile(room string, f model.File, _ string) {
	s.file = f
	cfg, _, err := image.DecodeConfig(bytes.NewReader(f.Data))
	if err != nil {
		return
	}
	s.event = model.Event{ID: "$panorama", Room: room, Sender: s.Me().ID, Time: time.Now(), Kind: model.EventMedia, Body: f.Name,
		Media: []model.Media{{Kind: model.MediaImage, Name: f.Name, Mime: f.Mime, W: cfg.Width, H: cfg.Height, Local: f.Data}}}
}

func (s *wideImageSource) Timeline(room string) []model.Event {
	if s.event.Room == room {
		return []model.Event{s.event}
	}
	return nil
}

func wideImagePNG(t *testing.T) []byte {
	t.Helper()
	pic := image.NewRGBA(image.Rect(0, 0, wideImageW, wideImageH))
	draw.Draw(pic, pic.Bounds(), image.NewUniform(color.RGBA{R: 30, G: 200, B: 100, A: 255}), image.Point{}, draw.Src)
	draw.Draw(pic, image.Rect(0, 0, wideImageW/4, wideImageH), image.NewUniform(wideImageLeft), image.Point{}, draw.Src)
	draw.Draw(pic, image.Rect(wideImageW*3/4, 0, wideImageW, wideImageH), image.NewUniform(wideImageRight), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, pic); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func imageEdgePixels(t *testing.T, img image.Image, r ui.Rect) {
	t.Helper()
	y := int(r.Y + r.H/2)
	for _, side := range []struct {
		x    int
		want color.RGBA
	}{
		{int(r.X + r.W/8), wideImageLeft},
		{int(r.X + r.W*7/8), wideImageRight},
	} {
		if got := color.RGBAModel.Convert(img.At(side.x, y)); got != side.want {
			t.Errorf("pixel at (%d,%d) = %v, want %v; image bounds %+v", side.x, y, got, side.want, r)
		}
	}
}

func TestWideImagePreview(t *testing.T) {
	data := wideImagePNG(t)
	for _, tc := range []struct {
		name          string
		width, height int
	}{{"narrow-desktop", 760, 700}, {"desktop", 1100, 700}, {"phone", 320, 700}} {
		t.Run(tc.name, func(t *testing.T) {
			was := kit.SetPhoneOS(tc.name == "phone")
			defer kit.SetPhoneOS(was)
			src := &wideImageSource{Source: mock.New(time.Now())}
			a := New(src, nil)
			posted := make(chan func(), 8)
			a.runUI = func(f func()) { posted <- f }
			waitForBitmap := func() {
				select {
				case f := <-posted:
					f()
				case <-time.After(5 * time.Second):
					t.Fatal("image decoding did not publish")
				}
			}
			room := src.Rooms()[0]
			a.open(room.ID)
			// Start where a pasted image enters the composer, without
			// touching the system clipboard in a headless test.
			a.addFile(room.ID, model.File{Name: "image.png", Mime: "image/png", Data: data})
			tt := ui.NewTester(a.View, tc.width, tc.height)
			settle(tt)
			if !tt.HasText("image.png") {
				t.Fatal("the pending image isn't in the composer")
			}
			waitForBitmap() // composer thumbnail
			if err := tt.Click("Send"); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(src.file.Data, data) || src.file.Mime != "image/png" || src.event.Room != room.ID {
				t.Fatalf("Send did not pass the PNG through to the correct room: %q, %d bytes, room %q", src.file.Mime, len(src.file.Data), src.event.Room)
			}
			settle(tt)
			waitForBitmap() // timeline still
			settle(tt)
			const label = "Open image: image.png"
			r, _ := tt.Find("image.png")
			snap(t, "wide-image-"+tc.name, tt)
			if r.W <= 0 || r.H <= 0 || r.X < 0 || int(r.X+r.W) > tc.width {
				t.Fatalf("inline preview is not visible within the viewport: %+v", r)
			}
			imageEdgePixels(t, tt.Image(), r)
			if d := r.W - 16*r.H; d > 2 || d < -2 {
				t.Errorf("inline picture is not 16:1: %+v", r)
			}
			if !tt.HasText("Open image") {
				t.Error("preview has no visible viewer affordance")
			}
			action, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatal("viewer action has no accessible button role")
			}
			switch tc.name {
			case "phone":
				if action.Bounds.H < 44 {
					t.Fatalf("viewer action is too short for touch: %+v", action.Bounds)
				}
				tt.UsePointer(ui.PointerTouch, 1)
				tt.ClickAt(action.Bounds.X+35, r.Y+r.H+22) // the visible action below the photo
			default:
				tt.Move(r.X+r.W/2, r.Y+r.H/2)
				if tt.Cursor() != ui.CursorPointer {
					t.Fatal("image does not indicate it can be clicked")
				}
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			}
			settleImageViewer(tt)
			if !a.viewer || len(a.viewerItems) != 1 || a.viewerItems[a.viewerAt].Label != "image.png" || !tt.HasText("Media viewer") {
				t.Fatalf("the image action did not open the existing viewer: %v", tt.Texts())
			}
			snap(t, "wide-image-viewer-"+tc.name, tt)
			// The existing viewer centers a contained picture in the area
			// underneath its 52 DIP toolbar, with 32 DIP side margins.
			imageEdgePixels(t, tt.Image(), ui.Rect{X: 32, Y: 52, W: float32(tc.width - 64), H: float32(tc.height - 52)})
			if err := tt.Click("Close"); err != nil {
				t.Fatal(err)
			}
			settleImageViewer(tt)
			if a.viewer || tt.HasText("Media viewer") {
				t.Fatal("Close did not dismiss the viewer")
			}
			imageEdgePixels(t, tt.Image(), r)
		})
	}
}

func TestWideImageViewerKeyboardDismissal(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	room, tl := longTimeline(a, 80)
	const name = "panorama.png"
	const label = "Open image: " + name
	tl[2].Kind, tl[2].Body = model.EventMedia, name
	tl[2].Media = []model.Media{{Kind: model.MediaImage, Name: name, W: wideImageW, H: wideImageH}}
	a.src = timeline{a.src, tl}
	a.open(room.ID)
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	ls := a.listState(room.ID)
	ls.ScrollTo(0, ui.Start)
	settle(tt)
	for range 40 {
		if tt.Focused(label) {
			break
		}
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(label) || ls.AtEnd() || !tt.HasText("Jump to latest") {
		t.Fatal("Tab did not reach the image action in older history")
	}
	before := a.scrollState(room.ID).Y
	for _, mode := range []string{"Escape", "Close", "Escape during opening"} {
		tt.Key(0, ui.KeyEnter)
		if mode != "Escape during opening" {
			settleImageViewer(tt)
		}
		if !a.viewer || !tt.HasText("Media viewer") || !tt.Focused("Zoom out") {
			t.Fatalf("%s: Enter did not move focus into the viewer", mode)
		}
		if mode == "Close" {
			tt.Key(ui.Shift, ui.KeyTab)
			if !tt.Focused("Close") {
				t.Fatal("Shift+Tab did not wrap to the viewer's Close button")
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("Zoom out") {
				t.Fatal("Tab moved focus outside the viewer")
			}
			tt.Key(ui.Shift, ui.KeyTab)
			tt.Key(0, ui.KeyEnter)
		} else {
			tt.Key(0, ui.KeyEscape)
		}
		settleImageViewer(tt)
		if a.viewer || tt.HasText("Media viewer") {
			t.Fatalf("%s: viewer stayed open", mode)
		}
		if ls.AtEnd() || !tt.HasText("Jump to latest") || a.scrollState(room.ID).Y != before {
			t.Fatalf("%s: closing the viewer moved the timeline", mode)
		}
		if !tt.Focused(label) {
			t.Fatalf("%s: focus did not return to the image action", mode)
		}
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !ls.AtEnd() || !tt.HasText("the answer to that") {
		t.Fatal("Escape did not jump to latest after the viewer had closed")
	}
}

func settleImageViewer(tt *ui.Tester) {
	for range 25 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
}
