package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestVideoMessagesUsePlayableTiles(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	for _, ev := range []model.Event{
		{ID: "$clip", Kind: model.EventMedia, Body: "clip.mp4", Media: []model.Media{{Kind: model.MediaVideo, Name: "clip.mp4", URL: "mxc://example.org/video"}}},
		{ID: "$link", Kind: model.EventText, Body: "https://example.org/clip.mp4"},
	} {
		_, media, _ := a.content(ev)
		if len(media) != 1 || media[0].Kind != kit.MediaVideo || media[0].W <= media[0].H || media[0].Video == nil {
			t.Errorf("%s: want a playable, landscape video tile; got %+v", ev.ID, media)
		}
	}
}

func TestSpoilerVideoRevealsBeforePlayback(t *testing.T) {
	src := &inlineVideoTestSource{Source: mock.New(time.Now()), spoiler: true}
	a := New(src, nil)
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	if a.playingVideo != nil {
		t.Fatal("revealing a spoiler unexpectedly started playback")
	}
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	if a.playingVideo == nil {
		t.Fatal("clicking the revealed video did not start playback")
	}
}

func TestVisibleMatrixVideoPosterWaitsForSpoilerReveal(t *testing.T) {
	src := &inlineVideoTestSource{Source: mock.New(time.Now()), spoiler: true, url: "mxc://example.org/clip", size: 1024}
	a := New(src, nil)
	a.runUI = func(func()) {} // the fixture holds the download in flight
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	if len(src.loads) != 0 {
		t.Fatal("hidden spoiler requested its video")
	}
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(src.loads) != 1 || src.loads[0] != src.url || a.playingVideo != nil {
		t.Fatalf("revealed spoiler should request its poster without playing; loads=%v, playing=%v", src.loads, a.playingVideo != nil)
	}
}

func TestDirectVideoLinkDoesNotOfferAPreload(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	_, media, _ := a.content(model.Event{ID: "$link", Kind: model.EventText, Body: "https://example.invalid/clip.mp4"})
	if len(media) != 1 || media[0].Video == nil || media[0].Video.Poster != nil {
		t.Fatal("a direct video link must be playable without exposing a preload callback")
	}
}

