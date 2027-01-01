package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/linkpreview"
	"slopement/model"
	"slopement/model/mock"
)

const tenorShare = "https://tenor.com/view/funny-cat-gif-26552422"
const tenorRendition = "https://media1.tenor.com/m/v6j3qu9ZmMIAAAAd/funny-cat.gif"
const tenorTitle = "Funny Cat GIF - Discover & Share GIFs"

// Reduced from the public share page's head. No test fetches Tenor.
const tenorHead = `<!doctype html><html><head>
<meta property="og:site_name" content="Tenor">
<meta property="og:title" content="` + tenorTitle + `">
<meta property="og:description" content="Click to view the GIF">
<meta property="og:image" content="` + tenorRendition + `">
<meta property="og:image:type" content="image/gif">
<meta property="og:video" content="https://media.tenor.com/v6j3qu9ZmMIAAAPo/funny-cat.mp4">
</head></html>`

type tenorRoundTrip func(*http.Request) (*http.Response, error)

func (f tenorRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func tenorResponse(req *http.Request, status int, mime, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Request: req,
		Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(strings.NewReader(body))}
}

func tenorFixtureGIF() []byte {
	pal := color.Palette{color.RGBA{154, 25, 48, 255}, color.RGBA{14, 69, 148, 255}}
	first := image.NewPaletted(image.Rect(0, 0, 240, 160), pal)
	second := image.NewPaletted(first.Rect, pal)
	for i := range second.Pix {
		second.Pix[i] = 1
	}
	var b bytes.Buffer
	_ = gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{10, 10}})
	return b.Bytes()
}

func TestTenorGIFBudget(t *testing.T) {
	data := tenorFixtureGIF()
	if !boundedGIF(data, 2, 2*240*160) {
		t.Fatal("the two-frame fixture should fit its exact budget")
	}
	if boundedGIF(data, 1, 2*240*160) {
		t.Fatal("animation exceeded the frame budget")
	}
	if boundedGIF(data, 2, 2*240*160-1) {
		t.Fatal("animation exceeded the aggregate pixel budget")
	}
}

// Tiny, valid animation with enough frames to fall outside the autoplay
// policy. It is safe to decode even on a build without the preview limit.
func tenorLongTinyGIF(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	var animation gif.GIF
	for i := range 161 {
		frame := image.NewPaletted(image.Rect(0, 0, 3, 2), pal)
		frame.Pix[i%len(frame.Pix)] = 1
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 4)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &animation); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func tenorTimeline(t *testing.T, body, formatted string) (*App, model.Event, chan func()) {
	t.Helper()
	a := New(mock.New(time.Now()), nil)
	r, _ := a.src.Room("!dm-alex")
	if !r.Encrypted {
		t.Fatal("fixture needs an encrypted room")
	}
	ev := model.Event{ID: "$tenor", Room: r.ID, Sender: r.Partner, Kind: model.EventText,
		Body: body, Formatted: formatted, Plain: formatted == "", Time: time.Now()}
	a.src = timeline{a.src, []model.Event{ev}}
	a.open(r.ID)
	queued := make(chan func(), 16)
	a.runUI = func(f func()) { queued <- f }
	return a, ev, queued
}

func tenorUpdate(t *testing.T, queued <-chan func()) {
	t.Helper()
	select {
	case f := <-queued:
		f()
	case <-time.After(3 * time.Second):
		t.Fatal("no UI update from the preview worker")
	}
}

func TestTenorShareRendersGIFFromThisDevice(t *testing.T) {
	a, ev, queued := tenorTimeline(t, tenorShare, "")
	a.prefs.previewsDirect, a.prefs.previewsE2EE = true, true
	var requests []string // the worker publishes its update before the test inspects these
	a.previewFetcher = &linkpreview.Client{HTTP: &http.Client{Transport: tenorRoundTrip(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.String())
		switch req.URL.String() {
		case tenorShare:
			return tenorResponse(req, http.StatusOK, "text/html", tenorHead), nil
		case tenorRendition:
			return tenorResponse(req, http.StatusOK, "image/gif", string(tenorFixtureGIF())), nil
		default:
			return nil, fmt.Errorf("unexpected request %s", req.URL)
		}
	})}}
	tt := ui.NewTester(a.View, 1100, 700)
	tenorUpdate(t, queued) // HTML parsed
	tt.Frame()
	tenorUpdate(t, queued) // GIF downloaded and decoded
	tt.Frame()
	if !tt.HasText("GIF") || tt.HasText(tenorTitle) || tt.HasText(tenorShare) {
		t.Fatalf("wanted a native GIF instead of the site card or URL; texts %q", tt.Texts())
	}
	if !slices.Equal(requests, []string{tenorShare, tenorRendition}) {
		t.Fatalf("requests = %v", requests)
	}
	_, tiles := a.timelinePreview(ev, a.doc(ev))
	if len(tiles) != 1 || tiles[0].Player == nil || !tiles[0].Player.Loop() || tiles[0].Paused || tiles[0].W != 240 || tiles[0].H != 160 {
		t.Fatalf("expected a 240×160 looping GIF: %+v", tiles)
	}
	snap(t, "tenor-share-gif", tt)
}

