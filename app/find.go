package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
)

// Find in this chat (⌘F): a bar under the room's header that steps through
// the messages that say something, jumping to each. It searches this room
// only — and, because an encrypted room's old messages are not held until
// they are fetched and decrypted, it pages older history in as it looks (a
// bounded number of pages, said in the bar) so that what was said last year
// is found too.

// findPagesAtOnce is how many pages of history a find asks for before it
// offers to keep looking: 100 events a page.
const findPagesAtOnce = 30

type findState struct {
	Open         bool
	Room         string
	Text         string
	Asked        string // the text Hits answer
	Hits         []model.SearchHit
	At           int    // the match shown (0 is the newest)
	Cur          string // its event, kept as older matches arrive
	Paging       bool   // history is being paged in
	More         bool   // the room has older messages than were searched
	Pages        int    // pages asked for so far
	focused      bool
	holdPosition bool // a newer explicit latest action owns the timeline

	lookupWork
}

// openFind opens the bar on the open room (a second ⌘F puts the cursor back
// in it).
func (a *App) openFind() {
	if a.view != viewRoom || a.room == "" {
		return
	}
	f := &a.find
	if !f.Open || f.Room != a.room {
		a.closeFind()
		*f = findState{Open: true, Room: a.room, Asked: noSearch}
	}
	f.focused = false
}

func (a *App) closeFind() {
	a.cancelFindJump()
	a.find.stop()
	a.find = findState{}
}

func (a *App) findActive() bool {
	return !a.detached && a.view == viewRoom && a.find.Open && a.find.Room == a.room &&
		a.activeRoomRoute()
}

// findStep runs the search once the text has rested, and starts paging
// older history in. Each frame the bar is open.
func (a *App) findStep(c *ui.Context, s model.Searcher) {
	f := &a.find
	if f.changed(c, f.Text) {
		a.cancelFindJump()
		f.Hits, f.At, f.Cur = nil, 0, ""
		f.Paging, f.More, f.Pages = false, false, 0
		f.holdPosition = false
	}
	if !f.due(c, f.Text != f.Asked || f.refresh) {
		return
	}
	f.gen++
	g := f.gen
	f.Asked, f.refresh = f.Text, false
	q := model.SearchQuery{Words: strings.TrimSpace(f.Text), Room: f.Room}
	if q.Empty() {
		f.Hits, f.At, f.Cur = nil, 0, ""
		c.Invalidate()
		return
	}
	ctx, text := f.context(), f.Text
	s.Search(ctx, q, func(hits []model.SearchHit, final bool, err string) {
		if ctx.Err() != nil || !a.findActive() || text != f.Text || g != f.gen {
			return // an answer to an older text
		}
		a.setFindHits(updatedSearchHits(f.Hits, hits, final && err == ""))
	})
	if f.Pages == 0 {
		a.startPaging() // once per find: older history comes in as the user looks
	}
	c.Invalidate()
}

// setFindHits takes new hits: the match shown stays the same message when it
// is still there (older matches arriving do not move the user), else the
// newest match is selected. A later explicit latest action keeps its scroll.
func (a *App) setFindHits(hits []model.SearchHit) {
	f := &a.find
	f.Hits = hits
	for i, h := range hits {
		if h.Event == f.Cur {
			f.At = i
			return
		}
	}
	f.At = 0
	if len(hits) == 0 {
		f.Cur = ""
		return
	}
	f.Cur = hits[0].Event
	if !f.holdPosition {
		a.queueLookupVisit(hits[0], visitFind)
	}
}

// findShow makes match i the one shown and jumps to it.
func (a *App) findShow(i int) {
	f := &a.find
	if !a.findActive() || f.Text != f.Asked || len(f.Hits) == 0 {
		return
	}
	i = (i%len(f.Hits) + len(f.Hits)) % len(f.Hits) // round the ends
	f.At, f.Cur = i, f.Hits[i].Event
	a.queueLookupVisit(f.Hits[i], visitFind)
}

