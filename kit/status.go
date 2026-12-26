package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Status is a user's custom status: an emoji and a short text, until a
// time or for good. It shows under their name in their DM's header and the
// member list, beside it in room rows, and in their profile card.
type Status struct {
	Emoji string
	Text  string
	Until time.Time // zero: until cleared
}

// Set reports whether there is a status to show at now (not expired).
func (s Status) Set(now time.Time) bool {
	return (s.Emoji != "" || s.Text != "") && (s.Until.IsZero() || now.Before(s.Until))
}

// StatusMaxLen is the longest status text.
const StatusMaxLen = 80

const (
	clearNever = 5
	clearKeep  = -1
)

// ClearAfter are the expiry options for the status shown to its owner.
var ClearAfter = []string{"30 minutes", "1 hour", "4 hours", "Today", "This week", "Never"}

// ClearTime returns when a status set at now expires, for ClearAfter[i];
// zero for never.
func ClearTime(i int, now time.Time) time.Time {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch i {
	case 0:
		return now.Add(30 * time.Minute)
	case 1:
		return now.Add(time.Hour)
	case 2:
		return now.Add(4 * time.Hour)
	case 3:
		return day.AddDate(0, 0, 1)
	case 4:
		// The end of the week: the coming Monday's start.
		days := (8 - int(now.Weekday())) % 7
		if days == 0 {
			days = 7
		}
		return day.AddDate(0, 0, days)
	}
	return time.Time{}
}

// StatusDraft is the status being edited.
type StatusDraft struct {
	SheetState
	Emoji string
	Text  string
	Clear int
	until time.Time // original absolute expiry, retained unless a new duration is chosen
	emoji EmojiPickerState
}

// Edit loads s into the draft and opens it.
func (d *StatusDraft) Edit(s Status) {
	// No emoji is a status too: it stays empty until one is chosen.
	d.Emoji, d.Text, d.Clear, d.Open = s.Emoji, s.Text, clearNever, true
	d.until, d.emoji = s.Until, EmojiPickerState{}
	if !s.Until.IsZero() {
		d.Clear = clearKeep
	}
}

// Status returns the draft as a status set at now.
func (d *StatusDraft) Status(now time.Time) Status {
	until := ClearTime(d.Clear, now)
	if d.Clear == clearKeep && now.Before(d.until) {
		until = d.until
	}
	return Status{Emoji: d.Emoji, Text: d.Text, Until: until}
}

func (d *StatusDraft) hasStatus() bool { return d.Emoji != "" || hasText(d.Text) }

// StatusAction is what the editor asked for.
type StatusAction struct {
	Save, Clear bool
}

// StatusEditor sets the user's status: a preview of how others see it,
// the emoji and text, and when it clears (Discord's on Mobbin). No
// suggested statuses: it's the user's own words. A dialog on desktops, a
// sheet on phones.
func StatusEditor(c *ui.Context, d *StatusDraft, me AvatarSpec, name string, now time.Time) (a StatusAction) {
	p := Of(c)
	form := func() {
		// What others will see: always one line under the name, the
		// status as typed or a faint placeholder in its place, so the
		// dialog never changes height as the user types.
		ui.Row(c).Gap(S3).Padding(S3).Radius(RadiusMd).Background(p.BgInset).AlignItems(ui.Center).Children(func() {
			av := me
			av.Size, av.Name = 40, name
			Avatar(c, av)
			ui.Column(c).MinWidth(0).Grow(1).Gap(1).Children(func() {
				ui.Text(c, name).FontSize(SizeBody).FontWeight(WeightSemibold)
				ui.Row(c).Height(18).AlignItems(ui.Center).MinWidth(0).Children(func() {
					if hasText(d.Text) {
						// Keep the preview and actions in place while editing; an
						// elapsed deadline is dropped when the draft is saved.
						StatusLine(c, d.Status(now), now, false)
					} else {
						lead := ""
						if d.Emoji != "" {
							lead = d.Emoji + " "
						}
						ui.RichText(c, ui.Span{Text: lead}, ui.Span{Text: "What's happening?", Color: p.TextFaint}).
							FontSize(SizeSmall).SingleLine()
					}
				})
			})
		})
		var input ui.Element
		a, input = StatusFields(c, d, now, false)
		input.AutoFocus()
	}
	if Compact(c) {
		sheet(c, &d.SheetState, "Set a status", true, form)
	} else {
		Dialog(c, &d.Open, "Set a status", 420, form)
	}
	if a.Save || a.Clear {
		d.Open = false
	}
	return a
}

