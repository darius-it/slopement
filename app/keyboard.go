package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

func (a *App) bindChatPane(c *ui.Context, e ui.Element) ui.Element {
	return focusPane(c, e.Bind(&a.chatPane), "Chat list")
}

func focusPane(c *ui.Context, e ui.Element, label string) ui.Element {
	e.TabStop(false).Label(label).FocusRing(false)
	if e.Focused() {
		// Handle.Focus does not turn on MyGo's keyboard-only ring after a
		// click. Paint inside the pane so the scroll viewport can't clip it.
		accent := kit.Of(c).Accent
		e.DrawOver(func(p *ui.Painter, r ui.Rect) { p.Stroke(r, accent, kit.RadiusSm, 2) })
	}
	return e
}

type workflowShortcut struct {
	id, label string
	primary   shortcutChord
	run       func(*App, *ui.Context)
	wideOnly  bool
}

type shortcutChord struct {
	mods ui.Modifiers
	key  ui.Key
}

// Keep this modifier separate from Cmd+K and from the editor's Control
// bindings on macOS. On Windows, Win+Ctrl+L opens Live Captions.
var workflowMods = func() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Ctrl | ui.Super
	}
	return ui.Ctrl | ui.Super | ui.Shift
}()

var (
	workflowHelpShortcut = workflowShortcut{"help", "Keyboard shortcuts", shortcutChord{workflowMods, ui.KeyG}, func(a *App, _ *ui.Context) { a.openKeyboardHelp() }, false}
	switcherShortcut     = workflowShortcut{"switcher", "Quick switcher", shortcutChord{ui.Cmd, ui.KeyK}, func(a *App, _ *ui.Context) { a.toggleSwitcher() }, false}
	inboxShortcut        = workflowShortcut{"inbox", "Unread inbox", shortcutChord{ui.Cmd, ui.KeyI}, (*App).openUnreadInbox, true}
	peopleShortcut       = workflowShortcut{"people", "People", shortcutChord{ui.Cmd | ui.Shift, ui.KeyP}, func(a *App, _ *ui.Context) { a.openPeople() }, true}
	searchShortcut       = workflowShortcut{"search", "Search all chats", shortcutChord{ui.Cmd | ui.Shift, ui.KeyF}, func(a *App, _ *ui.Context) { a.openSearch("") }, false}
	findShortcut         = workflowShortcut{"find", "Find in this chat", shortcutChord{ui.Cmd, ui.KeyF}, func(a *App, _ *ui.Context) { a.openFind() }, false}
	pinsShortcut         = workflowShortcut{"pins", "Pinned messages", shortcutChord{ui.Cmd, ui.KeyP}, func(a *App, _ *ui.Context) {
		if a.view == viewRoom && a.room != "" {
			a.togglePanel(panelPins)
		}
	}, true}
	settingsShortcut = workflowShortcut{"settings", "Settings", shortcutChord{ui.Cmd, ui.KeyComma}, func(a *App, _ *ui.Context) { a.openSettings() }, false}
)

var workflowShortcuts = []workflowShortcut{
	{"nextPane", "Next pane", shortcutChord{workflowMods, ui.KeyL}, func(a *App, c *ui.Context) { a.cycleChatPanes(c, 1) }, true},
	{"previousPane", "Previous pane", shortcutChord{workflowMods, ui.KeyH}, func(a *App, c *ui.Context) { a.cycleChatPanes(c, -1) }, true},
	{"nextUnread", "Next unread chat", shortcutChord{workflowMods, ui.KeyJ}, func(a *App, _ *ui.Context) { a.stepUnreadRoom(1) }, true},
	{"previousUnread", "Previous unread chat", shortcutChord{workflowMods, ui.KeyK}, func(a *App, _ *ui.Context) { a.stepUnreadRoom(-1) }, true},
	workflowHelpShortcut, switcherShortcut, inboxShortcut, peopleShortcut, searchShortcut, findShortcut, pinsShortcut, settingsShortcut,
}

// The old secondary bindings remain available even when the primary changes.
var inboxAlias = shortcutChord{ui.Cmd | ui.Shift, ui.KeyO}
var peopleAlias = shortcutChord{ui.Cmd, ui.KeyN} // File → New Message

func workflowModifierLabel() string {
	prefix := "Ctrl+Super+Shift"
	switch runtime.GOOS {
	case "darwin":
		prefix = "Ctrl+Cmd"
	case "windows":
		prefix = "Ctrl+Win+Shift"
	}
	return prefix
}

func workflowLetter(key ui.Key) string {
	if key < ui.KeyA || key > ui.KeyZ {
		return ""
	}
	return string(rune('A' + key - ui.KeyA))
}

func (k shortcutChord) label() string {
	key := workflowLetter(k.key)
	if k.key == ui.KeyComma {
		key = ","
	}
	if k.mods == workflowMods {
		return workflowModifierLabel() + "+" + key
	}
	if ui.Cmd == ui.Super {
		if k.mods&ui.Shift != 0 {
			return "⇧⌘" + key
		}
		return "⌘" + key
	}
	if k.mods&ui.Shift != 0 {
		return "Ctrl+Shift+" + key
	}
	return "Ctrl+" + key
}

