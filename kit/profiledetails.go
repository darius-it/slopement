package kit

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type profileDetailDraft struct {
	field string
	text  string
}

func profileDetails(c *ui.Context, card ui.Element, s ProfileSpec, a *ProfileAction) {
	p := Of(c)
	d := ui.Local(card, "detail-draft", func() profileDetailDraft { return profileDetailDraft{} })
	editing := d.field
	ui.Column(c.Key("private-details")).Gap(S05).Children(func() {
		ui.Text(c, "Only you see this").FontSize(SizeCaption).TextColor(p.TextMuted)
		for _, field := range []struct{ key, title, value, placeholder string }{
			{"nickname", "Nickname", s.Nickname, s.Name},
			{"note", "Note", s.Note, "Something to remember"},
		} {
			ui.Column(c.Key(field.key)).Children(func() {
				if editing == field.key {
					if value, saved := profileDetailEditor(c, d, field.title, field.value, field.placeholder); saved {
						a.SaveNickname, a.SaveNote, a.Detail = field.key == "nickname", field.key == "note", value
					}
				} else if privateDetail(c, field.title, field.value, "Add "+field.key, "Edit "+field.key, editing != "") {
					*d = profileDetailDraft{field.key, field.value}
					c.Invalidate()
				}
			})
		}
	})
}

func profileDetailEditor(c *ui.Context, d *profileDetailDraft, title, saved, placeholder string) (value string, apply bool) {
	p := Of(c)
	ui.Column(c.Key("editor")).Gap(S1).Children(func() {
		ui.Text(c, title).FontSize(SizeCaption).TextColor(p.TextMuted)
		ui.Row(c).Gap(S1).AlignItems(ui.Start).Children(func() {
			if d.field == "nickname" {
				ui.TextInput(c.Key("text"), &d.text).Grow(1).MinWidth(0).FontSize(SizeBody).Label(title).Placeholder(placeholder).AutoFocus()
			} else {
				ui.TextArea(c.Key("text"), &d.text).Lines(2, 3).Grow(1).MinWidth(0).FontSize(SizeBody).Label(title).Placeholder(placeholder).AutoFocus()
			}
			if IconButton(c, Ghost, IconX, "Clear "+d.field).Disabled(d.text == "").Clicked() {
				d.text = ""
				c.Invalidate()
			}
		})
		ui.Text(c, "Saved to your account; your homeserver can read it.").FontSize(SizeCaption).TextColor(p.TextMuted)
		ui.Row(c).Gap(S2).Justify(ui.End).Children(func() {
			if Button(c, Secondary, "Cancel", nil).Clicked() {
				*d = profileDetailDraft{}
				c.Invalidate()
				return
			}
			text := strings.TrimSpace(d.text)
			if Button(c, Primary, "Save", nil).Disabled(text == saved).Clicked() {
				value, apply = text, true
				*d = profileDetailDraft{}
				c.Invalidate()
			}
		})
	})
	return
}
