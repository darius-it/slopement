package format

import (
	"net/url"
	"strings"
	"unicode"
)

// RoomLinkLabel splits an explicit external-room declaration before checking
// its URL. Even malformed declarations should not get automatic previews.
func RoomLinkLabel(body string) (service, rest string) {
	label, rest, ok := strings.Cut(strings.TrimSpace(body), ":")
	if ok && (label == "Jitsi" || label == "Etherpad") {
		return label, strings.TrimSpace(rest)
	}
	return "", ""
}

// RoomLinkHost validates a declaration's sole HTTPS destination without
// changing it. This also validates the href of a formatted declaration.
func RoomLinkHost(raw string) string {
	if !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "\\\u003c>\"") || strings.ContainsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Opaque != "" {
		return ""
	}
	return u.Host
}

// ParseRoomLink turns a sole, explicitly labeled URL into a link without
// stripping punctuation. Normal messages still use the prose autolinker.
func ParseRoomLink(body string) *Node {
	service, raw := RoomLinkLabel(body)
	if service == "" || RoomLinkHost(raw) == "" {
		return nil
	}
	return &Node{Kind: Doc, Children: []*Node{{Kind: Paragraph, Children: []*Node{
		{Kind: Text, Text: service + ": "},
		{Kind: Link, Href: raw, Children: []*Node{{Kind: Text, Text: raw}}},
	}}}}
}

// RoomLinkAnchor accepts one visible, sanitized anchor after the label.
func RoomLinkAnchor(doc *Node) (service, raw, host string) {
	if doc == nil || len(doc.Children) != 1 || doc.Children[0].Kind != Paragraph {
		return "", "", ""
	}
	var label string
	for _, child := range doc.Children[0].Children {
		switch {
		case child.Kind == Text && raw == "":
			label += child.Text
		case child.Kind == Link && raw == "" && child.Href != "" && strings.TrimSpace(Plain(child)) != "" && !hiddenRoomLinkLabel(child):
			raw = child.Href
		case child.Kind == Text && strings.TrimSpace(child.Text) == "":
		default:
			return "", "", ""
		}
	}
	service, rest := RoomLinkLabel(label)
	host = RoomLinkHost(raw)
	if service == "" || rest != "" || host == "" {
		return "", "", ""
	}
	return service, raw, host
}

func hiddenRoomLinkLabel(n *Node) bool {
	switch n.Kind {
	case Spoiler, Code, CodeBlock:
		return true
	}
	for _, child := range n.Children {
		if hiddenRoomLinkLabel(child) {
			return true
		}
	}
	return false
}
