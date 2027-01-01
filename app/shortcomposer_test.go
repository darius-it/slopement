package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

func TestShortComposerEditRemovePreservesWaitingPayloads(t *testing.T) {
	for _, exit := range []string{"save", "escape"} {
		t.Run(exit, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			defer kit.SetPhoneOS(kit.SetPhoneOS(true))
			a, actions, room := actApp(t)
			src := &shortEditUpload{actSource: actions}
			a.src = src
			a.pushed = true
			st := a.draft(room.ID)
			st.Text = "unsent draft"
			a.addFile(room.ID, model.File{Name: "same.pdf", Data: []byte("original file")})
			tt := ui.NewTesterWith(a.View, 390, 478, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			settle(tt)
			ev := actions.Timeline(room.ID)[0]
			ev.Body = strings.Repeat("Long edit content.\n", 6) + "tail"
			a.messageChoice(room.ID, ev, kit.MsgEdit)
			a.addFile(room.ID, model.File{Name: "same.pdf", Data: []byte("take this one out")})
			// Exercise the native picker boundary and queued file-read callback
			// on the same UI thread as the composer. The chosen path is local.
			path := filepath.Join(t.TempDir(), "keep.pdf")
			if err := os.WriteFile(path, []byte("new file to keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			pick := pickPhotosFn
			pickPhotosFn = func(context.Context) ([]string, error) { return []string{path}, nil }
			t.Cleanup(func() { pickPhotosFn = pick })
			updates := make(chan func(), 4)
			a.runUI = func(f func()) { updates <- f }
			tt.SetInsets(24, 0, 230, 0)
			if err := tt.Click("Attach or create"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)
			if err := tt.Click("Photos"); err != nil {
				t.Fatal(err)
			}
			for range 2 { // size check, then receipt of the read file
				select {
				case f := <-updates:
					f()
				case <-time.After(3 * time.Second):
					t.Fatal("the selected file did not reach the UI thread")
				}
			}
			settle(tt)
			if err := tt.Click("Remove same.pdf"); err != nil {
				t.Fatal(err)
			}
			if exit == "save" {
				if err := tt.Click("Send"); err != nil {
					t.Fatal(err)
				}
				if len(actions.edits) != 1 || actions.edits[0] != [3]string{room.ID, ev.ID, ev.Body} {
					t.Fatalf("wrong edit: %v", actions.edits)
				}
			} else {
				// Removal can take focus, so return to the field before Escape.
				if err := tt.Click("Message"); err != nil {
					t.Fatal(err)
				}
				tt.Key(0, ui.KeyEscape)
				if len(actions.edits) != 0 {
					t.Fatal("Escape sent an edit")
				}
			}
			if st.Editing != "" || st.Text != "unsent draft" || len(st.Files) != 2 || st.Files[0].Name != "same.pdf" || st.Files[1].Name != "keep.pdf" || len(src.uploads) != 0 {
				t.Fatalf("draft not restored: %q, files=%v, sent=%v", st.Text, st.Files, src.uploads)
			}
			if err := tt.Click("Send"); err != nil {
				t.Fatal(err)
			}
			if len(src.uploads) != 2 || string(src.uploads[0].Data) != "original file" || string(src.uploads[1].Data) != "new file to keep" {
				t.Fatalf("visible chips did not match uploaded payloads: %v", src.uploads)
			}
		})
	}
}

func TestShortComposerKeepsThumbnailDecodedDuringEdit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, src, room := actApp(t)
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	st := a.draft(room.ID)
	st.Text = "unsent draft"
	updates := make(chan func(), 1)
	a.runUI = func(f func()) { updates <- f }
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	a.addFile(room.ID, model.File{Name: "waiting.png", Data: data.Bytes()})
	tt := ui.NewTester(a.View, 390, 478)
	settle(tt)
	a.messageChoice(room.ID, src.tl[0], kit.MsgEdit)
	select {
	case f := <-updates:
		f()
	case <-time.After(3 * time.Second):
		t.Fatal("the thumbnail did not reach the UI thread")
	}
	tt.SetInsets(24, 0, 230, 0)
	if err := tt.Click("Cancel editing"); err != nil {
		t.Fatal(err)
	}
	if st.Editing != "" || st.Text != "unsent draft" || len(st.Files) != 1 || st.Files[0].Thumb == nil {
		t.Fatalf("restored attachment lost its thumbnail: editing=%q draft=%q files=%+v", st.Editing, st.Text, st.Files)
	}
}

func TestShortComposerRestoresEmojiReplyAndFileAfterEdit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, actions, room := actApp(t)
	src := &shortEditUpload{actSource: actions}
	a.src, a.pushed = src, true
	st := a.draft(room.ID)
	a.messageAct(room.ID, actions.tl[2], nil, kit.MessageAction{Reply: true})
	a.addFile(room.ID, model.File{Name: "report.pdf", Data: []byte("reply file")})
	tt := ui.NewTester(a.View, 390, 478)
	settle(tt)
	tt.Type("text:smile:")
	if _, shown := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !shown {
		t.Fatal("the shortcode was not offered in the reply draft")
	}
	a.messageChoice(room.ID, actions.tl[0], kit.MsgEdit)
	settle(tt)
	tt.Type(" :smile:")
	if _, shown := tt.AccessByRole(ui.RoleListBox, "Suggestions"); !shown {
		t.Fatal("no shortcode suggestions in the edit")
	}
	tt.SetInsets(24, 0, 230, 0)
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if st.Text != actions.tl[0].Body+" 😄" || len(actions.edits) != 0 || len(src.uploads) != 0 {
		t.Fatal("first Enter did not complete only the edit's emoji")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if len(actions.edits) != 1 || actions.edits[0] != [3]string{room.ID, actions.tl[0].ID, actions.tl[0].Body + " 😄"} || len(src.uploads) != 0 {
		t.Fatalf("next Enter did not save only the completed edit: edits=%v uploads=%v", actions.edits, src.uploads)
	}
	if st.Text != "text:smile:" || st.Reply == nil || len(st.Files) != 1 || a.replyTo[room.ID] != actions.tl[2].ID {
		t.Fatal("the original draft, reply or file was not restored after the edit")
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if st.Text != "text😄" || len(src.uploads) != 0 {
		t.Fatalf("the first Enter should complete only the shortcode, got %q and %d uploads", st.Text, len(src.uploads))
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if len(src.uploads) != 1 || string(src.uploads[0].Data) != "reply file" || src.replies[0] != "" || len(src.texts) != 1 || src.texts[0] != "text😄" || src.textReplies[0] != actions.tl[2].ID || st.Reply != nil || st.Text != "" {
		t.Fatal("the next Enter did not send the completed text with the original reply, and the restored file after it")
	}
}

type shortEditUpload struct {
	*actSource
	uploads []model.File
	replies []string
	texts   []string

	textReplies []string
}

func (s *shortEditUpload) SendFile(_ string, f model.File, reply string) {
	s.uploads = append(s.uploads, f)
	s.replies = append(s.replies, reply)
}

func (s *shortEditUpload) Send(_, text, reply string) {
	s.texts, s.textReplies = append(s.texts, text), append(s.textReplies, reply)
}

func shortComposerImage(t *testing.T, a *App, room string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := range 20 {
		for x := range 20 {
			img.SetRGBA(x, y, color.RGBA{R: 192, G: 56, B: 26, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	thumb, err := ui.DecodeBitmapScaled(data.Bytes(), 160)
	if err != nil {
		t.Fatal(err)
	}
	a.addFile(room, model.File{Name: "one.png", Data: data.Bytes()})
	st := a.draft(room)
	st.Files[len(st.Files)-1].Thumb = thumb
}

// SetInsets may settle several frames. Observe the committed geometry in the
// first paint and save its pixels at the next build, before they are replaced.
type shortComposerFrame struct {
	tt    *ui.Tester
	armed bool
	after bool
	boxes map[string]ui.Rect
	img   *image.RGBA
}

func (f *shortComposerFrame) view(a *App, labels ...string) func(*ui.Context) {
	return func(c *ui.Context) {
		if f.after {
			f.capture()
		}
		a.View(c)
		if f.armed {
			c.Root().Draw(func(_ *ui.Painter, _ ui.Rect) {
				if !f.armed {
					return
				}
				f.boxes = make(map[string]ui.Rect, len(labels))
				for _, label := range labels {
					f.boxes[label], _ = f.tt.Find(label)
				}
				f.armed, f.after = false, true
			})
		}
	}
}

func (f *shortComposerFrame) capture() {
	f.img = f.tt.Image()
	f.after = false
}

func (f *shortComposerFrame) firstPaint(t *testing.T, frame func()) {
	t.Helper()
	f.armed, f.img = true, nil
	frame()
	if f.armed {
		t.Fatal("first paint was not observed")
	}
	if f.after {
		f.capture()
	}
}

func (f *shortComposerFrame) shrink(t *testing.T, top, bottom int) {
	t.Helper()
	f.firstPaint(t, func() { f.tt.SetInsets(float32(top), 0, float32(bottom), 0) })
}

func requireShortTarget(t *testing.T, label string, r ui.Rect, minSize, top, bottom float32) {
	t.Helper()
	if r.W+0.01 < minSize || r.H+0.01 < minSize || r.Y < top || r.Y+r.H > bottom+0.01 {
		t.Errorf("%s is clipped: %v (want at least %.0fx%.0f inside %.0f–%.0f)", label, r, minSize, minSize, top, bottom)
	}
}

func TestShortComposerMixedFilesAtKeyboardThreshold(t *testing.T) {
	for _, shape := range []struct{ width, height int }{{390, 478}, {914, 411}} {
		width, height := shape.width, shape.height
		for _, keyboardTop := range []int{248, 272, 332, 333, 360} {
			t.Run(fmt.Sprintf("%dx%d", width, keyboardTop), func(t *testing.T) {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				defer kit.SetPhoneOS(kit.SetPhoneOS(true))
				a, src, room := actApp(t)
				a.pushed = true
				st := a.draft(room.ID)
				st.Text = strings.Repeat("A line of draft.\n", 7) + "Visible tail"
				st.Focus()
				const safeTop = 24
				pin := keyboardTop == 248 || keyboardTop == 272
				if pin {
					src.Pin(room.ID, src.tl[0].ID, true)
				}
				reader, _ := a.person(room.Partner)
				receipt := "Read by " + reader.Name
				var first shortComposerFrame
				first.tt = ui.NewTesterWith(first.view(a, "Send", "Cancel reply", "Remove one.png", "the answer to that", receipt), width, height, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
				settle(first.tt)
				a.messageAct(room.ID, src.tl[2], nil, kit.MessageAction{Reply: true})
				shortComposerImage(t, a, room.ID)
				const longName = "long-report-name-"
				for i := range 3 {
					a.addFile(room.ID, model.File{Name: fmt.Sprintf("%d-%s.pdf", i, strings.Repeat(longName, 8)), Data: []byte{byte(i)}})
				}
				first.shrink(t, safeTop, height-keyboardTop)
				for _, label := range []string{"Send", "Cancel reply", "Remove one.png"} {
					requireShortTarget(t, label, first.boxes[label], kit.TouchTarget, safeTop, float32(keyboardTop))
				}
				if r := first.boxes["the answer to that"]; r.H < kit.SizeBody {
					t.Errorf("latest message text is clipped: %v", r)
				}
				if width == 390 && keyboardTop == 248 {
					r := first.boxes[receipt]
					// The 18-DIP stack enters at 80% scale.
					if r.W < 14 || r.H < 14 || r.Y < safeTop || r.Y+r.H > float32(keyboardTop) {
						t.Errorf("the latest message's reader is clipped: %v", r)
					}
				}
				if pin {
					if keyboardTop == 248 {
						saveShortComposerFrame(t, fmt.Sprintf("short-composer-pinned-mixed-first-%d", width), first.img)
					}
					pinLabel := "Go to pinned message: message number 0"
					if r, _ := first.tt.Find(pinLabel); r.H > 0 {
						t.Error("the pin banner remained in the short safe area")
					}
					first.tt.SetInsets(safeTop, 0, 0, 0)
					if r, _ := first.tt.Find(pinLabel); r.H == 0 {
						t.Error("the pin banner did not return with the available height")
					}
				}
			})
		}
	}
}

func TestShortComposerFirstPaintWhileReplying(t *testing.T) {
	for _, width := range []int{390, 914} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			defer kit.SetPhoneOS(kit.SetPhoneOS(true))
			a, src, room := actApp(t)
			a.pushed = true
			st := a.draft(room.ID)
			draft := strings.Repeat("A line of draft.\n", 7) + "ACTIVE tail"
			st.Text = draft
			field := "Message"
			if width == 914 {
				field = "Message " + room.Name
			}
			var first shortComposerFrame
			first.tt = ui.NewTesterWith(first.view(a, "Cancel reply", "Send", field), width, 478, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			settle(first.tt)
			a.messageAct(room.ID, src.tl[2], nil, kit.MessageAction{Reply: true})
			shortComposerImage(t, a, room.ID)
			settle(first.tt)
			beforeCaret, ok := first.tt.TextCaret()
			if !ok {
				t.Fatal("the reply did not focus the editor")
			}
			first.shrink(t, 24, 230)
			input, _ := first.tt.Find(field)
			caret, _ := first.tt.TextCaret()
			if caret.X != beforeCaret.X || caret.H != beforeCaret.H || caret.Y < input.Y || caret.Y+caret.H > input.Y+input.H+0.01 {
				t.Errorf("resize lost the active caret before further input: %v became %v, field %v", beforeCaret, caret, input)
			}
			first.tt.Advance(250 * time.Millisecond)
			still := first.tt.Image()
			for _, label := range []string{"Cancel reply", "Send"} {
				b := first.boxes[label]
				box := image.Rect(int(b.X), int(b.Y), int(b.X+b.W), int(b.Y+b.H))
				if !sameShortPixels(first.img, still, box) {
					t.Errorf("%s painted differently on the first frame", label)
				}
			}
			saveShortComposerFrame(t, fmt.Sprintf("short-composer-keyboard-first-%d", width), first.img)
			snap(t, fmt.Sprintf("short-composer-keyboard-settled-%d", width), first.tt)
			first.tt.Type("!")
			if st.Text != draft+"!" || st.Reply == nil {
				t.Fatal("typing after shrink lost the draft, caret position, or reply")
			}
		})
	}
}

func saveShortComposerFrame(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := os.Getenv("SNAP_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Error(err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
}

func sameShortPixels(a, b *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return !r.Empty()
}

func TestShortComposerCanCancelAnEditOnArrival(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	a, src, room := actApp(t)
	a.pushed = true
	st := a.draft(room.ID)
	st.Text = "waiting to send"
	var first shortComposerFrame
	first.tt = ui.NewTesterWith(first.view(a, "Cancel editing"), 390, 478, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
	settle(first.tt)
	a.messageChoice(room.ID, src.tl[0], kit.MsgEdit)
	first.shrink(t, 24, 230)
	requireShortTarget(t, "Cancel editing", first.boxes["Cancel editing"], kit.TouchTarget, 24, 248)
	saveShortComposerFrame(t, "short-composer-edit-first-390", first.img)
	if err := first.tt.Click("Cancel editing"); err != nil {
		t.Fatal(err)
	}
	if st.Text != "waiting to send" || st.Editing != "" || len(src.edits) != 0 {
		t.Fatal("cancel did not restore the draft without saving the edit")
	}
}

func TestShortComposerTouchTargetsAtInterfaceSizes(t *testing.T) {
	for i, size := range uiSizes {
		t.Run(size.Name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			defer kit.SetPhoneOS(kit.SetPhoneOS(true))
			a, src, room := actApp(t)
			a.prefs.uiSize = i
			a.draft(room.ID).Text = "a draft"
			a.messageAct(room.ID, src.tl[2], nil, kit.MessageAction{Reply: true})
			shortComposerImage(t, a, room.ID)
			a.addFile(room.ID, model.File{Name: "file.txt", Data: []byte("a file")})
			labels := []string{"Send", "Cancel reply", "Remove one.png", "Remove file.txt"}
			var first shortComposerFrame
			first.tt = ui.NewTesterWith(first.view(a, labels...), 390, 478, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			settle(first.tt)
			first.shrink(t, 24, 230)
			for _, label := range labels {
				requireShortTarget(t, label, first.boxes[label], kit.TouchTarget, 24, 248)
			}
		})
	}
}

func TestShortComposerOverflowRemovesTheReachedDuplicate(t *testing.T) {
	for _, method := range []string{"drag", "keyboard"} {
		t.Run(method, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			defer kit.SetPhoneOS(kit.SetPhoneOS(true))
			a, src, room := actApp(t)
			st := a.draft(room.ID)
			st.Text = "draft that stays put"
			a.messageAct(room.ID, src.tl[2], nil, kit.MessageAction{Reply: true})
			shortComposerImage(t, a, room.ID)
			name := strings.Repeat("long-report-", 12) + ".pdf"
			a.addFile(room.ID, model.File{Name: name, Data: []byte("first copy")})
			a.addFile(room.ID, model.File{Name: name, Data: []byte("last copy")})
			tt := ui.NewTesterWith(a.View, 390, 478, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
			tt.SetInsets(24, 0, 230, 0)
			settle(tt)
			if method == "drag" {
				first, _ := tt.Find("Remove one.png")
				y := first.Y + first.H/2
				tt.FingerDown(366, y)
				for _, x := range []float32{310, 210, 110, 60} {
					tt.FingerMove(x, y)
				}
				tt.FingerUp(60, y)
				var last ui.Rect
				for _, el := range tt.AccessAll() {
					if el.Role == ui.RoleButton && el.Name == "Remove "+name && !el.Offscreen {
						last = el.Bounds
					}
				}
				requireShortTarget(t, "trailing Remove", last, kit.TouchTarget, 24, 248)
				x, y := last.X+last.W/2, last.Y+last.H/2
				tt.FingerDown(x, y)
				tt.FingerUp(x, y)
			} else {
				found := false
				for i := 0; i < 8 && !found; i++ {
					tt.Key(ui.Shift, ui.KeyTab)
					for _, el := range tt.AccessAll() {
						if el.Focused && el.Name == "Remove "+name && !el.Offscreen {
							requireShortTarget(t, "focused Remove", el.Bounds, kit.TouchTarget, 24, 248)
							found = true
						}
					}
				}
				if !found {
					t.Fatal("reverse Tab did not reach the last removal button")
				}
				tt.Key(0, ui.KeyEnter)
			}
			fs := a.files[room.ID]
			if len(fs) != 2 || fs[0].Name != "one.png" || string(fs[1].Data) != "first copy" || st.Text != "draft that stays put" || st.Reply == nil {
				t.Fatal("removing the trailing duplicate changed the wrong payload, draft, or reply")
			}
		})
	}
}

func TestShortComposerFitsWhenFilesArriveAboveKeyboard(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		keyboardTop   int
	}{
		{"portrait", 390, 478, 248},
		{"landscape", 914, 411, 248},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkShortComposer(t, tc.width, tc.height, tc.keyboardTop, tc.name)
		})
	}
}

func checkShortComposer(t *testing.T, width, height, keyboardTop int, name string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer kit.SetPhoneOS(kit.SetPhoneOS(true))
	a := testApp()
	r, events := longTimeline(a, 8)
	src := &uploadSource{Source: timeline{a.src, events}}
	a.src = src
	a.open(r.ID)
	a.pushed = true
	a.draft(r.ID).Text = strings.Repeat("A line of the draft.\n", 8)
	report := strings.Repeat("some-long-name-", 10) + ".pdf"
	remove := "Remove " + report
	var first shortComposerFrame
	tt := ui.NewTesterWith(first.view(a, "Send", "Cancel reply", remove), width, height, ui.TesterOptions{Preferences: ui.Preferences{Pointer: ui.PointerCoarse}})
	first.tt = tt
	settle(tt)
	tt.SetInsets(24, 0, float32(height-keyboardTop), 0)
	a.messageAct(r.ID, events[2], nil, kit.MessageAction{Reply: true})
	a.addFile(r.ID, model.File{Name: report, Data: []byte("report")})
	a.addFile(r.ID, model.File{Name: "another-wide-file-name.txt", Data: []byte("attachment")})
	a.addFile(r.ID, model.File{Name: "notes-from-the-meeting.txt", Data: []byte("notes")})
	first.firstPaint(t, tt.Frame)
	for _, label := range []string{"Send", "Cancel reply", remove} {
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		count := 0
		for _, e := range tt.AccessAll() {
			if e.Role == ui.RoleButton && e.Name == label {
				count++
			}
		}
		if !ok || count != 1 {
			t.Errorf("%s should have one button: %+v", label, b.Bounds)
		}
		bounds := first.boxes[label]
		requireShortTarget(t, label, bounds, kit.TouchTarget, 24, float32(keyboardTop))
		if bounds.X < 0 || bounds.X+bounds.W > float32(width) {
			t.Errorf("%s is clipped horizontally: %v", label, bounds)
		}
	}
	// A former transition can still paint an inert second Send beneath the
	// keyboard. The accessibility tree deliberately omits that stale copy.
	send, _ := tt.AccessByRole(ui.RoleButton, "Send")
	bg := kit.Light.Accent
	accent := color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: bg.A}
	img := first.img
	for y := keyboardTop; y < img.Bounds().Max.Y; y++ {
		if img.RGBAAt(int(send.Bounds.X+send.Bounds.W/2), y) == accent {
			t.Fatal("an old Send button is still painted below the keyboard")
		}
	}
	saveShortComposerFrame(t, "short-composer-first-"+name, img)
	if err := tt.Click(remove); err != nil {
		t.Fatal(err)
	}
	if len(a.files[r.ID]) != 2 || a.files[r.ID][0].Name != "another-wide-file-name.txt" {
		t.Fatal("the first removal did not remove exactly its attachment")
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if len(src.texts) != 1 || len(src.files) != 2 || src.textReplies[0] != events[2].ID {
		t.Fatal("Send did not preserve the draft, remaining files and reply relation")
	}
}
