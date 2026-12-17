package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDesktopDialogScrimAndPanelFrames(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "standard"
		if reduced {
			name = "reduced-motion"
		}
		t.Run(name, func(t *testing.T) { testDesktopDialogFrames(t, reduced) })
	}
}

func testDesktopDialogFrames(t *testing.T, reduced bool) {
	const heading = "Nickname and note"
	open := false
	backgroundClicks := 0
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.ButtonBase(c).Fill().Label("Background").Background(ui.Hex("#7185a8")).
			OnClick(func() { backgroundClicks++ })
		Dialog(c, &open, heading, 420, func() { ui.Box(c).Height(100) })
	}, 1000, 700, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
	panelBounds := func() ui.Rect {
		t.Helper()
		dialog, ok := tt.AccessByRole(ui.RoleDialog, "")
		if !ok {
			t.Fatal("open panel is not exposed as a dialog")
		}
		return dialog.Bounds
	}
	before := tt.Image()
	open = true
	tt.Frame()
	first := tt.Image()
	tt.Advance(DurBase / 4)
	mid, midBounds := tt.Image(), panelBounds()
	tt.Advance(DurBase)
	settled, settledBounds := tt.Image(), panelBounds()
	scrim := settled.RGBAAt(10, 10)
	if scrim == before.RGBAAt(10, 10) || scrim != first.RGBAAt(10, 10) || scrim != mid.RGBAAt(10, 10) {
		t.Errorf("scrim did not hold steady: closed %v, first %v, mid %v, settled %v", before.RGBAAt(10, 10), first.RGBAAt(10, 10), mid.RGBAAt(10, 10), scrim)
	}
	// Sample inside the panel well away from text, borders, or controls.
	firstPanel, midPanel, settledPanel := first.RGBAAt(500, 365), mid.RGBAAt(500, 365), settled.RGBAAt(500, 365)
	if firstPanel != scrim || midPanel == firstPanel || midPanel == settledPanel || settledPanel == scrim {
		t.Errorf("panel did not fade in: scrim %v, first %v, mid %v, settled %v", scrim, firstPanel, midPanel, settledPanel)
	}
	if reduced && midBounds != settledBounds || !reduced && midBounds.W >= settledBounds.W {
		t.Errorf("panel scale did not respect reduced motion (%v): mid %+v, settled %+v", reduced, midBounds, settledBounds)
	}
	for _, r := range []ui.Rect{midBounds, settledBounds} {
		if dx, dy := r.X+r.W/2-500, r.Y+r.H/2-350; dx < -1 || dx > 1 || dy < -1 || dy > 1 {
			t.Errorf("panel moved off center: %+v", r)
		}
	}
	if _, ok := tt.Access("Background"); ok {
		t.Error("background remained accessible during modal dialog")
	}
	tt.ClickAt(500, 365)
	if !open || backgroundClicks != 0 {
		t.Fatal("click inside panel dismissed the dialog or clicked through")
	}
	tt.Key(0, ui.KeyEscape)
	first = tt.Image()
	tt.Advance(DurExit / 2)
	mid = tt.Image()
	tt.Advance(DurExit)
	settled = tt.Image()
	closedScrim, closedPanel := before.RGBAAt(10, 10), before.RGBAAt(500, 365)
	if open || first.RGBAAt(10, 10) != closedScrim || mid.RGBAAt(10, 10) != closedScrim || settled.RGBAAt(10, 10) != closedScrim {
		t.Error("Escape did not remove the scrim immediately")
	}
	firstPanel, midPanel, settledPanel = first.RGBAAt(500, 365), mid.RGBAAt(500, 365), settled.RGBAAt(500, 365)
	if firstPanel == closedPanel || midPanel == firstPanel || midPanel == closedPanel || settledPanel != closedPanel {
		t.Errorf("panel did not fade out: closed %v, first %v, mid %v, settled %v", closedPanel, firstPanel, midPanel, settledPanel)
	}
	open = true
	tt.Frame()
	tt.Advance(DurBase + DurExit)
	tt.ClickAt(10, 10)
	if open || backgroundClicks != 0 {
		t.Fatal("backdrop click did not dismiss or clicked through")
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); ok {
		t.Error("exiting panel remained accessible")
	}
	tt.ClickAt(500, 365)
	if backgroundClicks != 1 {
		t.Fatal("exiting panel intercepted a background click")
	}
}

func TestDesktopDialogsScopeFocusAndDismissTopFirst(t *testing.T) {
	var lower, upper bool
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Button(c, "Open dialog").OnClick(func() { lower = true })
		Dialog(c, &lower, "Lower", 360, func() {
			ui.Button(c, "Open another").AutoFocus().OnClick(func() { upper = true })
		})
		Dialog(c, &upper, "Upper", 300, func() {
			ui.Button(c, "Upper action").AutoFocus()
		})
	}, 1000, 700)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(DurBase + DurExit)
	}
	click("Open dialog")
	click("Open another")
	if !tt.Focused("Upper action") {
		t.Fatal("focus did not enter the top dialog")
	}
	if _, ok := tt.Access("Open another"); ok {
		t.Fatal("underlying dialog remained accessible")
	}
	tt.Key(0, ui.KeyEscape)
	if upper || !lower || !tt.Focused("Open another") {
		t.Fatal("Escape did not dismiss only the top dialog and restore focus")
	}
	tt.Key(0, ui.KeyEscape)
	if lower || !tt.Focused("Open dialog") {
		t.Fatal("Escape did not restore focus to the opener in the window")
	}
	click("Open dialog")
	tt.ClickAt(10, 10)
	if lower {
		t.Fatal("backdrop did not dismiss the dialog")
	}
}
