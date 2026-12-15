package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

const (
	jitsiFixture = "https://meet.example.org/Weekly%20Sync?lang=en#config.startWithAudioMuted=true"
	linkWarning  = "Leaving this Matrix room does not revoke access to the link."
)

type externalRoomSource struct {
	model.Source
	room        model.Room
	pins        []model.Event
	refreshes   int
	ignored     string
	unconfirmed bool
}

func (s *externalRoomSource) IsIgnored(sender string) bool { return sender == s.ignored }

func (s *externalRoomSource) IgnoredUsers() []string { return nil }

func (s *externalRoomSource) SetIgnored(sender string, on bool, done func(string)) {
	s.ignored = ""
	if on {
		s.ignored = sender
	}
	done("")
}

func (s *externalRoomSource) Room(id string) (model.Room, bool) {
	if id == s.room.ID {
		return s.room, true
	}
	return s.Source.Room(id)
}

func (s *externalRoomSource) Timeline(room string) []model.Event {
	if room == s.room.ID {
		return s.pins
	}
	return s.Source.Timeline(room)
}

func (s *externalRoomSource) RefreshPins(room string) {
	if room == s.room.ID {
		s.refreshes++
	}
}

func (s *externalRoomSource) PinnedEvents(room string) []model.Event {
	if room == s.room.ID {
		return s.pins
	}
	return nil
}

func (s *externalRoomSource) ConfirmedPin(room string) (model.Event, bool) {
	if room == s.room.ID && !s.unconfirmed && len(s.pins) == 1 {
		return s.pins[0], true
	}
	return model.Event{}, false
}

func externalFixture(t *testing.T, body string) (*App, *externalRoomSource) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	r, ok := m.Room("!crit")
	if !ok {
		t.Fatal("missing mock room")
	}
	r.Name, r.Topic, r.ReadOnly = "Weekly meeting", "External meeting links", true
	r.PostingRestricted = true
	p := model.Event{ID: "$shared-link", Room: r.ID, Kind: model.EventText, Sender: m.Me().ID, Time: time.Now(), Plain: true, Body: body}
	s := &externalRoomSource{Source: m, room: r, pins: []model.Event{p}}
	a := New(s, nil)
	a.nav = kit.NavRail
	a.open(r.ID)
	return a, s
}

func TestJitsiRoomOpensOnlyOnPress(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
		dark bool
	}{{"desktop", 1200, 780, false}, {"phone", 390, 800, true}} {
		t.Run(size.name, func(t *testing.T) {
			a, src := externalFixture(t, "Jitsi: "+jitsiFixture)
			tt := ui.NewTesterWith(a.View, size.w, size.h, ui.TesterOptions{Dark: size.dark})
			settle(tt)
			if len(tt.OpenedURLs()) != 0 || src.refreshes == 0 {
				t.Fatal("room did not request pins or unexpectedly opened a browser")
			}
			if !tt.HasText(linkWarning) || !tt.HasText("meet.example.org · Opens in browser") {
				t.Fatalf("access warning or browser destination missing: %v", tt.Texts())
			}
			if b, ok := tt.AccessByRole(ui.RoleButton, "Join Jitsi"); !ok || !b.Focusable || (size.w < 720 && b.Bounds.H < kit.TouchTarget) || b.Bounds.Y+b.Bounds.H > float32(size.h) {
				t.Fatalf("unreachable Jitsi action: %+v", b)
			}
			snap(t, "jitsi-"+size.name, tt)
			if err := tt.Click("Join Jitsi"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !slices.Equal(tt.OpenedURLs(), []string{jitsiFixture}) {
				t.Fatalf("opened %v", tt.OpenedURLs())
			}
			src.pins = nil
			settle(tt)
			if tt.HasText("Join Jitsi") || !tt.HasText("You don't have permission to post in this room") {
				t.Fatal("unpinning left a Jitsi action or changed the fallback composer")
			}
		})
	}
}

