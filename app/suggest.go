package app

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"slopement/format"
	"slopement/kit"
	"slopement/model"
)

// suggestMax is how many suggestions show at once.
const suggestMax = 6

// wordAtEnd is the word being typed — the text after the last space — and
// where it starts.
func wordAtEnd(text string) (word string, start int) {
	start = strings.LastIndexAny(text, " \n\t") + 1
	return text[start:], start
}

// suggestions offers emoji at the caret in either editor. Room and person
// mentions are only for new messages, which send their marked links.
func (a *App) suggestions(room string, st *kit.ComposerState) []kit.SuggestItem {
	if st.SuggestionsOff() {
		return nil
	}
	name, _, _, closed := emojiWord(st)
	if closed {
		// The exact shortcode under the caret wins over a mention query
		// elsewhere in the draft. A closing colon never takes a fuzzy match.
		if packs := a.packSuggestions(room, name, true); len(packs) != 0 {
			return packs
		}
		if emoji := emojiSuggestions(name, true); len(emoji) != 0 {
			return emoji
		}
	}
	if st.Editing == "" {
		word, _ := wordAtEnd(st.Text)
		switch {
		case strings.HasPrefix(word, "@"):
			return a.mentionSuggestions(room, strings.ToLower(word[1:]))
		case strings.HasPrefix(word, "#"):
			return a.roomSuggestions(room, strings.ToLower(word[1:]))
		}
	}
	if !closed && len(name) >= 2 {
		out := append(a.packSuggestions(room, name, false), emojiSuggestions(name, false)...)
		return out[:min(len(out), suggestMax)] // custom emoji lead
	}
	return nil
}

func (a *App) prepareSuggestions(room string, st *kit.ComposerState) {
	st.OfferSuggestions(func() []kit.SuggestItem { return a.suggestions(room, st) },
		func(it kit.SuggestItem, key ui.Key) { a.applySuggestion(st, it, key) })
}

// emojiWord finds a shortcode ending at the caret and identifies its byte
// range. Only closed codes may follow other text or have text after the caret.
func emojiWord(st *kit.ComposerState) (name string, start, end int, closed bool) {
	before, ok := st.TextBeforeCaret()
	if !ok {
		return "", 0, 0, false
	}
	word, start := wordAtEnd(before)
	code, closed := strings.CutSuffix(word, ":")
	colon := strings.LastIndexByte(code, ':')
	if colon < 0 || colon == len(code)-1 || (!closed && (colon != 0 || before != st.Text)) {
		return "", 0, 0, false
	}
	name = code[colon+1:]
	end = len(before)
	// At https:|//, the apparent closing colon belongs to the URL. Check
	// across the caret here so both showing and picking suggestions agree.
	if closed && strings.HasPrefix(st.Text[end:], "//") {
		switch strings.ToLower(name) {
		case "http", "https":
			return "", 0, 0, false
		}
	}
	// Avoid links and Matrix identifiers, not ordinary punctuation in text.
	// Also leave numeric clock fields alone even if a pack has that code.
	lead := code[:colon]
	if strings.HasPrefix(word, "#") || strings.ContainsRune(lead, '@') || emojiLinkPrefix(lead) ||
		(lead != "" && lead[len(lead)-1] >= '0' && lead[len(lead)-1] <= '9' && strings.Trim(name, "0123456789") == "") {
		return "", 0, 0, false
	}
	return name, start + colon, end, closed
}

