package app

import (
	"slices"

	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

// dropSpot is where in a strip a window dragged over it would go, let go
// there: onto a card, to be with its apps, or between two, to a card of its
// own. The strip shows which while the window is over it.
type dropSpot struct {
	ok   bool
	into string // the key of the card's set, or "" for a card of its own
	at   int    // its slot then, counted in the strip as it is
}

const (
	// cardEdge is the share of a card's height at its top and at its bottom
	// that counts as the gap beside it, which is narrow, and none at all
	// where the settings leave no space between the cards.
	cardEdge = 0.18
	// snapEdge is how near the edge of a display, in DIPs, the pointer is
	// Windows' to snap the window there: the strip is by that edge too, and
	// takes the window from further in.
	snapEdge = 6
)

// dropAt tells where in the strip a window let go at x, y goes, in DIPs of
// the strip's window: nowhere on the stage's own card, in a strip that lists
// it, as the window is there already.
func (s *strip) dropAt(x, y float32) dropSpot {
	if x < 0 || x >= s.d.viewW || y < 0 || y >= s.d.viewH {
		return dropSpot{}
	}
	cards := s.d.layout.cards
	for i, c := range cards[:min(len(cards), len(s.d.sets))] {
		if m := c.H * cardEdge; y >= c.Y+m && y < c.Y+c.H-m {
			if s.d.sets[i].staged {
				return dropSpot{}
			}
			return dropSpot{ok: true, into: s.d.sets[i].key}
		}
	}
	return dropSpot{ok: true, at: s.d.layout.slotAt(y)}
}

// atSnapEdge reports whether p is within reach, in pixels, of an edge of the
// display mon where Windows snaps windows: its sides and its top.
func atSnapEdge(p winapi.Point, mon winapi.Rect, reach int32) bool {
	return p.X < mon.Left+reach || p.X >= mon.Right-reach || p.Y < mon.Top+reach
}

// resized reports whether a window that went from one rectangle to another was
// resized rather than moved. A window dragged loose from where it was snapped
// or maximized changes size too, but keeps no side in place, where a resize
// keeps one of each pair at least.
func resized(from, to winapi.Rect) bool {
	if from.W() == to.W() && from.H() == to.H() {
		return false
	}
	return (from.Left == to.Left || from.Right == to.Right) && (from.Top == to.Top || from.Bottom == to.Bottom)
}

// moving reports whether the window has been moved since the drag began.
func (g *drag) moving() bool {
	r := winapi.WindowRect(g.h)
	return r != g.from && !resized(g.from, r)
}

// takesDrag reports whether the strip of display d would take the window being
// dragged, with the pointer at p, were it out: over it, and not where Windows
// snaps the window.
func (a *App) takesDrag(d *display, p winapi.Point) bool {
	g := a.drag
	if g == nil || !a.ready || d.strip == nil || d.inOverview || !a.managed(d) || !d.strip.rect.Contains(p) || !g.moving() {
		return false
	}
	if g.snaps && atSnapEdge(p, d.mon.Monitor, int32(snapEdge*d.mon.Scale())) {
		return false
	}
	if d != g.home {
		return a.settings.HideInactive
	}
	w, ok := a.listed(g.h)
	return ok && slices.Contains(a.heading(d), w.App)
}

// setDrop shows where in the strip a window dragged over it would go.
func (s *strip) setDrop(to dropSpot) {
	if to != s.drop {
		s.drop = to
		s.redraw()
	}
}

// followDrop finds where the window being dragged would go, with the pointer
// at p. A tile of the stage's list, dragged in the strip's own window, tells
// that itself (lineup.go).
func (s *strip) followDrop(p winapi.Point) {
	if s.line.drag.h != 0 {
		return
	}
	var to dropSpot
	if s.shown && s.a.takesDrag(s.d, p) {
		to = s.dropAt(s.toLocal(p))
	}
	s.setDrop(to)
}

// dropMark lights the strip up while it would take the window dragged over
// it, and marks the gap the window's card would come in at. A card it would
// join lights up itself (strip.card).
func (s *strip) dropMark(c *ui.Context, w, h float32) {
	accent, _ := s.a.accent()
	band := ui.Box(c.Key("drop")).Absolute().Left(2).Top(4).Size(w-4, h-8).Radius(10).PassThrough().
		Background(accent.Alpha(0.12)).Border(1, accent.Alpha(0.5))
	band.Opacity(band.AnimateTo("on", b2f(s.drop.ok), fadeQuick))
	if !s.drop.ok || s.drop.into != "" {
		return
	}
	y := s.d.layout.gapAt(s.drop.at, h*float32(s.a.settings.CardsAt))
	line := ui.Box(c.Key("gap")).Absolute().Left(stripPadLeft).Size(max(w-stripPadLeft-stripPadRight, 40), dropLine).
		Radius(dropLine/2).Background(accent).Shadow(0, 1, 6, 0, ui.RGBA(0, 0, 0, 0.4)).PassThrough()
	line.Top(line.AnimateTo("y", y, ui.Snappy) - dropLine/2)
}

// dropLine is how thick the line is that marks a gap between cards.
const dropLine = 5

// gapAt is the height of the middle of the gap above slot at of the strip,
// empty that of an empty strip.
func (l stripLayout) gapAt(at int, empty float32) float32 {
	n := len(l.cards)
	if n == 0 {
		return empty
	}
	half := (l.extent - l.cards[0].H) / 2
	switch {
	case at <= 0:
		return l.cards[0].Y - half
	case at >= n:
		return l.cards[n-1].Y + l.cards[n-1].H + half
	}
	return (l.cards[at-1].Y + l.cards[at-1].H + l.cards[at].Y) / 2
}
