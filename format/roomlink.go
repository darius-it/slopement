package format

import (
	"net/url"
	"strings"
	"unicode"
)

// EtherpadLabel splits an explicit declaration before validating it. Even
// malformed declarations should not get automatic previews.
func EtherpadLabel(body string) (rest string, ok bool) {
	label, rest, ok := strings.Cut(strings.TrimSpace(body), ":")
	return strings.TrimSpace(rest), ok && label == "Etherpad"
}

func etherpadHost(raw string) string {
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

// ParseEtherpad turns a sole, explicitly labeled URL into a link without
// stripping punctuation. Normal messages still use the prose autolinker.
func ParseEtherpad(body string) *Node {
	raw, ok := EtherpadLabel(body)
	if !ok || etherpadHost(raw) == "" {
		return nil
	}
	return &Node{Kind: Doc, Children: []*Node{{Kind: Paragraph, Children: []*Node{
		{Kind: Text, Text: "Etherpad: "},
		{Kind: Link, Href: raw, Children: []*Node{{Kind: Text, Text: raw}}},
	}}}}
}

// EtherpadAnchor accepts one visible, sanitized anchor after the label.
func EtherpadAnchor(doc *Node) (raw, host string) {
	if doc == nil || len(doc.Children) != 1 || doc.Children[0].Kind != Paragraph {
		return "", ""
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
			return "", ""
		}
	}
	rest, ok := EtherpadLabel(label)
	host = etherpadHost(raw)
	if !ok || rest != "" || host == "" {
		return "", ""
	}
	return raw, host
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
