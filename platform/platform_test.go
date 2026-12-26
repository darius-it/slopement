package platform

import (
	"testing"

	"github.com/egoist/mygo"

	"slopement/kit"
)

func TestWindowChrome(t *testing.T) {
	o := Window(mygo.WindowOptions{Title: "x"})
	switch Current() {
	case MacOS:
		if o.TitleBarStyle != mygo.TitleBarHidden || o.Vibrancy != mygo.VibrancySidebar || o.TrafficLightPosition == nil {
			t.Errorf("macOS chrome = %+v", o)
		}
	case Windows:
		if o.TitleBarStyle != mygo.TitleBarHidden || o.Vibrancy != mygo.VibrancyMica || !o.AutoHideMenuBar {
			t.Errorf("Windows chrome = %+v", o)
		}
	case Linux:
		if o.TitleBarStyle != mygo.TitleBarHidden || !o.AutoHideMenuBar {
			t.Errorf("Linux chrome = %+v", o)
		}
	}
	if o.Title != "x" {
		t.Error("options not kept")
	}
}

func TestMenuBar(t *testing.T) {
	ran := 0
	var muted kit.MuteFor = -1
	m := MenuBar(Actions{
		QuickSwitcher:    func() { ran++ },
		KeyboardHelp:     func() { ran++ },
		KeyboardHelpKeys: "example chord",
		Mute:             func(d kit.MuteFor) { muted = d },
		Leave:            func() {},
	}, func(fn func()) { fn() })
	items := m.Items()
	var labels []string
	for _, it := range items {
		l := it.Label
		if it.Role != "" {
			l = string(it.Role) // roles fill in their own labels
		}
		labels = append(labels, l)
	}
	want := []string{"File", "editMenu", "View", "Room", "windowMenu", "Help"}
	if Current() == MacOS {
		want[len(want)-1] = "help"
		want = append([]string{"appMenu"}, want...)
	}
	if len(labels) != len(want) {
		t.Fatalf("menus = %v, want %v", labels, want)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Errorf("menu %d = %q, want %q", i, labels[i], want[i])
		}
	}
	// View → Quick Switcher (⌘K) runs its action.
	var view, room *mygo.MenuItem
	for _, it := range items {
		switch it.Label {
		case "View":
			view = it
		case "Room":
			room = it
		}
	}
	if qs := view.Submenu[0]; qs.Label != "Quick Switcher" || qs.Accelerator != "CmdOrCtrl+K" {
		t.Fatalf("first View item = %+v", qs)
	} else {
		qs.Click(qs, nil)
	}
	if ran != 1 {
		t.Error("Quick Switcher did not run")
	}
	help := items[len(items)-1].Submenu
	if len(help) != 1 || help[0].Label != "Keyboard Shortcuts… (example chord)" || help[0].Accelerator != "" {
		t.Fatalf("Help items = %+v", help)
	}
	help[0].Click(help[0], nil)
	if ran != 2 {
		t.Error("Keyboard Shortcuts did not run")
	}
	// Room → Mute → 2 Hours mutes for two hours.
	for _, it := range room.Submenu {
		if it.Label == "Mute" {
			two := it.Submenu[1]
			if two.Label != "2 hours" {
				t.Fatalf("mute item = %q", two.Label)
			}
			two.Click(two, nil)
		}
	}
	if muted != kit.MuteChoices[1].For {
		t.Errorf("muted = %v", muted)
	}
}

func TestAppManagedMenuHintsDoNotRegisterAccelerators(t *testing.T) {
	var ran []string
	action := func(label string) func() { return func() { ran = append(ran, label) } }
	m := MenuBar(Actions{
		QuickSwitcher: action("Switcher"), QuickSwitcherKeys: "Custom K",
		Settings: action("Settings"), SettingsKeys: "Custom ,",
		NewMessage: action("People"), NewMessageKeys: "Cmd/Ctrl+N",
	}, func(fn func()) { fn() })
	for _, tc := range []struct{ name, title string }{
		{"Switcher", "Quick Switcher (Custom K)"},
		{"Settings", "Settings (Custom ,)"},
		{"People", "New Message (Cmd/Ctrl+N)"},
	} {
		if tc.name == "Settings" && Current() == MacOS {
			tc.title = "Settings… (Custom ,)"
		}
		var found *mygo.MenuItem
		for _, top := range m.Items() {
			for _, it := range top.Submenu {
				if it.Label == tc.title {
					found = it
				}
			}
		}
		if found == nil || found.Accelerator != "" {
			t.Fatalf("app-managed item %q missing or still claims a native accelerator: %+v", tc.title, found)
		}
		found.Click(found, nil)
		if got := ran[len(ran)-1]; got != tc.name {
			t.Fatalf("menu click invoked %q, want %q", got, tc.name)
		}
	}
	if len(ran) != 3 {
		t.Fatalf("want one invocation per click, got %v", ran)
	}
}

// View → Layout lists the three layouts, the one in use checked.
func TestLayoutMenu(t *testing.T) {
	var picked kit.NavLayout = -1
	m := MenuBar(Actions{Layout: func(l kit.NavLayout) { picked = l }, LayoutNow: kit.NavTabs}, func(fn func()) { fn() })
	for _, it := range m.Items() {
		if it.Label != "View" {
			continue
		}
		for _, sub := range it.Submenu {
			if sub.Label != "Layout" {
				continue
			}
			if len(sub.Submenu) != 3 || !sub.Submenu[1].Checked || sub.Submenu[0].Checked {
				t.Fatalf("layout items = %+v", sub.Submenu)
			}
			inbox := sub.Submenu[2]
			inbox.Click(inbox, nil)
			if picked != kit.NavInbox {
				t.Fatalf("picked = %v", picked)
			}
			return
		}
	}
	t.Fatal("no View → Layout")
}
