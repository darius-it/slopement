package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"slopement/model"
)

type noticeOutput struct{ banners, chimes int }

// captureNoticeOutput replaces the native notification and audio boundaries.
func captureNoticeOutput(t *testing.T) *noticeOutput {
	t.Helper()
	out := new(noticeOutput)
	oldShow, oldChime, oldSystem := showNotification, playChime, systemSound
	showNotification = func(mygo.NotificationOptions) { out.banners++ }
	playChime = func() { out.chimes++ }
	systemSound = false
	t.Cleanup(func() { showNotification, playChime, systemSound = oldShow, oldChime, oldSystem })
	return out
}

func (out *noticeOutput) check(t *testing.T, a *App, n model.Notice, want noticeOutput) {
	t.Helper()
	*out = noticeOutput{}
	a.notice(n)
	if *out != want {
		t.Errorf("notice for %q: got %+v, want %+v", n.Event, *out, want)
	}
}

func TestCompactRoomNoticeAfterBackToChats(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	out := captureNoticeOutput(t)
	a := testApp()
	room, events := longTimeline(a, 2)
	body := events[len(events)-1].Body
	a.src = timeline{a.src, events}
	a.open(room.ID)
	a.focused = true
	a.prefs.notifyDesktop, a.prefs.notifySound = true, true
	dm := model.Notice{Room: room.ID, Event: "$new", Sender: room.Partner, DM: true, Title: room.Name, Body: "New message"}

	tt := ui.NewTester(a.View, 390, 780)
	settle(tt)
	if !tt.HasText(body) {
		t.Fatal("expected the room's timeline before Back")
	}
	out.check(t, a, dm, noticeOutput{})

	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Chats") || tt.HasText(body) || a.room != room.ID || a.view != viewRoom || !a.focused {
		t.Fatal("Back must show Chats while retaining the selected room and window focus")
	}
	out.check(t, a, dm, noticeOutput{banners: 1, chimes: 1})
	a.prefs.notifyDesktop = false
	out.check(t, a, dm, noticeOutput{chimes: 1})
	a.prefs.notifySound = false
	out.check(t, a, dm, noticeOutput{})
	a.prefs.notifyDesktop = true
	out.check(t, a, dm, noticeOutput{banners: 1})
	a.prefs.notifySound = true

	// Widening shows the same room again even though it isn't pushed.
	tt.SetSize(1100, 780)
	settle(tt)
	if !tt.HasText(body) || a.pushed {
		t.Fatal("the wide view should show the retained room without a push")
	}
	out.check(t, a, dm, noticeOutput{})
	tt.SetSize(390, 780)
	settle(tt)

	if err := tt.Click(room.Name); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(body) || !a.focused {
		t.Fatal("expected to reopen the same timeline without losing window focus")
	}
	out.check(t, a, dm, noticeOutput{})
	a.focused = false
	out.check(t, a, dm, noticeOutput{banners: 1, chimes: 1})
}

func TestRoomNoticeWithMediaViewerOpen(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	out := captureNoticeOutput(t)
	a := testApp()
	room, events := longTimeline(a, 2)
	const photo = "fixture-photo.png"
	events[0].Kind, events[0].Body = model.EventMedia, ""
	events[0].Media = []model.Media{{Kind: model.MediaImage, URL: "mxc://example.org/fixture", Name: photo, W: 160, H: 100}}
	a.src = timeline{a.src, events} // no media loader or network
	a.open(room.ID)
	a.focused = true
	a.prefs.notifyDesktop, a.prefs.notifySound = true, true
	dm := model.Notice{Room: room.ID, Event: "$during-viewer", Sender: room.Partner, DM: true, Title: room.Name, Body: "New message"}

	tt := ui.NewTester(a.View, 390, 780)
	settle(tt)
	if err := tt.Click(photo); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	viewer, ok := tt.Find("Media viewer")
	if !ok || viewer.W != 390 || viewer.H != 780 || !a.focused {
		t.Fatalf("expected the viewer to cover the foreground window, got %+v", viewer)
	}
	out.check(t, a, dm, noticeOutput{banners: 1, chimes: 1})

	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.viewer || !tt.HasText(events[1].Body) {
		t.Fatal("the viewer did not return to the room")
	}
	out.check(t, a, dm, noticeOutput{})
}

