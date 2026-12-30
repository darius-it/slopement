package kit

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	rich "github.com/egoist/mygo/ui/richtext"
)

// The composer's text field is mygo's rich text editor kept to plain text:
// no Markdown shortcuts, no formatting keys, plain paste — what is typed is
// what is sent. What the editor gives that a text area cannot is a mark on a
// run of the text, which is how a mention chosen from the suggestions shows
// in the field: its name in a colored frame, a mention that is valid (it has
// a person behind it), sent as a link to them.
//
// ComposerState.Text stays the text, as before (drafts, tests and the rest
// of the app read and write it); the editor's document follows it, and the
// state follows the document.

// ClipboardText reads plain text from the system clipboard; the app sets it
// when it has a window. Without it (tests) the paste shortcut is left to the
// app's own handling of pictures and files.
var ClipboardText func() string

// ensureDoc makes the editor's document, and brings it in step with Text if
// the text was changed from outside (a draft restored, the field cleared by
// a send, a message taken to be edited): the document is then that text, its
// marks gone, the caret at its end.
func (st *ComposerState) ensureDoc() {
	if st.doc == nil {
		st.doc = rich.NewDocument(rich.NewText(st.Text))
		st.synced = st.Text
		n := utf8.RuneCountInString(st.Text)
		st.doc.SetSelection(n, n)
		return
	}
	if st.Text != st.synced {
		st.suggestOff = ""
		st.setDocument(rich.NewText(st.Text))
	}
}

func (st *ComposerState) setDocument(text rich.Text) {
	st.doc.SetText(text) // clears undo and puts the caret at the end
	st.synced, st.composing = st.Text, false
}

// pullDoc takes the document's text back into Text, after the editor or an
// edit of ours changed it.
func (st *ComposerState) pullDoc() {
	if st.doc == nil {
		return
	}
	if s := st.doc.Text().String(); s != st.synced {
		st.Text, st.synced = s, s
		st.suggestOff = ""
	}
}

// Complete replaces the trailing word with a suggestion.
func (st *ComposerState) Complete(startRune int, it SuggestItem) {
	st.CompleteRange(startRune, utf8.RuneCountInString(st.Text), it)
}

// CompleteRange replaces the text between startRune and endRune with a
// suggestion and puts the caret after it. A mention is marked to draw its
// frame and make it a link when sent; it gets a plain space after the frame.
// For other suggestions, the caller supplies any separator in Insert.
func (st *ComposerState) CompleteRange(startRune, endRune int, it SuggestItem) {
	st.ensureDoc()
	n := st.doc.Text().Len()
	startRune = max(0, min(startRune, n))
	endRune = max(startRune, min(endRune, n))
	mark := rich.Attributes{}
	if it.ID != "" {
		mark.Tag = it.ID
	}
	end := startRune + utf8.RuneCountInString(it.Insert)
	st.doc.Edit(func(e *rich.Edit) {
		e.ReplaceString(startRune, endRune, it.Insert, mark)
		if it.ID != "" {
			e.ReplaceString(end, end, " ", rich.Attributes{}) // plain: typing continues after the frame
			end++
		}
		e.Select(end, end)
	})
	st.pullDoc()
	// A custom emoji is inserted as a shortcode, so it would otherwise
	// immediately offer itself again and take the next Enter too.
	st.suggestOff = st.Text
	st.wantFocus = true
}

// TextBeforeCaret reports the draft up to an unselected caret. With a
// selection, completion would replace something the user didn't ask to.
func (st *ComposerState) TextBeforeCaret() (string, bool) {
	if st.doc == nil || st.Text != st.synced {
		return st.Text, true // a new or restored draft puts the caret at its end
	}
	a, b := st.doc.Selection()
	if a != b {
		return "", false
	}
	if b == st.doc.Text().Len() {
		return st.Text, true
	}
	for i := range st.Text {
		if b == 0 {
			return st.Text[:i], true
		}
		b--
	}
	return st.Text, true
}

// Focus gives the field the keyboard focus on the next frame: after Reply
// or Edit the user types at once.
func (st *ComposerState) Focus() { st.wantFocus = true }

