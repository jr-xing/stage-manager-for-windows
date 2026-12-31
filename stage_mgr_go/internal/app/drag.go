package app

import (
	"slices"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// dwell is how long a window dragged onto another display rests there
// before the stage there makes way, so that one only passing over, on to
// a third display or back, does not set it flying.
const dwell = 150 * time.Millisecond

// drag is a window the user is moving, from the start of the move to its
// end.
type drag struct {
	h    winapi.HWND
	from winapi.Rect // where it was as the move began
	// normal is where it was before it was maximized or snapped, if it was
	// as the move began: being dragged restores it to that size.
	normal winapi.Rect
	home   *display // the display it was on then
	// snaps is whether Windows snaps windows dragged to a display's edge.
	snaps bool
	// at is the display it is over, since since; over the one whose stage
	// made way for it, and stage what was on that stage.
	at, over *display
	since    time.Time
	stage    []string
	dwell    *time.Timer
}

// startDrag follows window h, which the user began to move.
func (a *App) startDrag(h winapi.HWND) {
	if a.drag != nil && a.drag.dwell != nil {
		a.drag.dwell.Stop()
	}
	home := a.displayByHandle(winapi.MonitorFromRect(winapi.FrameBounds(h)))
	a.drag = &drag{h: h, from: winapi.WindowRect(h), home: home, at: home, snaps: winapi.SnapsAtEdges()}
	a.drag.normal, _ = winapi.NormalRect(h)
}

// cardHome is where the window goes back to from the card a drag that ended
// with it at r made of it, and whether it was dragged there at all: one that
// was resized was not. A maximized or snapped window changes size as well as
// it is dragged, back to what it was before, and goes back to where it was
// then, a normal window as after any drag. One that Windows snapped or
// maximized as it was let go at the display's edge, snapped, was dropped
// there for that.
func (g *drag) cardHome(r winapi.Rect, snapped bool) (winapi.Rect, bool) {
	switch {
	case r.W() == g.from.W() && r.H() == g.from.H():
		return g.from, true
	case snapped || resized(g.from, r):
		return winapi.Rect{}, false
	case g.normal.Empty():
		return g.from, true
	}
	return g.normal, true
}

// resized reports whether a window that went from one rectangle to another
// of another size was resized by its border: the sides across from the ones
// held stay where they were. One restored by a drag comes under the pointer,
// off on every side.
func resized(from, to winapi.Rect) bool {
	if from.W() == to.W() && from.H() == to.H() {
		return false
	}
	return (from.Left == to.Left || from.Right == to.Right) && (from.Top == to.Top || from.Bottom == to.Bottom)
}

// dragOver makes way for a window dragged onto another display, as macOS
// does: the stage there flies into the strip once the window comes over,
// and back out should the window leave again before it is let go.
func (a *App) dragOver() {
	g := a.drag
	if !a.ready || g == nil {
		return
	}
	// By its visible frame, as displayOf goes: a switch must not take the
	// window for one of the stage it leaves, and park it under the pointer.
	// Not by its size: crossing to a display of another DPI resizes it.
	d := a.displayByHandle(winapi.MonitorFromRect(winapi.FrameBounds(g.h)))
	if d != g.at {
		g.at, g.since = d, time.Now()
	}
	if d == g.over {
		return
	}
	if o := g.over; o != nil {
		g.over = nil
		a.switchStage(o, g.stage, g.h, false, false)
	}
	if d == nil || d == g.home || !a.managed(d) || !a.settings.HideInactive {
		return
	}
	if wait := dwell - time.Since(g.since); wait > 0 {
		if g.dwell == nil {
			g.dwell = after(wait, func() {
				g.dwell = nil
				if a.drag == g {
					a.dragOver()
				}
			})
		}
		return
	}
	w, ok := a.listed(g.h)
	if !ok {
		return
	}
	stage := a.heading(d)
	if slices.Contains(stage, w.App) {
		return
	}
	g.over, g.stage = d, stage
	a.switchStage(d, []string{w.App}, g.h, false, false)
}

// windowMoved puts the app of a window moved to another display on that
// display's stage: the user put it there to use it, so it must not be taken
// for a stray and parked. A window dragged into a strip takes its app off
// the stage instead.
func (a *App) windowMoved(h winapi.HWND) {
	g := a.drag
	moved := g != nil && g.h == h
	// Dropped in a strip, unless it was a resize that ended over it, or
	// Windows snapped the window at the edge the strip is by.
	var into *display
	var spot dropSpot
	if moved {
		cur := winapi.Cursor()
		if d := a.stripUnder(cur); d != nil && a.takesDrag(d, cur) && !winapi.IsArranged(h) && !winapi.IsZoomed(h) {
			into, spot = d, d.strip.dropAt(d.strip.toLocal(cur))
		}
		// Where it was let go.
		a.dragOver()
	}
	if g != nil && g.dwell != nil {
		g.dwell.Stop()
	}
	a.drag = nil
	if !moved {
		// A move whose start went unseen.
		g = &drag{}
	}
	if !a.ready || a.park.IsParked(h) {
		return
	}
	a.listWindows()
	w, ok := a.listed(h)
	if !ok {
		return
	}
	switch d := into; {
	case d == nil:
	case d != g.home:
		stage := g.stage
		if d != g.over {
			stage = a.heading(d)
		}
		a.leave(g.home, w)
		a.sendAcross(d, w, stage, spot)
		return
	case spot.ok:
		// One that was resized, or that Windows maximized as it was let go,
		// stays where it is.
		if home, ok := g.cardHome(winapi.WindowRect(h), winapi.IsZoomed(h) || winapi.IsArranged(h)); ok {
			a.sendToStrip(d, w, home, spot)
			return
		}
	}
	d := a.displayOf(w)
	if d != g.home {
		a.leave(g.home, w)
	}
	// A stage that did not make way during the drag, as one whose windows
	// are never hidden or one let go of at once, takes the window now.
	if d != nil && a.managed(d) && !slices.Contains(a.heading(d), w.App) {
		// A tab torn off a browser is a window that opens as it is dragged.
		next := a.opensOn(d, w)
		if next == nil {
			next = []string{w.App}
		}
		a.switchStage(d, next, w.HWND, false, false)
	}
}

// leave lets display d go of the app of window w, just moved off it, at
// once rather than once its stage settles, unless a window of the app
// stays there: should the stage be left empty, the one before comes back.
func (a *App) leave(d *display, w catalog.Window) {
	// The window may sit on another display already, its stage where it
	// left: ask that display, not where the window is (stagedOn).
	if d == nil || !d.model.OnStage(w.App) || slices.ContainsFunc(a.windows, func(o catalog.Window) bool {
		return o.App == w.App && o.HWND != w.HWND && a.displayOf(o) == d
	}) {
		return
	}
	d.model.Leave(w.App)
	if d.model.Empty() {
		d.refill = true
	}
}

// followMoved puts the app of the window in front on the stage of its
// display, should it have moved there without a drag, as with
// Win+Shift+Arrow or by itself: it takes the stage as a dropped window
// does, rather than be parked for a stray once it loses the focus. It
// reports whether it started a switch.
func (a *App) followMoved() bool {
	if !a.settings.HideInactive || a.drag != nil || a.fg.h != 0 || a.fg.timer != nil {
		return false
	}
	fg := catalog.RootOwner(winapi.Foreground())
	w, ok := a.listed(fg)
	if !ok || a.park.IsParked(fg) {
		return false
	}
	d := a.displayOf(w)
	if a.stagedOn(w) != nil || d == nil || !a.managed(d) || d.model.Settling(time.Now()) {
		return false
	}
	debugf("%q moved to %s", w.Title, d.mon.Device)
	a.switchStage(d, []string{w.App}, w.HWND, false, false)
	return true
}

// stripUnder returns the display whose strip shows under a point.
func (a *App) stripUnder(p winapi.Point) *display {
	d := a.displayByHandle(winapi.MonitorFromPoint(p))
	if d == nil || !a.managed(d) || d.strip == nil || !d.strip.shown || !d.strip.rect.Contains(p) {
		return nil
	}
	return d
}

// sendToStrip takes a window dragged into a display's strip off the stage,
// onto the card it was dropped on or into one of its own; the others stay. It
// goes back to home, where the drag began (drag.cardHome), for when it
// returns.
func (a *App) sendToStrip(d *display, w catalog.Window, home winapi.Rect, to dropSpot) {
	debugf("%q dragged into the strip, %+v", w.Title, to)
	var homes map[winapi.HWND]winapi.Rect
	if a.settings.HideInactive {
		homes = map[winapi.HWND]winapi.Rect{w.HWND: home}
	} else {
		// Nothing is parked: the window goes back at once.
		winapi.Move(w.HWND, home.Left, home.Top)
	}
	a.sendOff(d, []winapi.HWND{w.HWND}, to, homes)
}

// sendAcross puts a window dragged into the strip of another display onto the
// card there it was dropped on, or into one of its own, and the stage there
// back as it was before the window came over. The window moves onto that
// display, clear of the strip, for when it comes out of the card.
func (a *App) sendAcross(d *display, w catalog.Window, stage []string, to dropSpot) {
	debugf("%q dragged into the strip of %s, %+v", w.Title, d.mon.Device, to)
	f := winapi.FitInto(w.Frame, d.mon.Handle)
	winapi.Move(w.HWND, w.Rect.Left+f.Left-w.Frame.Left, w.Rect.Top+f.Top-w.Frame.Top)
	app := w.App
	// Only this window goes where it was dropped, not those of its app there
	// already. A switch that runs names the apps as they are: they go along.
	if !a.busy() && slices.ContainsFunc(a.windows, func(o catalog.Window) bool {
		return o.App == w.App && o.HWND != w.HWND && a.displayOf(o) == d
	}) {
		app = a.standAlone(d, w)
	}
	next := slices.DeleteFunc(slices.Clone(stage), func(x string) bool { return x == app })
	a.start(&switchRequest{d: d, next: next, drop: to, dropped: []string{app}})
}
