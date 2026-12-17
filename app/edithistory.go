package app

import (
	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

type editHistory struct {
	sheet    kit.SheetState
	loading  bool
	versions []model.MessageVersion
	note     string
	list     ui.ListState
}

func (a *App) openEditHistory(room, event string) {
	src, ok := a.src.(model.EditHistorian)
	if !ok {
		return
	}
	d := &editHistory{sheet: kit.SheetState{Open: true}, loading: true}
	a.editHistory = d
	src.MessageEdits(room, event, func(versions []model.MessageVersion, note string) {
		if a.editHistory == d && d.sheet.Open {
			d.versions, d.note, d.loading = versions, note, false
		}
	})
}

func (a *App) editHistoryView(c *ui.Context) {
	d := a.editHistory
	if d == nil || (!d.sheet.Open && !kit.SheetAlive(&d.sheet)) {
		return
	}
	p := kit.Of(c)
	body := func() {
		switch {
		case d.loading:
			ui.Text(c, "Loading…").TextColor(p.TextMuted)
		case len(d.versions) == 0 && d.note == "":
			ui.Text(c, "No versions available.").TextColor(p.TextMuted)
		case len(d.versions) > 0:
			_, h := c.Size()
			ui.List(c.Key("edit-history-versions"), &d.list, len(d.versions), func(i int) {
				version := d.versions[i]
				label := "Edited"
				if i == 0 {
					label = "Original"
				}
				if !version.Time.IsZero() {
					label += " · " + fullTime(version.Time, a.now)
				}
				ui.Column(c.Key(i)).Gap(kit.S1).Children(func() {
					ui.Text(c, label).FontSize(kit.SizeCaption).TextColor(p.TextMuted)
					ui.Text(c, version.Body).FontSize(kit.SizeBody).TextColor(p.Text)
				})
			}).Height(min(360, h/2)).Gap(kit.S3)
		}
		if d.note != "" {
			ui.Text(c, d.note).FontSize(kit.SizeSmall).TextColor(p.TextMuted)
		}
	}
	if kit.Compact(c) {
		kit.Sheet(c, &d.sheet, "Edit history", body)
	} else {
		kit.Dialog(c, &d.sheet.Open, "Edit history", 480, body)
	}
}
