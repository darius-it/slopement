package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
	rich "github.com/egoist/mygo/ui/richtext"
)

// Keys can come faster than frames: an edit, then Tab, before suggestions for
// the new text were offered. The pick is for what the field says now.
func TestSuggestionsFollowAnEdit(t *testing.T) {
	for _, tc := range []struct {
		name, after string
		caret       int
		taken       bool
		query       string
	}{
		{"nothing changed", ":smile:", 7, true, ":smile:"},
		{"the colon was deleted", ":smil", 5, true, ":smil"},
		{"all of it was deleted", "", 0, false, ""},
		{"the caret left it", ":smile:", 0, false, ""},
	} {
		for _, key := range []ui.Key{ui.KeyTab, ui.KeyEnter} {
			st := &ComposerState{}
			st.insertPlain(":smile:")
			picked := ""
			st.OfferSuggestions(func() []SuggestItem {
				before, _ := st.TextBeforeCaret()
				if before == "" {
					return nil
				}
				return []SuggestItem{{Insert: before}}
			}, func(it SuggestItem, _ ui.Key) { picked = it.Insert })
			// The editor's own edit: the document changes, Text not yet.
			st.doc.SetText(rich.NewText(tc.after))
			st.doc.SetSelection(tc.caret, tc.caret)
			if taken := suggestKey(st, ui.TextKey{Key: key}); taken != tc.taken || picked != tc.query {
				t.Errorf("%s: taken=%v picked=%q, want %v %q", tc.name, taken, picked, tc.taken, tc.query)
			}
			if st.Text != tc.after {
				t.Errorf("%s: Text = %q, want %q", tc.name, st.Text, tc.after)
			}
		}
	}
}

// While suggestions show: Up and Down move the highlight (round), Tab takes
// the highlighted one (so does Enter), Escape puts them away.
func TestSuggestKeys(t *testing.T) {
	st := &ComposerState{Text: "hi @a", Suggest: []SuggestItem{{Insert: "@a1"}, {Insert: "@a2"}, {Insert: "@a3"}}}

	if !suggestKey(st, ui.TextKey{Key: ui.KeyEnter}) || st.pickKey != ui.KeyEnter {
		t.Fatal("Enter did not take the highlighted suggestion")
	}
	st.pickKey = ui.KeyUnknown
	// With a modifier (Shift+Enter breaks the line) the suggestions let go.
	if suggestKey(st, ui.TextKey{Key: ui.KeyEnter, Mods: ui.Shift}) {
		t.Fatal("Shift+Enter was taken by the suggestions")
	}
	for i, want := range []int{1, 2, 0} { // Down, round from the last to the first
		if !suggestKey(st, ui.TextKey{Key: ui.KeyDown}) || st.sel != want {
			t.Fatalf("Down #%d: sel = %d, want %d", i+1, st.sel, want)
		}
	}
	if !suggestKey(st, ui.TextKey{Key: ui.KeyUp}) || st.sel != 2 {
		t.Fatalf("Up from the first: sel = %d, want 2", st.sel)
	}
	if !suggestKey(st, ui.TextKey{Key: ui.KeyTab}) || st.pickKey != ui.KeyTab {
		t.Fatal("Tab did not take the highlighted suggestion")
	}
	st.pickKey = ui.KeyUnknown
	if !suggestKey(st, ui.TextKey{Key: ui.KeyEscape}) || !st.SuggestionsOff() {
		t.Fatal("Escape did not put the suggestions away")
	}
	st.Text = "hi @al"
	if st.SuggestionsOff() {
		t.Fatal("they stayed away after the text changed")
	}

	// With none showing, the keys are the field's own (Tab moves on, Up and
	// Down move the caret).
	st.Suggest = nil
	for _, k := range []ui.Key{ui.KeyTab, ui.KeyDown, ui.KeyUp, ui.KeyEnter} {
		if suggestKey(st, ui.TextKey{Key: k}) {
			t.Fatalf("key %v taken with no suggestions", k)
		}
	}
}