func (a *App) cancelFindJump() {
	if v := a.noticeVisit; v != nil && v.kind == visitFind {
		a.CancelNotificationVisit()
	}
}

// startPaging has a batch of older history paged in while the user looks:
// the first when the first search runs, and another when they ask to keep
// looking. Each page re-runs the search over what arrived.
func (a *App) startPaging() {
	f := &a.find
	deep, ok := a.src.(model.DeepSearch)
	if !ok || !a.findActive() || f.Text != f.Asked || f.Paging {
		return
	}
	f.Paging, f.More = true, true
	f.Pages += findPagesAtOnce
	ctx, text := f.context(), f.Text
	deep.PageBack(ctx, f.Room, findPagesAtOnce, func(done, more bool) {
		if ctx.Err() != nil || !a.findActive() || text != f.Text {
			return
		}
		a.find.More = more
		if done {
			a.find.Paging = false
		}
		f.refresh = true // search again over what arrived
	})
}

// findBar is the bar under the header.
func (a *App) findBar(c *ui.Context) {
	f := &a.find
	if !a.findActive() {
		return
	}
	if _, ok := a.src.(model.Searcher); !ok {
		return
	}
	p := kit.Of(c)
	locked := 0
	if f.Text != "" {
		for _, e := range a.src.Timeline(f.Room) {
			if e.Kind == model.EventUndecryptable {
				locked++
			}
		}
	}
	ui.Column(c.Key("findbar")).Shrink(0).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Background(p.BgSubtle).Children(func() {
		ui.Row(c).Gap(kit.S2).Padding(kit.S2, kit.S3).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				in := kit.SearchField(c.Key("find-q"), &f.Text, "Find in this chat", "")
				a.shortcutTextField(in)
				if !f.focused {
					in.Focus()
					f.focused = true
				}
				// Enter goes to the next match, older.
				if in.Submitted() {
					a.findShow(f.At + 1)
				}
			})
			ui.Text(c, a.findCount()).FontSize(kit.SizeSmall).FontFeatures("tnum").TextColor(p.TextMuted).SingleLine().Shrink(0)
			if kit.IconButton(c, kit.Ghost, kit.IconChevronL, "Newer match").Clicked() {
				a.findShow(f.At - 1)
			}
			if kit.IconButton(c, kit.Ghost, kit.IconChevronR, "Older match").Clicked() {
				a.findShow(f.At + 1)
			}
			if kit.IconButton(c, kit.Ghost, kit.IconX, "Close find").Clicked() {
				a.closeFind()
			}
		})
		if line := a.findStatus(locked); line != "" {
			ui.Row(c).Gap(kit.S2).Padding(0, kit.S4, kit.S2, kit.S4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, line).FontSize(kit.SizeCaption).TextColor(p.TextMuted)
				if !f.Paging && f.More && f.Text != "" {
					if kit.Button(c, kit.Ghost, "Keep looking", nil).Height(22).Clicked() {
						a.startPaging()
					}
				}
			})
		}
	})
}

// findCount is "3 of 12", or why there is no match yet.
func (a *App) findCount() string {
	f := &a.find
	switch {
	case strings.TrimSpace(f.Text) == "":
		return ""
	case f.Text == f.waiting && len(f.Hits) > 0:
		return strconv.Itoa(f.At+1) + " of " + strconv.Itoa(len(f.Hits))
	case f.Paging || f.Text != f.Asked:
		return "Searching…"
	}
	return "No matches"
}

// findStatus is the line under the bar: what has been searched.
func (a *App) findStatus(locked int) string {
	f := &a.find
	if strings.TrimSpace(f.Text) == "" {
		return ""
	}
	var parts []string
	switch {
	case f.Paging:
		parts = append(parts, "Looking through older messages…")
	case f.More:
		parts = append(parts, "Searched the last "+strconv.Itoa(f.Pages*100)+" messages.")
	}
	if locked > 0 {
		parts = append(parts, strconv.Itoa(locked)+" locked messages can't be searched until their keys arrive.")
	}
	return strings.Join(parts, " ")
}
