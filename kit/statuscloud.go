package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/rivo/uniseg"
)

// StatusMark is the first whole emoji for a small status badge. Keep the
// original status intact for labels and editing.
func StatusMark(emoji string) string {
	mark, _, _, _ := uniseg.FirstGraphemeClusterInString(emoji, -1)
	return mark
}

// StatusFooter is the Rail list's fixed action for setting or editing your
// own status. It belongs beside the scrolling list, not over it.
func StatusFooter(c *ui.Context, s Status, now time.Time) ui.Element {
	p := Of(c)
	label, title, details := "Set a status", "Set a status", ""
	active := s.Set(now)
	if active {
		label = "Edit your status: " + statusWords(s)
		title = s.Text
		if title == "" {
			title = "Edit status"
		}
		if !s.Until.IsZero() {
			details = "Until " + untilText(s.Until.Local(), now)
		}
	}
	b := ui.ButtonBase(c.Key("rail-status")).Height(24).MinWidth(0).Gap(S1).
		Radius(RadiusSm).AlignItems(ui.Center).Justify(ui.Start).
		Label(label).Description(details).HasPopup(ui.PopupDialog).FocusRing(true).FocusRingOffset(-2)
	if active {
		tip := statusWords(s)
		if details != "" {
			tip += " · " + details
		}
		b.Tooltip(tip)
	}
	RowFill(c, b, false)
	b.Children(func() {
		if active && s.Emoji != "" {
			ui.Box(c).Size(14, 14).Shrink(0).Center().Clip().AccessHidden(true).Children(func() {
				ui.Text(c, StatusMark(s.Emoji)).FontSize(SizeCaption).SingleLine()
			})
		}
		ui.Text(c, title).Grow(1).MinWidth(0).FontSize(SizeSmall).TextColor(p.TextMuted).
			SingleLine().Ellipsis("…").AccessHidden(true)
	})
	return b
}
