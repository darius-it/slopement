package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

var replyTestPixel = color.RGBA{R: 27, G: 177, B: 93, A: 255}

type replyMediaSource struct {
	timeline
	data         []byte
	loads        []model.Media
	loadsRegular int
}

func (s *replyMediaSource) LoadReplyThumbnail(m model.Media, limit int64, done func([]byte, error)) {
	s.loads = append(s.loads, m)
	done(s.data, nil)
}

func (s *replyMediaSource) LoadMediaBounded(_ model.Media, _ int64, done func([]byte, error)) {
	s.loadsRegular++
	done(nil, errors.New("not a private thumbnail loader"))
}

func replyTestBytes(t *testing.T, animated bool) []byte {
	t.Helper()
	r := image.Rect(0, 0, 192, 108)
	var b bytes.Buffer
	var err error
	if animated {
		palette := color.Palette{replyTestPixel, color.White}
		first, second := image.NewPaletted(r, palette), image.NewPaletted(r, palette)
		draw.Draw(second, r, image.White, image.Point{}, draw.Src)
		err = gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{5, 5}})
	} else {
		im := image.NewRGBA(r)
		draw.Draw(im, r, image.NewUniform(replyTestPixel), image.Point{}, draw.Src)
		err = png.Encode(&b, im)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestReplyMediaShowsStillInQuoteAndComposer(t *testing.T) {
	for _, tc := range []struct {
		name, label, mime string
		kind              model.MediaKind
		width             int
		dark, animated    bool
	}{
		{"desktop", "Quoted image", "image/png", model.MediaImage, 1000, false, false},
		{"phone", "Quoted GIF", "image/gif", model.MediaGIF, 360, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			a := testApp()
			r, events := longTimeline(a, 65)
			m := model.Media{Kind: tc.kind, Mime: tc.mime, Name: "camera-file", URL: "mxc://media.invalid/reply", Secret: "opaque-fixture", W: 192, H: 108}
			if !tc.animated {
				m.Secret, m.Size = "", 9<<20
			}
			events[2].Body, events[2].Kind, events[2].Media = "An explicit caption", model.EventMedia, []model.Media{m}
			src := &replyMediaSource{timeline: timeline{a.src, events}, data: replyTestBytes(t, tc.animated)}
			a.src, a.runUI = src, func(f func()) { f() }
			a.open(r.ID)
			a.pushed = true
			tt := ui.NewTesterWith(a.View, tc.width, 700, ui.TesterOptions{Dark: tc.dark, Preferences: ui.Preferences{ReduceMotion: true}})
			settle(tt)
			check := func(want int) image.Rectangle {
				t.Helper()
				// The quote button is one accessible node in MyGo. Count
				// painted pixels instead of looking for its child image.
				im := tt.Image()
				pixels := 0
				var bounds image.Rectangle
				for y := range im.Bounds().Dy() {
					for x := range im.Bounds().Dx() {
						if im.RGBAAt(x, y) == replyTestPixel {
							pixels++
							bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
						}
					}
				}
				if pixels < want*30*30 || pixels > want*33*33 {
					t.Fatalf("%d painted thumbnail pixels, want %d small, unclipped stills", pixels, want)
				}
				return bounds
			}
			if tt.HasText("message number 1") {
				t.Fatal("the original is already on screen")
			}
			check(1)
			a.messageAct(r.ID, events[2], nil, kit.MessageAction{Reply: true})
			settle(tt)
			check(2)
			if _, ok := tt.AccessByRole(ui.RoleImage, tc.label); !ok {
				t.Fatal("the composer thumbnail is not labelled")
			}
			if len(src.loads) != 1 || src.loads[0].Secret != m.Secret || src.loadsRegular != 0 || len(a.gifs) != 0 {
				t.Fatal("quote and composer should share one non-animated still from the private loader")
			}
			if q := a.draft(r.ID).Reply; q == nil || q.Body != "An explicit caption" {
				t.Fatalf("composer did not keep the quoted caption: %+v", q)
			}
			snap(t, "reply-thumbnails-"+tc.name, tt)
			if err := tt.Click("Cancel reply"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			quoteBounds := check(1)
			if a.replyTo[r.ID] != "" || a.draft(r.ID).Reply != nil {
				t.Fatal("cancel left the reply relation armed")
			}
			x, y := float32(quoteBounds.Min.X+quoteBounds.Max.X)/2, float32(quoteBounds.Min.Y+quoteBounds.Max.Y)/2
			if tc.name == "phone" {
				tt.FingerDown(x, y)
				tt.Advance(40 * time.Millisecond)
				tt.Frame()
				tt.FingerUp(x, y)
			} else {
				tt.ClickAt(x, y)
			}
			settle(tt)
			if a.flash != events[2].ID || !tt.HasText("message number 1") || a.viewer {
				t.Fatal("pressing the thumbnail did not jump to the original message")
			}
		})
	}
}

func TestReplyMediaFitsWithFilesAboveKeyboard(t *testing.T) {
	for _, width := range []int{390, 914} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			defer kit.SetPhoneOS(kit.SetPhoneOS(true))
			a, source, room := actApp(t)
			quoted := &source.tl[2]
			quoted.Kind, quoted.Body = model.EventMedia, "The quoted picture's caption"
			quoted.Media = []model.Media{{Kind: model.MediaImage, URL: "mxc://media.invalid/reply", W: 192, H: 108}}
			src := &replyMediaSource{timeline: source.timeline, data: replyTestBytes(t, false)}
			a.src, a.runUI = src, func(f func()) { f() }
			a.pushed = true
			a.draft(room.ID).Text = strings.Repeat("A line of draft.\n", 6) + "tail"
			labels := []string{"Cancel reply", "Remove report.pdf", "Send", "the answer to that"}
			var first shortComposerFrame
			first.tt = ui.NewTesterWith(first.view(a, labels...), width, 478, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			settle(first.tt)
			a.messageAct(room.ID, *quoted, nil, kit.MessageAction{Reply: true})
			a.addFile(room.ID, model.File{Name: "report.pdf", Data: []byte("file")})
			settle(first.tt)
			first.shrink(t, 24, 230)
			for _, label := range labels[:3] {
				requireShortTarget(t, label, first.boxes[label], kit.TouchTarget, 24, 248)
			}
			if r := first.boxes[labels[3]]; r.H < kit.SizeBody {
				t.Errorf("the latest message's text is clipped: %v", r)
			}
			// The timeline has a thumbnail of the same image; only count
			// the pixels actually painted alongside the composer banner.
			banner := first.boxes["Cancel reply"]
			pixels := 0
			for y := int(banner.Y); y < int(banner.Y+banner.H); y++ {
				for x := 0; x < int(banner.X); x++ {
					if first.img.RGBAAt(x, y) == replyTestPixel {
						pixels++
					}
				}
			}
			if pixels < 30*30 || pixels > 33*33 {
				t.Fatalf("the composer painted %d thumbnail pixels, want one unclipped still", pixels)
			}
			saveShortComposerFrame(t, "reply-thumbnail-keyboard-first-"+strconv.Itoa(width), first.img)
			if err := first.tt.Click("Cancel reply"); err != nil {
				t.Fatal(err)
			}
			if st := a.draft(room.ID); st.Reply != nil || a.replyTo[room.ID] != "" || len(st.Files) != 1 || len(src.loads) != 1 {
				t.Fatal("cancel changed files, loaded the thumbnail again, or left the reply relation armed")
			}
		})
	}
}

