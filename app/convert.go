package app

import (
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/embeds"
	"slopement/format"
	"slopement/kit"
	"slopement/model"
)

// Conversions from the model to the kit's view data. The kit knows nothing
// of the model, and the model nothing of the kit.

func presence(p model.Presence) kit.Presence {
	switch p {
	case model.Online:
		return kit.PresenceOnline
	case model.Away:
		return kit.PresenceAway
	}
	return kit.PresenceNone
}

func trust(t model.Trust) kit.Trust {
	switch t {
	case model.TrustVerified:
		return kit.TrustVerified
	case model.TrustWarning:
		return kit.TrustWarning
	}
	return kit.TrustUnknown
}

func status(s model.Status) kit.Status {
	return kit.Status{Emoji: s.Emoji, Text: s.Text, Until: s.Until}
}

func (a *App) avatar(p model.Person, size float32) kit.AvatarSpec {
	spec := kit.AvatarSpec{Name: p.Name, ID: p.ID, Size: size, Presence: presence(p.Presence), Colors: &a.colors,
		Image: a.avatarPic(p.Avatar)}
	if strings.HasPrefix(p.Avatar, "mxc://") {
		// "Animate profile pictures": a GIF picture plays always with the
		// setting on, otherwise while the pointer is on it (and in the
		// profile card). Its file is fetched only when it would play.
		url := p.Avatar
		spec.Animate = a.prefs.animatedAvatars
		spec.Anim = a.avatarAnims[url]
		spec.WantAnim = func() { a.wantAvatarAnim(url) }
	}
	return spec
}

func (a *App) kitPerson(p model.Person) kit.Person {
	return kit.Person{ID: p.ID, Name: a.shownName(p), Avatar: a.avatar(p, 0), Presence: presence(p.Presence),
		Status: status(p.Status), LastSeen: p.LastSeen}
}

// bridgeMarks are what a bridge's puppet users carry in their IDs: an
// appservice's users are @_discord_123, @whatsapp_49151…, @telegram_… .
var bridgeMarks = []string{"_discord", "discord_", "_telegram", "telegram_", "_whatsapp", "whatsapp_", "_signal", "signal_",
	"_slack", "slack_", "_irc", "irc_", "_facebook", "facebook_", "_instagram", "instagram_", "_twitter", "twitter_",
	"_gmessages", "gmessages_", "_googlechat", "googlechat_", "_meta", "bridge"}

type contactFilter uint8

const (
	contactLocal        contactFilter = 0
	contactOther        contactFilter = 1 << 0
	contactBridged      contactFilter = 1 << 1
	contactFilterStates               = (contactOther | contactBridged) + 1
)

// contactKind uses the existing appservice naming conventions, not a
// definitive bridge detector. Recognized puppets belong to the bridge
// category even when their Matrix ID uses a different homeserver.
func contactKind(mxid, home string) contactFilter {
	user := strings.TrimPrefix(strings.ToLower(mxid), "@")
	local, server, _ := strings.Cut(user, ":")
	if strings.HasPrefix(local, "_") {
		return contactBridged
	}
	for _, m := range bridgeMarks {
		if strings.Contains(local, m) {
			return contactBridged
		}
	}
	if home != "" && server != home {
		return contactOther
	}
	return contactLocal
}

func (a *App) contactHome() string {
	_, home, _ := strings.Cut(strings.ToLower(a.src.Me().ID), ":")
	return home
}

func (a *App) peopleFilters() (filters contactFilter) {
	if a.peopleOther {
		filters |= contactOther
	}
	if a.peopleBridged {
		filters |= contactBridged
	}
	return filters
}

func (filters contactFilter) includes(kind contactFilter) bool { return filters&kind == kind }