type tenorPreviewSource struct {
	model.Source
	preview         model.Preview
	loads           []model.Media
	bytes           []byte
	renderOnly      bool // the cached GIF fits the rendition, not the image byte budget
	attachmentLoads int
}

func (s *tenorPreviewSource) LinkPreview(_ string, done func(model.Preview, error)) {
	done(s.preview, nil)
}

func (s *tenorPreviewSource) LoadMedia(_ model.Media, done func([]byte, error)) {
	s.attachmentLoads++
	done(s.bytes, nil)
}

func (s *tenorPreviewSource) LoadPreviewGIF(mxc string, done func([]byte, error)) {
	s.loads = append(s.loads, model.Media{URL: mxc, Kind: model.MediaGIF})
	done(s.bytes, nil)
}

func (s *tenorPreviewSource) LoadPreviewImage(mxc string, done func([]byte, error)) {
	s.loads = append(s.loads, model.Media{URL: mxc, Kind: model.MediaImage})
	if s.renderOnly {
		done(nil, fmt.Errorf("cached rendition exceeds thumbnail byte budget"))
		return
	}
	done(s.bytes, nil)
}

func TestTenorFallbackUsesRestrictedThumbnailLoader(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		gifOff     bool
	}{
		{"surrounding text", "Look at " + tenorShare, false},
		{"GIF previews off", tenorShare, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, ev, queued := tenorTimeline(t, tc.body, "")
			a.prefs.previewsE2EE, a.prefs.gifPreviews = true, !tc.gifOff
			const still = "mxc://example.org/cachedPNG"
			src := &tenorPreviewSource{Source: a.src, bytes: pngPicture(), preview: model.Preview{
				Title: tenorTitle, Image: still,
			}}
			a.src = src
			// A preview thumbnail must not use the attachment downloader.
			tt := ui.NewTester(a.View, 1100, 700)
			tenorUpdate(t, queued)
			tt.Frame()
			if len(src.loads) != 1 || src.loads[0].URL != still || src.loads[0].Kind != model.MediaImage || src.attachmentLoads != 0 {
				t.Fatalf("preview loads = %v, attachment loads = %d", src.loads, src.attachmentLoads)
			}
			tenorUpdate(t, queued)
			tt.Frame()
			card, media := a.timelinePreview(ev, a.doc(ev))
			_, hasGIF := tt.Find("GIF")
			if card == nil || card.Image.Still == nil || len(media) != 0 || !tt.HasText(tenorTitle) || hasGIF {
				t.Fatalf("wanted the website card and a still thumbnail, got %q", tt.Texts())
			}
		})
	}
}

