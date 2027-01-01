package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model/mock"
	"slopement/picker"
)

func testApp() *App {
	src := mock.New(time.Now())
	src.Delay = 0 // no simulated replies
	return New(src, picker.New(nil))
}

func snap(t *testing.T, name string, tt *ui.Tester) {
	dir := os.Getenv("SNAP_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Logf("snapshot: %v", err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Logf("snapshot: %v", err)
	}
}

func settle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// TestSettingsPages renders each settings page; with SNAP_DIR it writes
// each, for the account (avatar editor) and the choice rows (security,
// advanced) to be eyeballed.
func TestSettingsPages(t *testing.T) {
	a := testApp()
	a.view = viewSettings
	tt := ui.NewTester(a.View, 1200, 800)
	for _, pg := range settingsPages {
		a.settings = pg.name
		settle(tt)
		snap(t, "settings-"+strings.ToLower(pg.name), tt)
	}
}

// TestLayouts renders every layout, wide and phone, light and dark; with
// SNAP_DIR it writes each.
func TestLayouts(t *testing.T) {
	for _, l := range []kit.NavLayout{kit.NavRail, kit.NavTabs, kit.NavInbox} {
		for _, dark := range []bool{false, true} {
			name := map[kit.NavLayout]string{kit.NavRail: "rail", kit.NavTabs: "tabs", kit.NavInbox: "inbox"}[l] +
				map[bool]string{false: "-light", true: "-dark"}[dark]
			a := testApp()
			a.nav = l
			tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Dark: dark})
			settle(tt)
			if !tt.HasText("Alex Rivera") {
				t.Fatalf("%s: no chats", name)
			}
			snap(t, "app-"+name, tt)
			p := ui.NewTesterWith(a.View, 390, 844, ui.TesterOptions{Dark: dark})
			a.pushed = false
			settle(p)
			snap(t, "app-phone-"+name, p)
		}
	}
}

func TestShortDesktopRailKeepsAccountMenuVisible(t *testing.T) {
	a := testApp()
	a.nav = kit.NavRail
	a.src.(*mock.Source).AddBulk(0, 16, 0, 0)
	tt := ui.NewTester(a.View, 800, 480)
	settle(tt)
	menu, ok := tt.Find("Account menu")
	if !ok || menu.H < 32 || menu.Y+menu.H > 480 {
		t.Fatalf("account menu is compressed or off-screen: %+v", menu)
	}
	snap(t, "short-desktop-rail", tt)
	a.railLS.ScrollToEnd()
	settle(tt)
	add, ok := tt.Find("Add a space")
	if !ok || add.H < 44 || add.Y+add.H > menu.Y {
		t.Fatalf("add button is unreachable at the end of the rail: %+v", add)
	}
}

func TestShortRoomKeepsSendReachable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, width := range []int{776, 390} {
		a := testApp()
		src := a.src.(*mock.Source)
		src.AddBulk(0, 16, 0, 200)
		a.open("!crit")
		tl := src.Timeline(a.room)
		src.Pin(a.room, tl[1].ID, true)
		a.draft(a.room).Text = strings.Repeat("A long draft with several lines.\n", 12)
		tt := ui.NewTester(a.View, width, 238)
		settle(tt)
		if slices.Contains(tt.Texts(), "Pinned") {
			t.Errorf("width %d: the pin banner uses space needed by the timeline in a short room", width)
		}
		button, ok := tt.Find("Send")
		if !ok || button.H < 32 || button.Y+button.H > 238 {
			t.Errorf("width %d: send button is outside the room: %+v", width, button)
		}
		var last ui.Rect
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, "message 199") {
				last, _ = tt.Find(text)
				break
			}
		}
		if last.H <= 0 || last.Y < 52 || last.Y+last.H > button.Y {
			t.Errorf("width %d: latest message is not visible between the header and composer: %+v", width, last)
		}
		if width == 776 {
			snap(t, "short-room-wide", tt)
		} else {
			snap(t, "short-room-compact", tt)
		}
	}
}