// contactsFor builds People cards only for contacts enabled by the filter.
// A frame can ask with different filters before and after an input event.
func (a *App) contactsFor(filters contactFilter) (out []kit.Person) {
	if a.fc.on && a.fc.contactsOK[filters] {
		return a.fc.contacts[filters]
	}
	defer func() {
		if a.fc.on {
			a.fc.contacts[filters], a.fc.contactsOK[filters] = out, true
		}
	}()
	// When the user last chatted with each person: the last activity of
	// their DM.
	lastChat := map[string]time.Time{}
	for _, r := range a.roomList() {
		if r.Kind == model.KindDM && r.Partner != "" && r.LastActivity.After(lastChat[r.Partner]) {
			lastChat[r.Partner] = r.LastActivity
		}
	}
	home := a.contactHome()
	for _, p := range a.src.People() {
		if !p.Contact || !filters.includes(contactKind(p.ID, home)) {
			continue
		}
		kp := a.kitPerson(p)
		kp.LastChat = lastChat[p.ID]
		out = append(out, kp)
	}
	return out
}

func (a *App) profile(id string) *kit.ProfileSpec {
	p, _ := a.src.Person(id)
	av := a.avatar(p, 0)
	av.Animate = true // in the profile card a GIF picture plays
	spec := &kit.ProfileSpec{Name: p.Name, MXID: p.ID, Avatar: av, Status: status(p.Status),
		Trust: trust(p.Trust), Pronouns: p.Pronouns, Self: p.ID == a.src.Me().ID,
		Recolor: p.ID != "", ColorIndex: a.colorOf(p.ID), NameColor: a.colors.Custom[p.ID], Picture: strings.HasPrefix(p.Avatar, "mxc://")}
	if ig, ok := a.src.(model.Ignorer); ok {
		spec.Ignorable, spec.Ignored = true, ig.IsIgnored(p.ID)
	}
	if _, ok := a.src.(model.PrivateNotes); ok {
		n := a.noteOf(p.ID)
		spec.Noteable, spec.Nickname, spec.Note = true, n.Nick, n.Note
	}
	return spec
}

// fullTime is a moment in full, for a tooltip: "Sunday 7th October, 12:02",
// with the year when it is not this one ("… October 2024, 12:02").
func fullTime(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	day := t.Day()
	suffix := "th"
	if day%100 < 11 || day%100 > 13 {
		switch day % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	s := t.Format("Monday ") + strconv.Itoa(day) + suffix + t.Format(" January")
	if t.Year() != now.Year() {
		s += t.Format(" 2006")
	}
	return s + t.Format(", 15:04")
}

// timeLabel is a room row's time: 14:02, Yesterday, Mon, 12 Nov.
func timeLabel(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.Sub(t) < 48*time.Hour && now.AddDate(0, 0, -1).Day() == d1:
		return "Yesterday"
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Mon")
	}
	return t.Format("2 Jan")
}

// dayLabel is a date separator's: Today, Yesterday, Monday 17 November.
func dayLabel(t, now time.Time) string {
	switch timeLabel(t, now) {
	case t.Format("15:04"):
		return "Today"
	case "Yesterday":
		return "Yesterday"
	}
	return t.Format("Monday 2 January")
}

// isChannel uses space membership too: Matrix classifies small rooms as
// groups even when they're channels in a space.
func isChannel(r model.Room) bool {
	return r.Kind != model.KindDM && (r.Kind == model.KindRoom || r.Community != "")
}

// row is a room as a row of a list: a DM shows its partner's presence and
// status; other rooms have a square avatar.
func (a *App) row(r model.Room) kit.RoomRowData {
	d := kit.RoomRowData{ID: r.ID, Name: r.Name, Preview: r.Preview, Time: timeLabel(r.LastActivity, a.now),
		Unread: r.Unread, Mention: r.Mentions, Muted: r.Muted, Fav: r.Favourite, Call: r.Call, Encrypted: r.Encrypted,
		LocalUnread: a.hasMessageUnread(r.ID),
		Avatar:      kit.AvatarSpec{Name: r.Name, ID: r.ID, Square: r.Kind != model.KindDM, Colors: &a.colors}, Channel: isChannel(r)}
	avatarURL := r.Avatar
	if r.Kind == model.KindDM {
		avatarURL = ""
		if p, ok := a.person(r.Partner); ok {
			d.Avatar.ID, d.Avatar.Presence = p.ID, presence(p.Presence)
			avatarURL = p.Avatar
			if p.Status.Set(a.now) {
				d.Status = status(p.Status)
			}
		}
	}
	if avatarURL != "" {
		d.Avatar.Image = a.avatars[avatarURL]
		if d.Avatar.Image == nil {
			d.LoadAvatar = func() *ui.Bitmap { return a.avatarPic(avatarURL) }
		}
	}
	if len(r.Typing) > 0 {
		d.Typing = r.Typing[0] + " is typing…"
	}
	return d
}

