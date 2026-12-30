package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"slopement/format"
	"slopement/kit"
	"slopement/model"
)

// Do not disclose access links to preview providers, even in malformed or
// unconfirmed declarations, or in the fallback text of an edit.
func potentialEtherpadLink(ev model.Event, doc *format.Node) bool {
	if _, ok := format.EtherpadLabel(strings.TrimPrefix(strings.TrimSpace(ev.Body), "* ")); ok {
		return true
	}
	if ev.Formatted != "" && doc != nil {
		_, ok := format.EtherpadLabel(strings.TrimPrefix(strings.TrimSpace(format.Plain(doc)), "* "))
		return ok
	}
	return false
}

func (a *App) etherpadBar(c *ui.Context, r model.Room) {
	if r.Kind == model.KindDM || !r.PostingRestricted || !a.showingRoom(r.ID) || a.detached {
		return
	}
	pins, ok := a.src.(model.ConfirmedPins)
	if !ok {
		return
	}
	ev, ok := pins.ConfirmedPin(r.ID)
	if !ok || ev.ID == "" || ev.Room != r.ID || ev.Pending || ev.Failed || ev.Edited || ev.ReplyTo != "" || ev.ThreadRoot != "" ||
		(ev.Kind != model.EventText && ev.Kind != model.EventNotice) || len(ev.Media) != 0 || ev.Location != nil {
		return
	}
	if ignored, ok := a.src.(model.Ignorer); ok && ignored.IsIgnored(ev.Sender) {
		return
	}
	raw, host := format.EtherpadAnchor(a.doc(ev))
	if raw == "" {
		return
	}
	key := [4]string{"etherpad", r.ID, ev.ID, raw}
	if kit.EtherpadBar(c.Key(key), host) {
		// Dispatch in the click frame; a URL queued alone could outlive its pin.
		c.Services().OpenURL(raw)
	}
}