// Focused reports whether the composer's editor has the keyboard.
func (st *ComposerState) Focused(c *ui.Context) bool { return st.field.Focused(c) }

// EditorMounted reports whether the editor was built in this pass. Call
// after building the view: state can outlive a closed panel or hidden row.
func (st *ComposerState) EditorMounted(c *ui.Context) bool { return c.Resolve(st.field).Valid() }

// Composing reports whether the rich editor is showing uncommitted IME text.
func (st *ComposerState) Composing() bool { return st.composing }

// insertPlain puts plain text at the caret (over the selection).
func (st *ComposerState) insertPlain(s string) {
	st.ensureDoc()
	a, b := st.doc.Selection()
	if a > b {
		a, b = b, a
	}
	st.doc.Edit(func(e *rich.Edit) {
		e.ReplaceString(a, b, s, rich.Attributes{})
		e.Select(a+utf8.RuneCountInString(s), a+utf8.RuneCountInString(s))
	})
	st.pullDoc()
}

// Draft is what is to be sent: the text, with each mention chosen from the
// suggestions as a Markdown link to the person (matrix.to), which the sender
// makes into a pill and a notification. A mention whose frame was edited
// into something else is still a link to the same person, under what the
// text now says.
func (st *ComposerState) Draft() string {
	if st.doc == nil {
		return st.Text
	}
	st.ensureDoc() // Text may have been set from outside since the field last built
	var b strings.Builder
	first := true
	for _, para := range st.doc.Text().Paragraphs() {
		if !first {
			b.WriteByte('\n')
		}
		first = false
		for _, run := range para.Runs {
			if run.Attributes.Tag != "" && strings.TrimSpace(run.Text) != "" {
				label := strings.NewReplacer("[", `\[`, "]", `\]`).Replace(run.Text)
				b.WriteString("[" + label + "](https://matrix.to/#/" + run.Attributes.Tag + ")")
			} else {
				b.WriteString(run.Text)
			}
		}
	}
	return b.String()
}

// roomComposerLines caps the field in unusually short windows, so a long
// draft scrolls inside the composer instead of swallowing the timeline.
func roomComposerLines(c *ui.Context, size float32, limit int) int {
	_, height := c.Size()
	top, _, bottom, _ := c.SafeArea()
	available := height - top - bottom
	if ShortChat(c) {
		// The editor still scrolls, but can't crowd out a reply banner,
		// the attachment row and the Send button while typing.
		return 1
	}
	return max(1, min(limit, int(available/(4*size*1.45))))
}

