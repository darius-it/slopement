package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"slopement/model"
	"slopement/model/mock"
)

const editEmojiRoom = "!dm-alex"

func mockMessageEditApp(t *testing.T, original string) (*App, *mock.Source) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := testApp()
	a.prefs.linkPreviews, a.prefs.gifPreviews = false, false
	src := a.src.(*mock.Source)
	a.open(editEmojiRoom)
	a.pushed = true
	src.Send(editEmojiRoom, original, "")
	return a, src
}

func chooseMessageEdit(t *testing.T, tt *ui.Tester, body string, compact bool) {
	t.Helper()
	msg, ok := tt.Find(body)
	if !ok {
		t.Fatalf("message %q is not visible", body)
	}
	if compact {
		tt.RightClickAt(12, msg.Y+msg.H/2) // the bubble row, outside the selectable message text
		settle(tt)
		if err := tt.Click("Edit"); err != nil {
			t.Fatal(err)
		}
	} else {
		tt.RightClickAt(msg.X+msg.W/2, msg.Y+msg.H/2)
		if err := tt.ChooseMenuItem("Edit"); err != nil {
			t.Fatal(err)
		}
	}
	settle(tt)
}

func TestMessageEditEmojiEnter(t *testing.T) {
	for _, tc := range []struct {
		name, field   string
		width, height int
		compact       bool
	}{
		{"inline", "Edit message", 1200, 800, false},
		{"compact", "Message", 390, 700, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const room, original = editEmojiRoom, "editable sample"
			a, src := mockMessageEditApp(t, original)
			before := len(src.Timeline(room))
			id := src.Timeline(room)[before-1].ID
			tt := ui.NewTester(a.View, tc.width, tc.height)
			settle(tt)
			chooseMessageEdit(t, tt, original, tc.compact)
			wantKeyboardFocus(t, tt, tc.field)

			tt.Type(" :smil")
			if _, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !ok {
				t.Fatal("no emoji autocomplete list in the focused message editor for :smil")
			}
			tt.Type("e:")
			if _, ok := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !ok || !tt.HasText(":smile:") {
				t.Fatal("no exact emoji suggestion for :smile:")
			}
			snap(t, "edit-emoji-"+tc.name, tt)

			st := a.draft(room)
			if !tc.compact {
				st = &a.edit.st
			}
			tt.Key(0, ui.KeyEnter)
			const want = original + " 😄"
			if st.Editing != id || st.Text != want || len(src.Timeline(room)) != before || src.Timeline(room)[before-1].Body != original {
				t.Fatalf("first Enter left edit %q with %q, timeline last: %+v", st.Editing, st.Text, src.Timeline(room)[before-1])
			}
			wantKeyboardFocus(t, tt, tc.field)
			tt.Key(0, ui.KeyEnter)
			settle(tt)
			if tl := src.Timeline(room); len(tl) != before || tl[before-1].ID != id || tl[before-1].Body != want || !tl[before-1].Edited {
				t.Fatalf("second Enter did not replace the original without sending: last=%+v, count=%d, want=%q", tl[len(tl)-1], len(tl), want)
			}
		})
	}
}