func TestReplyMediaUsesSmallRenditionOfLargeImage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	r, evs := longTimeline(a, 8)
	ev := &evs[2]
	ev.Kind, ev.Body, ev.Media = model.EventMedia, "photo.jpg", []model.Media{{
		Kind: model.MediaImage, URL: "mxc://example.invalid/image", Name: "photo.jpg", Size: 9 << 20,
	}}
	src := &replyMediaSource{timeline: timeline{a.src, evs}, data: replyTestBytes(t, false)}
	a.src, a.runUI = src, func(f func()) { f() }
	_ = a.quote(r.ID, ev.ID)
	q := a.quote(r.ID, ev.ID)
	if len(src.loads) != 1 || src.loads[0].Square != quoteThumbSide || src.loadsRegular != 0 || q.Thumbnail == nil || q.Body != "Image" {
		t.Fatalf("available thumbnail: requests = %+v, picture = %t, text = %q", src.loads, q.Thumbnail != nil, q.Body)
	}
}

type heldReplyThumbnailSource struct {
	timeline
	jobs []func([]byte, error)
}

func (s *heldReplyThumbnailSource) LoadReplyThumbnail(_ model.Media, _ int64, done func([]byte, error)) {
	s.jobs = append(s.jobs, done)
}

func TestReplyMediaRetriesTransientFailureOnLaterRender(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	r, evs := longTimeline(a, 8)
	ev := &evs[2]
	ev.Kind, ev.Body, ev.Media = model.EventMedia, "photo.png", []model.Media{{
		Kind: model.MediaImage, URL: "mxc://example.invalid/photo", Name: "photo.png",
	}}
	src := &heldReplyThumbnailSource{timeline: timeline{a.src, evs}}
	updates := make(chan func(), 1)
	a.src, a.runUI = src, func(f func()) { updates <- f }
	quote := func() *kit.Quote { return a.quote(r.ID, ev.ID) }
	finish := func(i int, data []byte, err error) {
		t.Helper()
		go src.jobs[i](data, err)
		select {
		case apply := <-updates:
			if quote().Thumbnail != nil || len(src.jobs) != i+1 {
				t.Fatal("worker published or resubmitted before the UI callback")
			}
			apply()
		case <-time.After(3 * time.Second):
			t.Fatal("worker did not post completion")
		}
	}
	if q := quote(); q.Thumbnail != nil || q.Body != "Image" || len(src.jobs) != 1 {
		t.Fatal("pending thumbnail should show the text fallback")
	}
	finish(0, nil, errors.New("temporary network failure"))
	for range 10 {
		if quote().Thumbnail != nil || len(src.jobs) != 1 {
			t.Fatal("temporary failure retried on an immediate redraw")
		}
	}
	a.now = a.now.Add(10 * time.Minute)
	if quote().Thumbnail != nil || len(src.jobs) != 2 {
		t.Fatalf("render after reconnect did not retry: %d requests", len(src.jobs))
	}
	finish(1, replyTestBytes(t, false), nil)
	if quote().Thumbnail == nil || len(src.jobs) != 2 {
		t.Fatal("successful retry did not publish its still")
	}
}

