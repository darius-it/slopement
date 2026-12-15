package matrix

import (
	"context"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// Whether the user may write in a room is the room's power levels
// (m.room.power_levels): a message uses m.room.message or, in an encrypted
// room, m.room.encrypted. A user needs the level for that type (or
// events_default, 0 unless the room says). An
// announcements room sets events_default high. The levels come with the sync
// as they change, and from the server once when the room is first shown (a
// cache resume does not repeat state); the server has the last word, and a
// refusal on sending is said as the message failing.

// canPost reports whether pl lets user send a message. Pure, for the tests.
func canPost(pl *event.PowerLevelsEventContent, user string, ty event.Type) bool {
	if pl == nil {
		return true // not known: the server decides
	}
	return pl.GetUserLevel(id.UserID(user)) >= pl.GetEventLevel(ty)
}

// onPowerLevels is a room's power levels changing.
func (s *Source) onPowerLevels(ctx context.Context, evt *event.Event) {
	pl, ok := evt.Content.Parsed.(*event.PowerLevelsEventContent)
	if evt.StateKey == nil || *evt.StateKey != "" || !ok || pl == nil {
		return
	}
	room := evt.RoomID.String()
	pl = s.withRoomCreator(ctx, evt.RoomID, pl)
	s.post(func() { s.setPower(room, pl) })
}

// The wire power levels don't list v12 creators. Add the already-known create
// event as mautrix's GetPowerLevels does, without replacing the fresh levels
// or reading the local state database on the UI thread.
func (s *Source) withRoomCreator(ctx context.Context, room id.RoomID, pl *event.PowerLevelsEventContent) *event.PowerLevelsEventContent {
	pl = pl.Clone()
	if pl.CreateEvent == nil && s.cli != nil && s.cli.StateStore != nil {
		pl.CreateEvent, _ = s.cli.StateStore.GetCreate(ctx, room)
	}
	return pl
}

func (s *Source) setPower(room string, pl *event.PowerLevelsEventContent) {
	r := s.roomOf(room)
	r.power, r.powerAsked = pl, true
	r.powerRevision++
	s.updatePosting(r)
}

func (s *Source) updatePosting(r *room) {
	ty := event.EventMessage
	if r.encrypted {
		ty = event.EventEncrypted
	}
	pl := r.power
	if pl != nil && pl.CreateEvent == nil && r.create != nil {
		pl = pl.Clone()
		pl.CreateEvent, r.power = r.create, pl
	}
	cannot := !canPost(pl, s.me.ID, ty)
	// A room is restricted only if an ordinary member cannot post either
	// a plaintext message or the encrypted wire event used by the composer.
	restricted := pl != nil && pl.UsersDefault < pl.GetEventLevel(event.EventMessage) && pl.UsersDefault < pl.GetEventLevel(ty)
	if cannot != r.cannotPost || restricted != r.postingRestricted {
		if !restricted {
			r.resetPinConfirmation()
		}
		r.cannotPost, r.postingRestricted = cannot, restricted
		s.changed()
	}
}

// askPower fetches a room's power levels the first time the room is shown.
func (s *Source) askPower(room string) {
	r, ok := s.rooms[room]
	// The first room can be chosen before the window is attached. Do not
	// start a lookup until its result can be delivered to the UI thread.
	if !ok || r.powerAsked || s.cli == nil || s.update == nil {
		return
	}
	r.powerAsked = true
	revision := r.powerRevision
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var pl event.PowerLevelsEventContent
		err := s.cli.StateEvent(ctx, id.RoomID(room), event.StatePowerLevels, "", &pl)
		var fresh *event.PowerLevelsEventContent
		if err == nil {
			fresh = s.withRoomCreator(ctx, id.RoomID(room), &pl)
		}
		s.post(func() {
			if s.rooms[room] != r || r.powerRevision != revision {
				return // newer sync or room replacement superseded this request
			}
			if err != nil {
				r.powerAsked = false // asked again next time
				return
			}
			s.setPower(room, fresh)
		})
	}()
}