func (k shortcutChord) access(e ui.Element) ui.Element { return e.KeyShortcuts(k.mods, k.key) }

func (a *App) switcherButton(c *ui.Context) ui.Element {
	keys := a.workflowKey(switcherShortcut)
	hint := keys.label()
	if keys.mods == workflowMods {
		hint = "" // a customized chord can take most of a narrow sidebar row
	}
	return keys.access(kit.SearchButton(c, "Search", hint)).Tooltip("Search (" + keys.label() + ")")
}

func (k shortcutChord) closes(c *ui.Context, panel ui.Element) bool {
	// Only this dialog's focus subtree may close it. OverlayShortcut would
	// also run behind a second dialog that doesn't bind this chord.
	return panel.Shortcut(k.mods, k.key) && !c.ShortcutRepeated()
}

// Text fields inside the shell pass their marked-text state to the registry.
// Detached dialog and popover fields already have their own focus scope.
func (a *App) shortcutTextField(in ui.Element) {
	if in.Focused() && in.Composing() {
		a.shortcutTextComposing = true
	}
}

func (a *App) workflowKey(shortcut workflowShortcut) shortcutChord {
	if letter := a.workflowKeys[shortcut.id]; letter != "" && !kit.PhoneOS() {
		return shortcutChord{workflowMods, ui.KeyA + ui.Key(letter[0]-'A')}
	}
	return shortcut.primary
}

func (a *App) capturingWorkflowKey(c *ui.Context) bool {
	return a.view == viewSettings && a.settings == keyboardSettingsPage && a.workflowCapture.Focused(c)
}

func (a *App) workflowBindingAvailable(shortcut workflowShortcut) bool {
	// Keep existing hardware bindings on mobile, without enabling the
	// desktop-only workflow or importing desktop overrides there.
	if kit.PhoneOS() {
		return shortcut.id == switcherShortcut.id || shortcut.id == searchShortcut.id || shortcut.id == findShortcut.id
	}
	return !shortcut.wideOnly || !a.narrow
}

func (a *App) keyboardShortcuts(c *ui.Context, shell ui.Element) {
	// Menus, dialogs and popovers live outside the shell's focus subtree.
	// Fall back to the window only when nothing has focus, for example
	// when the composer unmounts on navigation. Check again at dispatch.
	noFocus := !c.Root().FocusWithin()
	bind := func(shortcut workflowShortcut, chord shortcutChord) {
		run := func() {
			if !c.ShortcutRepeated() && a.allowWorkflowShortcut(c) {
				shortcut.run(a, c)
			}
		}
		shell.OnShortcut(chord.mods, chord.key, run)
		if noFocus {
			c.OnWindowShortcut(chord.mods, chord.key, func() {
				if !c.Root().FocusWithin() {
					run()
				}
			})
		}
	}
	for _, shortcut := range workflowShortcuts {
		if a.workflowBindingAvailable(shortcut) {
			bind(shortcut, a.workflowKey(shortcut))
		}
	}
	if a.workflowBindingAvailable(inboxShortcut) {
		bind(inboxShortcut, inboxAlias)
	}
	if !kit.PhoneOS() {
		bind(peopleShortcut, peopleAlias)
	}
}

func (a *App) openKeyboardHelp() { a.openCover(&a.keyboardHelp) }

func (a *App) keyboardHelpView(c *ui.Context) {
	kit.Dialog(c, &a.keyboardHelp, "Keyboard shortcuts", 460, func() {
		p := kit.Of(c)
		_, h := c.Size()
		ui.Scroll(c.Key("shortcut-reference")).MaxHeight(max(0, h-6*kit.S6)).Gap(kit.S2).Children(func() {
			row := func(label, keys string) {
				ui.Row(c.Key(label)).AlignItems(ui.Center).Gap(kit.S3).Children(func() {
					ui.Text(c, label).Grow(1).TextColor(p.Text).FontSize(kit.SizeBody).Wrap()
					kit.Kbd(c, keys).Shrink(0)
				})
			}
			for _, shortcut := range workflowShortcuts {
				if a.workflowBindingAvailable(shortcut) {
					row(shortcut.label, a.workflowKey(shortcut).label())
				}
			}
			a.fixedKeyboardShortcuts(c)
		})
		if !kit.PhoneOS() {
			kit.Button(c.Key("customize-shortcuts"), kit.Secondary, "Customize shortcuts", nil).OnClick(func() {
				a.keyboardHelp = false
				a.openKeyboardSettings()
			})
		}
	}, func(panel ui.Element) bool { return a.workflowKey(workflowHelpShortcut).closes(c, panel) })
}