func TestReplyMediaKeepsAuthorsLinkCaption(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	r, evs := longTimeline(a, 8)
	const link = "https://example.invalid/article"
	const picture = "mxc://example.invalid/cover"
	a.src = timeline{a.src, evs}
	a.prefs.previewsE2EE = true
	a.previews[link] = &previewState{asked: true, got: true, card: model.Preview{Title: "Publisher title", Image: picture}}
	a.stills[a.previewStillKey(link, picture)] = decodePreviewStillAt(replyTestBytes(t, false), quoteThumbSide)
	for _, tc := range []struct {
		name, body, formatted, want string
	}{
		{"formatted link", "My own caption", "\u003ca href=\"" + link + "\">My own caption\u003c/a>", "My own caption"},
		{"bare link", link, "", "Publisher title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev := &evs[2]
			ev.Body, ev.Formatted, ev.Plain = tc.body, tc.formatted, true
			q := a.quote(r.ID, ev.ID)
			if q.Thumbnail == nil || q.Body != tc.want {
				t.Fatalf("thumbnail = %t, quote = %q; want %q with its thumbnail", q.Thumbnail != nil, q.Body, tc.want)
			}
		})
	}
}

func TestReplyMediaKeepsCachedTenorStillWithoutGIFPreviews(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, name := range []string{"GIF-only still", "GIF-only poster", "separate cover"} {
		t.Run(name, func(t *testing.T) {
			a := testApp()
			r, evs := longTimeline(a, 8)
			ev := &evs[2]
			ev.Body, ev.Plain = tenorShare, true
			a.src = timeline{a.src, evs}
			a.prefs.previewsE2EE = true
			a.prefs.previewsDirect, a.previewsDirect, a.prefs.gifPreviews = true, true, false
			p := model.Preview{Title: tenorTitle, GIF: tenorRendition}
			still := decodePreviewStillAt(replyTestBytes(t, true), quoteThumbSide)
			switch name {
			case "GIF-only still":
				a.stills[a.previewStillKey(tenorShare, p.GIF)] = still
			case "GIF-only poster":
				a.tenorPosters = map[string]*ui.Bitmap{tenorPlayerKey(tenorShare, p.GIF): still}
			case "separate cover":
				p.Image = "https://media.tenor.com/cover.png"
				a.stills[a.previewStillKey(tenorShare, p.Image)] = still
			}
			a.previews[tenorShare] = &previewState{asked: true, got: true, card: p}
			card, tiles := a.timelinePreview(*ev, a.doc(*ev))
			if card == nil || card.Image.Still != still || len(tiles) != 0 {
				t.Fatal("the original needs a visible static link card, not an animation")
			}
			fetcher, busy := a.previewFetcher, len(a.stillBusy)
			q := a.quote(r.ID, ev.ID)
			if q.Thumbnail != still || q.MediaLabel != "link preview" || q.Body != tenorTitle {
				t.Fatalf("quote lost the original's cached static card: %+v", q)
			}
			if len(a.gifs) != 0 || len(a.stillBusy) != busy || a.previewFetcher != fetcher {
				t.Fatal("quoting started a player or preview fetch")
			}
		})
	}
}