func TestRoomNoticeForASeparateThread(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	out := captureNoticeOutput(t)
	a, src, room := thrApp(t)
	a.focused = true
	a.prefs.notifyDesktop, a.prefs.notifySound = true, true
	const otherBody = "reply in the other thread"
	other := model.Event{ID: "$other-thread-reply", Room: room.ID, Sender: room.Partner,
		Kind: model.EventText, Body: otherBody, ThreadRoot: src.tl[3].ID, Time: a.now}
	src.tl[3].Thread = &model.Thread{Replies: 1, Last: other.Time, LastSender: other.Sender, Participants: []string{other.Sender}}
	src.tl = append(src.tl, other)

	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	n := model.Notice{Room: room.ID, Event: "$r1", ThreadRoot: src.tl[2].ID, Sender: room.Partner, DM: true, Body: "first threaded reply"}
	if tt.HasText(n.Body) || tt.HasText(otherBody) {
		t.Fatal("thread replies must be hidden when there is no thread panel")
	}
	out.check(t, a, n, noticeOutput{banners: 1, chimes: 1})

	if err := tt.Click("Open the thread: 2 replies"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(n.Body) || tt.HasText(otherBody) || !a.focused {
		t.Fatal("expected only the open thread's replies in the foreground room")
	}
	out.check(t, a, n, noticeOutput{})
	n.Event, n.Body, n.ThreadRoot = other.ID, other.Body, other.ThreadRoot
	out.check(t, a, n, noticeOutput{banners: 1, chimes: 1})
	n.Event, n.Body, n.ThreadRoot = src.tl[3].ID, src.tl[3].Body, ""
	out.check(t, a, n, noticeOutput{}) // a thread root still shows in the room

	if err := tt.Click("Close the panel"); err != nil {
		t.Fatal(err)
	}
	tt.SetSize(390, 780)
	settle(tt)
	if !tt.HasText(otherBody) {
		t.Fatal("expected the reply inline in the compact timeline")
	}
	n.Event, n.Body, n.ThreadRoot = other.ID, other.Body, other.ThreadRoot
	out.check(t, a, n, noticeOutput{})
}

type noticeTimelineSpy struct {
	*thrSource
	reads int
}

func (s *noticeTimelineSpy) Timeline(room string) []model.Event {
	s.reads++
	return s.thrSource.Timeline(room)
}

func TestRoomNoticeDoesNotBuildATimeline(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	out := captureNoticeOutput(t)
	a, src, room := thrApp(t)
	a.focused = true
	a.prefs.notifyDesktop, a.prefs.notifySound = true, true
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	spy := &noticeTimelineSpy{thrSource: src}
	a.src = spy
	n := model.Notice{Room: room.ID, Event: src.tl[3].ID, DM: true}
	out.check(t, a, n, noticeOutput{})
	if spy.reads != 0 {
		t.Errorf("receiving a notice built %d timelines on the UI thread", spy.reads)
	}
}

// chimes counts the sounds a test would have heard.
var chimes int

// What gets shown: not with notifications off, not for the room that is on
// screen in a window in front, not for a mention when mentions are off —
// and a chat message, or a mention, otherwise, quietly if sound is off.
func TestWhichNoticesShow(t *testing.T) {
	var shown []mygo.NotificationOptions
	var silent []bool
	old := showNotification
	showNotification = func(n mygo.NotificationOptions) { shown, silent = append(shown, n), append(silent, n.Silent) }
	oldChime := playChime
	playChime = func() { chimes++ }
	oldSystem := systemSound
	systemSound = false // the app's own chime; macOS is tried below
	defer func() { showNotification, playChime, systemSound = old, oldChime, oldSystem }()

	a := testApp()
	a.open("!crit")
	dm := model.Notice{Room: "!crit", Title: "Kai", Body: "hi", DM: true}
	mention := model.Notice{Room: "!other", Title: "Club", Body: "Kai: @you", Mention: true}

	a.focused = true
	a.notice(dm) // the room in view, window in front
	if len(shown) != 0 {
		t.Fatal("notified for the room on screen")
	}
	a.focused = false
	a.notice(dm) // window behind
	if len(shown) != 1 {
		t.Fatal("no notification with the window behind")
	}
	a.focused = true
	a.notice(mention) // another room, window in front
	if len(shown) != 2 {
		t.Fatal("no notification for another room")
	}

	a.prefs.notifyMentions = false
	a.notice(mention)
	if len(shown) != 2 {
		t.Fatal("a mention notified with mentions off")
	}
	a.notice(model.Notice{Room: "!x", DM: true, Mention: true}) // a chat is not a mention
	if len(shown) != 3 {
		t.Fatal("a chat message did not notify with mentions off")
	}

	// The sound is the app's own chime, and the banner silent.
	a.focused = false
	chimes = 0
	a.prefs.notifySound = true
	a.notice(dm)
	if chimes != 1 || !silent[len(silent)-1] {
		t.Fatalf("sound on: %d chimes, banner silent=%v", chimes, silent[len(silent)-1])
	}
	a.prefs.notifySound = false
	a.notice(dm)
	if chimes != 1 {
		t.Fatal("chimed with sound off")
	}

	// Banners off, sound on: the chime without a banner.
	a.prefs.notifyDesktop = false
	a.prefs.notifySound = true
	before := len(shown)
	a.notice(dm)
	if len(shown) != before {
		t.Fatal("notified with desktop notifications off")
	}
	if chimes != 2 {
		t.Fatal("no chime with banners off and sound on")
	}
	// Nothing at all for the room in front.
	a.focused = true
	a.open("!crit")
	a.notice(dm)
	if chimes != 2 {
		t.Fatal("chimed for the room on screen")
	}
}

// On macOS the banner carries the sound, so it is heard with the app in the
// background; without a banner the chime is what is left.
func TestSystemSoundOnTheBanner(t *testing.T) {
	var silent []bool
	played := 0
	old, oldChime, oldSystem := showNotification, playChime, systemSound
	showNotification = func(n mygo.NotificationOptions) { silent = append(silent, n.Silent) }
	playChime = func() { played++ }
	systemSound = true
	defer func() { showNotification, playChime, systemSound = old, oldChime, oldSystem }()

	a := testApp()
	a.focused = false
	dm := model.Notice{Room: "!x", Title: "Kai", Body: "hi", DM: true}
	a.notice(dm)
	if len(silent) != 1 || silent[0] || played != 0 {
		t.Fatalf("sound on: silent=%v, %d chimes", silent, played)
	}
	a.prefs.notifySound = false
	a.notice(dm)
	if len(silent) != 2 || !silent[1] || played != 0 {
		t.Fatalf("sound off: silent=%v, %d chimes", silent, played)
	}
	a.prefs.notifySound, a.prefs.notifyDesktop = true, false
	a.notice(dm)
	if len(silent) != 2 || played != 1 {
		t.Fatalf("banners off: silent=%v, %d chimes", silent, played)
	}
}

func TestNotificationThumbnailBanners(t *testing.T) {
	// A 16×16 solid red lossless WebP, encoded with ffmpeg's libwebp.
	webp, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TA8AAAAvD8ADAAcQ9Y/+ByKi/wEA")
	if err != nil {
		t.Fatal(err)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
		want image.Point
	}{
		{name: "avatar", data: noticeTestPNG(t, 96, 72), want: image.Pt(96, 72)},
		{name: "JPEG avatar", data: jpg.Bytes(), want: image.Pt(40, 30)},
		{name: "resize", data: noticeTestPNG(t, 512, 256), want: image.Pt(256, 128)},
		{name: "large photo", data: noticeTestPNG(t, 1200, 900)},
		{name: "unreadable", data: []byte("not an image")},
		{name: "animated avatar", data: twoFrameGIF(), want: image.Pt(24, 16)},
		{name: "WebP avatar", data: webp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var shown []mygo.NotificationOptions
			old := showNotification
			showNotification = func(n mygo.NotificationOptions) { shown = append(shown, n) }
			t.Cleanup(func() { showNotification = old })
			a, src, n := noticeImageApp(t)
			a.desktopNotice(n, true, true)
			if len(src.done) != 1 {
				t.Fatalf("got %d thumbnail requests, want one", len(src.done))
			}
			src.done[0](tc.data)
			if len(shown) != 1 || shown[0].Title != n.Title || shown[0].Body != n.Body || !shown[0].Silent {
				t.Fatal("expected one banner with unchanged notification details")
			}
			to, ok := readNotificationTarget(shown[0].ID, a.src.Me().ID)
			if !ok || to.room != n.Room || to.event != n.Event || shown[0].Group == "" {
				t.Fatal("thumbnail changed the notification target")
			}
			data := shown[0].Image
			if tc.want == (image.Point{}) {
				if len(data) != 0 {
					t.Fatal("expected a text-only banner")
				}
				return
			}
			pic, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("expected a still PNG: %v", err)
			}
			if got := pic.Bounds().Size(); got != tc.want {
				t.Errorf("banner image size %v, want %v", got, tc.want)
			}
			if tc.name == "animated avatar" && color.GrayModel.Convert(pic.At(0, 0)) != (color.Gray{Y: 255}) {
				t.Error("expected the first frame of the GIF")
			}
		})
	}
}

func noticeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func noticeImageApp(t *testing.T) (*App, *noticeImageSource, model.Notice) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	src := &noticeImageSource{avatarSource: avatarSource{Source: a.src}}
	a.src = src
	a.runUI = func(f func()) { f() }
	room, _ := a.src.Room("!dm-alex")
	return a, src, model.Notice{Room: room.ID, Sender: room.Partner, DM: true, Title: "Alex", Body: "hi"}
}

func TestNotificationImagesDoNotReplaceNewerBanners(t *testing.T) {
	a, src, n := noticeImageApp(t)
	old := showNotification
	defer func() { showNotification = old }()
	var shown []mygo.NotificationOptions
	showNotification = func(n mygo.NotificationOptions) { shown = append(shown, n) }
	n.Body = "old"
	a.desktopNotice(n, true, true)
	n.Body = "new"
	a.desktopNotice(n, true, true)
	if len(src.done) != 2 || len(shown) != 0 {
		t.Fatalf("thumbnail requests=%d, notifications=%d", len(src.done), len(shown))
	}
	src.done[1](noticeTestPNG(t, 8, 8))
	src.done[0](noticeTestPNG(t, 16, 16))
	if len(shown) != 1 || shown[0].Body != "new" || len(shown[0].Image) == 0 || !shown[0].Silent {
		t.Fatal("expected only the newer banner, with its image")
	}
	if got := src.url; got != "mxc://example.org/"+n.Sender {
		t.Fatalf("thumbnail URL %q", got)
	}
	a.desktopNotice(n, true, true)
	src.done[2](nil)
	if len(shown) != 2 || len(shown[1].Image) != 0 {
		t.Fatal("a missing thumbnail should still show the notification")
	}
}

type noticeImageSource struct {
	avatarSource
	url  string
	done []func([]byte)
}

func (s *noticeImageSource) NotificationThumbnail(url string, done func([]byte)) {
	s.url = url
	s.done = append(s.done, done)
}

// The chime is a real, short WAV that the audio package decodes.
func TestChimeIsAWAV(t *testing.T) {
	w := chimeWAV()
	if string(w[:4]) != "RIFF" || string(w[8:12]) != "WAVE" || len(w) < 8000 || len(w) > 100000 {
		t.Fatalf("not a short WAV: %d bytes", len(w))
	}
}

// A click on a notification opens its room.
func TestNotificationClickOpensTheRoom(t *testing.T) {
	a := testApp()
	room, _ := longTimeline(a, 2)
	a.OpenFromNotification(issueNotification(a.src, model.Notice{Room: room.ID}))
	settle(ui.NewTester(a.View, 1280, 800))
	if a.room != room.ID || a.view != viewRoom {
		t.Fatalf("open %q view %v", a.room, a.view)
	}
}
