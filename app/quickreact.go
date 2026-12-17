package app

import (
	"slices"
	"strconv"
	"time"

	"slopement/kit"
	"slopement/model"
)

// quickSlots is how many emoji the hover toolbar offers to react with at once.
const quickSlots = 3

// quickReactions are the emoji the hover toolbar offers: the ones the user
// reacts with most often, then the usual ones to fill the places.
func (a *App) quickReactions() []string {
	var out []string
	if a.pick != nil {
		out = a.pick.TopReactions(quickSlots)
	}
	for _, k := range kit.QuickReactions {
		if len(out) < quickSlots && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// react counts adds reported by the source, not the row's snapshot. A target
// can leave the visible timeline while the picker is open.
func (a *App) react(room, eventID, key string) {
	if a.src.React(room, eventID, key) && a.pick != nil {
		a.pick.UsedReaction(key)
	}
}

// callLineText is the words of a call's line: what happened, and for an ended
// call how long it lasted ("The call ended · 12 min").
func callLineText(ev model.Event) string {
	if ev.Call == nil || !ev.Call.Ended || ev.Call.Duration <= 0 {
		return ev.Body
	}
	return ev.Body + " · " + callLength(ev.Call.Duration)
}

// callLength is a call's length in words: under a minute, "7 min", "1 h 5 min".
func callLength(d time.Duration) string {
	mins := int(d.Round(time.Minute) / time.Minute)
	switch {
	case d < time.Minute:
		return "under a minute"
	case mins < 60:
		return strconv.Itoa(mins) + " min"
	case mins%60 == 0:
		return strconv.Itoa(mins/60) + " h"
	}
	return strconv.Itoa(mins/60) + " h " + strconv.Itoa(mins%60) + " min"
}
