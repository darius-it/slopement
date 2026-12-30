package app

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/linkpreview"
	"slopement/model"
	"slopement/model/mock"
)

const etherpadFixtureURL = "https://pads.example.org/p/Room%20Notes?showChat=false#L5)."

const etherpadAccessWarning = "Matrix membership does not control access to the pad. Anyone with the link may be able to open it."

// The fixture is an isolated mock account, with the Matrix confirmation seam
// supplied separately. The actual MyGo room and pointer input are unchanged.
type etherpadSource struct {
	model.Source
	room model.Room
	pins []model.Event
	confirmed bool
	refreshes int
	reads int
}

func (s *etherpadSource) Room(id string) (model.Room, bool) {
	if id == s.room.ID {
		return s.room, true
	}
	return s.Source.Room(id)
}

func (s *etherpadSource) Timeline(id string) []model.Event {
	if id == s.room.ID {
		return s.pins
	}
	return s.Source.Timeline(id)
}

func (s *etherpadSource) RefreshPins(id string) {
	if id == s.room.ID {
		s.refreshes++
	}
}

func (s *etherpadSource) PinnedEvents(id string) []model.Event {
	if id == s.room.ID {
		return s.pins
	}
	return nil
}

func (s *etherpadSource) ConfirmedPin(id string) (model.Event, bool) {
	if id == s.room.ID && s.confirmed && len(s.pins) == 1 {
		return s.pins[0], true
	}
	return model.Event{}, false
}

func (s *etherpadSource) MarkRead(id string) { s.reads++ }

func etherpadRoomFixture(t *testing.T) (*App, *etherpadSource) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	r, ok := m.Room("!crit")
	if !ok {
		t.Fatal("missing mock room")
	}
	r.Name, r.Topic, r.ReadOnly, r.Encrypted = "Shared notes", "External document links", true, true
	r.PostingRestricted = true
	p := model.Event{ID: "$shared-pad", Room: r.ID, Kind: model.EventText, Sender: m.Me().ID, Time: time.Now(), Plain: true, Body: "Etherpad: " + etherpadFixtureURL}
	s := &etherpadSource{Source: m, room: r, pins: []model.Event{p}, confirmed: true}
	a := New(s, nil)
	a.nav = kit.NavRail
	a.openRoom(r.ID, openRoomPassively)
	return a, s
}

func TestEtherpadRoomOpensOnlyOnPress(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
		dark bool
	}{{"desktop", 1200, 780, true}, {"compact", 390, 800, false}} {
		t.Run(size.name, func(t *testing.T) {
			a, src := etherpadRoomFixture(t)
			if size.dark {
				// A formatted Matrix declaration may label the destination.
				src.pins[0].Formatted = "\u003cp>Etherpad: \u003ca href=\"" + etherpadFixtureURL + "\">Shared notes\u003c/a>\u003c/p>"
			}
			tt := ui.NewTesterWith(a.View, size.w, size.h, ui.TesterOptions{Dark: size.dark})
			settle(tt)
			b, ok := tt.AccessByRole(ui.RoleButton, "Open Etherpad")
			if !ok || !b.Focusable || (size.w < 720 && b.Bounds.H < kit.TouchTarget) || b.Bounds.Y+b.Bounds.H > float32(size.h) {
				t.Fatal("Open Etherpad button is missing or unreachable")
			}
			if !tt.HasText(etherpadAccessWarning) || !tt.HasText("Etherpad stores this pad. Matrix encryption does not protect it.") || !tt.HasText("pads.example.org · Opens in browser") {
				t.Fatal("access, encryption or browser destination warning missing")
			}
			if len(tt.OpenedURLs()) != 0 || src.refreshes == 0 || src.reads != 0 {
				t.Fatal("passive room did not request pins, or opened a browser or marked the room read")
			}
			snap(t, "etherpad-"+size.name, tt)
			x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
			tt.Press(x, y)
			if len(tt.OpenedURLs()) != 0 {
				t.Fatal("pointer down opened the pad before a completed click")
			}
			tt.Release(x, y)
			settle(tt)
			if !slices.Equal(tt.OpenedURLs(), []string{etherpadFixtureURL}) || src.reads != 0 {
				t.Fatal("the browser did not receive exactly the current pad URL once, or the passive room was marked read")
			}
			src.pins = nil
			settle(tt)
			if _, ok := tt.AccessByRole(ui.RoleButton, "Open Etherpad"); ok || !tt.HasText("You don't have permission to post in this room") {
				t.Fatal("unpinning left an action or changed the read-only fallback")
			}
		})
	}
}

