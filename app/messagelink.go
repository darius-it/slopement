package app

import (
	"net/url"
	"strings"
	"time"
	"unicode"

	"maunium.net/go/mautrix/id"
)

// messageLink recognizes only Matrix message permalinks. Split matrix.to's
// escaped fragment before unescaping: an opaque ID may contain a slash or ?.
func messageLink(href string) (room, event string, ok bool) {
	if len(href) > 4096 {
		return "", "", false
	}
	u, err := url.Parse(href)
	if err != nil || u.User != nil {
		return "", "", false
	}
	switch {
	case u.Scheme == "matrix" && u.Fragment == "":
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || q.Has("action") {
			return "", "", false
		}
		m, err := id.ProcessMatrixURI(u)
		if err != nil || m.EventID() == "" {
			return "", "", false
		}
		room, event = m.PrimaryIdentifier(), m.SecondaryIdentifier()
	case u.Scheme == "https" && strings.EqualFold(u.Host, "matrix.to") && u.EscapedPath() == "/" && u.RawQuery == "":
		path, query, _ := strings.Cut(u.EscapedFragment(), "?")
		q, err := url.ParseQuery(query)
		if err != nil || q.Has("action") || !strings.HasPrefix(path, "/") {
			return "", "", false
		}
		r, e, cut := strings.Cut(path[1:], "/")
		if !cut || strings.Contains(e, "/") {
			return "", "", false
		}
		room, _ = url.PathUnescape(r) // url.Parse has already checked fragment escaping
		event, _ = url.PathUnescape(e)
	default:
		return "", "", false
	}
	ok = len(room) > 1 && len(room) <= 255 && (room[0] == '!' || room[0] == '#') &&
		len(event) > 1 && event[0] == '$' && strings.IndexFunc(room+event, unicode.IsControl) < 0
	return room, event, ok
}

// joinedMessageLink resolves only current joined rooms. No directory query,
// join or account selection is implied by clicking a link in a conversation.
func (a *App) joinedMessageLink(href string) (notificationTarget, bool) {
	room, event, ok := messageLink(href)
	if !ok || a.detached {
		return notificationTarget{}, false
	}
	if room[0] == '!' {
		_, ok := a.src.Room(room)
		return notificationTarget{room, event}, ok
	}
	var found string
	for _, r := range a.roomList() {
		if r.Alias != room {
			continue
		}
		if found != "" && found != r.ID {
			return notificationTarget{}, false
		}
		found = r.ID
	}
	return notificationTarget{found, event}, found != ""
}

func (a *App) messageLinkAction(href string) (key string, action func()) {
	to, ok := a.joinedMessageLink(href)
	if !ok {
		return "", nil
	}
	return to.room, func() {
		// The press may outlive an alias change, leave or account switch.
		if current, ok := a.joinedMessageLink(href); ok && current == to {
			a.queueMessageVisit(to, time.Now().Add(jumpSeek))
		}
	}
}