func TestNarrowDesktopPanelLeavesRoomReadable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.nav = kit.NavRail
	a.open("!crit")
	a.draft(a.room).Text = strings.Repeat("A long draft with several lines.\n", 12)
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	if err := tt.Click("Members"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Close the panel") {
		t.Fatal("members should dock when the room has enough space")
	}
	tt.SetSize(745, 460)
	settle(tt)
	composer, ok := tt.Find("Message #design-crit")
	if !ok || composer.W < 200 {
		t.Errorf("opening members squeezed the message field: %+v", composer)
	}
	if !tt.HasText("Members") {
		t.Fatal("the members panel did not open")
	}
	snap(t, "narrow-desktop-members", tt)
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.panel != panelNone || !strings.HasPrefix(a.draft(a.room).DraftText(), "A long draft") {
		t.Fatalf("closing the overlay did not return to the draft (panel %v)", a.panel)
	}
}

func TestShallowTiledDMReservesSpaceForMessages(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.nav = kit.NavRail
	a.open("!dm-alex")
	a.draft(a.room).Text = strings.Repeat("Keep the chat readable even when drafting a longer message. ", 12)
	tt := ui.NewTester(a.View, 745, 640)
	tt.SetScale(2) // the reported tile was on a scaled desktop
	settle(tt)
	tt.SetSize(745, 232)
	settle(tt)
	input, ok := tt.Find("Message Alex Rivera")
	if !ok || input.W < 220 || input.H > 52 {
		t.Errorf("draft field is squeezed or taking too much height: %+v", input)
	}
	var last ui.Rect
	for _, item := range tt.AccessAll() {
		if item.Name == "sounds good, tomorrow 10?" && !item.Offscreen && item.Bounds.X >= 320 {
			last = item.Bounds
			break
		}
	}
	if last.H <= 0 || last.Y < 52 || last.Y+last.H > input.Y {
		t.Errorf("latest DM is not fully visible: %+v", last)
	}
	snap(t, "shallow-tiled-dm", tt)
}

// TestRoomInfo shows the room info panel, then mutes from its Mute menu:
// how long it's muted shows under the name, and Mute becomes Unmute.
func TestRoomInfo(t *testing.T) {
	a := testApp()
	a.nav = kit.NavRail
	a.open("!crit")
	a.panel = panelInfo
	tt := ui.NewTesterWith(a.View, 1440, 900, ui.TesterOptions{Dark: true})
	settle(tt)
	snap(t, "app-info", tt)
	if err := tt.Click("Mute"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	snap(t, "app-info-menu", tt)
	if err := tt.ChooseMenuItem("For 2 hours"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r, _ := a.src.Room("!crit"); !r.Muted || !tt.HasText("Unmute") {
		t.Fatal("not muted from the menu")
	}
	snap(t, "app-info-muted", tt)
}

// TestSendAndNavigate sends a message, opens a community room, People and
// Settings, and the switcher.
func TestSendAndNavigate(t *testing.T) {
	a := testApp()
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1440, 900)
	settle(tt)
	if err := tt.Click("Alex Rivera"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.room != "!dm-alex" {
		t.Fatalf("opened %q first", a.room)
	}
	a.draft(a.room).Text = "lunch tomorrow?"
	settle(tt)
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("lunch tomorrow?") {
		t.Fatal("the message wasn't sent")
	}
	// A community, then one of its rooms.
	if err := tt.Click("Design Collective"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("design-crit"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.room != "!crit" || !tt.HasText("Where should the offsite be?") {
		t.Fatalf("design-crit not open: %q", a.room)
	}
	snap(t, "app-crit", tt)
	if err := tt.Click("Members"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	snap(t, "app-members", tt)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("Settings") {
		t.Fatal("settings didn't open")
	}
	snap(t, "app-settings", tt)
	a.switcher.Toggle()
	settle(tt)
	snap(t, "app-switcher", tt)
}
