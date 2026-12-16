package linkpreview

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

const share = "https://tenor.com/view/cat-gif-123"
const rendition = "https://media.tenor.com/Xy9AbCdEAAAC/cat.gif"

type fixtureRoundTrip func(*http.Request) (*http.Response, error)

func (f fixtureRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixtureResponse(r *http.Request, status int, mime, body string) *http.Response {
	return &http.Response{Request: r, StatusCode: status, Status: http.StatusText(status),
		Header: http.Header{"Content-Type": {mime}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestTenorMetadataUsesOnlyValidatedHeadRenditions(t *testing.T) {
	for _, tc := range []struct{ name, link, redirect, head, want string }{
		{name: "OG GIF", link: share, head: `<meta property="og:image" content="` + rendition + `">`, want: rendition},
		{name: "Twitter GIF after still", link: share, head: `<meta property="og:image" content="https://media.tenor.com/a/cat.png"><meta name="twitter:image" content="` + rendition + `">`, want: rendition},
		{name: "not the requested origin", link: "https://example.org/view/cat-gif-123", redirect: share, head: `<meta property="og:image" content="` + rendition + `">`},
		{name: "left Tenor", link: share, redirect: "https://example.org/view/cat-gif-123", head: `<meta property="og:image" content="` + rendition + `">`},
		{name: "non-share page", link: "https://tenor.com/search/cat", head: `<meta property="og:image" content="` + rendition + `">`},
		{name: "not a head tag", link: share, head: `</head><body><meta property="og:image" content="` + rendition + `">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Client{HTTP: &http.Client{Transport: fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
				if tc.redirect != "" && r.URL.String() == tc.link {
					resp := fixtureResponse(r, http.StatusFound, "", "")
					resp.Header.Set("Location", tc.redirect)
					return resp, nil
				}
				return fixtureResponse(r, http.StatusOK, "text/html", `<html><head><title>Fallback</title>`+tc.head+`</html>`), nil
			})}}
			p, err := c.Fetch(context.Background(), tc.link)
			if err != nil || p.Title != "Fallback" || p.GIF != tc.want {
				t.Fatalf("preview = %+v, err = %v, want rendition %q", p, err, tc.want)
			}
		})
	}
}

func TestTenorMetadataKeepsDistinctStill(t *testing.T) {
	const still = "https://media.tenor.com/i/cat.png"
	for _, head := range []string{
		`<meta property="og:image" content="` + still + `"><meta name="twitter:image" content="` + rendition + `">`,
		`<meta property="og:image" content="` + rendition + `"><meta property="og:image:type" content="image/gif"><meta name="twitter:image" content="` + still + `">`,
	} {
		c := &Client{HTTP: &http.Client{Transport: fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
			return fixtureResponse(r, http.StatusOK, "text/html", `<html><head><title>Fallback</title>`+head+`</head></html>`), nil
		})}}
		p, err := c.Fetch(context.Background(), share)
		if err != nil || p.GIF != rendition || p.Image != still {
			t.Fatalf("preview = %+v, err = %v, want the distinct still and GIF", p, err)
		}
	}
}

func TestTenorRenditionRejectsUnexpectedAddresses(t *testing.T) {
	for _, target := range []string{
		"https://127.0.0.1/abc/cat.gif",
		"https://example.org/abc/cat.gif",
		"https://media.tenor.com.example.org/abc/cat.gif",
		"https://media.tenor.com:444/abc/cat.gif",
		"https://user@media.tenor.com/abc/cat.gif",
		"http://media.tenor.com/abc/cat.gif",
		"https://media.tenor.com/abc%2fdef/cat.gif",
		"https://media.tenor.com/abc/cat.mp4",
	} {
		t.Run(target, func(t *testing.T) {
			requests := 0
			c := &Client{HTTP: &http.Client{Transport: fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
				requests++
				if r.URL.String() != rendition {
					t.Errorf("contacted unexpected URL %s", r.URL)
				}
				resp := fixtureResponse(r, http.StatusFound, "", "")
				resp.Header.Set("Location", target)
				return resp, nil
			})}}
			if _, err := c.TenorGIF(context.Background(), target); err == nil || requests != 0 {
				t.Fatalf("invalid initial URL: requests %d, err %v", requests, err)
			}
			if _, err := c.TenorGIF(context.Background(), rendition); err == nil || requests != 1 {
				t.Fatalf("invalid redirect: requests %d, err %v", requests, err)
			}
		})
	}
}

func TestTenorGIFRejectsOversizeChunkedRendition(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: fixtureRoundTrip(func(r *http.Request) (*http.Response, error) {
		return fixtureResponse(r, http.StatusOK, "image/gif", strings.Repeat("x", maxImage+1)), nil
	})}}
	if _, err := c.TenorGIF(context.Background(), rendition); err == nil {
		t.Fatal("oversize rendition accepted")
	}
}