// StatusFields is the status form without the surrounding dialog or preview.
// Its parent owns the surface, the input's initial focus, and the chosen action.
// The inline version places Clear inside the field and Save beside expiry.
func StatusFields(c *ui.Context, d *StatusDraft, now time.Time, inline bool) (a StatusAction, input ui.Element) {
	p := Of(c)
	// Emoji and text: the emoji opens the whole emoji picker.
	box := ui.Row(c)
	box.Children(func() {
		e := ui.ButtonBase(c.Key("emoji")).Size(28, 28).Shrink(0).Radius(RadiusSm).AlignItems(ui.Center).Justify(ui.Center).
			Label("Status emoji").Tooltip("Change emoji").FocusRing(true).HasPopup(ui.PopupDialog)
		if e.Hovered() || d.emoji.Open {
			e.Background(p.Hover)
		}
		e.Children(func() {
			if d.Emoji == "" {
				ui.Icon(c, IconSmile).Size(18, 18).TextColor(p.TextMuted)
			} else {
				ui.Text(c, StatusMark(d.Emoji)).FontSize(18).SingleLine()
			}
		})
		if e.Clicked() {
			d.emoji.Open = !d.emoji.Open
		}
		if em := EmojiPopover(c, e, &d.emoji, nil); em != "" {
			d.Emoji = em
		}
		if d.Emoji != "" {
			rm := ui.ButtonBase(c.Key("noemoji")).Size(20, 20).Shrink(0).Radius(RadiusFull).AlignItems(ui.Center).Justify(ui.Center).
				Label("Remove emoji").Tooltip("Remove emoji")
			if rm.Hovered() {
				rm.Background(p.Hover)
			}
			rm.Children(func() { ui.Icon(c, IconX).Size(14, 14).TextColor(p.TextMuted) })
			if rm.Clicked() {
				d.Emoji = ""
			}
		}
		input = ui.TextInputBase(c.Key("text"), &d.Text).Grow(1).MinWidth(0).MaxLength(StatusMaxLen).
			Placeholder("What's happening?").PlaceholderColor(p.TextMuted).FontSize(fieldSize(c)).Label("Status")
		if input.Submitted() && d.hasStatus() {
			a.Save = true
		}
		if inline {
			x := ui.ButtonBase(c.Key("clear-status")).Size(24, 24).Shrink(0).Radius(RadiusSm).
				AlignItems(ui.Center).Justify(ui.Center).Label("Clear status").Tooltip("Clear status").
				KeepFocus().FocusRing(true).FocusRingOffset(-2)
			RowFill(c, x, false)
			x.Children(func() { ui.Icon(c, IconX).Size(14, 14).TextColor(p.TextMuted).AccessHidden(true) })
			a.Clear = x.Clicked()
		} else if d.Text != "" {
			x := ui.ButtonBase(c.Key("x")).Size(20, 20).Shrink(0).Radius(RadiusFull).AlignItems(ui.Center).Justify(ui.Center).Label("Clear text")
			if x.Hovered() {
				x.Background(p.Hover)
			}
			x.Children(func() { ui.Icon(c, IconX).Size(14, 14).TextColor(p.TextMuted) })
			if x.Clicked() {
				d.Text = ""
			}
		}
	})
	field(c, box)
	if inline {
		ui.Row(c).Gap(S2).AlignItems(ui.Center).Children(func() {
			statusExpirySelect(c.Key("status-expiry"), d, now)
			a.Save = Button(c.Key("save"), Primary, "Save", nil).Disabled(!d.hasStatus()).Clicked() || a.Save
		})
		statusExpiryHint(c, d)
		return a, input
	}
	expiry := func() {
		statusExpiryChips(c, d)
		statusExpiryHint(c, d)
	}
	if Compact(c) {
		// Let the expiry options scroll rather than pushing the actions
		// behind the on-screen keyboard.
		ui.Scroll(c.Key("expiry-options")).MinHeight(0).Shrink(1).Gap(S3).Children(expiry)
	} else {
		expiry()
	}
	ui.Row(c).Gap(S2).Shrink(0).Children(func() {
		if Button(c, Ghost, "Clear status", nil).Clicked() {
			a.Clear = true
		}
		ui.Spacer(c)
		if Button(c, Primary, "Save", nil).Disabled(!d.hasStatus()).Clicked() {
			a.Save = true
		}
	})
	return a, input
}

