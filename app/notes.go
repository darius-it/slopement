package app

import (
	"slopement/kit"
	"slopement/model"
)

func (a *App) saveProfileDetail(id string, act kit.ProfileAction) {
	pn, ok := a.src.(model.PrivateNotes)
	if !ok {
		return
	}
	note := pn.PersonNotes()[id]
	if act.SaveNickname {
		note.Nick = act.Detail
	} else {
		note.Note = act.Detail
	}
	pn.SetPersonNote(id, note)
}