func TestEtherpadRoomDoesNotOpenReplacementOnPointerRelease(t *testing.T) {
	for _, change := range []string{"different URL", "same URL, new pin", "unconfirmed"} {
		t.Run(change, func(t *testing.T) {
			a, src := etherpadRoomFixture(t)
			tt := ui.NewTester(a.View, 390, 800)
			settle(tt)
			b, ok := tt.AccessByRole(ui.RoleButton, "Open Etherpad")
			if !ok {
				t.Fatal("missing initial action")
			}
			x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
			tt.Press(x, y)
			current := etherpadFixtureURL
			switch change {
			case "different URL":
				current = "https://pads.example.org/p/replacement"
				src.pins[0].Body = "Etherpad: " + current
				fallthrough
			case "same URL, new pin":
				src.pins[0].ID = "$replacement"
			case "unconfirmed":
				src.confirmed = false
			}
			settle(tt)
			tt.Release(x, y)
			settle(tt)
			if len(tt.OpenedURLs()) != 0 {
				t.Fatal("an old press opened a pad")
			}
			if !src.confirmed {
				return
			}
			if err := tt.Click("Open Etherpad"); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(tt.OpenedURLs(), []string{current}) {
				t.Fatal("a fresh click did not open the exact current pad once")
			}
		})
	}
}

func TestEtherpadRoomForModeratorKeepsComposer(t *testing.T) {
	a, src := etherpadRoomFixture(t)
	src.room.ReadOnly = false
	tt := ui.NewTester(a.View, 1100, 780)
	if !tt.HasText("Open Etherpad") || !tt.HasText("Message #Shared notes") || tt.HasText("You don't have permission to post in this room") {
		t.Fatal("moderator’s Etherpad action or composer missing")
	}
}

func TestEtherpadRoomRejectsUnsupportedDeclarations(t *testing.T) {
	for name, configure := range map[string]func(*etherpadSource){
		"open posting": func(s *etherpadSource) { s.room.PostingRestricted = false },
		"unconfirmed": func(s *etherpadSource) { s.confirmed = false },
		"direct chat": func(s *etherpadSource) { s.room.Kind = model.KindDM },
		"wrong room": func(s *etherpadSource) { s.pins[0].Room = "!elsewhere" },
		"edited": func(s *etherpadSource) { s.pins[0].Edited = true },
		"reply": func(s *etherpadSource) { s.pins[0].ReplyTo = "$other" },
		"locked": func(s *etherpadSource) { s.pins[0].Kind = model.EventUndecryptable },
		"unlabelled": func(s *etherpadSource) { s.pins[0].Body = etherpadFixtureURL },
		"HTTP": func(s *etherpadSource) { s.pins[0].Body = "Etherpad: http://pads.example.org/p/notes" },
		"userinfo": func(s *etherpadSource) { s.pins[0].Body = "Etherpad: https://user@pads.example.org/p/notes" },
		"other provider": func(s *etherpadSource) { s.pins[0].Body = "Link: " + etherpadFixtureURL },
		"multiple URLs": func(s *etherpadSource) { s.pins[0].Body += " https://other.example.org/p/notes" },
		"multiple pins": func(s *etherpadSource) { s.pins = append(s.pins, model.Event{ID: "$other"}) },
	} {
		t.Run(name, func(t *testing.T) {
			a, src := etherpadRoomFixture(t)
			configure(src)
			tt := ui.NewTester(a.View, 1100, 780)
			if _, ok := tt.AccessByRole(ui.RoleButton, "Open Etherpad"); ok || len(tt.OpenedURLs()) != 0 {
				t.Fatal("unexpected Etherpad action or browser launch")
			}
		})
	}
}

func TestEtherpadDoesNotSendAccessLinksToPreviewProviders(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("\u003chtml>\u003chead>\u003ctitle>Fixture preview\u003c/title>\u003c/head>\u003c/html>"))
	}))
	defer srv.Close()
	for _, direct := range []bool{false, true} {
		a, src := etherpadRoomFixture(t)
		proxy := &countingPreviewSource{Source: src}
		a.src = proxy
		updates := make(chan func(), 8)
		a.runUI = func(f func()) { updates <- f }
		a.previewFetcher = &linkpreview.Client{HTTP: srv.Client(), AllowPrivate: true}
		a.prefs.linkPreviews, a.prefs.previewsE2EE, a.prefs.previewsDirect = true, true, direct
		ev := src.pins[0]
		for _, suffix := range []string{"", " plus extra text"} {
			ev.Body = "Etherpad: " + srv.URL + "/p/notes" + suffix
			doc, media, yt := a.content(ev)
			if len(media) != 0 || yt != nil || a.linkCard(ev, doc) != nil || len(a.previews) != 0 {
				t.Fatal("a declaration was queued for preview or turned into an embed")
			}
		}
		// Real request/response for a non-declaration on the same fixture.
		ev.Body = "Ordinary link: " + srv.URL + "/public"
		doc, _, _ := a.content(ev)
		_ = a.linkCard(ev, doc)
		select {
		case f := <-updates:
			f()
		case <-time.After(3 * time.Second):
			t.Fatal("ordinary link never reached the preview provider")
		}
		if a.linkCard(ev, doc) == nil || proxy.asked.Load() != map[bool]int32{false: 1, true: 0}[direct] || requests.Load() != map[bool]int32{false: 0, true: 1}[direct] {
			t.Fatal("ordinary preview failed or a declaration was sent to a provider")
		}
	}
}
