package matrix

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"

	"slopement/embeds"
	"slopement/model"
)

var errNotConnected = errors.New("not connected")

// LinkPreview asks the homeserver what a page says about itself (its
// OpenGraph title, description and picture). The homeserver fetches the page,
// not this device, so the site never sees the user's address; the link does
// go to the homeserver, which is why previews in encrypted rooms are the
// user's choice.
func (s *Source) LinkPreview(link string, done func(model.Preview, error)) {
	cli := s.cli
	if cli == nil {
		done(model.Preview{}, errNotConnected)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var lp mautrix.RespPreviewURL
		_, err := previewRequest(ctx, cli, mautrix.FullRequest{
			URL:               cli.BuildURLWithQuery(mautrix.ClientURLPath{"v1", "media", "preview_url"}, map[string]string{"url": link}),
			ResponseJSON:      &lp,
			ResponseSizeLimit: 1 << 20,
		})
		if err != nil {
			done(model.Preview{}, err)
			return
		}
		p := model.Preview{URL: link, Site: lp.SiteName, Title: lp.Title, Description: lp.Description}
		// Only Matrix-cached images can be used in homeserver mode, even if
		// there's no confirmed animation or the post isn't a Tenor share.
		if uri, err := lp.ImageURL.Parse(); err == nil && uri.IsValid() {
			p.Image, p.W, p.H = string(lp.ImageURL), int(lp.ImageWidth), int(lp.ImageHeight)
			if u, err := url.Parse(link); err == nil && embeds.IsTenorShare(u) {
				if mt, _, err := mime.ParseMediaType(lp.ImageType); err == nil && mt == "image/gif" {
					p.GIF = p.Image
				}
			}
		}
		if lp.CanonicalURL != "" {
			p.URL = lp.CanonicalURL
		}
		done(p, nil)
	}()
}

var _ model.Previewer = (*Source)(nil)

// LoadPreviewGIF loads just the cached image through the authenticated media
// endpoint. Unlike an attachment download, this is automatic and must not
// follow a redirect to another origin or read an unbounded response.
func (s *Source) LoadPreviewGIF(mxc string, done func([]byte, error)) {
	s.loadPreviewMedia(mxc, 20<<20, done)
}

// LoadPreviewImage downloads the homeserver's cached preview picture with a
// smaller byte budget. Not every homeserver offers a resized thumbnail for
// its URL-preview cache; the app scales this picture and uses it as a still.
func (s *Source) LoadPreviewImage(mxc string, done func([]byte, error)) {
	s.loadPreviewMedia(mxc, 4<<20, done)
}

func (s *Source) loadPreviewMedia(mxc string, limit int64, done func([]byte, error)) {
	cli := s.cli
	if cli == nil {
		done(nil, errNotConnected)
		return
	}
	uri, err := id.ParseContentURI(mxc)
	if err != nil || !uri.IsValid() {
		done(nil, errors.New("invalid preview media address"))
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		data, err := previewRequest(ctx, cli, mautrix.FullRequest{
			URL:               cli.BuildClientURL("v1", "media", "download", uri.Homeserver, uri.FileID),
			ResponseSizeLimit: limit,
		})
		done(data, err)
	}()
}

// previewRequest is the transport policy for every automatic homeserver
// preview request, metadata and MXC alike. Reuse the account's transport,
// timeouts and redirect checks without changing anything for other requests.
func previewRequest(ctx context.Context, cli *mautrix.Client, req mautrix.FullRequest) ([]byte, error) {
	return homeserverMediaRequest(ctx, cli, req, true)
}

func homeserverMediaRequest(ctx context.Context, cli *mautrix.Client, req mautrix.FullRequest, followSameOrigin bool) ([]byte, error) {
	origin, err := url.Parse(req.URL)
	if err != nil || cli.HomeserverURL == nil || !samePreviewOrigin(cli.HomeserverURL, origin) {
		return nil, errors.New("invalid homeserver media address")
	}
	base := cli.Client
	if base == nil {
		base = http.DefaultClient
	}
	client := *base
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if !followSameOrigin {
			return http.ErrUseLastResponse // a quote's rendition may not redirect to the original, even here
		}
		if !samePreviewOrigin(origin, next.URL) || len(via) >= 5 {
			return errors.New("unexpected homeserver preview redirect")
		}
		if check := base.CheckRedirect; check != nil {
			return check(next, via)
		}
		return nil
	}
	req.Method, req.Client = http.MethodGet, &client
	return cli.MakeFullRequest(ctx, req)
}

func samePreviewOrigin(a, b *url.URL) bool {
	return (a.Scheme == "http" || a.Scheme == "https") && b.Scheme == a.Scheme &&
		a.Host != "" && b.Host == a.Host && b.User == nil && b.Opaque == ""
}

var _ model.PreviewGIFLoader = (*Source)(nil)
var _ model.PreviewImageLoader = (*Source)(nil)