func statusExpiryHint(c *ui.Context, d *StatusDraft) {
	if d.Clear != clearNever {
		ui.Text(c, "Use Clear status to remove it for others.").FontSize(SizeSmall).TextColor(Of(c).TextMuted)
	}
}

func statusExpiryOptions(d *StatusDraft, now time.Time, option func(int, string)) {
	if !d.until.IsZero() {
		option(clearKeep, "Keep until "+untilText(d.until, now))
	}
	for i, label := range ClearAfter {
		option(i, label)
	}
}

func statusExpiryChips(c *ui.Context, d *StatusDraft) {
	p := Of(c)
	ui.Column(c).Gap(S15).Children(func() {
		ui.Text(c, "Hide after").FontSize(SizeSmall).FontWeight(WeightMedium).TextColor(p.TextMuted)
		ui.Row(c).Gap(S15).Wrap().Children(func() {
			if !d.until.IsZero() {
				label := "Keep until " + d.until.Format("2 Jan, 15:04")
				if Chip(c.Key("keep-deadline"), label, d.Clear == clearKeep).Clicked() {
					d.Clear = clearKeep
				}
			}
			for i, label := range ClearAfter {
				if Chip(c.Key("clear:"+label), label, d.Clear == i).Clicked() {
					d.Clear = i
				}
			}
		})
	})
}

func statusExpirySelect(c *ui.Context, d *StatusDraft, now time.Time) {
	p := Of(c)
	ui.Row(c).Grow(1).MinWidth(0).Gap(S2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Hide after").FontSize(SizeSmall).FontWeight(WeightMedium).TextColor(p.TextMuted)
		sel := ui.SelectBase(c.Key("when"), &d.Clear)
		sel.Trigger.Height(controlHeight(c)).Grow(1).MinWidth(0).PaddingX(S2).Gap(S2).AlignItems(ui.Center).
			Radius(RadiusSm).Border(1, p.Border).Label("Status expiry").FocusRing(true)
		RowFill(c, sel.Trigger, false)
		sel.Trigger.Children(func() {
			statusExpiryOptions(d, now, func(i int, label string) {
				if d.Clear == i {
					ui.Text(c, label).FontSize(SizeSmall).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").AccessHidden(true)
				}
			})
			ui.Icon(c, IconChevronD).Size(14, 14).Shrink(0).TextColor(p.TextMuted).AccessHidden(true)
		})
		sel.Popup(func(panel ui.Element) {
			panel.Width(sel.Trigger.Bounds().W).Margin(S1, 0, 0, 0).Radius(RadiusMd).
				Background(p.Raised).Border(1, p.Border).Shadow(0, 12, 32, -6, p.Shadow)
			ui.Scroll(c).MinHeight(0).Padding(S1).Children(func() {
				statusExpiryOptions(d, now, func(i int, label string) {
					item := sel.Item(i).Height(RowCompact).PaddingX(S2).Radius(RadiusSm).AlignItems(ui.Center).Label(label)
					RowFill(c, item, item.Highlighted())
					item.Children(func() { ui.Text(c, label).FontSize(SizeSmall).AccessHidden(true) })
				})
			})
		})
	})
}

// StatusLine is a status in one quiet line: its emoji and text, with when
// it clears when full is set ("until 15:00"). Set full only for the
// user's own status: when someone's status clears is theirs to know.
func StatusLine(c *ui.Context, s Status, now time.Time, full bool) ui.Element {
	p := Of(c)
	if !s.Set(now) {
		return ui.Element{}
	}
	text := s.Text
	if full && !s.Until.IsZero() {
		text += " · until " + untilText(s.Until, now)
	}
	// No emoji, no leading gap: the words start where the line does.
	if s.Emoji == "" {
		return ui.RichText(c, ui.Span{Text: text, Color: p.TextMuted}).FontSize(SizeSmall).SingleLine()
	}
	return ui.RichText(c,
		ui.Span{Text: s.Emoji + " "},
		ui.Span{Text: text, Color: p.TextMuted},
	).FontSize(SizeSmall).SingleLine()
}

