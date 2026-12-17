package embeds

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	tenorSharePath = regexp.MustCompile(`^/view/[a-zA-Z0-9_-]+/?$`)
	tenorGIFPath   = regexp.MustCompile(`^/(m/)?[a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+\.gif$`)
)

// IsTenorShare recognizes Tenor's public GIF share pages, not its other pages.
func IsTenorShare(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && strings.EqualFold(u.Host, "tenor.com") &&
		tenorSharePath.MatchString(u.EscapedPath())
}

// IsTenorGIF recognizes a direct GIF on the exact Tenor CDN hosts. Check the
// escaped path to exclude encoded separators and other ambiguous addresses.
func IsTenorGIF(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	switch strings.ToLower(u.Host) {
	case "media.tenor.com", "media1.tenor.com":
		return tenorGIFPath.MatchString(u.EscapedPath())
	}
	return false
}
