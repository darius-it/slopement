package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmojiSuggestionTabAndEscapeKeepComposer(t *testing.T) {
	a, tt, room := emojiComposer(t, false)
	st := a.draft(room.ID)
	const code = ":grinning_face:"
	tt.Type(code)
	if !tt.HasText(code) {
		t.Fatal("emoji suggestions did not open")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText(code) || st.Text != code || !tt.Focused("Message "+room.Name) || a.room != room.ID {
		t.Fatalf("Escape did not dismiss only the suggestion: draft %q, room %q", st.Text, a.room)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyRight)
	settle(tt)
	if tt.HasText(code) {
		t.Fatal("caret movement reopened a dismissed suggestion")
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Type(":")
	if !tt.HasText(code) {
		t.Fatal("editing the shortcode did not reopen suggestions")
	}
	before := len(a.src.Timeline(room.ID))
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if st.Text != "😀 " || len(a.src.Timeline(room.ID)) != before || !tt.Focused("Message "+room.Name) {
		t.Fatalf("Tab did not accept in place: draft %q", st.Text)
	}
}

func TestEmojiPickerEscapeWhenComposerHasFocus(t *testing.T) {
	a, tt, room := emojiComposer(t, false)
	const code = ":grinning_face:"
	message := "Message " + room.Name
	tt.Type(code)
	if err := tt.Click("Emoji"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for range 12 {
		if tt.Focused(message) {
			break
		}
		tt.Key(ui.Shift, ui.KeyTab)
	}
	if !a.picker.Open || !tt.Focused(message) || !tt.HasText(code) {
		t.Fatalf("need the full picker open with the composer focused: open %v, focused %v, suggestions %v", a.picker.Open, tt.Focused(message), tt.HasText(code))
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.picker.Open || !tt.HasText(code) || a.draft(room.ID).Text != code {
		t.Fatalf("Escape should close only the full picker: open %v, suggestions %v, draft %q", a.picker.Open, tt.HasText(code), a.draft(room.ID).Text)
	}
}

func TestEmojiPickerEscapeWithSearchFocused(t *testing.T) {
	a, tt, room := emojiComposer(t, false)
	const search = "Find the perfect emoji"
	tt.Type("draft text")
	if err := tt.Click("Emoji"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Type("face")
	if !tt.Focused(search) || a.picker.Query != "face" {
		t.Fatal("full picker search did not take the keyboard")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.picker.Open || tt.Focused(search) || a.draft(room.ID).Text != "draft text" || a.room != room.ID {
		t.Fatalf("Escape left picker open=%v, draft %q, room %q", a.picker.Open, a.draft(room.ID).Text, a.room)
	}
}

func TestEmojiPickerEscapeOnlyClosesTopLayer(t *testing.T) {
	a, tt, room := emojiComposer(t, false)
	_, tl := longTimeline(a, 200)
	a.src = timeline{a.src, tl}
	a.listState(room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	settle(tt)
	const code = ":grinning_face:"
	const search = "Find the perfect emoji"
	st := a.draft(room.ID)
	tt.Type(code)
	if !tt.HasText(code) || a.listState(room.ID).AtEnd() {
		t.Fatal("need an active suggestion over a scrolled-up timeline")
	}
	if err := tt.Click("Emoji"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.picker.Open || !tt.Focused(search) {
		t.Fatal("full picker did not take focus")
	}
	tt.Type("face")
	if a.picker.Query != "face" {
		t.Fatalf("picker query = %q", a.picker.Query)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	settle(tt)
	if a.picker.Open || tt.Focused(search) || a.picker.Query != "face" {
		t.Fatalf("Escape did not close the full picker without clearing its query: open=%v, query=%q", a.picker.Open, a.picker.Query)
	}
	if st.Text != code || !tt.HasText(code) || a.room != room.ID || a.listState(room.ID).AtEnd() {
		t.Fatalf("Escape changed the underlying suggestion, draft or timeline: draft %q, room %q, at end %v", st.Text, a.room, a.listState(room.ID).AtEnd())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText(code) || st.Text != code || a.room != room.ID || a.listState(room.ID).AtEnd() {
		t.Fatalf("second Escape: popup %v, draft %q, room %q, at end %v", tt.HasText(code), st.Text, a.room, a.listState(room.ID).AtEnd())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !a.listState(room.ID).AtEnd() || st.Text != code {
		t.Fatal("third Escape should jump to latest without changing the draft")
	}
}

func TestAdjacentEmojiShortcodeCompletesOnlyItsRange(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, code, emoji, suffix string
		packs                             bool
		key                               ui.Key
	}{
		{name: "Unicode at end", prefix: "café", code: ":grinning_face:", emoji: "😀", key: ui.KeyEnter},
		{name: "punctuated text", prefix: "Wait...really", code: ":grinning_face:", emoji: "😀 ", key: ui.KeyTab},
		{name: "slash in prose", prefix: "yes/no", code: ":grinning_face:", emoji: "😀 ", key: ui.KeyTab},
		{name: "Unicode before punctuation", prefix: "café", code: ":grinning_face:", emoji: "😀", suffix: "! and  then", key: ui.KeyEnter},
		{name: "custom before text", prefix: "café", code: ":WAVE:", emoji: ":wave: ", suffix: "尾", packs: true, key: ui.KeyTab},
		{name: "leave existing separator alone", prefix: "café", code: ":grinning_face:", emoji: "😀", suffix: "  then", key: ui.KeyTab},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, room := emojiComposer(t, tc.packs)
			st := a.draft(room.ID)
			before := len(a.src.Timeline(room.ID))
			tt.Type(tc.prefix + tc.code + tc.suffix)
			for range tc.suffix {
				tt.Key(0, ui.KeyLeft)
			}
			if _, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !ok {
				t.Fatalf("no visible popup for %q at the caret", tc.code)
			}
			if tc.suffix == "! and  then" {
				snap(t, "adjacent-emoji-shortcode", tt)
			}
			tt.Key(0, tc.key)
			settle(tt)
			if want := tc.prefix + tc.emoji + tc.suffix; st.Text != want || len(a.src.Timeline(room.ID)) != before || !tt.Focused("Message "+room.Name) {
				t.Fatalf("acceptance left %q, want %q without sending or moving focus", st.Text, want)
			}
			tt.Type("+ ")
			tt.Key(0, ui.KeyEnter)
			settle(tt)
			if tl, want := a.src.Timeline(room.ID), tc.prefix+tc.emoji+"+ "+tc.suffix; len(tl) != before+1 || tl[len(tl)-1].Body != want {
				t.Fatalf("sent %q, want %q with typed space at the caret", tl[len(tl)-1].Body, want)
			}
		})
	}
}

func TestAdjacentSmileAliasShowsPopupForEnterAndTab(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		key        ui.Key
	}{
		{"enter", "text😄", ui.KeyEnter},
		{"tab", "text😄 ", ui.KeyTab},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, room := emojiComposer(t, false)
			before := len(a.src.Timeline(room.ID))
			tt.Type("text:smile")
			tt.Type(":")
			if _, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !ok || !tt.HasText(":smile:") {
				t.Fatal("text:smile: did not show an emoji suggestion")
			}
			snap(t, "adjacent-smile-alias-"+tc.name, tt)
			tt.Key(0, tc.key)
			if got := a.draft(room.ID).Text; got != tc.want || len(a.src.Timeline(room.ID)) != before {
				t.Fatalf("accepted draft = %q, want %q without sending", got, tc.want)
			}
		})
	}
}

func TestAdjacentEmojiShortcodeUsesCaretBeforeMention(t *testing.T) {
	a, tt, room := emojiComposer(t, false)
	st := a.draft(room.ID)
	before := len(a.src.Timeline(room.ID))
	const suffix = " @al"
	tt.Type("café:grinning_face:" + suffix)
	for range suffix {
		tt.Key(0, ui.KeyLeft)
	}
	tt.Key(0, ui.KeyTab)
	settle(tt)
	if want := "café😀" + suffix; st.Text != want || len(a.src.Timeline(room.ID)) != before || !tt.Focused("Message "+room.Name) {
		t.Fatalf("Tab at shortcode left draft %q, want %q without sending or moving focus", st.Text, want)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if tl, want := a.src.Timeline(room.ID), "café😀"+suffix; len(tl) != before+1 || tl[len(tl)-1].Body != want {
		t.Fatalf("second key did not send the untouched suffix: draft %q, last body %q", st.Text, tl[len(tl)-1].Body)
	}
}

func TestAdjacentEmojiShortcodePreservesLiteralText(t *testing.T) {
	for _, draft := range []string{
		"café:grinning_f:",
		"https://example.org/name:grinning_face:",
		"example.org/name:grinning_face:",
		"matrix:u/alex:grinning_face:",
		"www.example.org/name:grinning_face:",
		"www.example.org?emoji=:grinning_face:",
		"(www.example.org?emoji=:grinning_face:",
		"name@example.org:grinning_face:",
		"#design:grinning_face:",
		"12:30",
		"12:30:45",
	} {
		t.Run(draft, func(t *testing.T) {
			a, tt, room := emojiComposer(t, false)
			before := len(a.src.Timeline(room.ID))
			tt.Type(draft)
			tt.Key(0, ui.KeyEnter)
			settle(tt)
			if tl := a.src.Timeline(room.ID); len(tl) != before+1 || tl[len(tl)-1].Body != draft {
				t.Fatalf("Enter did not send %q literally; draft %q, last body %q", draft, a.draft(room.ID).Text, tl[len(tl)-1].Body)
			}
		})
	}
}
