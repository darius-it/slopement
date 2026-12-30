package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// orderSource records what is sent, in order: "text" or "file name|caption",
// each with what it replies to.
type orderSource struct {
	model.Source
	sent []string
}

func (s *orderSource) Send(_, text, reply string) { s.sent = append(s.sent, text+" >"+reply) }
func (s *orderSource) SendFile(_ string, f model.File, reply string) {
	s.sent = append(s.sent, f.Name+"|"+f.Caption+" >"+reply)
}

// One picture with words is one message; with more files, or one that is no
// picture, the words go first and the files after them in their order. The
// reply goes with what goes first. Words or a picture alone are as they were.
func TestWordsAndFilesSentTogether(t *testing.T) {
	pic := func(name string) model.File { return model.File{Name: name, Data: []byte("x")} }
	for name, tc := range map[string]struct {
		files []model.File
		words string
		want  []string
	}{
		"picture and words":   {[]model.File{pic("a.png")}, "**look**", []string{"a.png|**look** >$q"}},
		"pasted picture":      {[]model.File{{Name: "image", Mime: "image/png"}}, "look", []string{"image|look >$q"}},
		"two pictures":        {[]model.File{pic("a.png"), pic("b.jpg")}, "look", []string{"look >$q", "a.png| >", "b.jpg| >"}},
		"a document":          {[]model.File{pic("a.pdf")}, "read", []string{"read >$q", "a.pdf| >"}},
		"picture alone":       {[]model.File{pic("a.png")}, "", []string{"a.png| >$q"}},
		"picture and a space": {[]model.File{pic("a.png")}, "  ", []string{"a.png| >$q"}},
		"words alone":         {nil, "hello", []string{"hello >$q"}},
	} {
		t.Run(name, func(t *testing.T) {
			a := testApp()
			src := &orderSource{Source: a.src}
			a.src = src
			room := a.src.Rooms()[0].ID
			a.runUI = func(f func()) { f() }
			a.open(room)
			tt := ui.NewTester(a.View, 1100, 700)
			settle(tt)
			for _, f := range tc.files {
				a.addFile(room, f)
			}
			a.replyTo[room], a.draft(room).Reply = "$q", &kit.Quote{Sender: "Mira", Body: "hm"}
			a.draft(room).Text = tc.words
			settle(tt)
			if err := tt.Click("Send"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !slices.Equal(src.sent, tc.want) {
				t.Fatalf("sent %q, want %q", src.sent, tc.want)
			}
			if d := a.draft(room); d.Text != "" || len(d.Files) != 0 || len(a.files[room]) != 0 || a.replyTo[room] != "" {
				t.Fatalf("left in the composer: %+v", d)
			}
		})
	}
}

// The words of a picture stand above it, on a phone and on a wide window,
// while it goes up and once it is there.
func TestCaptionStandsAboveThePicture(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{90, 140, 120, 255}), image.Point{}, draw.Src)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	for _, uploading := range []bool{true, false} {
		for _, size := range [][2]int{{1100, 700}, {390, 844}} {
			a := testApp()
			room, _ := longTimeline(a, 2)
			a.src = timeline{a.src, []model.Event{{ID: "$1", Room: room.ID, Sender: a.src.Me().ID, Kind: model.EventMedia,
				Body: "Here is the screenshot", Plain: true, Time: time.Now(), Pending: uploading, Uploading: uploading, Uploaded: 0.4,
				Media: []model.Media{{Kind: model.MediaImage, Name: "shot.png", Mime: "image/png", W: 320, H: 200, Local: buf.Bytes()}}}}}
			a.runUI = func(f func()) { f() }
			a.open(room.ID)
			a.pushed = true
			tt := ui.NewTester(a.View, size[0], size[1])
			settle(tt)
			name := "caption-wide"
			if size[0] < 500 {
				name = "caption-phone"
			}
			if uploading {
				name += "-uploading"
			}
			snap(t, name, tt)
			words, ok := tt.Find("Here is the screenshot")
			if !ok {
				t.Fatalf("%s: no caption", name)
			}
			pic, ok := tt.Find("shot.png")
			if !ok {
				t.Fatalf("%s: no picture", name)
			}
			if words.Y+words.H > pic.Y+1 {
				t.Fatalf("%s: the caption at %v is not above the picture at %v", name, words, pic)
			}
		}
	}
}

// The words of a picture can be edited, as a message of their own could; a
// picture without any has nothing to edit.
func TestCaptionCanBeEdited(t *testing.T) {
	a := testApp()
	ev := model.Event{ID: "$1", Sender: a.src.Me().ID, Kind: model.EventMedia, Body: "look",
		Media: []model.Media{{Kind: model.MediaImage, Name: "a.png", Mime: "image/png"}}}
	if st := a.msgMenu(ev); !st.HasText || !st.Mine {
		t.Fatalf("a captioned picture: %+v", st)
	}
	ev.Body = "a.png"
	if a.msgMenu(ev).HasText {
		t.Fatal("a picture's file name can be edited")
	}
}