func TestMessageEditOwnsSuggestionsWhileRoomDraftWaits(t *testing.T) {
	const original = "edit this"
	a, src := mockMessageEditApp(t, original)
	draft := a.draft(editEmojiRoom)
	draft.Text = "draft :heart:"
	replyTo := src.Timeline(editEmojiRoom)[0].ID
	draft.Reply, a.replyTo[editEmojiRoom] = a.quote(editEmojiRoom, replyTo), replyTo
	a.addFile(editEmojiRoom, model.File{Name: "waiting.pdf", Data: []byte("original attachment")})
	before := len(src.Timeline(editEmojiRoom))
	tt := ui.NewTester(a.View, 1200, 800)
	settle(tt)
	chooseMessageEdit(t, tt, original, false)
	tt.Type(":smile:") // closed alias adjacent to the original body
	if !tt.HasText(":smile:") || tt.HasText(":heart:") {
		t.Fatal("the inline editor must own the only visible suggestion list")
	}
	if err := tt.Click(":smile:"); err != nil {
		t.Fatal(err)
	}
	if st := &a.edit.st; st.Text != original+"😄" || len(src.Timeline(editEmojiRoom)) != before || !tt.Focused("Edit message") {
		t.Fatalf("pointer did not complete only the emoji: %q", st.Text)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if tl := src.Timeline(editEmojiRoom); len(tl) != before || tl[before-1].Body != original+"😄" {
		t.Fatal("Save added a message or did not apply the chosen emoji")
	}
	if draft.Text != "draft :heart:" || draft.Reply == nil || a.replyTo[editEmojiRoom] != replyTo ||
		len(draft.Files) != 1 || string(a.files[editEmojiRoom][0].File.Data) != "original attachment" {
		t.Fatal("editing changed the waiting draft, reply or attachment")
	}
}

func TestMessageEditEmojiEscapeKeepsScrolledTimeline(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	_, tl := longTimeline(a, 140)
	src.tl = tl
	const original = "message number 0"
	a.draft(room.ID).Text = "keep the unsent draft"
	tt := ui.NewTester(a.View, 1200, 800)
	a.listState(room.ID).ScrollTo(0, ui.Start)
	settle(tt)
	chooseMessageEdit(t, tt, original, false)
	tt.Type(" :smile:")
	if !tt.HasText(":smile:") || a.listState(room.ID).AtEnd() {
		t.Fatal("need a visible emoji suggestion over a scrolled-up timeline")
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText(":smile:") || a.edit == nil || a.edit.st.Text != original+" :smile:" || a.listState(room.ID).AtEnd() {
		t.Fatal("first Escape did not dismiss only the suggestion")
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyRight)
	if tt.HasText(":smile:") {
		t.Fatal("moving the caret reopened the dismissed suggestion")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.edit != nil || len(src.edits) != 0 || a.draft(room.ID).Text != "keep the unsent draft" || a.listState(room.ID).AtEnd() {
		t.Fatal("second Escape failed to cancel only the edit")
	}
}

func TestMessageEditEmojiTabReplacesOnlyShortcode(t *testing.T) {
	for _, suffix := range []string{"", "  @alex", "尾"} {
		t.Run(suffix, func(t *testing.T) {
			const original = "café"
			a, src := mockMessageEditApp(t, original)
			before := len(src.Timeline(editEmojiRoom))
			tt := ui.NewTester(a.View, 1200, 800)
			settle(tt)
			chooseMessageEdit(t, tt, original, false)
			tt.Type(":smile:" + suffix)
			for range suffix {
				tt.Key(0, ui.KeyLeft)
			}
			if !tt.HasText(":smile:") {
				t.Fatal("no exact suggestion at the caret")
			}
			tt.Key(0, ui.KeyTab)
			want := original + "😄"
			if !strings.HasPrefix(suffix, " ") {
				want += " "
			}
			want += suffix
			if a.edit == nil || a.edit.st.Text != want || !tt.Focused("Edit message") || src.Timeline(editEmojiRoom)[before-1].Body != original {
				t.Fatalf("Tab did not insert %q without saving", want)
			}
			tt.Key(0, ui.KeyEnter)
			if tl := src.Timeline(editEmojiRoom); len(tl) != before || tl[before-1].Body != want {
				t.Fatalf("Enter did not save exactly %q", want)
			}
		})
	}
}

func TestCompactMessageEditAcceptsEmojiByTouch(t *testing.T) {
	const original = "edit on touch"
	a, src := mockMessageEditApp(t, original)
	before := len(src.Timeline(editEmojiRoom))
	tt := ui.NewTesterWith(a.View, 390, 478, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
	settle(tt)
	chooseMessageEdit(t, tt, original, true)
	tt.SetInsets(24, 0, 190, 0) // imitate a compact viewport after the keyboard appears
	tt.Type(" :grinning_face")
	const option = ":grinning_face:"
	r, shown := tt.Find(option)
	if !shown || r.W == 0 || r.H == 0 {
		snap(t, "edit-emoji-compact-touch-red", tt)
		t.Fatalf("no visible suggestion in the short touch viewport; bounds=%+v draft=%q suggestions=%d texts=%q", r, a.draft(editEmojiRoom).Text, len(a.draft(editEmojiRoom).Suggest), tt.Texts())
	}
	snap(t, "edit-emoji-compact-touch-short", tt)
	tt.FingerDown(r.X+r.W/2, r.Y+r.H/2)
	tt.FingerUp(r.X+r.W/2, r.Y+r.H/2)
	if st := a.draft(editEmojiRoom); st.Text != original+" 😀" || st.Editing == "" || !tt.Focused("Message") {
		t.Fatalf("touch did not complete in the editor: %q", st.Text)
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if tl := src.Timeline(editEmojiRoom); len(tl) != before || tl[before-1].Body != original+" 😀" {
		t.Fatal("the compact submit control did not save just the edit")
	}
}

type packEditSource struct {
	*mock.Source
	model.Packs
}

type overlappingEditPacks struct {
	*mock.Source
	loaded []string
}

func (s *overlappingEditPacks) AddToPack(model.PackEmoji, func(string)) {}

func (s *overlappingEditPacks) EmojiPacks(room string) []model.EmojiPack {
	return []model.EmojiPack{
		{ID: "user", Name: "User pack", Mine: true, Emoji: []model.PackEmoji{
			{Shortcode: "wave", URL: "mxc://example.invalid/user-wave", Emoticon: true},
		}},
		{ID: "room", Name: "Room pack", Room: room, Emoji: []model.PackEmoji{
			{Shortcode: "Wave", URL: "mxc://example.invalid/uppercase-wave", Emoticon: true},
			{Shortcode: "wave", URL: "mxc://example.invalid/room-wave", Emoticon: true},
		}},
	}
}

func (s *overlappingEditPacks) LoadMedia(m model.Media, _ func([]byte, error)) {
	if m.Name == "wave" || m.Name == "Wave" {
		s.loaded = append(s.loaded, m.URL)
	}
}

func TestMessageEditWithOverlappingEmojiPacks(t *testing.T) {
	for _, tc := range []struct{ query, insert, uri string }{
		{":wa", ":wave:", "mxc://example.invalid/user-wave"},
		{":wave:", ":wave:", "mxc://example.invalid/user-wave"},
		{":Wave:", ":Wave:", "mxc://example.invalid/uppercase-wave"},
		{":WAVE:", ":wave:", "mxc://example.invalid/user-wave"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			const original = "edit with two packs"
			a, src := mockMessageEditApp(t, original)
			before := len(src.Timeline(editEmojiRoom))
			withPacks := &overlappingEditPacks{Source: src}
			a.src, a.runUI = withPacks, func(func()) {} // record the requested picture without loading remote media
			tt := ui.NewTester(a.View, 1200, 700)
			settle(tt)
			chooseMessageEdit(t, tt, original, false)
			tt.Type(" " + tc.query)
			if len(a.rowPanics) != 0 {
				t.Fatalf("overlapping packs broke the inline editor: %v", a.rowPanics)
			}
			code := strings.Trim(tc.insert, ":")
			if !slices.Contains(withPacks.loaded, tc.uri) || slices.Contains(withPacks.loaded, "mxc://example.invalid/room-wave") {
				t.Fatalf("wrong pack picture offered for %s: requested %v, want %s and no shadowed image", tc.query, withPacks.loaded, tc.uri)
			}
			n, ok := tt.AccessByRole(ui.RoleOption, code)
			if !ok || n.Offscreen {
				t.Fatalf("no visible option for %s", tc.insert)
			}
			r := n.Bounds
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			if a.edit == nil || a.edit.st.Text != original+" "+tc.insert || src.Timeline(editEmojiRoom)[before-1].Edited {
				t.Fatalf("the option must write %q without saving", tc.insert)
			}
			tt.Key(0, ui.KeyEnter)
			if tl := src.Timeline(editEmojiRoom); len(tl) != before || tl[before-1].Body != original+" "+tc.insert || !tl[before-1].Edited {
				t.Fatalf("save did not replace the message with the selected shortcode %s", tc.insert)
			}
		})
	}
}

func TestCompactEditDoesNotReuseDraftSuggestionDismissal(t *testing.T) {
	const original = "a custom :wave:"
	a, src := mockMessageEditApp(t, original)
	a.src = packEditSource{src, &packSource{}}
	before := len(src.Timeline(editEmojiRoom))
	tt := ui.NewTester(a.View, 390, 700)
	settle(tt)
	tt.Type(original)
	if !tt.HasText("Cats") {
		t.Fatal("room pack was not offered before editing")
	}
	tt.Key(0, ui.KeyEscape)
	chooseMessageEdit(t, tt, original, true)
	if !tt.HasText("Cats") {
		t.Fatal("dismissing autocomplete in the draft incorrectly hid the same code in an edit")
	}

	tt.Key(0, ui.KeyEscape)
	if tt.HasText("Cats") || a.draft(editEmojiRoom).Editing == "" {
		t.Fatal("first Escape did not dismiss only the edit popup")
	}
	tt.Key(0, ui.KeyEscape)
	if st := a.draft(editEmojiRoom); st.Editing != "" || st.Text != original || tt.HasText("Cats") {
		t.Fatal("cancel did not restore the draft and its own dismissed popup")
	}

	chooseMessageEdit(t, tt, original, true)
	if !tt.HasText("Cats") {
		t.Fatal("new edit inherited an earlier dismissal")
	}
	tt.Key(0, ui.KeyEnter)
	if st := a.draft(editEmojiRoom); st.Text != original || st.Editing == "" || tt.HasText("Cats") || src.Timeline(editEmojiRoom)[before-1].Edited {
		t.Fatal("choosing the exact custom shortcode did not complete it once without saving")
	}
	tt.Key(0, ui.KeyEnter)
	if tl := src.Timeline(editEmojiRoom); len(tl) != before || tl[before-1].Body != original || !tl[before-1].Edited || tt.HasText("Cats") {
		t.Fatal("the next Enter did not save the shortcode and restore the dismissed draft")
	}
}

func TestThreadReplyEditUsesEmojiSuggestions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, ts, room := thrApp(t)
	src := &threadEditSource{actSource{timeline: ts.timeline}}
	a.src = src
	tt := ui.NewTester(a.View, 1600, 800)
	settle(tt)
	if err := tt.Click("Open the thread: 2 replies"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Reply in thread"); err != nil {
		t.Fatal(err)
	}
	tt.Type("unsent thread reply :smile:")
	if tt.HasText(":smile:") {
		t.Fatal("the separate thread reply input gained emoji suggestions")
	}
	ev := ts.tl[len(ts.tl)-1]
	chooseMessageEdit(t, tt, ev.Body, false)
	tt.Type(":smile:")
	if !tt.HasText(":smile:") {
		t.Fatal("the thread's mounted message editor has no suggestions")
	}
	tt.Key(0, ui.KeyEnter)
	if len(src.edits) != 0 || a.edit == nil || a.edit.st.Text != ev.Body+"😄" {
		t.Fatal("first Enter did not only complete the emoji in the reply edit")
	}
	tt.Key(0, ui.KeyEnter)
	if len(src.edits) != 1 || src.edits[0] != [3]string{room.ID, ev.ID, ev.Body + "😄"} || a.thread.draft().String() != "unsent thread reply :smile:" {
		t.Fatalf("reply edit or unsent thread reply changed unexpectedly: %v, %q", src.edits, a.thread.Draft)
	}
}
