package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
	"slopement/picker"
)

func navApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mock.New(time.Now())
	m.Delay = 0
	a := New(m, picker.New(nil))
	a.nav = kit.NavRail
	tt := ui.NewTesterWith(a.View, 1300, 800, ui.TesterOptions{Dark: true})
	settle(tt)
	return a, tt
}

// Back and forward walk the places visited, as a browser does: a new place
// after going back drops the ones ahead.
func TestBackAndForward(t *testing.T) {
	a, tt := navApp(t)
	a.open("!crit")
	settle(tt)
	a.open("!dm-alex")
	settle(tt)
	a.view = viewPeople
	settle(tt)
	if a.canGoForward() || !a.canGoBack() {
		t.Fatalf("at the end: back %v forward %v", a.canGoBack(), a.canGoForward())
	}

	tt.Key(0, ui.KeyBack) // a mouse's back button
	settle(tt)
	if a.view != viewRoom || a.room != "!dm-alex" {
		t.Fatalf("back #1: view %v room %q", a.view, a.room)
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.room != "!crit" {
		t.Fatalf("back #2: room %q", a.room)
	}
	tt.Key(0, ui.KeyForward)
	settle(tt)
	if a.room != "!dm-alex" || a.view != viewRoom {
		t.Fatalf("forward: view %v room %q", a.view, a.room)
	}

	// A new place now: what was ahead (People) is gone.
	a.open("!crit")
	settle(tt)
	if a.canGoForward() {
		t.Fatal("the stops ahead were kept after a new place")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.room != "!dm-alex" {
		t.Fatalf("back after the new place: room %q", a.room)
	}
}

// The top bar has Back and Forward arrows, disabled at the ends of the history.
func TestTopBarArrows(t *testing.T) {
	a, tt := navApp(t)
	tt.SetTitleBar(ui.TitleBar{Height: 32, Left: 80})
	a.open("!crit")
	settle(tt)
	a.open("!dm-alex")
	settle(tt)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.room != "!crit" {
		t.Fatalf("Back went to %q", a.room)
	}
	if err := tt.Click("Forward"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.room != "!dm-alex" {
		t.Fatalf("Forward went to %q", a.room)
	}
	snap(t, "app-toparrows", tt)
}

// Coming back to a chat from a space (Chats on the rail), or from Settings,
// asks for the keyboard in that chat's composer (Settings here; a space with
// "Jump to last chat" on is scope_test.go).
func TestReturningToAChatFocusesItsComposer(t *testing.T) {
	a, tt := navApp(t)
	a.open("!dm-alex")
	settle(tt)

	a.view = viewSettings
	settle(tt)
	a.focusRoom = ""
	a.view = viewRoom
	a.navTrack()
	if a.focusRoom != "!dm-alex" {
		t.Fatalf("no focus asked for the chat after Settings: %q", a.focusRoom)
	}
	// Typed now, it goes to the composer.
	settle(tt)
	tt.Type("hi")
	settle(tt)
	if got := a.draft("!dm-alex").Text; got != "hi" {
		t.Fatalf("the draft is %q", got)
	}
}

// A room that is gone is passed over, and the ends of the history do nothing.
func TestBackSkipsGoneRooms(t *testing.T) {
	a, tt := navApp(t)
	a.open("!crit")
	settle(tt)
	a.trail = navHistory{stops: []place{{view: viewRoom, room: "!gone"}, {view: viewRoom, room: "!crit"}}, at: 1}
	a.open("!dm-alex")
	settle(tt)
	tt.Key(0, ui.KeyBack) // to !crit
	settle(tt)
	tt.Key(0, ui.KeyBack) // !gone is skipped: nowhere further back
	settle(tt)
	if a.room != "!crit" {
		t.Fatalf("room = %q", a.room)
	}
	tt.Key(0, ui.KeyForward)
	tt.Key(0, ui.KeyForward) // the end
	settle(tt)
	if a.room != "!dm-alex" {
		t.Fatalf("room = %q", a.room)
	}
}

// Opening a room puts the keyboard in its composer (not on phones).
func TestOpeningARoomFocusesItsComposer(t *testing.T) {
	a, tt := navApp(t)
	a.open("!crit")
	settle(tt)
	if a.focusRoom != "" {
		t.Fatalf("the focus was not taken: %q", a.focusRoom)
	}
	tt.Type("hello")
	settle(tt)
	if got := a.draft("!crit").Text; got != "hello" {
		t.Fatalf("typing went elsewhere: the draft is %q", got)
	}
}

// Existing name heuristics take precedence over the homeserver comparison.
func TestContactKind(t *testing.T) {
	a, _ := navApp(t)
	_, home, _ := strings.Cut(a.src.Me().ID, ":")
	for _, tc := range []struct {
		local, server string
		kind          contactFilter
	}{
		{"ada", home, contactLocal},
		{"Marathon", home, contactLocal},
		{"signalfan", home, contactLocal}, // a name, not a bridge's "signal_"
		{"ircfan", home, contactLocal},
		{"slackerjack", home, contactLocal},
		{"discordfan", home, contactLocal},
		{"_discord_123", home, contactBridged},
		{"whatsapp_4915100", home, contactBridged},
		{"telegram_77", home, contactBridged},
		{"signal_ab", home, contactBridged},
		{"bridgebot", home, contactBridged},
		{"_slackpuppet", home, contactBridged},
		{"irc_nick", home, contactBridged},
		{"googlechat_abc", home, contactBridged},
		{"_discord_123", "other.example", contactBridged},
		{"alice", "other.example", contactOther},
		{"ada", home + ".example", contactOther},
	} {
		if got := contactKind("@"+tc.local+":"+tc.server, home); got != tc.kind {
			t.Errorf("contactKind(@%s:%s) = %v, want %v", tc.local, tc.server, got, tc.kind)
		}
	}
}
