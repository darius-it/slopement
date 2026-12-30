package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

type schemeEmojiPack struct{}

func (schemeEmojiPack) AddToPack(model.PackEmoji, func(string)) {}
func (schemeEmojiPack) EmojiPacks(string) []model.EmojiPack {
	var emoji []model.PackEmoji
	for _, code := range []string{"http", "https", "HtTp", "HTTPS", "wave"} {
		emoji = append(emoji, model.PackEmoji{Shortcode: code, URL: "mxc://example.invalid/" + code, Emoticon: true})
	}
	return []model.EmojiPack{{ID: "fixture", Name: "Scheme emoji", Emoji: emoji}}
}

func TestEmojiTabAtURLSchemeCaret(t *testing.T) {
	for _, tc := range []struct {
		name, left, right, code string
		compact, edit, paste    bool
		wantOption              bool
		separator               string
	}{
		{name: "inline URL", left: "Docs:HTTPS:", right: "//example.invalid/docs", code: "HTTPS", edit: true},
		{name: "compact URL", left: "Docs:HTTPS:", right: "//example.invalid/docs", code: "HTTPS", compact: true, edit: true},
		{name: "composer pasted query URL", left: "(Docs:HtTp:", right: "//example.invalid?q=x)", code: "HtTp", paste: true},
		{name: "inline http emoji", left: "(:http:", right: "  keep)", code: "http", edit: true, wantOption: true},
		{name: "compact https emoji", left: ":https:", code: "https", compact: true, edit: true, wantOption: true, separator: " "},
		{name: "composer non-scheme emoji before slashes", left: ":wave:", right: "//literal", code: "wave", wantOption: true, separator: " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const original, waiting = "editable sample", "unsent draft"
			a, src := mockMessageEditApp(t, original)
			a.src = packEditSource{src, schemeEmojiPack{}}
			room, _ := src.Room(editEmojiRoom)
			draft := a.draft(room.ID)
			if tc.edit {
				draft.Text = waiting
			}
			width, height := 1200, 720
			if tc.compact {
				width, height = 390, 700
			}
			tt := ui.NewTester(a.View, width, height)
			settle(tt)
			st, prefix, button := draft, "", "Send"
			if tc.edit {
				chooseMessageEdit(t, tt, original, tc.compact)
				prefix = original + " "
				if !tc.compact {
					st, button = &a.edit.st, "Save"
				}
			} else if err := tt.Click("Message " + room.Name); err != nil {
				t.Fatal(err)
			}

			text := tc.left + tc.right
			if tc.edit {
				text = " " + text
			}
			if tc.paste {
				oldClipboard := kit.ClipboardText
				t.Cleanup(func() { kit.ClipboardText = oldClipboard })
				kit.ClipboardText = func() string { return text }
				tt.Key(ui.Ctrl, ui.KeyV)
			} else {
				tt.Type(text)
			}
			left, before := prefix+tc.left, prefix+tc.left+tc.right
			for range len(tc.right) + 3 { // a visual line break can use an extra move
				if got, ok := st.TextBeforeCaret(); ok && got == left {
					break
				}
				tt.Key(0, ui.KeyLeft)
			}
			if got, ok := st.TextBeforeCaret(); !ok || got != left || st.Text != before {
				t.Fatalf("caret prefix = %q, text = %q; want %q and %q", got, st.Text, left, before)
			}
			if !tc.wantOption && tc.edit {
				snap(t, "emoji-url-"+strings.ReplaceAll(tc.name, " ", "-"), tt)
			}
			origTL := src.Timeline(room.ID)
			origID := origTL[len(origTL)-1].ID
			_, shown := tt.AccessByRole(ui.RoleOption, tc.code)
			tt.Key(0, ui.KeyTab)
			want := left + tc.separator + tc.right
			if shown != tc.wantOption || st.Text != want {
				t.Errorf("option visible = %v, after Tab = %q; want %v and %q", shown, st.Text, tc.wantOption, want)
			}
			if tl := src.Timeline(room.ID); len(tl) != len(origTL) || tl[len(tl)-1].Body != original || tl[len(tl)-1].Edited {
				t.Fatal("Tab unexpectedly submitted")
			}
			if tc.paste && st.Text == before {
				// Applying an option from an earlier frame must recheck the same caret boundary.
				a.applySuggestion(st, kit.SuggestItem{Insert: ":" + tc.code + ":"}, ui.KeyTab)
				if st.Text != before {
					t.Errorf("stale option mutated the URL to %q", st.Text)
				}
			}
			if err := tt.Click(button); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			tl := src.Timeline(room.ID)
			last := tl[len(tl)-1]
			if last.Body != want || last.Edited != tc.edit {
				t.Errorf("%s stored %q (edited=%v); want %q (edited=%v)", button, last.Body, last.Edited, want, tc.edit)
			}
			if tc.edit && (len(tl) != len(origTL) || last.ID != origID || draft.Text != waiting) {
				t.Fatalf("edit changed the target, message count or waiting draft (draft = %q)", draft.Text)
			}
			if !tc.edit && (len(tl) != len(origTL)+1 || last.ID == origID) {
				t.Fatal("Send did not create exactly one new message")
			}
		})
	}
}
