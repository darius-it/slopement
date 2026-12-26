package app

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

type railProfileSource struct {
	model.Source
	name, picture   string
	picked          model.File
	saves, removals int
}

func (s *railProfileSource) Me() model.Person {
	p := s.Source.Me()
	if s.name != "" {
		p.Name = s.name
	}
	p.Avatar = s.picture
	return p
}

func (s *railProfileSource) SetDisplayName(name string, done func(string)) {
	s.name = name
	s.saves++
	done("")
}

func (s *railProfileSource) SetAvatar(f model.File, done func(string)) {
	s.picked = f
	s.picture = "mxc://example.invalid/picture"
	done("")
}

func (s *railProfileSource) RemoveAvatar(done func(string)) {
	s.picture = ""
	s.removals++
	done("")
}

func clickRail(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

type pictureDialogResult struct {
	paths []string
	err   error
}

// Fake only the blocking OS call; the app still runs its picker worker and
// posts completion and file results to the tester's UI owner.
func fakeRailPictureDialog(t *testing.T, a *App) (opened func(), answer func(pictureDialogResult), update func()) {
	ctx := t.Context()
	requests := make(chan mygo.OpenDialogOptions, 1)
	answers := make(chan pictureDialogResult, 1)
	updates := make(chan func(), 2)
	a.openPictureFn = func(opts mygo.OpenDialogOptions) ([]string, error) {
		select {
		case requests <- opts:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		select {
		case result := <-answers:
			return result.paths, result.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	a.runUI = func(f func()) {
		select {
		case updates <- f:
		case <-ctx.Done():
		}
	}
	opened = func() {
		t.Helper()
		select {
		case opts := <-requests:
			if opts.Title != "Choose a profile picture" || opts.ButtonLabel != "Use picture" || len(opts.Filters) != 1 {
				t.Fatalf("wrong picture chooser: %+v", opts)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the picture chooser did not open")
		}
	}
	answer = func(result pictureDialogResult) {
		answers <- result
	}
	update = func() {
		t.Helper()
		select {
		case f := <-updates:
			f()
		case <-time.After(2 * time.Second):
			t.Fatal("the picture chooser did not post its result")
		}
	}
	return opened, answer, update
}

func TestRailPopupEditsNameInPlace(t *testing.T) {
	src := &railProfileSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav, a.settings = kit.NavRail, "Appearance"
	room := a.room
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Unsaved status")
	clickRail(t, tt, "Change display name")
	if !tt.Focused("Display name") {
		t.Fatal("clicking the name should focus its inline input")
	}
	snap(t, "rail-inline-profile-name-edit", tt)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("  Robin Quinn  ")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if src.name != "Robin Quinn" || src.saves != 1 {
		t.Fatalf("unexpected display name changes: %q (%d)", src.name, src.saves)
	}
	if a.room != room || a.view != viewRoom || a.settings != "Appearance" || a.statusDraft.Open || a.profileSheet.Open {
		t.Fatal("editing the name opened another surface or navigated away")
	}
	clickRail(t, tt, "Save")
	if src.Me().Status.Text != "Unsaved status" {
		t.Fatal("the inline name editor lost the status draft")
	}
}

func TestRailPopupEditsAvatarInPlace(t *testing.T) {
	src := &railProfileSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavRail
	opened, answer, update := fakeRailPictureDialog(t, a)
	path := filepath.Join(t.TempDir(), "profile.png")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Change picture")
	opened()
	if src.picked.Name != "" {
		t.Fatal("the avatar uploaded before a picture was chosen")
	}
	answer(pictureDialogResult{paths: []string{path}})
	update() // chooser ended
	update() // file read; publish the upload
	settle(tt)
	if src.picked.Name != "profile.png" || string(src.picked.Data) != "fixture" || a.profileSheet.Open || a.view != viewRoom {
		t.Fatalf("the picker did not set the picture in place: %+v", src.picked)
	}
	clickRail(t, tt, "Remove picture")
	if src.picture != "" || src.removals != 1 {
		t.Fatal("the remove control did not remove the picture")
	}
}

func TestRailPopupWithoutProfileCapability(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	for _, el := range tt.AccessAll() {
		if el.Role == ui.RoleButton && (el.Name == "Change display name" || el.Name == "Change picture" || el.Name == "Remove picture") {
			t.Fatalf("unsupported profile control: %q", el.Name)
		}
	}
	if !tt.Focused("Status") {
		t.Fatal("the status field must still work without model.Profile")
	}
}

type railSelfDetailsSource struct {
	model.Source
	trust model.Trust
}

func (s railSelfDetailsSource) Me() model.Person {
	me := s.Source.Me()
	me.Pronouns = "they/them"
	me.Avatar = "mxc://example.invalid/original"
	me.Trust = s.trust
	return me
}

func (s railSelfDetailsSource) Person(id string) (model.Person, bool) {
	if me := s.Me(); id == me.ID {
		return me, true
	}
	return s.Source.Person(id)
}

func TestRailPopupShowsOwnDetailsWithoutSecondProfile(t *testing.T) {
	for _, size := range []struct {
		label string
		w, h  int
	}{{"short", 800, 300}, {"normal", 1100, 700}} {
		t.Run(size.label, func(t *testing.T) {
			src := railSelfDetailsSource{Source: mock.New(time.Now())}
			a := New(src, nil)
			a.nav = kit.NavRail
			room := a.room
			tt := ui.NewTester(a.View, size.w, size.h)
			settle(tt)
			clickRail(t, tt, "Account menu")
			if _, ok := tt.AccessByRole(ui.RoleButton, "View profile"); ok {
				t.Fatal("Rail still offers a second self-profile surface")
			}
			if !tt.Focused("Status") {
				t.Fatal("profile details displaced status autofocus")
			}
			tt.Type("Keep this draft")
			snap(t, "rail-unified-profile-"+size.label, tt)
			if _, ok := tt.AccessByRole(ui.RoleButton, "Profile details"); ok {
				t.Fatal("profile details should not require a disclosure")
			}
			if !tt.HasText("they/them") || a.profileSheet.Open || a.view != viewRoom || a.room != room {
				t.Fatal("profile details did not show pronouns inline in the current room")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "Name colour"); !ok {
				t.Fatal("profile popup lost the name colour submenu")
			}
			if size.label == "short" {
				panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
				tt.Scroll(panel.Bounds.X+panel.Bounds.W/2, panel.Bounds.Y+panel.Bounds.H/2, 0, 240)
				settle(tt)
			}
			snap(t, "rail-unified-profile-details-"+size.label, tt)
			a.colors.Custom = map[string]string{src.Me().ID: "#FF8800"}
			settle(tt)
			clickRail(t, tt, "Name colour")
			color, ok := tt.AccessByRole(ui.RoleButton, "Automatic color")
			if !ok || color.Bounds.W <= 0 || color.Bounds.H <= 0 {
				t.Fatalf("Automatic color is not shown in the name colour submenu: %v", color.Bounds)
			}
			clickRail(t, tt, "Automatic color")
			if got := a.colors.Custom[src.Me().ID]; got != "" {
				t.Fatalf("automatic colour did not clear local custom colour: %q", got)
			}
			// The name colour submenu closes first, then the popup.
			for i := 0; i < 3; i++ {
				tt.Key(0, ui.KeyEscape)
				settle(tt)
				if _, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !open {
					break
				}
			}
			if !tt.Focused("Account menu") || src.Me().Status.Text != "" {
				_, popupOpen := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
				_, subOpen := tt.AccessByRole(ui.RolePopup, "Name colour")
				t.Fatalf("dismissal did not restore the anchor and leave the draft unsaved: popup=%v sub=%v status=%q", popupOpen, subOpen, src.Me().Status.Text)
			}
		})
	}
}

func TestRailPopupOpensOwnPictureWithoutDiscardingStatus(t *testing.T) {
	src := railSelfDetailsSource{Source: mock.New(time.Now())}
	a := New(src, nil)
	a.nav = kit.NavRail
	picture := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(color.RGBA{R: 76, G: 109, B: 153, A: 255}), image.Point{}, draw.Src)
	a.avatars[src.Me().Avatar] = ui.NewBitmap(picture)
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Do not discard")
	clickRail(t, tt, "View profile picture")
	if !a.viewer || len(a.viewerItems) != 1 || a.viewerItems[0].ID != "avatar:"+src.Me().ID || a.profileSheet.Open {
		t.Fatal("the existing image viewer did not open directly for the signed-in user")
	}
	clickRail(t, tt, "Close")
	if a.viewer || !tt.Focused("View profile picture") {
		t.Fatal("clicking Close did not return to the picture button")
	}
	clickRail(t, tt, "View profile picture")
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.viewer || !tt.Focused("View profile picture") {
		t.Fatal("dismissing the viewer did not return to its button in the Rail popup")
	}
	clickRail(t, tt, "Save")
	if got := src.Me().Status.Text; got != "Do not discard" {
		t.Fatalf("opening the picture lost the status draft: %q", got)
	}
}

func TestRailPopupCustomColourAtShortHeight(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Keep this draft")
	panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
	tt.Scroll(panel.Bounds.X+panel.Bounds.W/2, panel.Bounds.Y+panel.Bounds.H/2, 0, 240)
	settle(tt)
	clickRail(t, tt, "Name colour")
	clickRail(t, tt, "Custom name colour")
	if !a.nameColorEd.sheet.Open || a.nameColorEd.id != src.Me().ID || a.profileSheet.Open {
		t.Fatal("custom colour did not open the existing picker for the signed-in user")
	}
	tt.Scroll(400, 150, 0, 400)
	settle(tt)
	snap(t, "rail-unified-profile-custom-colour-short", tt)
	clickRail(t, tt, "Hex")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("ff8800")
	settle(tt)
	clickRail(t, tt, "Apply colour")
	if got := a.colors.Custom[src.Me().ID]; got != "#FF8800" {
		t.Fatalf("short colour picker did not apply the colour: %q", got)
	}
	if !tt.Focused("Custom name colour") {
		_, popup := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
		t.Fatalf("closing the picker did not return to its button: popup=%v anchorFocus=%v statusFocus=%v", popup, tt.Focused("Account menu"), tt.Focused("Status"))
	}
	tt.Scroll(panel.Bounds.X+panel.Bounds.W/2, panel.Bounds.Y+panel.Bounds.H/2, 0, -240)
	settle(tt)
	clickRail(t, tt, "Save")
	if got := src.Me().Status.Text; got != "Keep this draft" {
		t.Fatalf("using the colour picker lost the status draft: %q", got)
	}
}

func TestRailPopupPreservesApplicableVerifyAction(t *testing.T) {
	src := railSelfDetailsSource{Source: mock.New(time.Now()), trust: model.TrustWarning}
	a := New(src, nil)
	a.nav, a.verifier = kit.NavRail, &stubVerify{}
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	if !tt.HasText("Not verified") {
		t.Fatal("the existing trust warning is missing")
	}
	clickRail(t, tt, "Verify")
	if !a.verify.Open || !tt.HasText("Verify this session") || a.profileSheet.Open {
		t.Fatal("Verify did not hand off directly to the existing verification dialog")
	}
	clickRail(t, tt, "Close")
	if !tt.Focused("Verify") || a.verify.Open {
		t.Fatal("closing verification did not return to its Rail profile action")
	}
}

// Model Matrix's optimistic rename and hold its completion on the UI test
// thread. An older failure would otherwise roll a newer rename back.
type delayedRailProfileSource struct {
	railProfileSource
	complete func(string)
}

func (s *delayedRailProfileSource) SetDisplayName(name string, done func(string)) {
	prev := s.name
	s.name = name
	s.saves++
	s.complete = func(err string) {
		if err != "" {
			s.name = prev
		}
		s.complete = nil
		done(err)
	}
}

func TestRailProfileNameSaveSurvivesDismissAndSharesSettingsGuard(t *testing.T) {
	for _, start := range []string{"Rail", "Settings"} {
		t.Run(start, func(t *testing.T) {
			src := &delayedRailProfileSource{railProfileSource: railProfileSource{Source: mock.New(time.Now()), name: "Robin Original"}}
			a := New(src, nil)
			a.nav = kit.NavRail
			tt := ui.NewTester(a.View, 1100, 700)
			settle(tt)
			openRail := func() {
				a.prefs.classicRailAccount = false
				settle(tt)
				clickRail(t, tt, "Account menu")
				clickRail(t, tt, "Change display name")
			}
			openSettings := func() {
				a.prefs.classicRailAccount = true // Settings edits profiles in fallback layouts
				settle(tt)
				clickRail(t, tt, "Settings")
			}
			submit := func(name string) {
				t.Helper()
				field, ok := tt.AccessByRole(ui.RoleTextField, "Display name")
				if !ok {
					t.Fatal("missing Display name input")
				}
				tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(name)
				tt.Key(0, ui.KeyEnter)
				settle(tt)
			}
			if start == "Rail" {
				openRail()
			} else {
				openSettings()
			}
			submit("Optimistic name")
			if src.saves != 1 || src.Me().Name != "Optimistic name" || src.complete == nil {
				t.Fatalf("first write should be visible and in flight: saves=%d name=%q focused=%v", src.saves, src.Me().Name, tt.Focused("Display name"))
			}
			fail := src.complete
			if start == "Rail" {
				tt.Key(0, ui.KeyEscape)
				settle(tt)
			} else {
				clickRail(t, tt, "Settings")
			}
			openRail()
			submit("Second Rail name")
			if src.saves != 1 {
				t.Fatal("reopened Rail editor started a concurrent name write")
			}
			openSettings()
			submit("Second Settings name")
			if src.saves != 1 {
				t.Fatal("Settings started a concurrent name write")
			}
			fail("Could not change your name")
			settle(tt)
			if src.Me().Name != "Robin Original" {
				t.Fatal("the failed write did not roll back the optimistic name")
			}
			clickRail(t, tt, "Save name")
			if src.saves != 2 || src.Me().Name != "Second Settings name" || src.complete == nil {
				t.Fatal("the failed write did not release the guard for retry")
			}
			src.complete("")
			settle(tt)
			clickRail(t, tt, "Settings")
			openRail()
			if src.Me().Name != "Second Settings name" || src.saves != 2 {
				t.Fatal("the successful write was lost or repeated")
			}
		})
	}
}

func TestRailPopupClearStatusKeepsEditorOpen(t *testing.T) {
	now := time.Now()
	src := mock.New(now)
	src.SetStatus(model.Status{Emoji: "🎉", Text: "Old status", Until: now.Add(time.Hour)})
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Unsubmitted draft")
	clear, ok := tt.AccessByRole(ui.RoleButton, "Clear status")
	if !ok {
		t.Fatal("missing Clear status")
	}
	r := clear.Bounds
	fieldBefore, _ := tt.AccessByRole(ui.RoleTextField, "Status")
	expiry, _ := tt.Find("Status expiry")
	saveBefore, _ := tt.AccessByRole(ui.RoleButton, "Save")
	if !tt.HasText("Hide after") || !tt.HasText("Use Clear status to remove it for others.") {
		t.Fatal("status editor does not distinguish local expiry from public clearing")
	}
	snap(t, "rail-profile-hide-after", tt)
	f, e, s := fieldBefore.Bounds, expiry, saveBefore.Bounds
	if r.X < f.X+f.W || r.Y+r.H/2 < f.Y || r.Y+r.H/2 > f.Y+f.H {
		t.Fatalf("Clear status must be at the right edge of the field: %v beside %v", r, f)
	}
	if _, found := tt.AccessByRole(ui.RoleButton, "Clear text"); found {
		t.Fatal("status field offers two conflicting clear actions")
	}
	if e.W == 0 || s.X < e.X+e.W || s.Y != e.Y {
		t.Fatalf("Save should sit beside the expiry selector: %v beside %v", s, e)
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	settle(tt)
	if got := src.Me().Status; got != (model.Status{}) {
		t.Fatalf("Clear status did not clear the account status: %+v", got)
	}
	if _, open := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !open {
		t.Fatal("Clear status dismissed the popup")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "Status")
	if !ok || field.Value != "" || !tt.Focused("Status") {
		t.Fatalf("Clear status did not reset and refocus the input: %+v", field)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Remove emoji"); ok {
		t.Fatal("Clear status kept the previous emoji in the draft")
	}
	if save, _ := tt.AccessByRole(ui.RoleButton, "Save"); !save.Disabled {
		t.Fatal("Save is enabled with an empty status")
	}
	tt.Type("New status")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if got := src.Me().Status; got != (model.Status{Text: "New status"}) {
		t.Fatalf("new status inherited cleared values: %+v", got)
	}
}

func TestRailPopupSavesEmojiOnlyStatus(t *testing.T) {
	src := mock.New(time.Now())
	src.SetStatus(model.Status{Emoji: "🎧"})
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Status expiry")
	snap(t, "rail-inline-profile-expiry-short", tt)
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if err := tt.Click("Status"); err != nil || !tt.Focused("Status") {
		t.Fatalf("status did not take focus: %v", err)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if got := src.Me().Status; got.Emoji != "🎧" || got.Text != "" || got.Until.IsZero() {
		t.Fatalf("the emoji-only custom status was not saved: %+v", got)
	}
}

func TestRailPopupKeepsExistingStatusExpiry(t *testing.T) {
	src := mock.New(time.Now())
	until := time.Now().Add(50 * time.Minute).Truncate(time.Second)
	src.SetStatus(model.Status{Text: "Working", Emoji: "🎧", Until: until})
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 1100, 700)
	settle(tt)
	clickRail(t, tt, "Account menu")
	if !tt.Focused("Status") {
		t.Fatal("the existing status is not focused")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Still working")
	clickRail(t, tt, "Save")
	if got := src.Me().Status; got.Text != "Still working" || got.Emoji != "🎧" || !got.Until.Equal(until) {
		t.Fatalf("editing status text changed its emoji or expiry: %+v, expected expiry %v", got, until)
	}
	clickRail(t, tt, "Account menu")
	clickRail(t, tt, "Status expiry")
	clickRail(t, tt, "30 minutes")
	before := time.Now().Add(30 * time.Minute)
	clickRail(t, tt, "Save")
	if got := src.Me().Status.Until; got.Before(before) || got.After(time.Now().Add(30*time.Minute)) {
		t.Fatalf("did not save the new duration: %v", got)
	}
}

func TestRailPopupStatusEmojiDoesNotDismissEditor(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	clickRail(t, tt, "Account menu")
	tt.Type("Listening")
	clickRail(t, tt, "Status emoji")
	if !tt.Focused("Find the perfect emoji") {
		t.Fatal("the emoji picker did not open")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); !ok || !tt.Focused("Status emoji") {
		t.Fatalf("Escape should dismiss only the emoji picker and return to its button: popup=%v emoji button=%v status=%v anchor=%v search=%v", ok, tt.Focused("Status emoji"), tt.Focused("Status"), tt.Focused("Account menu"), tt.Focused("Find the perfect emoji"))
	}
	clickRail(t, tt, "Status emoji")
	tt.Type("headphone")
	settle(tt)
	clickRail(t, tt, "🎧")
	clickRail(t, tt, "Save")
	if got := src.Me().Status; got.Text != "Listening" || got.Emoji != "🎧" {
		t.Fatalf("emoji selection lost the status or the selection: %+v", got)
	}
}
func TestRailPopupShortWindowDoesNotCoverFooterOrDimChat(t *testing.T) {
	src := mock.New(time.Now())
	a := New(src, nil)
	a.nav = kit.NavRail
	tt := ui.NewTester(a.View, 800, 300)
	settle(tt)
	before := tt.Image().RGBAAt(775, 140)
	clickRail(t, tt, "Account menu")
	if after := tt.Image().RGBAAt(775, 140); before != after {
		t.Fatalf("the popup dimmed the chat: %v → %v", before, after)
	}
	panel, _ := tt.AccessByRole(ui.RolePopup, "Your profile and accounts")
	save, _ := tt.AccessByRole(ui.RoleButton, "Save")
	if save.Bounds.H < 28 || save.Bounds.Y+save.Bounds.H > panel.Bounds.Y+panel.Bounds.H {
		t.Fatalf("the short editor clipped Save: panel=%+v save=%+v", panel.Bounds, save.Bounds)
	}
	tt.Type("Discard me")
	// A press elsewhere should dismiss the popup without a blocking backdrop.
	clickRail(t, tt, "Settings")
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); ok || a.view != viewSettings || src.Me().Status.Text != "" {
		t.Fatal("the outside click did not dismiss without saving and open Settings")
	}
	clickRail(t, tt, "Settings")
	if _, ok := tt.AccessByRole(ui.RolePopup, "Your profile and accounts"); ok {
		t.Fatal("returning to the sidebar reopened the popup")
	}
}