func TestTenorGIFOnlyCardKeepsFirstFrame(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprintf("direct=%v", direct), func(t *testing.T) {
			a, ev, queued := tenorTimeline(t, "Look at "+tenorShare, "")
			a.prefs.previewsDirect, a.prefs.previewsE2EE = direct, true
			const mxc = "mxc://example.org/cachedGIF"
			src := &tenorPreviewSource{Source: a.src, bytes: tenorFixtureGIF(), preview: model.Preview{
				Title: tenorTitle, Image: mxc, GIF: mxc,
			}}
			a.src = src
			var pageHits, gifHits atomic.Int32
			a.previewFetcher = &linkpreview.Client{HTTP: &http.Client{Transport: tenorRoundTrip(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case tenorShare:
					pageHits.Add(1)
					return tenorResponse(req, http.StatusOK, "text/html", tenorHead), nil
				case tenorRendition:
					gifHits.Add(1)
					return tenorResponse(req, http.StatusOK, "image/gif", string(src.bytes)), nil
				default:
					return nil, fmt.Errorf("unexpected preview request: %s", req.URL)
				}
			})}}

			a.timelinePreview(ev, a.doc(ev))
			tenorUpdate(t, queued)
			card, tiles := a.timelinePreview(ev, a.doc(ev))
			if card == nil || card.Image.Label != tenorTitle || len(tiles) != 0 {
				t.Fatalf("expected a website card with a thumbnail request, got card=%+v tiles=%v", card, tiles)
			}
			tenorUpdate(t, queued)
			card, tiles = a.timelinePreview(ev, a.doc(ev))
			if card == nil || card.Image.Still == nil || len(tiles) != 0 || len(a.gifs) != 0 {
				t.Fatal("the card needs a still thumbnail, not an animation")
			}
			if direct {
				if pageHits.Load() != 1 || gifHits.Load() != 1 || len(src.loads) != 0 {
					t.Fatalf("direct preview used the wrong transport: page=%d GIF=%d MXC=%v", pageHits.Load(), gifHits.Load(), src.loads)
				}
			} else if pageHits.Load() != 0 || gifHits.Load() != 0 || len(src.loads) != 1 || src.loads[0].Kind != model.MediaGIF {
				t.Fatalf("homeserver preview did not request the cached GIF once: page=%d GIF=%d MXC=%v", pageHits.Load(), gifHits.Load(), src.loads)
			}
			if src.attachmentLoads != 0 {
				t.Fatal("a thumbnail used the ordinary attachment loader")
			}
		})
	}
}

func TestTenorFallbackReloadsOnlyStillAfterEviction(t *testing.T) {
	a, ev, queued := tenorTimeline(t, tenorShare, "")
	a.prefs.previewsE2EE = true
	const mxc = "mxc://example.org/longGIF"
	src := &tenorPreviewSource{Source: a.src, bytes: tenorLongTinyGIF(t), renderOnly: true, preview: model.Preview{
		Title: tenorTitle, Image: mxc, GIF: mxc,
	}}
	a.src = src
	doc := a.doc(ev)
	a.timelinePreview(ev, doc)
	tenorUpdate(t, queued) // metadata
	a.timelinePreview(ev, doc)
	tenorUpdate(t, queued) // animation declined; first frame saved
	card, tiles := a.timelinePreview(ev, doc)
	if card == nil || card.Image.Still == nil || len(tiles) != 0 || len(src.loads) != 1 || src.loads[0].Kind != model.MediaGIF {
		t.Fatal("fixture must begin with a GIF-only fallback card and one rendition request")
	}
	for i := range stillMax {
		a.keepStill(fmt.Sprintf("other-picture-%d", i), ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1))))
	}
	if a.stills[a.previewStillKey(tenorShare, mxc)] != nil {
		t.Fatal("fixture did not evict the original still")
	}
	a.timelinePreview(ev, doc)
	if len(src.loads) != 2 || src.loads[1].URL != mxc || src.loads[1].Kind != model.MediaGIF || src.attachmentLoads != 0 {
		t.Fatalf("after eviction, the still needs the same bounded rendition download; got %v", src.loads)
	}
	if a.previews[tenorShare].gif != tenorGIFStillOnly {
		t.Fatal("reloading the still must not start another animation attempt")
	}
	tenorUpdate(t, queued)
	card, tiles = a.timelinePreview(ev, doc)
	if card == nil || card.Image.Still == nil || len(tiles) != 0 || len(a.gifs) != 0 || len(src.loads) != 2 {
		t.Fatal("reloaded fallback must have a still and not retry playback")
	}
}

func TestWebsiteCardKeepsAnimatedWebPFirstFrame(t *testing.T) {
	a, ev, queued := tenorTimeline(t, "See https://example.org/article", "")
	a.prefs.previewsE2EE = true
	data, err := base64.StdEncoding.DecodeString(animatedWebP)
	if err != nil {
		t.Fatal(err)
	}
	src := &tenorPreviewSource{Source: a.src, bytes: data, preview: model.Preview{
		Title: "An article", Image: "mxc://example.org/webp",
	}}
	a.src = src
	a.timelinePreview(ev, a.doc(ev))
	tenorUpdate(t, queued)
	a.timelinePreview(ev, a.doc(ev))
	tenorUpdate(t, queued)
	card, tiles := a.timelinePreview(ev, a.doc(ev))
	if card == nil || card.Image.Still == nil || len(tiles) != 0 || len(a.gifs) != 0 || src.attachmentLoads != 0 {
		t.Fatal("animated WebP thumbnail must use its first frame and stay on the preview loader")
	}
}