// Match a bare domain before a path, query, or fragment without treating a
// slash in ordinary text or the ellipsis in "Wait...really" as a link.
var emojiBareDomain = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}[:/?#]`)

func emojiLinkPrefix(lead string) bool {
	lead = strings.ToLower(strings.TrimLeft(lead, "(\"'[\u003c"))
	return strings.Contains(lead, "://") || format.SafeURL(lead) || strings.HasPrefix(lead, "www.") || emojiBareDomain.MatchString(lead)
}

// packSuggestions are custom emoji (of the packs on offer in the room) whose
// shortcode matches the query: exact if closed, otherwise prefix then substring.
// Picking one writes ":shortcode:", which the source sends as the picture.
func (a *App) packSuggestions(room, query string, exact bool) []kit.SuggestItem {
	ps, ok := a.src.(model.Packs)
	if !ok {
		return nil
	}
	folded := strings.ToLower(query)
	var starts, contains, fallback []kit.SuggestItem
	for p, e := range model.TextEmoji(ps.EmojiPacks(room)) {
		code := strings.ToLower(e.Shortcode)
		if (exact && code != folded) || (!exact && !strings.Contains(code, folded)) {
			continue
		}
		it := kit.SuggestItem{Label: e.Shortcode, Sub: p.Name, Insert: ":" + e.Shortcode + ":", Image: a.packImage(e)}
		if exact {
			// Prefer the typed wire token over case-insensitive completion.
			if e.Shortcode == query {
				return []kit.SuggestItem{it}
			}
			if fallback == nil {
				fallback = []kit.SuggestItem{it}
			}
		} else if strings.HasPrefix(code, folded) {
			starts = append(starts, it)
		} else {
			contains = append(contains, it)
		}
	}
	if exact {
		return fallback
	}
	out := append(starts, contains...)
	if len(out) > suggestMax {
		out = out[:suggestMax]
	}
	return out
}

// roomSuggestions are the rooms (not chats with a person, nor communities)
// whose name or address starts with the query, then those that contain it:
// picking one writes its address and makes the word a link to it, which
// other clients show as a room pill.
func (a *App) roomSuggestions(current, query string) []kit.SuggestItem {
	type scored struct {
		r     model.Room
		score int
	}
	var found []scored
	for _, r := range a.src.Rooms() { // already most recently active first
		if r.Kind == model.KindDM || r.ID == current {
			continue
		}
		name := strings.ToLower(r.Name)
		alias := strings.ToLower(strings.TrimPrefix(r.Alias, "#"))
		switch {
		case query == "":
			found = append(found, scored{r, 2})
		case strings.HasPrefix(name, query) || strings.HasPrefix(alias, query):
			found = append(found, scored{r, 2})
		case strings.Contains(name, query) || strings.Contains(alias, query):
			found = append(found, scored{r, 1})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
	var out []kit.SuggestItem
	for _, f := range found {
		if len(out) == suggestMax {
			break
		}
		target := f.r.Alias // linked by its address; a room with none, by its ID
		insert := f.r.Alias
		if target == "" {
			target, insert = f.r.ID, "#"+f.r.Name
		}
		out = append(out, kit.SuggestItem{Label: f.r.Name, Sub: f.r.Alias,
			Avatar: kit.AvatarSpec{Name: f.r.Name, ID: f.r.ID, Size: 24, Square: true, Colors: &a.colors, Image: a.avatarPic(f.r.Avatar)},
			Insert: insert, ID: target})
	}
	return out
}

// mentionSuggestions are people of the room whose name or address starts
// with the query, then those that contain it.
func (a *App) mentionSuggestions(room, query string) []kit.SuggestItem {
	me := a.src.Me().ID
	seen := map[string]bool{me: true}
	var ids []string
	if r, ok := a.src.Room(room); ok && r.Partner != "" && !seen[r.Partner] {
		seen[r.Partner] = true
		ids = append(ids, r.Partner)
	}
	tl := a.src.Timeline(room)
	for i := len(tl) - 1; i >= 0; i-- { // the most recent speakers first
		if s := tl[i].Sender; s != "" && !seen[s] && tl[i].Kind != model.EventSystem {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	type scored struct {
		p     model.Person
		score int
	}
	var found []scored
	for _, id := range ids {
		p, _ := a.person(id)
		name, local := strings.ToLower(p.Name), strings.ToLower(strings.TrimPrefix(id, "@"))
		switch {
		case query == "":
			found = append(found, scored{p, 2})
		case strings.HasPrefix(name, query) || strings.HasPrefix(local, query):
			found = append(found, scored{p, 2})
		case strings.Contains(name, query) || strings.Contains(local, query):
			found = append(found, scored{p, 1})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
	var out []kit.SuggestItem
	for _, f := range found {
		if len(out) == suggestMax {
			break
		}
		out = append(out, kit.SuggestItem{Label: f.p.Name, Sub: f.p.ID, Avatar: a.avatar(f.p, 24),
			Insert: "@" + f.p.Name, ID: f.p.ID})
	}
	return out
}

// These common shortcodes differ from the Unicode names. Keep them explicit
// so an exact, closed shortcode never picks a fuzzy search hit.
var emojiAliases = map[string]string{
	"smile": "😄", "smiley": "😃", "grin": "😁", "joy": "😂", "rofl": "🤣",
	"blush": "😊", "wave": "👋", "heart": "❤️", "tada": "🎉", "thinking": "🤔",
	"+1": "👍", "-1": "👎",
}

// emojiSuggestions are emoji whose name matches the word after the colon
// (":smi", ":thumbs_up").
func emojiSuggestions(query string, exact bool) []kit.SuggestItem {
	q := strings.ToLower(strings.ReplaceAll(query, "_", " "))
	item := func(e kit.Emoji) kit.SuggestItem {
		return kit.SuggestItem{Label: e.Name, Sub: ":" + strings.ReplaceAll(e.Name, " ", "_") + ":",
			Emoji: e.Char, Insert: e.Char}
	}
	var out []kit.SuggestItem
	alias := emojiAliases[q]
	if alias != "" {
		out = append(out, kit.SuggestItem{Label: kit.EmojiName(alias), Sub: ":" + q + ":", Emoji: alias, Insert: alias})
		if exact {
			return out
		}
	}
	// Of the many that contain the word, the names that start with it come
	// first, then names with a word starting with it, then the rest.
	var starts, wordStarts, rest []kit.Emoji
	for _, e := range kit.SearchEmoji(q) {
		if e.Char == alias {
			continue
		}
		if exact {
			if e.Name == q {
				return []kit.SuggestItem{item(e)}
			}
			continue
		}
		switch {
		case strings.HasPrefix(e.Name, q):
			starts = append(starts, e)
		case strings.Contains(" "+e.Name, " "+q):
			wordStarts = append(wordStarts, e)
		default:
			rest = append(rest, e)
		}
	}
	for _, list := range [][]kit.Emoji{starts, wordStarts, rest} {
		for _, e := range list {
			if len(out) == suggestMax {
				return out
			}
			out = append(out, item(e))
		}
	}
	return out
}

// applySuggestion takes a suggestion: it replaces the word being typed, with
// the caret after it, the user going on typing. A mention is marked with the
// person it is of — the field draws it in a frame, and the draft sends it as
// a link to them (kit.ComposerState.Draft).
func (a *App) applySuggestion(st *kit.ComposerState, it kit.SuggestItem, key ui.Key) {
	if it.ID != "" {
		_, start := wordAtEnd(st.Text)
		st.Complete(utf8.RuneCountInString(st.Text[:start]), it)
		return
	}
	if name, start, end, _ := emojiWord(st); name != "" {
		if next, _ := utf8.DecodeRuneInString(st.Text[end:]); key == ui.KeyTab && !unicode.IsSpace(next) {
			it.Insert += " "
		}
		st.CompleteRange(utf8.RuneCountInString(st.Text[:start]), utf8.RuneCountInString(st.Text[:end]), it)
	}
}
