package app

import (
	"testing"

	"github.com/egoist/mygo"

	"slopement/model"
)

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

func TestNotificationImagesDoNotReplaceNewerBanners(t *testing.T) {
	a := testApp()
	src := &noticeImageSource{avatarSource: avatarSource{Source: a.src}}
	a.src = src
	a.runUI = func(f func()) { f() }
	a.focused = false
	a.prefs.notifySound = false
	old := showNotification
	defer func() { showNotification = old }()
	var shown []mygo.NotificationOptions
	showNotification = func(n mygo.NotificationOptions) { shown = append(shown, n) }
	sender, _ := a.src.Room("!dm-alex")
	n := model.Notice{Room: "!dm-alex", Sender: sender.Partner, DM: true, Body: "old"}
	a.desktopNotice(n, true, true)
	n.Body = "new"
	a.desktopNotice(n, true, true)
	if len(src.done) != 2 || len(shown) != 0 {
		t.Fatalf("thumbnail requests=%d, notifications=%d", len(src.done), len(shown))
	}
	src.done[1]([]byte("thumbnail"))
	src.done[0]([]byte("stale"))
	if len(shown) != 1 || shown[0].Body != "new" || string(shown[0].Image) != "thumbnail" || !shown[0].Silent {
		t.Fatalf("notifications: %+v", shown)
	}
	if got := src.url; got != "mxc://example.org/"+sender.Partner {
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
	a.OpenFromNotification(room.ID)
	if a.room != room.ID || a.view != viewRoom {
		t.Fatalf("open %q view %v", a.room, a.view)
	}
}