func TestTenorShareRendersGIFFromHomeserver(t *testing.T) {
	a, ev, queued := tenorTimeline(t, tenorShare, `<a href="`+tenorShare+`">`+tenorShare+`</a>`)
	a.prefs.previewsE2EE = true
	a.prefs.gifAutoplay = false
	src := &tenorPreviewSource{Source: a.src, bytes: tenorFixtureGIF(), preview: model.Preview{
		URL: tenorRendition, Site: "Tenor", Title: tenorTitle, Image: "mxc://example.org/cachedGIF", GIF: "mxc://example.org/cachedGIF",
	}}
	a.src = src
	var direct atomic.Int32
	a.previewFetcher = &linkpreview.Client{HTTP: &http.Client{Transport: tenorRoundTrip(func(req *http.Request) (*http.Response, error) {
		direct.Add(1)
		return nil, fmt.Errorf("homeserver preview must not fetch %s from this device", req.URL)
	})}}
	tt := ui.NewTester(a.View, 390, 844)
	tenorUpdate(t, queued)
	tt.Frame()
	tenorUpdate(t, queued)
	tt.Frame()
	if !tt.HasText("GIF") || tt.HasText(tenorTitle) || tt.HasText(tenorShare) {
		t.Fatalf("phone did not replace the link card with a GIF")
	}
	_, tiles := a.timelinePreview(ev, a.doc(ev))
	if len(tiles) != 1 || !tiles[0].Paused || tiles[0].Player == nil || !tiles[0].Player.Loop() {
		t.Fatalf("expected a looping native GIF that honors Animate GIFs off: %+v", tiles)
	}
	if len(src.loads) != 1 || src.loads[0].URL != src.preview.GIF || direct.Load() != 0 {
		t.Fatalf("homeserver loads = %v, direct requests = %d", src.loads, direct.Load())
	}
	snap(t, "tenor-share-gif-phone", tt)
}

func TestTenorPlaybackResumesAfterSettingsToggle(t *testing.T) {
	a, ev, queued := tenorTimeline(t, tenorShare, "")
	a.prefs.previewsE2EE = true
	a.prefs.gifAutoplay = false
	src := &tenorPreviewSource{Source: a.src, bytes: tenorFixtureGIF(), preview: model.Preview{
		Title: tenorTitle, Image: "mxc://example.org/cachedGIF", GIF: "mxc://example.org/cachedGIF",
	}}
	a.src = src
	tt := ui.NewTester(a.View, 1100, 860)
	tenorUpdate(t, queued)
	tt.Frame()
	tenorUpdate(t, queued)
	tt.Frame()
	_, tiles := a.timelinePreview(ev, a.doc(ev))
	if len(tiles) != 1 || tiles[0].Player == nil || tiles[0].Player.Playing() {
		t.Fatalf("expected a paused native player, got %+v", tiles)
	}
	p := tiles[0].Player
	before := p.Position()
	tt.Advance(70 * time.Millisecond)
	if p.Position() != before {
		t.Fatal("GIF advanced with Animate GIFs off")
	}
	for _, on := range []bool{true, false, true} {
		for _, label := range []string{"Settings", "Appearance"} {
			if err := tt.Click(label); err != nil {
				t.Fatalf("click %s: %v", label, err)
			}
		}
		tt.Scroll(860, 640, 0, 1050)
		switchNode, ok := tt.AccessByRole(ui.RoleSwitch, "Animate GIFs")
		b := switchNode.Bounds
		if !ok || switchNode.Offscreen || b.W <= 0 || b.H <= 0 {
			t.Fatalf("Animate GIFs switch not visible: %+v", switchNode)
		}
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		if a.prefs.gifAutoplay != on {
			t.Fatal("the Animate GIFs switch did not change the preference")
		}
		if err := tt.Click("Close settings"); err != nil {
			t.Fatal(err)
		}
		before := p.Position()
		box, built := tt.Find("GIF")
		x, y := int(box.X+box.W/2), int(box.Y+box.H/2)
		pixel := tt.Image().RGBAAt(x, y)
		tt.Advance(40 * time.Millisecond)
		_, tiles := a.timelinePreview(ev, a.doc(ev))
		if a.prefs.gifAutoplay != on || len(tiles) != 1 || tiles[0].Player != p || p.Playing() != on || (on && p.Position() == before) || !built || box.H <= 0 || len(src.loads) != 1 {
			t.Fatalf("Animate GIFs = %v (want %v), playing = %v, position = %v → %v, box = %v, loads = %d", a.prefs.gifAutoplay, on, p.Playing(), before, p.Position(), box, len(src.loads))
		}
		if !on && (pixel != (color.RGBA{154, 25, 48, 255}) || tt.Image().RGBAAt(x, y) != pixel) {
			t.Fatalf("disabled GIF didn't hold the first frame: %v → %v", pixel, tt.Image().RGBAAt(x, y))
		}
	}
}

