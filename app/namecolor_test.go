package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func TestCustomNameColorFromProfilePersistsAcrossRoomsAndRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "ui.json")
	a := testApp()
	a.SetStatePath(path)
	a.open("!dm-alex")
	person := "@alex:example.com"
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	clickProfileHeader(t, tt, "Alex Rivera", 352)
	settle(tt)
	snap(t, "profile-name-colour", tt)
	if err := tt.Click("Custom name colour"); err != nil {
		t.Fatalf("profile card has no custom colour action: %v", err)
	}
	settle(tt)
	snap(t, "profile-hex-editor", tt)
	if err := tt.Click("Hex"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("ff8800")
	settle(tt)
	if err := tt.Click("Apply colour"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := a.colors.Custom[person]; got != "#FF8800" {
		t.Fatalf("other person's colour was not set: %q", got)
	}
	a.open("!crit")
	settle(tt)
	if err := tt.Click("Members"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	clickProfileHeader(t, tt, "Alex Rivera", 890)
	settle(tt)
	if !tt.HasText("#FF8800") {
		t.Fatal("the profile in the community room did not use the saved colour")
	}
	a.SaveState()
	b := testApp()
	b.SetStatePath(path)
	if got := b.colors.Custom[person]; got != "#FF8800" || b.room != "!crit" || b.colors.Custom[b.src.Me().ID] != "" {
		t.Fatalf("reopened with colour %q in room %q", got, b.room)
	}
	if got := b.colors.Color(&kit.DarkPalette, person); got != kit.NameColor(&kit.DarkPalette, "#FF8800") {
		t.Fatal("dark theme did not resolve the restored colour")
	}
}

func TestClickingAutoReplacesCustomNameColor(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	me := a.src.Me().ID
	a.colors.Custom = map[string]string{me: "#FF8800"}
	a.profileOpen, a.profileSheet.Open = me, true
	tt := ui.NewTester(a.View, 390, 844)
	settle(tt)
	snap(t, "compact-profile-name-colour", tt)
	if err := tt.Click("Automatic color"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.colors.Custom[me] != "" {
		t.Fatal("Auto left the custom colour in effect")
	}
}

func TestVisualNameColorPickerAppliesTheSelectedColor(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	const person = "@alex:example.com"
	a.openNameColor(person)
	tt := ui.NewTester(a.View, 390, 665)
	settle(tt)
	snap(t, "compact-name-colour-picker", tt)
	var square ui.Rect
	for _, item := range tt.AccessAll() {
		if item.Name == "Saturation and brightness" && item.Role == ui.RoleSlider && !item.Offscreen {
			square = item.Bounds
			break
		}
	}
	if square.W == 0 || square.H == 0 {
		t.Fatal("custom name colour is missing its visual picker")
	}
	tt.ClickAt(square.X+1, square.Y+square.H-1)
	settle(tt)
	if err := tt.Click("Apply colour"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := a.colors.Custom[person]; got != "#010101" && got != "#020202" && got != "#030303" {
		t.Fatalf("clicking the dark corner did not apply a near-black colour: %q", got)
	}
}

func clickProfileHeader(t *testing.T, tt *ui.Tester, label string, leftEdge float32) {
	t.Helper()
	for _, item := range tt.AccessAll() {
		if item.Role == ui.RoleButton && item.Name == label && !item.Offscreen && item.Bounds.X >= leftEdge {
			tt.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
			return
		}
	}
	t.Fatalf("no profile header for %s", label)
}