func TestReplyMediaPrivacyAndFallbacks(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	r, evs := longTimeline(a, 8)
	const link = "https://example.invalid/article"
	const picture = "mxc://example.invalid/cover"
	src := &replyMediaSource{timeline: timeline{a.src, evs}, data: replyTestBytes(t, false)}
	a.src, a.runUI = src, func(f func()) { f() }
	ev := &evs[2]
	quote := func(want string, hasPicture bool) {
		t.Helper()
		q := a.quote(r.ID, ev.ID)
		if q == nil {
			t.Fatal("quote missing")
		}
		if q.MediaLabel != want || (q.Thumbnail != nil) != hasPicture {
			t.Fatalf("quote label = %q, picture = %t; want %q, %t", q.MediaLabel, q.Thumbnail != nil, want, hasPicture)
		}
	}
	ev.Kind, ev.Body, ev.Plain = model.EventText, link, true
	a.prefs.previewsE2EE = true
	quote("", false)
	if len(a.previews) > 0 {
		t.Fatal("quoting an unseen link started a preview request")
	}
	a.previews[link] = &previewState{got: true, card: model.Preview{Title: "Article title", Image: picture}}
	a.stills[a.previewStillKey(link, picture)] = decodePreviewStillAt(src.data, quoteThumbSide)
	quote("link preview", true)
	a.prefs.previewsE2EE = false
	quote("", false)
	a.prefs.previewsE2EE = true
	a.noPreview[ev.ID] = true
	quote("", false)
	delete(a.noPreview, ev.ID)
	a.prefs.linkPreviews = false
	quote("", false)
	a.prefs.linkPreviews, a.prefs.previewsDirect = true, true
	quote("", false) // not fetched with the current transport
	ev.Plain, ev.Body = false, "||[secret]("+link+")||"
	a.prefs.previewsDirect = false
	quote("", false)

	ev.Kind, ev.Body = model.EventMedia, "filename.png"
	ev.Media = []model.Media{{Kind: model.MediaImage, Name: ev.Body, URL: picture, Spoiler: true}}
	quote("", false)
	if len(src.loads) > 0 || src.loadsRegular != 0 {
		t.Fatal("quotes fetched external or spoiler media")
	}
	ev.Media[0].Spoiler = false
	ev.Media[0].Secret = "opaque-fixture"
	ev.Media[0].Size = quoteThumbBytes + 1
	quote("image", false) // oversized encrypted original has no server rendition
	if len(src.loads) > 0 {
		t.Fatal("quote started downloading an oversized attachment")
	}
	ev.Media[0].Size, ev.Media[0].Secret = 0, ""
	src.data = []byte("not an image")
	quote("image", false)
	quote("image", false)
	if len(src.loads) != 1 || src.loads[0].Square != quoteThumbSide {
		t.Fatal("an unavailable thumbnail was retried or was not requested at thumbnail size")
	}
}

func TestReplyMediaBoundsQueuedWorkAndCachedStills(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	src := &heldReplyThumbnailSource{}
	updates := make(chan func(), 1)
	a.src, a.runUI = src, func(f func()) { updates <- f }
	data := replyTestBytes(t, false)
	still := func(i int) *ui.Bitmap {
		return a.quoteStill(model.Event{}, model.Media{URL: "mxc://example.invalid/" + strconv.Itoa(i)})
	}
	finish := func(i int, data []byte) {
		t.Helper()
		go src.jobs[i](data, nil)
		select {
		case f := <-updates:
			f()
		case <-time.After(3 * time.Second):
			t.Fatal("worker did not post completion")
		}
	}
	for i := range quoteThumbParallel + 1 {
		if still(i) != nil {
			t.Fatal("held request was already visible")
		}
	}
	if len(src.jobs) != quoteThumbParallel {
		t.Fatalf("started %d requests before the workers completed", len(src.jobs))
	}
	for i := range quoteThumbParallel {
		finish(i, data)
	}
	for i := quoteThumbParallel; i <= quoteThumbLimit; i++ {
		_ = still(i)
		finish(i, data)
	}
	if still(quoteThumbLimit) == nil || still(0) != nil || len(src.jobs) != quoteThumbLimit+2 {
		t.Fatal("cache did not keep a recent still and evict the oldest")
	}
	var big bytes.Buffer
	if err := png.Encode(&big, image.NewGray(image.Rect(0, 0, 4096, 1025))); err != nil {
		t.Fatal(err)
	}
	finish(quoteThumbLimit+1, big.Bytes())
	if still(0) != nil || len(src.jobs) != quoteThumbLimit+2 {
		t.Fatal("oversized decoded dimensions must keep the fallback without retrying")
	}
}
