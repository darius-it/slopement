package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func editSuggestionBounds(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	p, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions")
	if !ok || p.Offscreen || p.Bounds.W <= 0 || p.Bounds.H <= 0 {
		t.Fatalf("no visible suggestion popup: %+v", p)
	}
	return p.Bounds
}

func TestInlineEditActionsWithEmojiPopup(t *testing.T) {
	const query = " :grinning_face"
	for _, tc := range []struct {
		name        string
		w, h        int
		top, resize bool
	}{
		{"below-narrow", kit.CompactWidth, 510, true, false},
		{"below-short", 745, 360, true, true},
		{"above", 1130, 590, false, false},
	} {
		for _, action := range []string{"Save", "Cancel"} {
			t.Run(tc.name+"/"+action, func(t *testing.T) {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				a, src, room := actApp(t)
				a.prefs.linkPreviews, a.prefs.gifPreviews = false, false
				_, src.tl = longTimeline(a, 139)
				index := len(src.tl) - 4 // an owned message near the bottom
				w, h := tc.w, tc.h
				if tc.resize {
					w, h = kit.CompactWidth, 510
				}
				tt := ui.NewTester(a.View, w, h)
				if tc.top {
					index = 0
					a.listState(room.ID).ScrollTo(index, ui.Start)
				}
				ev := src.tl[index]
				settle(tt)
				chooseMessageEdit(t, tt, ev.Body, false)
				tt.Type(query)
				if tc.resize {
					editSuggestionBounds(t, tt)
					tt.SetSize(tc.w, tc.h)
				}
				popup := editSuggestionBounds(t, tt)
				field, _ := tt.Access("Edit message")
				if below := popup.Y > field.Bounds.Y; below != tc.top {
					t.Errorf("wanted popup below field = %v: field=%+v popup=%+v", tc.top, field.Bounds, popup)
				}
				for _, name := range []string{"Edit message", "Save", "Cancel"} {
					n, ok := tt.Access(name)
					r := n.Bounds
					if !ok || n.Offscreen || r.W <= 0 || r.H <= 0 {
						t.Fatalf("%s hidden while the popup is open: %+v", name, n)
					}
					if popup.X < r.X+r.W && r.X < popup.X+popup.W && popup.Y < r.Y+r.H && r.Y < popup.Y+popup.H {
						t.Errorf("popup covers %s: popup=%+v control=%+v", name, popup, r)
					}
				}
				if action == "Save" {
					snap(t, "edit-emoji-actions-"+tc.name, tt)
				}
				n, _ := tt.Access(action)
				r := n.Bounds
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				settle(tt)
				var want [][3]string
				if action == "Save" {
					want = append(want, [3]string{room.ID, ev.ID, ev.Body + query})
				}
				if a.edit != nil || !slices.Equal(src.edits, want) {
					t.Fatalf("%s click: editor still open=%v, edits=%v, want %v", action, a.edit != nil, src.edits, want)
				}
			})
		}
	}
}

func TestCompactEditEmojiTargetAtInterfaceSizes(t *testing.T) {
	const original = "edit at this zoom"
	for i, size := range uiSizes {
		t.Run(size.Name, func(t *testing.T) {
			a, _ := mockMessageEditApp(t, original)
			a.prefs.uiSize = i
			tt := ui.NewTesterWith(a.View, 390, 700, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			settle(tt)
			chooseMessageEdit(t, tt, original, true)
			tt.Type(" :smile:")
			editSuggestionBounds(t, tt)
			n, ok := tt.AccessByRole(ui.RoleOption, "grinning face with smiling eyes")
			if !ok || n.Offscreen || n.Bounds.H+0.01 < kit.TouchTarget || n.Bounds.W+0.01 < kit.TouchTarget {
				t.Fatalf("suggestion needs a full %d-DIP touch target at zoom %.2f: %+v", kit.TouchTarget, size.Zoom, n)
			}
		})
	}
}

func TestCompactEditEmojiScrollAndTapAtSmallZoom(t *testing.T) {
	const original, query = "edit on touch", " :grinning_face"
	a, src := mockMessageEditApp(t, original)
	a.prefs.uiSize = 1 // Small (90%)
	tt := ui.NewTesterWith(a.View, 390, 478, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
	settle(tt)
	chooseMessageEdit(t, tt, original, true)
	tt.SetInsets(24, 0, 190, 0)
	tt.Type(query)
	p := editSuggestionBounds(t, tt)
	st := a.draft(editEmojiRoom)
	if len(st.Suggest) < 4 {
		t.Fatal("need enough suggestions to overflow the popup")
	}
	last := st.Suggest[len(st.Suggest)-1]
	if n, ok := tt.AccessByRole(ui.RoleOption, last.Label); ok && !n.Offscreen && n.Bounds.H+0.01 >= kit.TouchTarget {
		t.Fatalf("last option was not clipped before scrolling: %+v", n)
	}
	x, y := p.X+p.W/2, p.Y+p.H-14
	tt.FingerDown(x, y)
	for range 6 {
		y -= 27
		tt.Advance(30 * time.Millisecond)
		tt.FingerMove(x, y)
	}
	tt.Advance(120 * time.Millisecond)
	tt.FingerUp(x, y)
	settle(tt)
	if st.Text != original+query {
		t.Fatalf("scroll unexpectedly completed the shortcode: %q", st.Text)
	}
	n, ok := tt.AccessByRole(ui.RoleOption, last.Label)
	if !ok || n.Offscreen || n.Bounds.H+0.01 < kit.TouchTarget || n.Bounds.Y < p.Y || n.Bounds.Y+n.Bounds.H > p.Y+p.H+0.01 {
		t.Fatalf("could not scroll the last suggestion fully into view: %+v", n)
	}
	snap(t, "edit-emoji-small-touch-scroll", tt)
	x, y = n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	want := original + " " + last.Insert
	if st.Text != want || st.Editing == "" {
		t.Fatalf("tapping the revealed option must only complete the shortcode: got %q, want %q", st.Text, want)
	}
	before := len(src.Timeline(editEmojiRoom))
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if after := src.Timeline(editEmojiRoom); len(after) != before || after[before-1].Body != want {
		t.Fatal("the compact submit control did not save just the edit")
	}
}
