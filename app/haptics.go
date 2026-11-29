package app

import "github.com/egoist/mygo"

// Haptics, kept to the few moments where a finger gains from feeling them:
// picking a community up to move it, a recording starting or being thrown
// away, and a message that did not send. (Swipe to reply ticks in the kit,
// and a long press is mygo's own.) Phones only: desktops have none. Variables,
// so tests hear them.
var (
	hapticLight = func() { mygo.Haptics.Light() }
	hapticError = func() { mygo.Haptics.Error() }
)

// failStep taps the finger once when one of the user's messages in the room on
// screen fails to send. Those that had failed before the room was opened are
// old news. Called each frame with the room's rows.
func (a *App) failStep(room string, rows []trow) {
	arrived := a.failRoom != room
	if arrived {
		a.failRoom, a.failSeen = room, map[string]bool{}
	}
	me := a.src.Me().ID
	fresh := false
	for i := range rows {
		ev := rows[i].ev
		if ev == nil || ev.Sender != me {
			continue
		}
		if !ev.Failed {
			delete(a.failSeen, ev.ID) // sent again: a second failure is news
		} else if !a.failSeen[ev.ID] {
			a.failSeen[ev.ID] = true
			fresh = true
		}
	}
	if fresh && !arrived {
		hapticError()
	}
}
