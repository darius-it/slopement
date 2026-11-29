package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// How the media viewer moves: it grows out of the thumbnail that was pressed
// and goes back into it, pictures are swiped between by finger, and a zoomed
// picture glides, gives at its edges and carries on when flung.

// viewerSpring moves all of it: no bounce, and it keeps its speed when sent
// somewhere else on the way.
var viewerSpring = ui.SpringOptions{Duration: 300 * time.Millisecond}

type tileOrigin struct {
	ID   string
	Rect ui.Rect // in the window
}

var (
	// viewPressed is the media tile pressed last; viewFrom the one the open
	// viewer came out of (none: it fades, as it did).
	viewPressed, viewFrom tileOrigin
	// viewFresh is set for the viewer's first frame, viewClosing while the
	// picture flies back to its tile.
	viewFresh, viewClosing bool
	// viewPage is how far a finger has pulled the pictures sideways.
	viewPage ui.Point
	// viewSwiped is the item a swipe arrived at: it is already in place.
	viewSwiped string
)

// viewerOpened picks up the tile the viewer is opening from.
func viewerOpened(id string) {
	viewFrom = tileOrigin{}
	if viewPressed.ID == id && viewPressed.Rect.W > 0 && viewPressed.Rect.H > 0 {
		viewFrom = viewPressed
	}
	viewPressed = tileOrigin{}
	viewFresh, viewClosing = true, false
	viewSwiped, viewPage = "", ui.Point{}
}

// flight places box, mw×mh and centered on (cx, cy), at t of the way from the
// tile (0) to there (1).
func flight(box ui.Element, from ui.Rect, mw, mh, cx, cy, t float32) {
	if mw <= 0 || mh <= 0 {
		return
	}
	k0 := max(from.W/mw, from.H/mh) // as the tile crops it
	k := k0 + (1-k0)*t
	if k <= 0 {
		return
	}
	dx := (from.X + from.W/2 - cx) * (1 - t)
	dy := (from.Y + from.H/2 - cy) * (1 - t)
	box.Scale(k, k).Translate(dx, dy) // Translate moves after the scale: in screen DIPs
}

// pageSwipe lets a finger pull track, one page wide, to the picture before or
// after. It reports the step taken once the page has arrived: -1, 1, or 0.
func pageSwipe(track ui.Element, width float32, hasPrev, hasNext bool) int {
	var lo, hi float32
	if hasNext {
		lo = -width
	}
	if hasPrev {
		hi = width
	}
	track.Draggable(&viewPage, ui.DraggableOptions{
		Axis:   ui.Horizontal,
		Bounds: &ui.Rect{X: lo, W: hi - lo}, // past the first or last: it resists
		Snap: func(p ui.Point) ui.Point {
			switch {
			case p.X < -width/2:
				return ui.Point{X: lo}
			case p.X > width/2:
				return ui.Point{X: hi}
			}
			return ui.Point{}
		},
		Animation: ui.Animation{Spring: viewerSpring},
	})
	at := track.DragOffset().X
	switch {
	case track.Dragging():
		return 0
	case hasNext && viewPage.X <= -width && at <= -width+1:
		return 1
	case hasPrev && viewPage.X >= width && at >= width-1:
		return -1
	}
	return 0
}

// banded is where a pan pulled to raw shows, with limit either way of the
// middle: past it, less and less far.
func banded(raw, limit, dim float32) float32 {
	switch {
	case raw > limit:
		return limit + rubberBand(raw-limit, dim)
	case raw < -limit:
		return -limit - rubberBand(-limit-raw, dim)
	}
	return raw
}

// panZoomed moves a zoomed picture with the pointer dragging area, and flings
// it: let go, it glides to where its speed takes it, held within its edges.
func panZoomed(area ui.Element, mw, mh, aw, ah float32) {
	s := viewZoom.Scale
	limX := max((mw*s-aw)/2, 0)
	limY := max((mh*s-ah)/2, 0)
	dx, dy, held := area.Dragged()
	vx, vy, ended := area.DragEnded()
	if held && (dx != 0 || dy != 0) {
		if !viewZoom.dragging {
			// Caught where it shows, even mid-glide.
			viewZoom.dragging, viewZoom.glide = true, false
			viewZoom.lx, viewZoom.ly = viewZoom.shownX, viewZoom.shownY
		}
		viewZoom.lx += dx
		viewZoom.ly += dy
		viewZoom.X = banded(viewZoom.lx, limX, aw)
		viewZoom.Y = banded(viewZoom.ly, limY, ah)
	}
	if viewZoom.dragging && (ended || !held) {
		x, y := viewZoom.X, viewZoom.Y
		if ended {
			x, y = ui.Project(x, vx), ui.Project(y, vy)
		}
		viewZoom.X = min(max(x, -limX), limX)
		viewZoom.Y = min(max(y, -limY), limY)
		viewZoom.dragging, viewZoom.glide = false, true
	}
}

// zoomed gives pic the zoom and pan: at once under a finger, a wheel or a
// key, on the spring otherwise.
func zoomed(pic ui.Element) (scale float32) {
	move := func(key string, to float32) float32 {
		if viewZoom.glide {
			return pic.Spring(key, to, viewerSpring)
		}
		return pic.Jump(key, to)
	}
	scale = move("zoom", viewZoom.Scale)
	viewZoom.shownX, viewZoom.shownY = move("pan-x", viewZoom.X), move("pan-y", viewZoom.Y)
	if scale != 1 && scale > 0 {
		// Translate moves after the scale, so the pan is in screen DIPs, as
		// zoomAt and the pan's limits have it.
		pic.Scale(scale, scale).Translate(viewZoom.shownX, viewZoom.shownY)
	}
	return scale
}