func TestTenorOverscanDoesNotAdvancePlayback(t *testing.T) {
	a, ev, queued := tenorTimeline(t, tenorShare, "")
	a.openRoom(ev.Room, openRoomPassively)
	a.prefs.previewsE2EE = true
	events := []model.Event{ev}
	for i := range 30 {
		msg := ev
		msg.ID = fmt.Sprintf("$filler%d", i)
		msg.Body = fmt.Sprintf("Message number %d", i)
		events = append(events, msg)
	}
	src := &tenorPreviewSource{Source: timeline{a.src, events}, bytes: tenorFixtureGIF(), preview: model.Preview{
		Title: tenorTitle, Image: "mxc://example.org/cachedGIF", GIF: "mxc://example.org/cachedGIF",
	}}
	a.src = src
	ls := a.listState(ev.Room)
	ls.ScrollTo(1, ui.Start) // row 0 is the date, row 1 is the GIF
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.View(c)
	}, 1100, 420)
	tenorUpdate(t, queued)
	tt.Frame()
	tenorUpdate(t, queued)
	tt.Frame()
	box, built := tt.Find("GIF")
	if !built || box.H <= 0 {
		t.Fatalf("expected the GIF on screen, box = %v", box)
	}
	_, tiles := a.timelinePreview(ev, a.doc(ev))
	p := tiles[0].Player
	before := p.Position()
	tt.Advance(40 * time.Millisecond)
	if p.Position() == before {
		t.Fatal("visible GIF did not advance")
	}
	tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, 222)
	box, built = tt.Find("GIF")
	if !built || (box.W > 0 && box.H > 0) {
		t.Fatalf("fixture must keep a built but clipped GIF row: found = %v, box = %v", built, box)
	}
	// Let queued decoder work and the scroll UI's wake-ups settle, then
	// verify the clipped row does not itself keep rebuilding the view.
	tt.Advance(500 * time.Millisecond)
	count := builds
	tt.Advance(300 * time.Millisecond)
	if builds != count {
		t.Fatalf("clipped overscan kept the timeline rebuilding: %d extra builds", builds-count)
	}
	ls.ScrollTo(1, ui.Start)
	tt.Frame()
	before = p.Position()
	tt.Advance(40 * time.Millisecond)
	if box, built := tt.Find("GIF"); !built || box.H <= 0 || p.Position() == before {
		t.Fatalf("returning to the GIF did not resume, box = %v, position %v → %v", box, before, p.Position())
	}
}

