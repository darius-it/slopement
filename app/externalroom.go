package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"slopement/format"
	"slopement/kit"
	"slopement/model"
)

type externalRoomLink struct {
	raw     string
	host    string
	service string
}

// Suppress automatic URL previews even for malformed declarations, edits,
// and messages we haven't confirmed as the room's pin. A preview may disclose
// an access link without anyone choosing to open it.
func potentialExternalLink(ev model.Event, doc *format.Node) bool {
	if service, _ := format.RoomLinkLabel(strings.TrimPrefix(strings.TrimSpace(ev.Body), "* ")); service != "" {
		return true
	}
	if ev.Formatted != "" && doc != nil {
		service, _ := format.RoomLinkLabel(format.Plain(doc))
		return service != ""
	}
	return false
}

func (a *App) externalRoomLink(r model.Room) externalRoomLink {
	if r.Kind == model.KindDM || !r.PostingRestricted {
		return externalRoomLink{}
	}
	pins, ok := a.src.(model.ConfirmedPins)
	if !ok {
		return externalRoomLink{}
	}
	ev, ok := pins.ConfirmedPin(r.ID)
	if !ok || ev.ID == "" || ev.Room != r.ID || ev.Pending || ev.Failed || ev.Edited || ev.ReplyTo != "" || ev.ThreadRoot != "" ||
		(ev.Kind != model.EventText && ev.Kind != model.EventNotice) || len(ev.Media) != 0 || ev.Location != nil {
		return externalRoomLink{}
	}
	if ignored, ok := a.src.(model.Ignorer); ok && ignored.IsIgnored(ev.Sender) {
		return externalRoomLink{}
	}
	service, raw, host := format.RoomLinkAnchor(a.doc(ev))
	return externalRoomLink{raw: raw, host: host, service: service}
}

func (a *App) externalRoomBar(c *ui.Context, r model.Room) {
	link := a.externalRoomLink(r)
	if link.raw == "" {
		return
	}
	icon, action := kit.IconSpeaker, "Join Jitsi"
	var dataWarning string
	if link.service == "Etherpad" {
		icon, action = kit.IconNotebook, "Open Etherpad"
		dataWarning = "Etherpad stores this pad. Matrix encryption does not protect it."
	}
	key := [4]string{"external-room", r.ID, link.service, link.raw}
	if kit.ExternalRoomBar(c.Key(key), icon, action, link.host, dataWarning) {
		// Dispatch in the click frame; a URL queued alone could outlive its pin.
		c.Services().OpenURL(link.raw)
	}
}