func untilText(t, now time.Time) string {
	// A status that clears at midnight ("Today", "This week") names the
	// day it ends on, without a time.
	if t.Hour() == 0 && t.Minute() == 0 {
		tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		switch {
		case t.Equal(tomorrow):
			return "tomorrow"
		case t.Sub(now) < 7*24*time.Hour:
			return t.Format("Monday")
		}
		return t.Format("2 Jan")
	}
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	if t.Sub(now) < 6*24*time.Hour {
		return t.Format("Mon 15:04")
	}
	return t.Format("2 Jan")
}

// ProfileSpec is a user's profile card.
type ProfileSpec struct {
	Name, MXID string
	Avatar     AvatarSpec
	Status     Status
	Trust      Trust
	Pronouns   string
	Self       bool // the user's own card: edit the status, no Message or Call
	// Recolor shows the row to choose the name's color; ColorIndex is the
	// one chosen now (-1 automatic).
	Recolor    bool
	ColorIndex int
	NameColor  string // the written hex, if it overrides the palette
	// Ignorable shows Ignore (or Unignore, when Ignored) under the buttons.
	Ignorable, Ignored bool
	// Picture: they have a profile picture, which a click on it enlarges.
	Picture bool
	// Nickname and Note are what the user privately calls them, and a note
	// about them; Noteable allows editing them in the card. With a nickname, Name
	// is their own display name, shown under it.
	Nickname, Note string
	Noteable       bool
}

// ProfileAction is what the card asked for.
type ProfileAction struct {
	Message, Call, Verify, EditStatus bool
	EditNote                          bool
	// OpenPicture: the profile picture was clicked, to see it enlarged.
	OpenPicture bool
	// Ignore and Unignore are explicit, not a toggle: a card may be built
	// twice in a frame, and an action must do the same the second time.
	Ignore, Unignore bool
	// SetColor: the name's color was chosen (Color: an index of the
	// palette, -1 for automatic).
	SetColor  bool
	Color     int
	EditColor bool
}

// ProfileCard is the card a user's avatar or name opens: their picture,
// name, ID, status, trust, and quick actions. A popover on desktops.
func ProfileCard(c *ui.Context, s ProfileSpec, colors *UserColors, now time.Time) (a ProfileAction) {
	p := Of(c)
	card := ui.Column(c.Key("profile:" + s.MXID)).Width(300).MaxWidthPercent(100).Gap(S3)
	card.Children(func() {
		ui.Row(c).Gap(S3).AlignItems(ui.Center).Children(func() {
			av := s.Avatar
			av.Size, av.Name, av.ID, av.Colors, av.Trust = 56, s.Name, s.MXID, colors, s.Trust
			if s.Picture {
				// A picture opens enlarged.
				open := ui.ButtonBase(c.Key("avatar-open")).Radius(RadiusFull).Label("View profile picture").
					Tooltip("View profile picture").Cursor(ui.CursorPointer)
				open.Children(func() { Avatar(c, av) })
				Pressable(open)
				if open.Clicked() {
					a.OpenPicture = true
				}
			} else {
				Avatar(c, av)
			}
			ui.Column(c).MinWidth(0).Gap(1).Children(func() {
				title := s.Name
				if s.Nickname != "" {
					title = s.Nickname
				}
				ui.Text(c, title).FontSize(SizeTitle - 1).FontWeight(WeightSemibold).TextColor(colors.Color(p, s.MXID)).SingleLine()
				if s.Nickname != "" && s.Name != "" && s.Name != s.Nickname {
					ui.Text(c, s.Name).FontSize(SizeSmall).TextColor(p.TextMuted).SingleLine()
				}
				sub := s.MXID
				if s.Pronouns != "" {
					sub += " · " + s.Pronouns
				}
				ui.Text(c, sub).FontSize(SizeSmall).TextColor(p.TextMuted).SingleLine().Selectable()
			})
		})
		if s.Status.Set(now) {
			// The status in a soft bubble, as Discord's profile shows it.
			ui.Row(c).Padding(S2, S3).Radius(RadiusMd).Background(p.BgInset).Children(func() {
				StatusLine(c, s.Status, now, false).Grow(1)
			})
		}

		ProfileDetails(c, s, &a)
		ui.Row(c).Gap(S2).Children(func() {
			if s.Self {
				a.EditStatus = Button(c, Primary, "Edit status", IconSmile).Grow(1).Clicked()
				return
			}
			a.Message = Button(c, Primary, "Message", IconMessage).Grow(1).Clicked()
			a.Call = IconButton(c, Secondary, IconPhone, "Call").Clicked()
		})
		if s.Noteable && !s.Self {
			label := "Add a nickname or note"
			if s.Nickname != "" || s.Note != "" {
				label = "Edit nickname and note"
			}
			ui.Row(c).Justify(ui.Center).Children(func() {
				if Button(c, Ghost, label, IconPencil).Height(26).Clicked() {
					a.EditNote = true
				}
			})
		}
		if s.Ignorable && !s.Self {
			label := "Ignore"
			if s.Ignored {
				label = "Unignore"
			}
			ui.Row(c).Justify(ui.Center).Children(func() {
				if Button(c, Ghost, label, nil).Height(26).Clicked() {
					if s.Ignored {
						a.Unignore = true
					} else {
						a.Ignore = true
					}
				}
			})
		}
	})
	return a
}

