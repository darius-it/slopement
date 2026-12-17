package matrix

import (
	"context"
	"sort"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

var _ model.EditHistorian = (*Source)(nil)

// MessageEdits fetches replacements on demand rather than keeping old copies
// of all edited messages on disk. Only the original sender can replace it.
func (s *Source) MessageEdits(room, eventID string, done func([]model.MessageVersion, string)) {
	if s.cli == nil {
		done(nil, "Not signed in.")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		roomID, target := id.RoomID(room), id.EventID(eventID)
		original, err := s.cli.GetEvent(ctx, roomID, target)
		if err != nil {
			s.post(func() { done(nil, "Could not load the original message: "+plain(err)) })
			return
		}
		msg := s.historyMessage(ctx, roomID, original)
		if msg == nil || msg.Body == "" {
			s.post(func() { done(nil, "The original message is unavailable or cannot be decrypted.") })
			return
		}
		reply := msg.RelatesTo != nil && msg.RelatesTo.GetNonFallbackReplyTo() != ""
		body := msg.Body
		if reply {
			body = stripReplyFallback(body)
		}
		originalVersion := model.MessageVersion{Body: body, Time: time.UnixMilli(original.Timestamp)}
		replacements, note := s.messageReplacements(ctx, roomID, target, original.Sender, reply)
		versions := append([]model.MessageVersion{originalVersion}, replacements...)
		s.post(func() { done(versions, note) })
	}()
}

func (s *Source) historyMessage(ctx context.Context, roomID id.RoomID, e *event.Event) *event.MessageEventContent {
	if e == nil || e.Unsigned.RedactedBecause != nil {
		return nil
	}
	e.RoomID = roomID
	if err := e.Content.ParseRaw(e.Type); err != nil {
		return nil
	}
	if e.Type == event.EventEncrypted {
		if s.helper == nil {
			return nil
		}
		e = s.decryptFetched(ctx, e)
	}
	if e == nil || e.Type != event.EventMessage || e.Unsigned.RedactedBecause != nil {
		return nil
	}
	return e.Content.AsMessage()
}

func (s *Source) messageReplacements(ctx context.Context, roomID id.RoomID, target id.EventID, sender id.UserID, reply bool) ([]model.MessageVersion, string) {
	req := &mautrix.ReqGetRelations{RelationType: event.RelReplace, Dir: mautrix.DirectionBackward, Limit: 50}
	var versions []model.MessageVersion
	seen := make(map[id.EventID]bool)
	note := ""
	for page := 0; page < 4; page++ {
		resp, err := s.cli.GetRelations(ctx, roomID, target, req)
		if err != nil {
			note = "Could not load all edits: " + plain(err)
			break
		}
		for _, e := range resp.Chunk {
			if e == nil || e.Sender != sender || e.ID == "" || seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			msg := s.historyMessage(ctx, roomID, e)
			if msg == nil {
				note = "Some edits were unavailable or could not be decrypted."
				continue
			}
			editedID, body, _, ok := editOf(msg)
			if ok && editedID == target.String() {
				if reply && msg.NewContent.RelatesTo != nil && msg.NewContent.RelatesTo.GetNonFallbackReplyTo() != "" {
					body = stripReplyFallback(body)
				}
				versions = append(versions, model.MessageVersion{Body: body, Time: time.UnixMilli(e.Timestamp)})
			}
		}
		if resp.NextBatch == "" {
			break
		}
		if page == 3 || resp.NextBatch == req.From {
			note = "Some older edits are not shown."
			break
		}
		req.From = resp.NextBatch
	}
	sort.SliceStable(versions, func(i, j int) bool { return versions[i].Time.Before(versions[j].Time) })
	return versions, note
}
