package matrix

import (
	"bytes"
	"context"
	"image"
	_ "image/gif" // decoders for the dimensions of what is sent
	_ "image/jpeg"
	_ "image/png"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/attachment"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// maxUpload is the largest file the app sends: it holds the file in memory
// (and, in an encrypted room, a second copy to encrypt).
const maxUpload = 50 << 20

// SendFile uploads a file to the media repo and sends it to a room as an
// image, video, audio or file message. In an encrypted room the file is
// encrypted first and its key travels in the (encrypted) message, as every
// client does. It shows at once, pending; the sync's echo lands on the same
// message, and a failure — too large, the server refusing — marks it.
func (s *Source) SendFile(room string, f model.File, replyTo string) {
	if s.cli == nil || len(f.Data) == 0 {
		return
	}
	mimeType := f.Mime
	if mimeType == "" {
		mimeType = mime.TypeByExtension(strings.ToLower(filepath.Ext(f.Name)))
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(f.Data)
	}
	if i := strings.Index(mimeType, ";"); i >= 0 {
		mimeType = strings.TrimSpace(mimeType[:i])
	}
	info := &event.FileInfo{MimeType: mimeType, Size: len(f.Data)}
	msgType := event.MsgFile
	media := model.Media{Kind: model.MediaFile, Name: f.Name, Size: int64(len(f.Data)), Mime: mimeType}
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		msgType, media.Kind = event.MsgImage, model.MediaImage
		if mimeType == "image/gif" {
			media.Kind = model.MediaGIF
		}
		if len(f.Data) <= 12<<20 {
			media.Local = f.Data // shown while it uploads
		}
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(f.Data)); err == nil {
			info.Width, info.Height = cfg.Width, cfg.Height
			media.W, media.H = cfg.Width, cfg.Height
		}
	case strings.HasPrefix(mimeType, "video/"):
		msgType, media.Kind = event.MsgVideo, model.MediaVideo
	case strings.HasPrefix(mimeType, "audio/"):
		msgType = event.MsgAudio
	}

	r, ok := s.rooms[room]
	if !ok {
		return
	}
	encrypted := r.encrypted
	txn := s.cli.TxnID()
	local := localPrefix + txn
	pending := model.Event{ID: local, Room: room, Sender: s.me.ID, Time: time.Now(), Kind: model.EventMedia,
		Body: f.Name, Media: []model.Media{media}, ReplyTo: replyTo, Pending: true, Uploading: true}
	limit := s.sendLimit() // the server's, when it has said it

	content := &event.MessageEventContent{MsgType: msgType, Body: f.Name, FileName: f.Name, Info: info}
	if strings.TrimSpace(f.Caption) != "" {
		// A caption is the body, beside the file's own name (Matrix 1.10).
		words := s.messageContent(room, f.Caption)
		content.Body, content.FormattedBody, content.Format, content.Mentions = words.Body, words.FormattedBody, words.Format, words.Mentions
		pending.Body, pending.Formatted, pending.Plain = words.Body, words.FormattedBody, words.FormattedBody == ""
	}
	voiceContent(content, f.Voice)
	if replyTo != "" {
		content.RelatesTo = (&event.RelatesTo{}).SetReplyTo(id.EventID(replyTo))
	}
	send := s.sendOf(room, txn, event.EventMessage, func() any { return content })
	s.queueSend(room, pending, &outgoing{timeout: 5 * time.Minute, send: func(ctx context.Context) (string, error) {
		if int64(len(f.Data)) > limit {
			return "", refusal(tooLargeText(limit))
		}
		if !encrypted && s.cli.Crypto != nil {
			// The room may have become encrypted while the file waited: it must
			// not go up, or stay, in the clear.
			on, err := s.cli.StateStore.IsEncrypted(ctx, id.RoomID(room))
			if err != nil {
				return "", err
			}
			if encrypted = on; on {
				content.URL = ""
			}
		}
		if content.URL == "" && content.File == nil { // else it went up in an earlier try
			if err := s.uploadFor(ctx, room, local, f.Data, mimeType, encrypted, content); err != nil {
				return "", err
			}
		}
		return send(ctx)
	}})
}

// uploadFor puts a file on the media repo for the message local of a room,
// encrypted for an encrypted one, and names it in the message's content.
func (s *Source) uploadFor(ctx context.Context, room, local string, data []byte, mimeType string, encrypted bool, content *event.MessageEventContent) error {
	upload, uploadType := data, mimeType
	var enc *attachment.EncryptedFile
	if encrypted {
		enc = attachment.NewEncryptedFile()
		upload, uploadType = enc.Encrypt(data), "application/octet-stream"
	}
	s.post(func() { s.roomOf(room).beginUpload(local) })
	body := &progressBody{Reader: bytes.NewReader(upload), report: func(done float32) {
		s.post(func() { s.roomOf(room).setUpload(local, done) })
	}}
	resp, err := s.cli.UploadMedia(ctx, mautrix.ReqUploadMedia{Content: body, ContentLength: int64(len(upload)), ContentType: uploadType})
	if err != nil {
		return err
	}
	s.post(func() { s.roomOf(room).endUpload(local) })
	uri := id.ContentURIString(resp.ContentURI.String())
	if enc != nil {
		content.File = &event.EncryptedFileInfo{EncryptedFile: *enc, URL: uri}
	} else {
		content.URL = uri
	}
	return nil
}

// voiceContent marks an audio message as a voice message (MSC3245) with its
// length and waveform (MSC1767), as Element and the other clients write them:
// they show it with a waveform and a play button, not as a file. Nothing for a
// message that is not one.
func voiceContent(c *event.MessageEventContent, v *model.VoiceNote) {
	if v == nil || c.MsgType != event.MsgAudio {
		return
	}
	ms := int(v.Duration / time.Millisecond)
	c.Info.Duration = ms
	c.MSC3245Voice = &event.MSC3245Voice{}
	c.MSC1767Audio = &event.MSC1767Audio{Duration: ms, Waveform: v.Waveform}
}

var _ model.Uploader = (*Source)(nil)