func (a *App) menuState(r model.Room) kit.RoomMenuState {
	_, canRename := a.src.(model.PrivateRoomNames)
	return kit.RoomMenuState{Muted: r.Muted, MutedUntil: r.MutedUntil, Favourite: r.Favourite, LowPrio: r.LowPriority,
		Unread: r.Unread > 0 || r.Mentions > 0, Level: int(r.Notify), CanRename: canRename}
}

// pollData is a poll as the kit's card shows it.
func (a *App) pollData(id string, p model.Poll, mine bool) *kit.PollData {
	me := a.src.Me().ID
	pd := &kit.PollData{ID: id, Question: p.Question, Multiple: p.Multiple, Hidden: p.Hidden, Ends: p.Ends, Ended: p.Ended,
		Mine: mine, Colors: &a.colors}
	for _, an := range p.Answers {
		ka := kit.PollAnswer{Text: an.Text, Votes: len(an.Voters)}
		for _, v := range an.Voters {
			if v == me {
				ka.Mine = true
				continue
			}
			p, _ := a.person(v)
			ka.Voters = append(ka.Voters, kit.PollVoter{ID: v, Name: p.Name})
		}
		pd.Answers = append(pd.Answers, ka)
	}
	return pd
}

// doc parses an event's Markdown once (and again only if it changes).
// doc is what a message says, as the tree the timeline draws. A message
// that came with HTML is drawn from it — the formatting its sender wrote, a
// list's bullets and all, whichever client wrote it; one that came without is
// plain text, shown as typed (its links still links); only an event that says
// neither (the mock's) is Markdown.
func (a *App) doc(ev model.Event) *format.Node {
	key := ev.Body
	if ev.Formatted != "" {
		key = "html:" + ev.Formatted
	} else if ev.Plain {
		key = "plain:" + ev.Body
	}
	// An emote ("/me waves") reads as "* Mira waves": the sender's name leads.
	actor := ""
	if ev.Kind == model.EventEmote {
		p, _ := a.person(ev.Sender)
		if actor = p.Name; actor == "" {
			actor = ev.Sender
		}
		key = "emote:" + actor + ":" + key
	}
	if d, ok := a.docs[ev.ID]; ok && d.body == key {
		return d.doc
	}
	var n *format.Node
	switch {
	case actor != "" && ev.Formatted != "":
		n = format.ParseHTML("<em>" + html.EscapeString(actor) + "</em> " + ev.Formatted)
	case actor != "":
		n = format.ParsePlain("* " + actor + " " + ev.Body)
	case ev.Formatted != "":
		n = format.ParseHTML(ev.Formatted)
	case ev.Plain:
		n = format.ParseEtherpad(ev.Body)
		if n == nil {
			n = format.ParsePlain(ev.Body)
		}
	default:
		n = format.Parse(ev.Body)
	}
	a.docs[ev.ID] = parsed{key, n}
	return n
}

type parsed struct {
	body string
	doc  *format.Node
}

// locationSpec is the card of a shared place, or nil. "Open in maps" goes to
// OpenStreetMap, which needs no account and is shown the place only if the
// user follows the link.
func (a *App) locationSpec(ev model.Event) *kit.LocationSpec {
	l := ev.Location
	if l == nil {
		return nil
	}
	lat := strconv.FormatFloat(l.Lat, 'f', 5, 64)
	lon := strconv.FormatFloat(l.Lon, 'f', 5, 64)
	return &kit.LocationSpec{
		ID:          ev.ID,
		Title:       l.Description,
		Coordinates: strconv.FormatFloat(l.Lat, 'f', 4, 64) + ", " + strconv.FormatFloat(l.Lon, 'f', 4, 64),
		URL:         "https://www.openstreetmap.org/?mlat=" + lat + "&mlon=" + lon + "#map=16/" + lat + "/" + lon,
		Map:         a.mapPicture(l), // nil unless the user allowed maps and it has been fetched
	}
}

