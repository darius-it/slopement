package matrix

import (
	"context"
	"net/http"
	"strings"
	"time"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// SendSticker sends a sticker as an m.sticker event. A picture's bytes are
// uploaded first (unencrypted, as clients send stickers: it is a public
// picture, and m.sticker carries a plain url); one that is already an mxc://
// (a pack's) is sent as it is. It shows at once, pending, and a failure marks
// it.
func (s *Source) SendSticker(room string, st model.Sticker, replyTo string) {
	_, ok := s.rooms[room]
	if s.cli == nil || !ok || (len(st.Data) == 0 && st.URL == "") {
		return
	}
	mimeType := st.Mime
	if i := strings.Index(mimeType, ";"); i >= 0 {
		mimeType = strings.TrimSpace(mimeType[:i])
	}
	if mimeType == "" && len(st.Data) > 0 {
		mimeType = http.DetectContentType(st.Data)
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	body := st.Body
	if body == "" {
		body = "Sticker"
	}
	media := model.Media{Kind: model.MediaImage, Name: body, Mime: mimeType, W: st.W, H: st.H, Sticker: true, URL: st.URL}
	if mimeType == "image/gif" {
		media.Kind = model.MediaGIF
	}
	if len(st.Data) > 0 && len(st.Data) <= 12<<20 {
		media.Local = st.Data
	}
	txn := s.cli.TxnID()
	shown := model.Event{ID: localPrefix + txn, Room: room, Sender: s.me.ID, Time: time.Now(), Kind: model.EventMedia,
		Body: body, Media: []model.Media{media}, ReplyTo: replyTo, Pending: true}
	content := &event.MessageEventContent{Body: body, URL: id.ContentURIString(st.URL),
		Info: &event.FileInfo{MimeType: mimeType, Width: st.W, Height: st.H, Size: len(st.Data)}}
	if replyTo != "" {
		content.RelatesTo = (&event.RelatesTo{}).SetReplyTo(id.EventID(replyTo))
	}
	send := s.sendOf(room, txn, event.EventSticker, func() any { return content })
	s.queueSend(room, shown, &outgoing{timeout: 2 * time.Minute, send: func(ctx context.Context) (string, error) {
		if content.URL == "" { // else it is up already, from the pack or an earlier try
			if len(st.Data) > maxUpload {
				return "", refusal("Too large to send (over 50 MB)")
			}
			resp, err := s.cli.UploadBytes(ctx, st.Data, mimeType)
			if err != nil {
				return "", err
			}
			content.URL = id.ContentURIString(resp.ContentURI.String())
		}
		return send(ctx)
	}})
}

var _ model.StickerSender = (*Source)(nil)
