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

// StatusFooterDetails gives the identity trigger the unabridged status for
// its accessible description and tooltip.
func StatusFooterDetails(s Status, now time.Time) string {
	if !s.Set(now) {
		return "Set a status"
	}
	text := statusWords(s)
	if !s.Until.IsZero() {
		text += " · Until " + untilText(s.Until.Local(), now)
	}
	return text
}

// StatusFooter draws the compact second line of the Rail account button.
func StatusFooter(c *ui.Context, s Status, now time.Time) {
	p := Of(c)
	title := "Set a status"
	active := s.Set(now)
	if active {
		title = s.Text
		if title == "" {
			title = "Edit status"
		}
	}
	ui.Row(c).MinWidth(0).Gap(S1).AlignItems(ui.Center).Children(func() {
		if active && s.Emoji != "" {
			ui.Box(c).Size(14, 14).Shrink(0).Center().Clip().AccessHidden(true).Children(func() {
				ui.Text(c, StatusMark(s.Emoji)).FontSize(SizeCaption).SingleLine()
			})
		}
		ui.Text(c, title).Grow(1).MinWidth(0).FontSize(SizeSmall).TextColor(p.TextMuted).
			SingleLine().Ellipsis("…").AccessHidden(true)
	})
}