func TestJitsiRoomRequiresOneVisiblePinnedLink(t *testing.T) {
	for name, configure := range map[string]func(*externalRoomSource){
		"ordinary members can post": func(s *externalRoomSource) { s.room.PostingRestricted = false },
		"pins not confirmed":        func(s *externalRoomSource) { s.unconfirmed = true },
		"direct message":            func(s *externalRoomSource) { s.room.Kind = model.KindDM },
		"unlabelled link":           func(s *externalRoomSource) { s.pins[0].Body = jitsiFixture },
		"HTTP":                      func(s *externalRoomSource) { s.pins[0].Body = "Jitsi: http://meet.example.org/room" },
		"credentials":               func(s *externalRoomSource) { s.pins[0].Body = "Jitsi: https://account@meet.example.org/room" },
		"two links":                 func(s *externalRoomSource) { s.pins[0].Body += " https://other.example.org/meeting" },
		"spoiler": func(s *externalRoomSource) {
			s.pins[0].Plain = false
			s.pins[0].Body = "Jitsi: ||" + jitsiFixture + "||"
		},
		"quoted":     func(s *externalRoomSource) { s.pins[0].Plain = false; s.pins[0].Body = "> Jitsi: " + jitsiFixture },
		"reply":      func(s *externalRoomSource) { s.pins[0].ReplyTo = "$other" },
		"locked":     func(s *externalRoomSource) { s.pins[0].Kind = model.EventUndecryptable },
		"edited":     func(s *externalRoomSource) { s.pins[0].Edited = true },
		"other room": func(s *externalRoomSource) { s.pins[0].Room = "!other" },
		"pending":    func(s *externalRoomSource) { s.pins[0].Pending = true },
		"ignored":    func(s *externalRoomSource) { s.ignored = s.pins[0].Sender },
		"unrelated second pin": func(s *externalRoomSource) {
			other := s.pins[0]
			other.ID, other.Body = "$second", "Just a room announcement"
			s.pins = append(s.pins, other)
		},
		"ambiguous pins": func(s *externalRoomSource) {
			other := s.pins[0]
			other.ID, other.Body = "$second", "Jitsi: https://other.example.org/meeting"
			s.pins = append(s.pins, other)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, src := externalFixture(t, "Jitsi: "+jitsiFixture)
			configure(src)
			tt := ui.NewTester(a.View, 1100, 780)
			if tt.HasText("Join Jitsi") || len(tt.OpenedURLs()) != 0 {
				t.Fatal("unexpected integration action or browser launch")
			}
		})
	}
}

func TestJitsiRoomForModeratorKeepsComposer(t *testing.T) {
	a, src := externalFixture(t, "Jitsi: "+jitsiFixture)
	src.room.ReadOnly = false
	src.room.PostingRestricted = true
	tt := ui.NewTester(a.View, 1100, 780)
	if !tt.HasText("Join Jitsi") || !tt.HasText("Message #Weekly meeting") || tt.HasText("You don't have permission to post in this room") {
		t.Fatalf("moderator's Jitsi action or composer missing: %v", tt.Texts())
	}
}

func TestExternalRoomLinkDoesNotRequestAPreview(t *testing.T) {
	for _, message := range []string{
		"Jitsi: " + jitsiFixture,
		"Jitsi: " + jitsiFixture + ").",
		"Etherpad: http://pads.example.org/not-https",
		"Etherpad: https://www.youtube.com/watch?v=jNQXAC9IVRw extra words",
	} {
		a, src := externalFixture(t, message)
		a.prefs.linkPreviews = true
		a.prefs.previewsE2EE = true // mock room is encrypted; exercise the preview guard itself
		ev := src.pins[0]
		doc, _, youtube := a.content(ev)
		if youtube != nil || a.linkCard(ev, doc) != nil || len(a.previews) != 0 {
			t.Errorf("%q was queued for preview or turned into an embed", message)
		}
	}
}

func TestExternalRoomMalformedDeclarationDoesNotLoadMedia(t *testing.T) {
	a, src := externalFixture(t, "Etherpad: https://pads.example.org/notes extra words")
	ev := src.pins[0]
	ev.Kind = model.EventMedia
	ev.Media = []model.Media{{Kind: model.MediaImage, URL: "https://pads.example.org/notes.png"}}
	if _, media, _ := a.content(ev); len(media) != 0 {
		t.Fatal("a malformed declaration became a media preview")
	}
}

func TestExternalRoomPreviewGuardKeepsOrdinaryLinks(t *testing.T) {
	a, src := externalFixture(t, "A normal link: https://site.example.org/post")
	a.prefs.linkPreviews = true
	a.prefs.previewsE2EE = true
	ev := src.pins[0]
	doc, _, _ := a.content(ev)
	_ = a.linkCard(ev, doc)
	if len(a.previews) != 1 {
		t.Fatal("ordinary link was not considered for preview")
	}
}

func TestJitsiRoomOpensTheEntirePlainURL(t *testing.T) {
	const exact = "https://meet.example.org/room_(one)?key=hello!#config.label=end)."
	a, _ := externalFixture(t, "Jitsi: "+exact)
	tt := ui.NewTester(a.View, 1100, 780)
	if err := tt.Click("Join Jitsi"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !slices.Equal(tt.OpenedURLs(), []string{exact}) {
		t.Fatalf("opened %q, want exact declared destination", tt.OpenedURLs())
	}
}

func TestJitsiRoomDoesNotOpenReplacementOnPointerRelease(t *testing.T) {
	const replacement = "https://meet.example.org/other-call"
	a, src := externalFixture(t, "Jitsi: "+jitsiFixture)
	tt := ui.NewTester(a.View, 390, 800)
	settle(tt)
	b, ok := tt.AccessByRole(ui.RoleButton, "Join Jitsi")
	if !ok {
		t.Fatal("missing initial action")
	}
	x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
	tt.Press(x, y)
	src.pins[0].ID, src.pins[0].Body = "$replacement", "Jitsi: "+replacement
	settle(tt)
	tt.Release(x, y)
	settle(tt)
	if len(tt.OpenedURLs()) != 0 {
		t.Fatalf("an old press opened %q", tt.OpenedURLs())
	}
	if err := tt.Click("Join Jitsi"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !slices.Equal(tt.OpenedURLs(), []string{replacement}) {
		t.Fatalf("a fresh click opened %q", tt.OpenedURLs())
	}
}