// These shortcuts are intentionally not part of the capture registry. The
// native menu is authoritative for platform roles; the editor owns editing.
func (a *App) fixedKeyboardShortcuts(c *ui.Context) {
	p := kit.Of(c)
	cmd := "Ctrl+"
	shiftCmd := "Ctrl+Shift+"
	redo := "Ctrl+Shift+Z"
	back := "Alt+Left / Alt+Right"
	if ui.Cmd == ui.Super {
		cmd, shiftCmd, redo, back = "⌘", "⇧⌘", "⇧⌘Z", "⌘[ / ⌘]"
	} else if runtime.GOOS == "windows" {
		redo = "Ctrl+Y"
	}
	group(c, "Fixed shortcuts", "", func() {
		text := func(line string) {
			ui.Text(c.Key(line), line).FontSize(kit.SizeSmall).TextColor(p.TextMuted).Padding(kit.S1, kit.S2).Wrap()
		}
		if a.workflowBindingAvailable(inboxShortcut) {
			text("Unread Inbox (alternate): " + inboxAlias.label())
		}
		if !kit.PhoneOS() {
			text("People (File → New Message): " + peopleAlias.label())
		}
		for _, line := range []string{
			"Back / forward: " + back,
			"Tab / Shift+Tab: move focus · Enter: activate · Esc: dismiss",
			"Page Up / Page Down: scroll the focused pane",
			"Edit menu: cut " + cmd + "X · copy " + cmd + "C · paste " + cmd + "V · select all " + cmd + "A",
			"Undo " + cmd + "Z · redo " + redo,
			"Send: Enter · New line: Shift+Enter · Edit last message: ↑ in an empty composer",
			"New room " + shiftCmd + "N · join room " + shiftCmd + "J · toggle sidebar " + shiftCmd + "S",
			"Mark as read: Shift+Esc · Favourite: " + cmd + "D",
			"Close window " + cmd + "W · zoom " + cmd + "+ / " + cmd + "− · reset zoom " + cmd + "0",
			"For full screen and other system commands, see the native menus.",
		} {
			text(line)
		}
	})
}

func (a *App) allowWorkflowShortcut(c *ui.Context) bool {
	if a.shortcutTextComposing {
		return false
	}
	if a.view == viewRoom && a.room != "" && (!a.narrow || a.pushed) {
		if a.composerPickerOpen(a.room) || (a.edit != nil && a.edit.st.EditorMounted(c)) {
			return false
		}
		draft := a.draft(a.room)
		if draft.Voice.Active || draft.Editing != "" || (draft.Focused(c) && (len(draft.Suggest) != 0 || draft.Composing())) {
			return false
		}
	}
	return true
}

func (a *App) cycleChatPanes(c *ui.Context, direction int) {
	chat := c.Resolve(a.chatPane)
	var timeline *ui.ListState
	var focusComposer func()
	var composerFocused bool
	if r, ok := a.roomByID(a.room); a.view == viewRoom && ok {
		timeline = a.listState(r.ID)
		if !r.ReadOnly {
			draft := a.draft(r.ID)
			composerFocused = draft.Focused(c)
			focusComposer = draft.Focus
		}
	}

	// Use committed focus (including children) to pick a starting point;
	// hidden panes never receive a request that could fire on a later view.
	type pane struct {
		focused bool
		focus   func()
	}
	var panes []pane
	if chat.Valid() {
		panes = append(panes, pane{a.chatPane.FocusWithin(c), func() { a.chatPane.Focus(c) }})
	}
	if timeline != nil && c.Resolve(timeline.Handle).Valid() {
		panes = append(panes, pane{timeline.Handle.FocusWithin(c), func() { timeline.Handle.Focus(c) }})
	}
	if focusComposer != nil {
		panes = append(panes, pane{composerFocused, focusComposer})
	}
	for i, p := range panes {
		if p.focused {
			if len(panes) > 1 {
				panes[(i+direction+len(panes))%len(panes)].focus()
			}
			return
		}
	}
	if len(panes) > 0 {
		if direction > 0 {
			panes[0].focus()
		} else {
			panes[len(panes)-1].focus()
		}
	}
}

// Follow the account's recent-room order, which does not change when a
// different community opens. Use the same read/marker handoff as the Inbox.
func (a *App) stepUnreadRoom(direction int) {
	if a.view != viewRoom {
		return
	}
	rooms := a.roomList()
	n := len(rooms)
	start := -1
	if direction < 0 {
		start = n
	}
	for i, r := range rooms {
		if r.ID == a.room {
			start = i
			break
		}
	}
	for step := 1; step <= n; step++ {
		r := rooms[(start+step*direction+n)%n]
		if r.ID == a.room {
			continue
		}
		switch {
		case !r.Muted && (r.Unread > 0 || r.Mentions > 0):
			a.activateInboxLine(unreadInboxLine{room: r})
		case a.hasMessageUnread(r.ID):
			a.activateInboxLine(unreadInboxLine{room: r, marker: true})
		default:
			continue
		}
		return
	}
}
