package matrix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"slopement/model"
)

// LoadMedia downloads an attachment from the homeserver's media repo and
// decrypts it when it is an encrypted one, off the UI thread; done gets
// the plain bytes.
func (s *Source) LoadMedia(m model.Media, done func([]byte, error)) {
	s.LoadMediaBounded(m, 0, done)
}

func (s *Source) LoadMediaBounded(m model.Media, limit int64, done func([]byte, error)) {
	cli := s.cli
	if cli == nil {
		done(nil, errors.New("not connected"))
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		uri, err := id.ParseContentURI(m.URL)
		if err != nil {
			done(nil, fmt.Errorf("media address: %w", err))
			return
		}
		var data []byte
		if m.Square > 0 {
			data = thumbnailBytes(ctx, cli, uri, m.Square) // nil: the server would not; take the whole file
		}
		if data == nil {
			if limit > 0 {
				var body io.ReadCloser
				if resp, downloadErr := cli.Download(ctx, uri); downloadErr != nil {
					err = downloadErr
				} else {
					body = resp.Body
					defer body.Close()
					data, err = io.ReadAll(io.LimitReader(body, limit+1))
				}
			} else {
				data, err = cli.DownloadBytes(ctx, uri)
			}
			if err != nil {
				done(nil, fmt.Errorf("downloading: %w", err))
				return
			}
		}
		if limit > 0 && int64(len(data)) > limit {
			done(nil, errors.New("media exceeds playback size limit"))
			return
		}
		if m.Secret != "" {
			if err := decryptMedia(data, m.Secret); err != nil {
				done(nil, err)
				return
			}
		}
		done(data, nil)
	}()
}

func decryptMedia(data []byte, secret string) error {
	var info event.EncryptedFileInfo
	if err := json.Unmarshal([]byte(secret), &info); err != nil {
		return fmt.Errorf("attachment key: %w", err)
	}
	if err := info.DecryptInPlace(data); err != nil {
		return fmt.Errorf("decrypting: %w", err)
	}
	return nil
}

func (s *Source) LoadReplyThumbnail(m model.Media, limit int64, done func([]byte, error)) {
	cli := s.cli
	if cli == nil {
		done(nil, errNotConnected)
		return
	}
	uri, err := id.ParseContentURI(m.URL)
	if err != nil || !uri.IsValid() || limit <= 0 || m.Spoiler ||
		(m.Secret == "" && m.Square <= 0) || (m.Secret != "" && m.Size > limit) {
		done(nil, model.ErrReplyThumbnailUnavailable)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var url string
		if m.Secret == "" {
			side := strconv.Itoa(m.Square)
			url = cli.BuildURLWithQuery(mautrix.ClientURLPath{"v1", "media", "thumbnail", uri.Homeserver, uri.FileID},
				map[string]string{"width": side, "height": side, "method": "crop", "animated": "false"})
		} else {
			// The homeserver cannot resize ciphertext; allow only a bounded
			// read of this MXC and decrypt it off the UI thread.
			url = cli.BuildClientURL("v1", "media", "download", uri.Homeserver, uri.FileID)
		}
		data, err := homeserverMediaRequest(ctx, cli, mautrix.FullRequest{
			URL: url, ResponseSizeLimit: limit, MaxAttempts: 1,
		}, false)
		if err != nil {
			var httpErr mautrix.HTTPError
			if errors.Is(err, mautrix.ErrResponseTooLong) || errors.Is(err, mautrix.ErrBodyReadReachedLimit) ||
				(errors.As(err, &httpErr) && httpErr.Response != nil &&
					httpErr.Response.StatusCode >= 300 && httpErr.Response.StatusCode < 500 &&
					!httpErr.IsStatus(http.StatusUnauthorized) && !httpErr.IsStatus(http.StatusRequestTimeout) &&
					!httpErr.IsStatus(http.StatusTooManyRequests)) {
				err = model.ErrReplyThumbnailUnavailable
			}
			done(nil, err)
			return
		}
		if m.Secret != "" && decryptMedia(data, m.Secret) != nil {
			done(nil, model.ErrReplyThumbnailUnavailable)
			return
		}
		done(data, nil)
	}()
}

var _ model.ReplyThumbnailLoader = (*Source)(nil)

// NotificationThumbnail never falls back to downloading the original: a
// slow or missing avatar should not hold up a notification.
func (s *Source) NotificationThumbnail(url string, done func([]byte)) {
	cli := s.cli
	uri, err := id.ParseContentURI(url)
	if err != nil || cli == nil {
		done(nil)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		data := thumbnailBytes(ctx, cli, uri, 96)
		done(data)
	}()
}

var _ model.NotificationThumbnailer = (*Source)(nil)

// thumbnailBytes is a square, cropped thumbnail from the media repo, or
// nil when it cannot be had.
func thumbnailBytes(ctx context.Context, cli *mautrix.Client, uri id.ContentURI, side int) []byte {
	resp, err := cli.DownloadThumbnail(ctx, uri, side, side, mautrix.DownloadThumbnailExtra{Method: "crop"})
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || len(b) == 0 {
		return nil
	}
	return b
}

var _ model.MediaLoader = (*Source)(nil)
