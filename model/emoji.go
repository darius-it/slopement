package model

import "iter"

// TextEmoji yields the first emoticon for each case-sensitive shortcode,
// in pack order. Suggestions and message formatting must use the same
// winner: a draft carries the shortcode, not the pack ID or image URL.
func TextEmoji(packs []EmojiPack) iter.Seq2[EmojiPack, PackEmoji] {
	return func(yield func(EmojiPack, PackEmoji) bool) {
		seen := make(map[string]bool)
		for _, p := range packs {
			for _, e := range p.Emoji {
				if !e.Emoticon || seen[e.Shortcode] {
					continue
				}
				seen[e.Shortcode] = true
				if !yield(p, e) {
					return
				}
			}
		}
	}
}