func TestDirectVideoBrowserHandoffUsesCurrentLink(t *testing.T) {
	const first = "https://example.invalid/first.mp4?token=abc%2Bdef"
	const second = "https://example.invalid/second.mp4?token=xyz%2B123"
	src := &inlineVideoTestSource{Source: mock.New(time.Now()), link: first}
	a := New(src, nil)
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	if len(tt.OpenedURLs()) != 0 || a.playingVideo != nil {
		t.Fatal("rendering the direct link opened it")
	}
	button, ok := tt.AccessByRole(ui.RoleButton, "Open in browser")
	if !ok {
		t.Fatal("direct video has no browser fallback before playback")
	}
	x, y := button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2
	tt.Press(x, y)
	src.link = second
	a.srcGen++
	settle(tt)
	tt.Release(x, y)
	if len(tt.OpenedURLs()) != 0 {
		t.Fatal("a stale press opened a replaced video link")
	}
	if err := tt.Click("Open in browser"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != second || a.playingVideo != nil {
		t.Fatalf("browser handoff opened %v, playback=%v", got, a.playingVideo != nil)
	}
	if err := tt.Click("Video"); err != nil || a.playingVideo == nil {
		t.Fatalf("could not start inline video: %v", err)
	}
	// Headless dispatch is disabled, so no request is made to the fixture URL.
	a.playingVideo.message = "Could not play this video."
	settle(tt)
	if err := tt.Click("Open in browser"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 2 || got[1] != second {
		t.Fatalf("browser fallback after decode failure opened %v", got)
	}
}

func TestVideoPosterLimitIncludesOutOfViewDownloads(t *testing.T) {
	src := &inlineVideoTestSource{Source: mock.New(time.Now()), url: "mxc://example.org/clip", size: 1024}
	a := New(src, nil)
	updates := make(chan func(), 1)
	a.runUI = func(f func()) { updates <- f }
	a.open("!crit")
	for i := 0; i < videoPosterSlots+1; i++ {
		ev := src.Timeline("!crit")[0]
		ev.ID += strconv.Itoa(i)
		_, media, _ := a.content(ev)
		media[0].Video.Poster()
	}
	if len(src.loads) != videoPosterSlots {
		t.Fatalf("got %d downloads; want %d", len(src.loads), videoPosterSlots)
	}
	a.open("!trip")
	ev := src.Timeline("!crit")[0]
	ev.ID += "next-room"
	_, media, _ := a.content(ev)
	media[0].Video.Poster()
	if len(a.videoPosters) != 0 || len(src.loads) != videoPosterSlots {
		t.Fatal("opening a new room retained old posters or exceeded the in-flight limit")
	}
	src.done[0](nil, nil)
	select {
	case f := <-updates:
		f()
	case <-time.After(time.Second):
		t.Fatal("poster download did not release its slot")
	}
	media[0].Video.Poster()
	if len(src.loads) != videoPosterSlots+1 {
		t.Fatal("freed slot was not reusable")
	}
}

func TestNativeVideoPlaysInline(t *testing.T) {
	if os.Getenv("SLOPEMENT_TEST_NATIVE_VIDEO") != "1" {
		t.Skip("requires system video codecs")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal("native video test requires ffmpeg to generate its local fixture")
	}
	clip := filepath.Join(t.TempDir(), "pattern.mp4")
	// Keep enough clip after the 67% seek for a slow fullscreen and click test.
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=12", "-c:v", "mpeg4", clip).CombinedOutput(); err != nil {
		t.Fatalf("generate test video: %v: %s", err, out)
	}
	data, err := os.ReadFile(clip)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("desktop", func(t *testing.T) { testNativeVideoControls(t, data, 1100, 780, "") })
	t.Run("phone-width", func(t *testing.T) {
		defer kit.SetPhoneOS(kit.SetPhoneOS(true))
		testNativeVideoControls(t, data, 360, 740, "-phone")
	})
}

func testNativeVideoControls(t *testing.T, data []byte, width, height int, suffix string) {
	seed := mock.New(time.Now())
	src := &inlineVideoTestSource{Source: seed, clip: data}
	a := New(src, nil)
	updates := make(chan func(), 8)
	a.runUI = func(f func()) { updates <- f }
	a.open("!crit")
	t.Cleanup(a.Detach)
	var beforeView func()
	tt := ui.NewTester(func(c *ui.Context) {
		if f := beforeView; f != nil {
			beforeView = nil
			f()
		}
		a.View(c)
	}, width, height)
	settle(tt)
	for until := time.Now().Add(5 * time.Second); !hasVideoPattern(tt); {
		if time.Now().After(until) {
			t.Fatal("no decoded video preview before Play")
		}
		select {
		case f := <-updates:
			f()
		default:
		}
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if a.playingVideo != nil {
		t.Fatal("the preview started inline playback without a click")
	}
	var poster *ui.VideoPlayer
	for _, p := range a.videoPosters {
		poster = p.player
	}
	if poster == nil || !poster.Ready() || poster.Playing() || !poster.Muted() {
		t.Fatal("expected a ready, paused, muted poster player")
	}
	position := poster.Position()
	tt.Advance(time.Second)
	if poster.Position() != position || poster.Playing() {
		t.Fatal("the poster advanced before Play")
	}
	snap(t, "slopement-video-poster"+suffix, tt)
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	if a.viewer {
		t.Fatal("video opened a fullscreen viewer instead of playing inline")
	}
	if a.playingVideo == nil || a.playingVideo.player != poster || poster.Muted() {
		t.Fatal("Play did not reuse and unmute the prepared poster")
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case f := <-updates:
			f()
		default:
		}
		tt.Frame()
		if v := a.playingVideo; v != nil && v.player != nil {
			if err := v.player.Err(); err != nil {
				t.Fatal(err)
			}
			if v.player.Ready() && v.player.Position() > 200*time.Millisecond {
				if w, h := v.player.Size(); w != 320 || h != 180 {
					t.Fatalf("wrong rendered dimensions: %dx%d", w, h)
				}
				snap(t, "slopement-video-playing"+suffix, tt)
				if err := tt.Click("Pause video"); err != nil || v.player.Playing() {
					t.Fatalf("pause failed: %v", err)
				}
				seek, ok := tt.AccessByRole(ui.RoleSlider, "Video timeline")
				if !ok || !seek.Focusable || seek.Bounds.W <= 0 {
					t.Fatalf("missing usable seek slider: %+v", seek)
				}
				tt.ClickAt(seek.Bounds.X+seek.Bounds.W*0.67, seek.Bounds.Y+seek.Bounds.H/2)
				for until := time.Now().Add(2 * time.Second); v.player.Position() < 7*time.Second && time.Now().Before(until); {
					tt.Frame()
					time.Sleep(20 * time.Millisecond)
				}
				if v.player.Position() < 7*time.Second || v.player.Playing() {
					t.Fatalf("seeking did not advance the paused playhead: %v", v.player.Position())
				}
				if err := tt.Click("Play video"); err != nil || !v.player.Playing() {
					t.Fatalf("resume failed: %v", err)
				}
				if err := tt.Click("Enter fullscreen"); err != nil {
					t.Fatal(err)
				}
				if _, ok := tt.Access("Exit fullscreen"); !ok || a.playingVideo != v || !v.player.Playing() {
					t.Fatal("fullscreen did not preserve the playing video")
				}
				if dialog, ok := tt.AccessByRole(ui.RoleDialog, "Fullscreen video"); !ok || dialog.Bounds.W != float32(width) || dialog.Bounds.H != float32(height) {
					t.Fatalf("fullscreen video did not fill the window: %+v", dialog.Bounds)
				}
				snap(t, "slopement-video-fullscreen"+suffix, tt)
				if err := tt.Click("Playback speed"); err != nil {
					t.Fatal(err)
				}
				if err := tt.Click("1.5×"); err != nil || v.player.Rate() != 1.5 {
					t.Fatalf("changing fullscreen playback speed: rate=%v, click=%v", v.player.Rate(), err)
				}
				tt.Key(0, ui.KeyEscape)
				if _, ok := tt.Access("Enter fullscreen"); !ok || a.playingVideo != v || v.player.Rate() != 1.5 {
					t.Fatal("Escape did not restore the inline video")
				}
				tt.Advance(time.Second)
				if err := tt.Click("Video picture"); err != nil {
					t.Fatal(err)
				}
				if v.player.Playing() || v.fullscreen {
					t.Fatal("single picture click did not pause inline playback immediately")
				}
				tt.Advance(time.Second)
				if v.player.Playing() || v.fullscreen {
					t.Fatal("single picture click produced a delayed action")
				}
				if err := tt.Click("Video picture"); err != nil {
					t.Fatal(err)
				}
				if !v.player.Playing() || v.fullscreen {
					t.Fatal("separate picture click did not resume inline playback immediately")
				}
				tt.Advance(time.Second)
				checkVideoPictureDoubleClick(t, tt, a, v, false, true)
				tt.Key(0, ui.KeyBack)
				if v.fullscreen || a.room != "!crit" || a.playingVideo != v || !v.player.Playing() {
					t.Fatal("Back should leave fullscreen, not leave the conversation or pause playback")
				}
				if err := tt.Click("Pause video"); err != nil || v.player.Playing() {
					t.Fatalf("pause before double click failed: %v", err)
				}
				checkVideoPictureDoubleClick(t, tt, a, v, false, false)
				checkVideoPictureDoubleClick(t, tt, a, v, true, false)
				checkVideoPictureInterruptedClicks(t, tt, v)
				if suffix == "-phone" {
					checkVideoPictureTap(t, tt, v)
				}
				if err := tt.Click("Enter fullscreen"); err != nil {
					t.Fatal(err)
				}
				checkVideoPictureTransportDuringPress(t, tt, v, nil)
				checkVideoPictureTransportDuringPress(t, tt, v, func(input func()) {
					// Dispatch both real events at the start of a frame. The
					// Tester's nested settle attempts can't build while MyGo
					// is already in a frame, so both reach this same view pass.
					beforeView = input
					tt.Frame()
				})
				// Escape while a picture press is held must not turn its late
				// release into a click on the reappearing inline video.
				playing := v.player.Playing()
				x, y := videoPictureCenter(t, tt)
				tt.Press(x, y)
				tt.Key(0, ui.KeyEscape)
				tt.Release(x, y)
				if v.fullscreen || v.player.Playing() != playing {
					t.Fatal("a press that outlived fullscreen changed playback on release")
				}
				if err := tt.Click("Enter fullscreen"); err != nil {
					t.Fatal(err)
				}
				a.open("!trip")
				settle(tt)
				if a.viewer || a.playingVideo != nil {
					t.Fatal("leaving the room did not release the inline player")
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no decoded video reached the inline player: %+v", a.playingVideo)
}

func checkVideoPictureDoubleClick(t *testing.T, tt *ui.Tester, a *App, v *playingVideo, fullscreen, playing bool) {
	t.Helper()
	tt.Advance(time.Second)
	x, y := videoPictureCenter(t, tt)
	tt.ClickAt(x, y)
	if v.player.Playing() == playing || v.fullscreen != fullscreen {
		t.Fatal("first click should toggle immediately without changing fullscreen")
	}
	tt.Press(x, y)
	if v.fullscreen != fullscreen || v.player.Playing() == playing {
		t.Fatal("a second press alone should not commit the double click")
	}
	tt.Release(x, y)
	if v.fullscreen == fullscreen || v.player.Playing() != playing {
		t.Fatalf("double click from fullscreen=%t, playing=%t ended at fullscreen=%t, playing=%t", fullscreen, playing, v.fullscreen, v.player.Playing())
	}
	label := "Exit fullscreen"
	if fullscreen {
		label = "Enter fullscreen"
	}
	tt.Advance(time.Second)
	if _, ok := tt.Access(label); !ok || a.playingVideo != v || v.player.Playing() != playing || v.player.Rate() != 1.5 {
		t.Fatal("the new presentation did not retain the same player, playback state and speed")
	}
}

func checkVideoPictureInterruptedClicks(t *testing.T, tt *ui.Tester, v *playingVideo) {
	t.Helper()
	x, y := videoPictureCenter(t, tt)
	tt.ClickAt(x, y)
	tt.Press(x, y)
	tt.CancelPress()
	if v.fullscreen || !v.player.Playing() {
		t.Fatal("a canceled second click undid the first picture click")
	}
	if err := tt.Click("Pause video"); err != nil || v.player.Playing() {
		t.Fatalf("the explicit pause did not take precedence: %v", err)
	}
	tt.ClickAt(x, y)
	if v.fullscreen || !v.player.Playing() {
		t.Fatal("a picture click after an explicit pause did not behave as a fresh single")
	}
	tt.Advance(time.Second)
	if v.fullscreen || !v.player.Playing() {
		t.Fatal("an interrupted gesture changed playback later")
	}
}

func checkVideoPictureTransportDuringPress(t *testing.T, tt *ui.Tester, v *playingVideo, batch func(func())) {
	t.Helper()
	if v.player.Playing() {
		if err := tt.Click("Pause video"); err != nil {
			t.Fatal(err)
		}
	}
	tt.Advance(time.Second)
	x, y := videoPictureCenter(t, tt)
	tt.ClickAt(x, y) // starts playing, so the explicit action is Pause
	tt.Press(x, y)   // start the second click without releasing it
	for i := 0; i < 6 && !tt.Focused("Pause video"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("Pause video") || !v.player.Playing() {
		t.Fatal("could not focus Pause during the second picture press")
	}
	if batch == nil {
		tt.Key(0, ui.KeyEnter)
		if v.player.Playing() || !v.fullscreen {
			t.Fatal("the explicit pause did not take effect")
		}
		tt.Release(x, y)
	} else {
		batch(func() {
			tt.Key(0, ui.KeyEnter)
			tt.Release(x, y)
			if !v.player.Playing() || !v.fullscreen {
				t.Fatal("test did not queue both inputs before the view handled them")
			}
		})
	}
	if v.player.Playing() || !v.fullscreen {
		t.Fatalf("stale second release overrode explicit Pause (same frame=%t, playing=%t, fullscreen=%t)", batch != nil, v.player.Playing(), v.fullscreen)
	}
}

func checkVideoPictureTap(t *testing.T, tt *ui.Tester, v *playingVideo) {
	t.Helper()
	x, y := videoPictureCenter(t, tt)
	tt.FingerDown(x, y)
	if !v.player.Playing() {
		t.Fatal("holding a finger down paused before the tap completed")
	}
	tt.FingerUp(x, y)
	if v.player.Playing() || v.fullscreen {
		t.Fatal("a completed tap did not pause immediately")
	}
}

func videoPictureCenter(t *testing.T, tt *ui.Tester) (float32, float32) {
	t.Helper()
	picture, ok := tt.Access("Video picture")
	if !ok {
		t.Fatal("missing video picture")
	}
	return picture.Bounds.X + picture.Bounds.W/2, picture.Bounds.Y + picture.Bounds.H/2
}

// Detect the generated test pattern's saturated green pixels inside the tile,
// not merely a native player object that may never have painted a frame.
func hasVideoPattern(tt *ui.Tester) bool {
	tile, ok := tt.Access("Test pattern.mp4")
	if !ok {
		return false
	}
	img := tt.Image()
	b := tile.Bounds
	green := 0
	for y := int(b.Y); y < int(b.Y+b.H); y += 4 {
		for x := int(b.X); x < int(b.X+b.W); x += 4 {
			p := img.RGBAAt(x, y)
			if p.G > 180 && p.R < 70 && p.B < 70 {
				green++
				if green >= 10 {
					return true
				}
			}
		}
	}
	return false
}

type inlineVideoTestSource struct {
	*mock.Source
	link    string
	clip    []byte
	spoiler bool
	url     string
	size    int64
	loads   []string
	done    []func([]byte, error)
}

func (s *inlineVideoTestSource) LoadMediaBounded(m model.Media, _ int64, done func([]byte, error)) {
	s.loads = append(s.loads, m.URL)
	s.done = append(s.done, done)
}

func (s *inlineVideoTestSource) Timeline(room string) []model.Event {
	if room != "!crit" {
		return s.Source.Timeline(room)
	}
	if s.link != "" {
		return []model.Event{{ID: "$test-clip", Room: room, Sender: s.Me().ID, Time: time.Now(),
			Kind: model.EventText, Body: s.link}}
	}
	return []model.Event{{ID: "$test-clip", Room: room, Sender: s.Me().ID, Time: time.Now(),
		Kind: model.EventMedia, Body: "Test pattern.mp4",
		Media: []model.Media{{Kind: model.MediaVideo, Name: "Test pattern.mp4", Mime: "video/mp4", Local: s.clip, Spoiler: s.spoiler, URL: s.url, Size: s.size}},
	}}
}