// composerField is the text field of both composers. size is its font size;
// maxLines, how many lines it grows to before it scrolls.
func composerField(c *ui.Context, st *ComposerState, placeholder string, size float32, maxLines int, touch bool) ui.Element {
	p := Of(c)
	st.ensureDoc()
	// EditorBase: the field has no box of its own (the composer draws its
	// border and background), and a mention's frame is a tint of the accent
	// over the composer's own background.
	frame := p.Accent.Alpha(0.2).Over(p.BgInset)
	options := rich.EditorOptions{
		Label:       placeholder,
		Placeholder: placeholder,
		NoMarkdown:  true,
		Font:        ui.Font{Size: size},
		// A mention chosen from the suggestions: its name in a frame.
		TagStyle: func(tag string, s *ui.Span) {
			s.Background, s.Color = frame, p.AccentStrong
			s.Weight = WeightMedium
			s.Radius, s.PaddingX, s.PaddingY = RadiusSm, 4, 1
		},
		// The pinned rich editor does not expose Element.Composing(). It
		// includes marked text in the spans for the caret's paragraph only.
		// Compare lengths without changing what gets drawn or committed.
		Spans: func(paragraph int, _ rich.ParagraphStyle, spans []ui.Span) []ui.Span {
			text := st.doc.Text()
			_, caret := st.doc.Selection()
			start, end := text.ParagraphRange(caret)
			if paragraph == text.Slice(0, start).ParagraphCount()-1 {
				n := 0
				for _, span := range spans {
					n += utf8.RuneCountInString(span.Text)
				}
				st.composing = n > end-start
			}
			return spans
		},
		OnKey: func(k ui.Key, mods ui.Modifiers) bool {
			taken := fieldKey(st, k, mods, touch)
			if taken {
				c.Invalidate() // what the key changed (a pick, the highlight) is drawn at once
			}
			return taken
		},
		OnCommand: func(name string) bool {
			if name == "paste" {
				defer c.Invalidate()
				return st.paste()
			}
			return false
		},
	}
	// As tall as its text: one line to maxLines, then it scrolls. The height
	// is the text's as the editor last laid it out, so a change in it asks
	// for a frame to show it at once.
	line := size * 1.45
	h := line
	if ch, ok := st.doc.ContentHeight(); ok {
		h = min(max(ch, line), line*float32(maxLines))
	}
	// MyGo anchors the scroll offset on resize, not the caret line. If the
	// shrink would hide a visible selection end, bring it back into view.
	// ScrollBy clamps to the last painted height, so finish on the next
	// build if the old height prevented scrolling all the way. Do not set
	// the selection again: that would cancel an active IME composition.
	if focused := st.Focused(c); focused && (st.keepCaret || h < st.fieldH) {
		caret, visible := st.doc.CaretRect()
		keep := st.keepCaret || visible
		st.keepCaret = keep && h != st.fieldH
		if keep && caret.H > 0 && caret.H <= h {
			if caret.Y < 0 {
				st.doc.ScrollBy(caret.Y)
			} else if end := caret.Y + caret.H; end > h {
				st.doc.ScrollBy(end - h)
			}
		}
	} else {
		st.keepCaret = false
	}
	if h != st.fieldH {
		st.fieldH = h
		c.Invalidate()
	}
	// MyGo clips an element's children, not its own custom paint. Wrap the
	// rich editor so scrolled draft text cannot paint over the timeline.
	return ui.Column(c).Grow(1).MinWidth(0).Height(h).Clip().Children(func() {
		ed := rich.EditorBase(c.Key("text"), st.doc, options).Height(h).MinWidth(0).Bind(&st.field)
		// With predictions off, iOS shows its Passwords shortcut instead.
		ed.Capitalize(ui.CapitalizeSentences).Autocorrect(true).Autofill(ui.AutofillNone)
		st.pullDoc()
		if st.wantFocus {
			st.wantFocus = false
			ed.Focus()
		}
	})
}

// paste handles the paste shortcut as plain text: whatever text the
// clipboard has goes in unformatted. With no text on it, the app is asked to
// look for a picture or files. It reports whether the editor must do nothing.
func (st *ComposerState) paste() bool {
	if ClipboardText != nil {
		if s := ClipboardText(); s != "" {
			st.insertPlain(s)
			return true
		}
	}
	st.wantPaste = true
	return true // nothing of text to paste, and the editor's own paste would bring in formats
}

// fieldKey is a key pressed in the field. It reports whether the key was
// taken (the editor then does nothing with it).
func fieldKey(st *ComposerState, k ui.Key, mods ui.Modifiers, touch bool) bool {
	if k == ui.KeyEscape && mods == 0 && st.PickerOpen {
		return false // the picker takes Escape before the layers below it
	}
	tk := ui.TextKey{Key: k, Mods: mods}
	if suggestKey(st, tk) {
		return true // the suggestions took it
	}
	if pasteKey(tk) {
		return st.paste()
	}
	// The word processor's formatting shortcuts have no place in a message
	// that goes as typed.
	if mods&(ui.Super|ui.Ctrl) != 0 {
		switch k {
		case ui.KeyB, ui.KeyI, ui.KeyU, ui.KeyK:
			return true
		}
	}
	if k == ui.KeyEnter && mods == 0 && !touch {
		st.send = true
		return true
	}
	// ↑ with nothing written (and nothing waiting to be sent) edits the last
	// message of yours, as in Element and Discord.
	if k == ui.KeyUp && mods == 0 && !touch && st.Editing == "" && len(st.Files) == 0 && st.Reply == nil &&
		strings.TrimSpace(st.Draft()) == "" {
		st.wantEditLast = true
		return true
	}
	if k == ui.KeyEscape && st.Editing != "" {
		st.EndEdit() // changed your mind: the old message stays as it was
		return true
	}
	if k == ui.KeyEscape && st.Reply != nil {
		st.Reply = nil
		return true
	}
	return false
}