// fileSpec is the card of a message that is a file (a document, audio), or
// nil.
func (a *App) fileSpec(ev model.Event) *kit.FileSpec {
	for _, m := range ev.Media {
		if m.Kind == model.MediaFile {
			return &kit.FileSpec{Name: m.Name, Size: sizeLabel(int(m.Size)), Progress: uploadProgress(ev)}
		}
	}
	return nil
}

// uploadProgress is how far the message's file is on its way, as the kit's
// media and file cards take it: negative when nothing is being uploaded.
func uploadProgress(ev model.Event) float32 {
	if !ev.Uploading {
		return -1
	}
	return ev.Uploaded
}

// content fills a message's body, media and embeds: a message that is
// only a GIF link shows as the GIF; a YouTube link gets its card.
func (a *App) content(ev model.Event) (doc *format.Node, media []kit.MediaSpec, yt *kit.YouTubeSpec) {
	doc = a.doc(ev)
	if potentialEtherpadLink(ev, doc) {
		return doc, nil, nil
	}
	if ev.Kind == model.EventMedia && len(ev.Media) > 0 && strings.TrimSpace(ev.Body) == ev.Media[0].Name {
		doc = nil // the body of a picture or file is its file name: the card or picture says it
	}
	for i, m := range ev.Media {
		if m.Kind == model.MediaFile {
			continue // a file card (fileSpec), not a picture
		}
		spec := kit.MediaSpec{ID: ev.ID + ":" + strconv.Itoa(i), Kind: kit.MediaImage, W: float32(m.W), H: float32(m.H),
			Progress: uploadProgress(ev), Label: m.Name, Spoiler: m.Spoiler}
		saved := m
		spec.Save = func() { a.saveMedia(saved) }
		if m.Kind == model.MediaVideo || m.Kind == model.MediaGIF && strings.HasPrefix(m.Mime, "video/") {
			a.videoTile(&spec, m)
			media = append(media, spec)
			continue
		}
		if isGIFFile(m) {
			// A GIF sent as a file: it plays, looping and muted, as the
			// picker's does — and, with "Animate GIFs" off, holds its first
			// frame.
			spec.Kind, spec.Paused = kit.MediaGIF, !a.prefs.gifAutoplay
			spec.Player = a.gifPlayer(m)
			if spec.Player != nil {
				if w, h := spec.Player.Size(); w > 0 && h > 0 {
					spec.W, spec.H = float32(w), float32(h)
				}
			}
		}
		if pl, ok := a.gifs[m.URL]; ok && m.Mime == "image/webp" && m.Kind == model.MediaImage {
			// An animated WebP (found so when its picture was fetched): it plays
			// like a GIF, and holds its first frame with "Animate GIFs" off.
			spec.Kind, spec.Paused, spec.Player = kit.MediaGIF, !a.prefs.gifAutoplay, pl
		}
		if m.Sticker {
			// A sticker is small, as itself: at most stickerSize a side.
			w, h := spec.W, spec.H
			if w <= 0 || h <= 0 {
				w, h = stickerSize, stickerSize
			}
			s := min(1, stickerSize/max(w, h))
			spec.W, spec.H, spec.Sticker = w*s, h*s, true
		}
		spec.Still = a.still(m)
		if m.Kind == model.MediaImage && !isGIFFile(m) {
			mm := m
			spec.Full = func() ui.ImageSource { return a.fullPic(mm) }
		}
		media = append(media, spec)
	}
	if doc == nil {
		return nil, media, nil // nothing written beside the picture or file: no links to preview
	}
	if e, ok := embeds.SoleMedia(doc); ok {
		gif := embeds.IsGIF(e.MediaURL)
		// With a kind of preview off, the link stays a link.
		if gif && !a.prefs.gifPreviews || e.Kind == embeds.Video && !a.prefs.videoPreviews {
			return doc, media, nil
		}
		m := kit.MediaSpec{ID: ev.ID + ":media", Kind: kit.MediaImage, W: 4, H: 3, Progress: -1, Label: "GIF"}
		if e.Kind == embeds.Video || embeds.Classify(e.MediaURL).Kind == embeds.Video || strings.HasSuffix(strings.SplitN(e.MediaURL, "?", 2)[0], ".mp4") {
			if !a.prefs.videoPreviews {
				return doc, media, nil
			}
			m.Label, m.W, m.H = "Video", 16, 9
			a.videoTile(&m, model.Media{URL: e.MediaURL})
			m.Video.BrowserURL = e.URL // the original link, not a rewritten playback source
			return nil, append([]kit.MediaSpec{m}, media...), nil
		}
		if gif {
			// A placeholder until the GIF loads; then its own size and
			// shape, never cropped. Paused honors "Animate GIFs": the
			// first frame shows, nothing plays.
			m.Kind, m.W, m.H = kit.MediaGIF, 240, 180
			m.Paused = !a.prefs.gifAutoplay
			link := model.Media{URL: e.MediaURL}
			m.Save = func() { a.saveMedia(link) }
			if a.pick != nil {
				url := e.MediaURL
				m.Player = a.pick.Animation(url)
				if m.Player != nil {
					if w, h := m.Player.Size(); w > 0 && h > 0 {
						m.W, m.H = float32(w), float32(h)
					}
				}
				// The star adds it to the picker's favorite GIFs.
				w, h := int(m.W), int(m.H)
				m.Starred = a.pick.FavoriteURL(url)
				m.Star = func(on bool) {
					a.pick.SetFavoriteURL(url, w, h, on)
					if on {
						a.toast = "Added to your favorite GIFs"
					} else {
						a.toast = "Removed from your favorite GIFs"
					}
				}
			}
		}
		return nil, append([]kit.MediaSpec{m}, media...), nil
	}
	if a.prefs.linkPreviews {
		for _, l := range embeds.Links(doc, 3) {
			if e := embeds.Classify(l); e.Kind == embeds.YouTube {
				yt = &kit.YouTubeSpec{ID: e.VideoID, Title: "YouTube video", Channel: "youtube.com", Thumb: embeds.YouTubeThumb(e.VideoID)}
				break
			}
		}
	}
	return doc, media, yt
}

