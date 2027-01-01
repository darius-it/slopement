package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
)

const keyboardSettingsPage = "Keyboard shortcuts"

// An allowlist keeps normal native and editing accelerators intact. These
// letters were checked with the exact platform workflow modifier; arbitrary
// OS, compositor, and third-party bindings cannot be detected here.
const workflowLetters = "GHJKLMOPRSUVXYZ"

var workflowLetterList = strings.Join(strings.Split(workflowLetters, ""), ", ")

func workflowConflict(keys map[string]string, shortcut workflowShortcut, key ui.Key) string {
	letter := workflowLetter(key)
	if letter == "" || !strings.Contains(workflowLetters, letter) {
		return "Choose one of these letters: " + workflowLetterList + ". Other keys are reserved."
	}
	for _, other := range workflowShortcuts {
		if other.id != shortcut.id && (keys[other.id] == letter || other.primary == (shortcutChord{workflowMods, key})) {
			return "Already used by " + other.label + "."
		}
	}
	return ""
}

func restoreWorkflowKeys(saved map[string]string) map[string]string {
	keys := make(map[string]string)
	for _, shortcut := range workflowShortcuts {
		letter := saved[shortcut.id]
		if len(letter) != 1 || letter[0] < 'A' || letter[0] > 'Z' {
			continue
		}
		key := ui.KeyA + ui.Key(letter[0]-'A')
		if shortcut.primary != (shortcutChord{workflowMods, key}) && workflowConflict(keys, shortcut, key) == "" {
			keys[shortcut.id] = letter
		}
	}
	return keys
}

func (a *App) openKeyboardSettings() {
	a.openSettings()
	a.settings = keyboardSettingsPage
}

type workflowEditor struct {
	id, message string
	restore     string
}

func (a *App) keyboardSettings(c *ui.Context) {
	p := kit.Of(c)
	box := ui.Column(c.Key("workflow-settings")).Gap(kit.S4)
	st := ui.Local(box, "editing", func() workflowEditor { return workflowEditor{} })
	box.Children(func() {
		ui.Text(c, "Change the primary shortcuts for this account on this device. Custom shortcuts use "+workflowModifierLabel()+" plus a letter. Alternate and system/editor shortcuts stay the same.").TextColor(p.TextMuted).Wrap()
		group(c, "App shortcuts", "", func() {
			for _, shortcut := range workflowShortcuts {
				ui.Row(c.Key(shortcut.id)).AlignItems(ui.Center).Gap(kit.S2).Padding(kit.S2).Wrap().Children(func() {
					ui.Text(c, shortcut.label).Grow(1)
					kit.Kbd(c, a.workflowKey(shortcut).label())
					change := kit.Button(c.Key("change"), kit.Secondary, "Change", nil).Label("Change " + shortcut.label)
					if st.restore == shortcut.id {
						change.Focus()
						st.restore = ""
					}
					change.OnClick(func() {
						st.id, st.message = shortcut.id, ""
						a.workflowCapture.Focus(c)
					})
				})
				if st.id == shortcut.id {
					a.workflowCaptureView(c.Key(shortcut.id+":capture"), st, shortcut)
				}
			}
		})
		kit.Button(c.Key("reset"), kit.Secondary, "Reset shortcuts", nil).Disabled(len(a.workflowKeys) == 0).OnClick(func() {
			a.workflowKeys = nil
			st.id, st.message = "", ""
			a.workflowKeysChanged()
		})
		a.fixedKeyboardShortcuts(c)
	})
}

// This field captures one simultaneous chord, only while focused. It is
// not a typing mode; Tab leaves it and Escape or Cancel returns to Change.
func (a *App) workflowCaptureView(c *ui.Context, st *workflowEditor, shortcut workflowShortcut) {
	p := kit.Of(c)
	done := func() { st.restore, st.id, st.message = shortcut.id, "", "" }
	ui.Column(c).Gap(kit.S2).Padding(kit.S2).Background(p.BgInset).Radius(kit.RadiusSm).Children(func() {
		prompt := "Hold " + workflowModifierLabel() + " and press one of these letters: " + workflowLetterList
		ui.Box(c.Key("capture")).Focusable().Bind(&a.workflowCapture).FocusRing(true).Label(prompt).
			HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind != ui.InputKeyDown || ev.Key == ui.KeyTab || ev.Key == ui.KeyUnknown {
					return false
				}
				if ev.Repeat {
					return true
				}
				if ev.Key == ui.KeyEscape && ev.Mods == 0 {
					done()
					return true
				}
				if ev.Mods != workflowMods {
					st.message = "Use a shortcut with " + workflowModifierLabel() + "."
					return true
				}
				if st.message = workflowConflict(a.workflowKeys, shortcut, ev.Key); st.message != "" {
					return true
				}
				if shortcut.primary == (shortcutChord{ev.Mods, ev.Key}) {
					delete(a.workflowKeys, shortcut.id)
				} else {
					if a.workflowKeys == nil {
						a.workflowKeys = make(map[string]string)
					}
					a.workflowKeys[shortcut.id] = workflowLetter(ev.Key)
				}
				done()
				a.workflowKeysChanged()
				return true
			}).Children(func() {
			ui.Text(c, prompt).Wrap()
		})
		if st.message != "" {
			ui.Text(c, st.message).TextColor(p.Danger).Wrap().Role(ui.RoleAlert)
		}
		if a.workflowKeys[shortcut.id] != "" {
			kit.Button(c.Key("default"), kit.Ghost, "Use default", nil).OnClick(func() {
				delete(a.workflowKeys, shortcut.id)
				done()
				a.workflowKeysChanged()
			})
		}
		kit.Button(c.Key("cancel"), kit.Ghost, "Cancel", nil).OnClick(done)
	})
}

func (a *App) workflowKeysChanged() {
	if a.MenuChanged != nil {
		a.MenuChanged()
	}
	a.saveState()
}
