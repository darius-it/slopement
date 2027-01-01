package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"maunium.net/go/mautrix/id"
)

func TestMessagePermalinkKeepsOpaqueIDs(t *testing.T) {
	const room, event = "!old/%?#:example.org", "$old/%?#:example.org"
	uri := id.RoomID(room).EventURI(id.EventID(event))
	for _, href := range []string{uri.String(), uri.MatrixToURL()} {
		if r, e, ok := messageLink(href); !ok || r != room || e != event {
			t.Fatalf("%q: decoded room=%q event=%q valid=%t", href, r, e, ok)
		}
	}
	for _, raw := range []string{
		"https://not-matrix.to/#/!r:example.org/$x",
		"https://matrix.to@other.example/#/!r:example.org/$x",
		"https://matrix.to/#/!r:example.org/$x/extra",
		"https://matrix.to/#/!r:example.org/$x?action=join",
		"https://matrix.to/#/!r:example.org/$x%00",
		"matrix:roomid/r:example.org/e/x?action=",
		"matrix:roomid/r:example.org/e/x?via=%xx",
	} {
		if _, _, ok := messageLink(raw); ok {
			t.Errorf("accepted an invalid or actionable link %q", raw)
		}
	}
}

func TestChatMessageLinksVisitWithoutReadingLatest(t *testing.T) {
	cases := []struct {
		name, url string
		width     int
		thread    bool
	}{
		{"opaque message link", "https://matrix.to/#/!old%2F$opaque:example.org/$old%2F$event:example.org?via=example.org", 1280, true},
		{"matrix URI on phone", "matrix:roomid/old%2F$opaque:example.org/e/old%2F$event:example.org", 390, false},
		{"joined alias", "https://matrix.to/#/%23alias:example.org/$old%2F$event:example.org", 1280, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := notificationFixture()
			src.room.Alias = "#alias:example.org"
			if tc.thread {
				for i := 15; i < 42; i++ {
					src.events[i].ThreadRoot = src.events[1].ID
				}
			}
			const label = "Open earlier message"
			src.events[89].Body = label
			src.events[89].Formatted = fmt.Sprintf("\u003ca href=\"%s\">%s\u003c/a>", tc.url, label)
			a := New(notificationThreadSource{src}, nil)
			a.prefs.previewsE2EE = true
			tt := ui.NewTester(a.View, tc.width, 800)
			settle(tt)
			a.openRoom(src.room.ID, openRoomPassively)
			settle(tt)
			if urls := tt.OpenedURLs(); len(urls) != 0 {
				t.Fatal("link opened without activation")
			}
			clickInlineLink(t, tt, label)
			settle(tt)
			if urls := tt.OpenedURLs(); len(urls) != 0 {
				t.Fatalf("joined message link escaped to the system: %q", urls)
			}
			if a.room != src.room.ID || !tt.HasText(src.events[25].Body) || len(src.reads) != 0 {
				t.Fatalf("exact message did not open without a receipt: room=%q shown=%t reads=%v", a.room, tt.HasText(src.events[25].Body), src.reads)
			}
			if tc.thread && (a.panel != panelThread || a.thread.Root != src.events[1].ID) {
				t.Fatalf("link did not open the correct thread: panel=%v root=%q", a.panel, a.thread.Root)
			}
			if _, requested := a.previews[tc.url]; requested {
				t.Fatal("a Matrix message link was passed to the web-preview path")
			}
			snap(t, fmt.Sprintf("message-link-%d-%t", tc.width, tc.thread), tt)
		})
	}
}

func TestChatMessageLinksLeaveExternalOrUnjoinedTargetsAlone(t *testing.T) {
	for _, link := range []string{
		"https://matrix.to/#/!absent:example.org/$event:example.org",
		"https://not-matrix.to/#/!old%2F$opaque:example.org/$old%2F$event:example.org",
		"https://example.org/docs",
	} {
		t.Run(link, func(t *testing.T) {
			src := notificationFixture()
			src.events[89].Body = "External destination"
			src.events[89].Formatted = fmt.Sprintf("\u003ca href=\"%s\">External destination\u003c/a>", link)
			a := New(src, nil)
			a.openRoom(src.room.ID, openRoomPassively)
			tt := ui.NewTester(a.View, 1280, 800)
			settle(tt)
			clickInlineLink(t, tt, "External destination")
			settle(tt)
			if !slices.Equal(tt.OpenedURLs(), []string{link}) || a.room != src.room.ID || a.noticeVisit != nil || len(src.reads) != 0 {
				t.Fatalf("external link changed app navigation: urls=%q room=%q reads=%v", tt.OpenedURLs(), a.room, src.reads)
			}
		})
	}
}

func TestEditingPressedMessageLinkDoesNotRetargetRelease(t *testing.T) {
	src := notificationFixture()
	const label = "Open earlier message"
	linkTo := func(event string) string {
		href := id.RoomID(src.room.ID).EventURI(id.EventID(event)).MatrixToURL()
		return fmt.Sprintf("\u003ca href=\"%s\">%s\u003c/a>", href, label)
	}
	src.events[89].Body, src.events[89].Formatted = label, linkTo(src.events[25].ID)
	a := New(src, nil)
	a.openRoom(src.room.ID, openRoomPassively)
	tt := ui.NewTester(a.View, 1280, 800)
	settle(tt)
	x, y := inlineLinkCenter(t, tt, label)
	tt.Move(x, y)
	tt.Press(x, y)
	tt.Frame()
	src.events[89].Formatted = linkTo(src.events[50].ID)
	settle(tt)
	tt.Release(x, y)
	settle(tt)
	if a.noticeVisit != nil || a.flash != "" || len(tt.OpenedURLs()) != 0 || len(src.reads) != 0 {
		t.Fatal("the old press activated an edited link")
	}
	clickInlineLink(t, tt, label)
	settle(tt)
	if a.flash != src.events[50].ID || len(src.reads) != 0 {
		t.Fatalf("a fresh click did not show the new target without reading: flash=%q reads=%v", a.flash, src.reads)
	}
}

func inlineLinkCenter(t *testing.T, tt *ui.Tester, name string) (float32, float32) {
	t.Helper()
	link, ok := tt.AccessByRole(ui.RoleLink, name)
	if !ok {
		t.Fatalf("missing link %q", name)
	}
	box := link.Bounds
	return box.X + box.W/2, box.Y + box.H/2
}

func clickInlineLink(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	x, y := inlineLinkCenter(t, tt, name)
	tt.Move(x, y)
	tt.Frame()
	tt.Press(x, y)
	tt.Frame()
	tt.Release(x, y)
	tt.Frame()
}