func (a *App) reactions(rs []model.Reaction) []kit.Reaction {
	out := make([]kit.Reaction, len(rs))
	for i, r := range rs {
		const shown = 5
		var people []string
		for _, who := range r.People[:min(shown, len(r.People))] {
			p, _ := a.person(who.Sender)
			name := p.Name
			if name == "" {
				name = who.Sender
			}
			if who.Timestamp != 0 {
				name += " — " + time.UnixMilli(who.Timestamp).Local().Format("02.01.06, 15:04")
			}
			people = append(people, name)
		}
		if extra := len(r.People) - shown; extra > 0 {
			people = append(people, "and "+strconv.Itoa(extra)+" more")
		}
		out[i] = kit.Reaction{Key: r.Key, Count: r.Count, Mine: r.Mine, Details: strings.Join(people, "\n")}
	}
	return out
}

// quote is the event replied to, as the reply's quote.
func (a *App) quote(room, id string) *kit.Quote {
	if id == "" {
		return nil
	}
	for _, ev := range a.src.Timeline(room) {
		if ev.ID == id {
			p, _ := a.person(ev.Sender)
			doc := a.doc(ev)
			q := &kit.Quote{Sender: p.Name, SenderID: p.ID, Body: format.Plain(doc), ID: id, Avatar: a.avatar(p, 16)}
			a.quotePicture(q, ev, doc)
			return q
		}
	}
	return nil
}
