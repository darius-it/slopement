package kit

import (
	"hash/fnv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// UserColors resolves the color of a Matrix user: an override the user
// chose (their own, from account data, or locally for others), else a
// stable color of the palette hashed from the MXID.
type UserColors struct {
	// Overrides maps an MXID to an index of Palette.Users.
	Overrides map[string]int
	Custom    map[string]string // device-local hex overrides
}

// UserIndex returns the palette index of mxid: its override, or its hash.
func (u *UserColors) UserIndex(mxid string) int {
	if u != nil {
		if i, ok := u.Overrides[mxid]; ok && i >= 0 && i < len(Light.Users) {
			return i
		}
	}
	return HashIndex(mxid)
}

// HashIndex is the default palette index of mxid.
func HashIndex(mxid string) int {
	h := fnv.New32a()
	h.Write([]byte(mxid))
	return int(h.Sum32() % uint32(len(Light.Users)))
}

// Color returns mxid's color in p.
func (u *UserColors) Color(p *Palette, mxid string) ui.Color {
	if u != nil {
		if hex, ok := ParseNameColor(u.Custom[mxid]); ok {
			return NameColor(p, hex)
		}
	}
	return p.Users[u.UserIndex(mxid)]
}

// ParseNameColor accepts exactly six hex digits, with an optional #.
func ParseNameColor(raw string) (string, bool) {
	hex := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(hex) != 6 || strings.IndexFunc(hex, func(r rune) bool {
		return !strings.ContainsRune("0123456789abcdefABCDEF", r)
	}) >= 0 {
		return "", false
	}
	return "#" + strings.ToUpper(hex), true
}

// NameColor resolves a validated hex colour against the theme's surfaces.
func NameColor(p *Palette, hex string) ui.Color {
	color := ui.Hex(hex)
	surfaces := [...]ui.Color{p.Bg, p.BgSubtle, p.BgInset, p.Raised, p.Wallpaper, p.BubbleIn}
	passes := func(fg ui.Color) bool {
		for _, bg := range surfaces {
			if contrast(fg, bg) < 4.5 {
				return false
			}
		}
		return true
	}
	if passes(color) {
		return color
	}
	lo, hi := float32(0), float32(1)
	for range 10 {
		mid := (lo + hi) / 2
		if passes(color.Mix(p.Text, mid)) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return color.Mix(p.Text, hi)
}

// Set overrides mxid's color with palette index i; -1 clears it.
func (u *UserColors) Set(mxid string, i int) {
	if u.Overrides == nil {
		u.Overrides = map[string]int{}
	}
	if i < 0 {
		delete(u.Overrides, mxid)
		return
	}
	u.Overrides[mxid] = i
}