// ProfileDetails draws the optional notes, name colours and trust warning
// shared by the profile card and the Rail self profile, without the identity
// header or any status/chat controls.
func ProfileDetails(c *ui.Context, s ProfileSpec, a *ProfileAction) {
	p := Of(c)
	if s.Note != "" {
		ui.Column(c.Key("note")).Gap(1).Padding(S2, S3).Radius(RadiusMd).Background(p.BgInset).Children(func() {
			ui.Text(c, "Your note").FontSize(SizeCaption).FontWeight(WeightMedium).TextColor(p.TextMuted)
			ui.Text(c, s.Note).FontSize(SizeSmall).MaxLines(6)
		})
	}
	if s.Recolor {
		ui.Column(c.Key("recolor")).Gap(S1).Children(func() {
			label, selected := "Custom…", s.ColorIndex
			if s.NameColor != "" {
				label, selected = s.NameColor, -2 // a custom colour is not a preset
			}
			ui.Row(c).Gap(S2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Name colour").FontSize(SizeSmall).TextColor(p.TextMuted).Grow(1).SingleLine()
				a.EditColor = Button(c.Key("custom-colour"), Ghost, label, nil).Label("Custom name colour").Clicked()
			})
			if i, ok := ColorDots(c, selected, s.MXID); ok {
				a.SetColor, a.Color = true, i
			}
		})
	}
	if s.Trust == TrustWarning {
		ui.Row(c).Gap(S2).Padding(S2, S3).Radius(RadiusMd).Background(p.DangerSubtl).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, IconShieldX).Size(16, 16).TextColor(p.Danger)
			ui.Text(c, "Not verified").FontSize(SizeSmall).FontWeight(WeightMedium).TextColor(p.Danger).Grow(1)
			a.Verify = Button(c, Secondary, "Verify", nil).Height(26).Clicked()
		})
	}
}

func privateDetail(c *ui.Context, title, value, add, edit string, disabled bool) bool {
	p := Of(c)
	label := edit
	if value == "" {
		label = add
	}
	b := ui.ButtonBase(c).MinHeight(controlHeight(c)).Radius(RadiusSm).Padding(S1, S2).
		Gap(S2).AlignItems(ui.Center).Justify(ui.Start).Label(label).Disabled(disabled)
	RowFill(c, b, false)
	b.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			if value == "" {
				ui.Text(c, add).FontSize(SizeSmall).TextColor(p.TextMuted)
			} else {
				ui.Text(c, title).FontSize(SizeCaption).TextColor(p.TextMuted)
				ui.Text(c, value).FontSize(SizeSmall).TextColor(p.Text).MaxLines(2)
			}
		})
		ui.Icon(c, IconPencil).Size(14, 14).TextColor(p.TextMuted)
	})
	return b.Clicked()
}
