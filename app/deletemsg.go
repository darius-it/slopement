package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// deleteAsk is the question before a message is deleted, with an optional
// reason. It is asked from the message's menu, and by saving an edit that has
// no words left.
type deleteAsk struct {
	Sheet  kit.SheetState
	Room   string
	ID     string
	Reason string
}

// confirmDelete asks before deleting: a deleted message is gone for everyone.
func (a *App) confirmDelete(room, id string) {
	if _, ok := a.src.(model.Actions); !ok {
		return
	}
	a.deleting = deleteAsk{Room: room, ID: id}
	a.openCover(&a.deleting.Sheet.Open)
}

func (a *App) deleteDialog(c *ui.Context) {
	d := &a.deleting
	if d.ID == "" {
		return
	}
	done, yes := kit.Confirm(c, &d.Sheet, kit.ConfirmSpec{
		Title:   "Delete this message?",
		Body:    "It is removed for everyone in the room.",
		Confirm: "Delete", Danger: true,
		Extra: func() {
			p := kit.Of(c)
			note := "Everyone in the room can see the reason."
			if r, ok := a.src.Room(d.Room); ok && r.Encrypted {
				note = "Everyone in the room can see the reason, and it isn't encrypted."
			}
			ui.Column(c).Gap(kit.S15).Children(func() {
				kit.TextField(c.Key("delete-reason"), &d.Reason, "Reason (optional)", "")
				ui.Text(c, note).FontSize(kit.SizeCaption).TextColor(p.TextMuted)
			})
		},
	})
	if !done {
		return
	}
	room, id, reason := d.Room, d.ID, strings.TrimSpace(d.Reason)
	d.ID, d.Reason = "", ""
	if !yes {
		return // an edit that led here is still open, as it was
	}
	if e := a.edit; e != nil && e.room == room && e.st.Editing == id {
		e.st.EndEdit()
	}
	if st := a.draft(room); st.Editing == id {
		st.EndEdit()
	}
	if acts, ok := a.src.(model.Actions); ok {
		acts.Redact(room, id, reason)
	}
	c.Invalidate()
}