func TestTenorShareKeepsWebsiteFallback(t *testing.T) {
	for _, tc := range []struct {
		name, body, head, mime, data string
		gifOff, fetchGIF             bool
		status                       int
	}{
		{name: "unsafe metadata", head: strings.Replace(tenorHead, tenorRendition, "https://media1.tenor.com.example/i/cat.gif", 1)},
		{name: "video only", head: strings.Replace(tenorHead, tenorRendition, "https://media.tenor.com/i/cat.jpg", 1)},
		{name: "404", head: tenorHead, fetchGIF: true, status: http.StatusNotFound},
		{name: "wrong MIME", head: tenorHead, fetchGIF: true, status: http.StatusOK, mime: "video/mp4", data: string(twoFrameGIF())},
		{name: "corrupt GIF", head: tenorHead, fetchGIF: true, status: http.StatusOK, mime: "image/gif", data: "GIF89a"},
		{name: "long tiny GIF", head: tenorHead, fetchGIF: true, status: http.StatusOK, mime: "image/gif", data: string(tenorLongTinyGIF(t))},
		{name: "with message text", body: "Look at " + tenorShare, head: tenorHead, fetchGIF: true, status: http.StatusOK, mime: "image/gif", data: string(tenorFixtureGIF())},
		{name: "GIF previews off", head: tenorHead, gifOff: true, fetchGIF: true, status: http.StatusOK, mime: "image/gif", data: string(tenorFixtureGIF())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == "" {
				body = tenorShare
			}
			a, ev, queued := tenorTimeline(t, body, "")
			a.prefs.previewsDirect, a.prefs.previewsE2EE, a.prefs.gifPreviews = true, true, !tc.gifOff
			var requests []string
			a.previewFetcher = &linkpreview.Client{HTTP: &http.Client{Transport: tenorRoundTrip(func(req *http.Request) (*http.Response, error) {
				requests = append(requests, req.URL.String())
				switch req.URL.String() {
				case tenorShare:
					return tenorResponse(req, http.StatusOK, "text/html", tc.head), nil
				case tenorRendition:
					return tenorResponse(req, tc.status, tc.mime, tc.data), nil
				default:
					return nil, fmt.Errorf("unexpected request %s", req.URL)
				}
			})}}
			doc := a.doc(ev)
			a.timelinePreview(ev, doc)
			tenorUpdate(t, queued)
			a.timelinePreview(ev, doc)
			want := []string{tenorShare}
			if tc.fetchGIF {
				tenorUpdate(t, queued)
				want = append(want, tenorRendition)
			}
			for range 3 {
				card, media := a.timelinePreview(ev, doc)
				if card == nil || card.Title != tenorTitle || card.URL != tenorShare || len(media) != 0 {
					t.Fatalf("card = %+v, media = %v; wanted the Tenor website fallback", card, media)
				}
				if (tc.name == "long tiny GIF" || tc.name == "with message text" || tc.gifOff) && card.Image.Still == nil {
					t.Fatal("the website card lost its first frame")
				}
			}
			if !slices.Equal(requests, want) {
				t.Fatalf("requests = %v, want %v", requests, want)
			}
		})
	}
}

func TestTenorSharePreviewPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name, formatted            string
		linkOff, noE2EE, dismissed bool
	}{
		{name: "link previews off", linkOff: true},
		{name: "encrypted opt-in off", noE2EE: true},
		{name: "dismissed preview", dismissed: true},
		{name: "spoiler", formatted: `<span data-mx-spoiler><a href="` + tenorShare + `">` + tenorShare + `</a></span>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, direct := range []bool{false, true} {
				a, ev, _ := tenorTimeline(t, tenorShare, tc.formatted)
				a.prefs.previewsDirect, a.prefs.linkPreviews, a.prefs.previewsE2EE = direct, !tc.linkOff, !tc.noE2EE
				a.noPreview[ev.ID] = tc.dismissed
				if card, media := a.timelinePreview(ev, a.doc(ev)); card != nil || len(media) != 0 || len(a.previews) != 0 {
					t.Fatalf("direct = %v: a gated preview was requested", direct)
				}
			}
		})
	}
}

func TestTenorHomeserverPreviewDoesNotFetchOfferedWebGIF(t *testing.T) {
	a, ev, queued := tenorTimeline(t, tenorShare, "")
	a.prefs.previewsE2EE = true
	src := &tenorPreviewSource{Source: a.src, preview: model.Preview{
		Title: tenorTitle, Image: tenorRendition, GIF: tenorRendition,
	}}
	a.src = src
	var direct atomic.Int32
	a.previewFetcher = &linkpreview.Client{HTTP: &http.Client{Transport: tenorRoundTrip(func(req *http.Request) (*http.Response, error) {
		direct.Add(1)
		return nil, fmt.Errorf("unexpected request %s", req.URL)
	})}}
	doc := a.doc(ev)
	a.timelinePreview(ev, doc)
	tenorUpdate(t, queued)
	if card, media := a.timelinePreview(ev, doc); card == nil || card.Title != tenorTitle || len(media) != 0 || len(src.loads) != 0 || direct.Load() != 0 {
		t.Fatalf("card = %+v, media = %v, homeserver loads = %v, device requests = %d", card, media, src.loads, direct.Load())
	}
}
