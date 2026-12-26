package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"slopement/model"
)

// The user's own profile and colors, on a source that can change them
// (model.Profile, model.UserColors): the mock has neither, and the
// settings say what is not possible there.

// profileDone reports a profile change's result as a toast: nothing on
// success, why on a failure.
func (a *App) profileDone(ok string) func(err string) {
	return func(err string) {
		switch {
		case err != "":
			a.toast = err
		case ok != "":
			a.toast = ok
		}
	}
}

// pickPicture opens the file dialog for a picture, off the view, and calls
// then (on the UI thread) with the file chosen. finished, if supplied, runs
// as soon as the dialog returns, even when it is canceled or cannot open.
func (a *App) pickPicture(title string, then func(model.File), finished func()) {
	win, runUI, open := a.win, a.runUI, a.openPictureFn
	if runUI == nil || win == nil && open == nil {
		if finished != nil {
			finished()
		}
		return
	}
	if open == nil {
		open = mygo.Dialog.Open
	}
	a.cancelPendingRoomVisits()
	go func() {
		paths, err := open(mygo.OpenDialogOptions{
			Parent: win, Title: title, ButtonLabel: "Use picture",
			Filters: []mygo.FileFilter{{Name: "Pictures", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp"}}},
		})
		if finished != nil {
			runUI(finished)
		}
		if err != nil || len(paths) == 0 {
			return
		}
		a.readPicture(paths[0], runUI, then)
	}()
}

// readPicture runs on the picker worker and publishes only on the UI thread.
func (a *App) readPicture(path string, runUI func(func()), then func(model.File)) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > 20<<20 {
		runUI(func() { a.toast = "Choose a picture under 20 MB" })
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		runUI(func() { a.toast = "Could not read " + filepath.Base(path) })
		return
	}
	runUI(func() { then(model.File{Name: filepath.Base(path), Data: data}) })
}

// pickAvatar chooses a new profile picture and sets it.
func (a *App) pickAvatar(finished func()) {
	prof, ok := a.src.(model.Profile)
	if !ok {
		if finished != nil {
			finished()
		}
		a.toast = "This account can't change its picture here"
		return
	}
	a.pickPicture("Choose a profile picture", func(f model.File) {
		a.toast = "Setting your picture…"
		prof.SetAvatar(f, a.profileDone("Profile picture changed"))
	}, finished)
}

// removeAvatar takes the profile picture away.
func (a *App) removeAvatar() {
	if prof, ok := a.src.(model.Profile); ok {
		prof.RemoveAvatar(a.profileDone("Profile picture removed"))
	}
}

// saveName serializes the app's display-name writes. Matrix updates the
// profile optimistically and rolls back before calling done on failure.
// Neither leaving Settings nor dismissing the Rail editor ends that write.
func (a *App) saveName(name string, onSaved func()) {
	name = strings.TrimSpace(name)
	if a.nameSaving || name == "" || name == a.src.Me().Name {
		return
	}
	prof, ok := a.src.(model.Profile)
	if !ok {
		a.toast = "This account can't change its name here"
		return
	}
	a.nameSaving = true
	prof.SetDisplayName(name, func(err string) {
		a.nameSaving = false
		if err == "" && onSaved != nil {
			onSaved()
		}
		a.profileDone("Name changed")(err)
	})
}

// setIgnore ignores someone, or stops ignoring them. It is a state, not a
// toggle: asked twice it does the same.
func (a *App) setIgnore(person string, on bool) {
	ig, ok := a.src.(model.Ignorer)
	if !ok {
		a.toast = "This account can't ignore people here"
		return
	}
	if ig.IsIgnored(person) == on {
		return
	}
	p, _ := a.src.Person(person)
	ig.SetIgnored(person, on, func(err string) {
		switch {
		case err != "":
			a.toast = err
		case on:
			a.toast = "Ignoring " + p.Name + ": their messages are hidden"
		default:
			a.toast = "No longer ignoring " + p.Name
		}
	})
}

// syncColors takes the colors the account has (every session's) into the
// view's resolver. Called each frame: it only points at the source's map.
func (a *App) syncColors() {
	if uc, ok := a.src.(model.UserColors); ok {
		a.colors.Overrides = uc.UserColors()
	}
}

// chooseColor gives a name a color (an index of the palette; -1 for the
// automatic one): kept with the account where the source can, else here.
func (a *App) chooseColor(mxid string, index int) {
	delete(a.colors.Custom, mxid)
	if uc, ok := a.src.(model.UserColors); ok {
		uc.SetUserColor(mxid, index)
		return
	}
	a.colors.Set(mxid, index)
}

// colorOf is the palette index chosen for a name, -1 for automatic.
func (a *App) colorOf(mxid string) int {
	if i, ok := a.colors.Overrides[mxid]; ok {
		return i
	}
	return -1
}
