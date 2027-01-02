package app

import (
	"cmp"
	"slices"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The stages in the overview: its windows stand by stage, in the order of
// the strip, so that one is found where the user keeps it rather than where
// it happened to be. Dragged onto another stage, a window joins it, and let
// go anywhere else it has a stage of its own there; the overview stays open
// meanwhile, for more of them to be sorted.

const (
	// A window dragged shrinks to this, to uncover where it goes.
	carryScale = 0.6
	// The panel of a stage's radius, and how far its name rises above it.
	panelRadius = 16
	panelRise   = 12
)

var (
	// stageFill and stageLine are the panel of a stage, and hereFill and
	// hereLine that of the one the user is on.
	stageFill = style.RGBA(255, 255, 255, 0.09)
	stageLine = style.RGBA(255, 255, 255, 0.16)
	hereFill  = style.RGBA(255, 255, 255, 0.17)
	hereLine  = style.RGBA(255, 255, 255, 0.55)
	ruleColor = style.RGBA(255, 255, 255, 0.18)
)

// ovStage is a stage in the overview: the windows that go on the stage
// together.
type ovStage struct {
	app    string // the first of its apps, which tells it
	name   string // what the user called it, or ""
	staged bool   // it is the one on the stage
	tiles  []winapi.HWND
	shelf  ui.Rect // the row of stages it is in, in DIPs of the window
	// Its panel moves with the windows, in DIPs of the window. A stage of
	// one window takes its place as any, but shows none (toOp 0): the
	// window tells as much by itself.
	from, to     ui.Rect
	fromOp, toOp float32
}

// at is where the panel of s shows, e of the way.
func (s *ovStage) at(e float32) (ui.Rect, float32) {
	return mixRect(s.from, s.to, e), s.fromOp + (s.toOp-s.fromOp)*e
}

func mixRect(a, b ui.Rect, e float32) ui.Rect {
	return ui.Rect{X: a.X + (b.X-a.X)*e, Y: a.Y + (b.Y-a.Y)*e, W: a.W + (b.W-a.W)*e, H: a.H + (b.H-a.H)*e}
}

// ovCarry is the window the user drags in the overview.
type ovCarry struct {
	h winapi.HWND
	// gx and gy are where on the window the pointer took it, from 0 to 1.
	gx, gy float32
	at     pose // where it shows, as last drawn
	// put is set once it is let go: it stays there until it sets off.
	put bool
}

// ovDrop is where a window dragged goes, let go where it is.
type ovDrop struct {
	// into is the app that tells the stage it joins, or "" for a stage of
	// its own, in the strip above that of the app below ("" for the end).
	into, below string
	ok          bool // false: back to its place
}

// plan gives every window its place, and every stage its panel, as the
// display's stages are now. Those that showed go on from where they are;
// moved is the window that made the difference, or 0.
func (o *overview) plan(moved winapi.HWND) {
	a, d := o.a, o.d
	was := o.stages
	o.stages = nil
	order := map[string]int{} // of an app in its stage
	of := map[string]int{}    // the stage of an app
	add := func(apps []*group, name string, staged bool) {
		for i, g := range apps {
			order[g.app], of[g.app] = i, len(o.stages)
		}
		o.stages = append(o.stages, ovStage{app: apps[0].app, name: name, staged: staged})
	}
	// A strip that lists every stage has the one the user is on in its slot;
	// it comes first otherwise.
	if len(d.onStage) > 0 && !slices.ContainsFunc(d.sets, func(s *set) bool { return s.staged }) {
		add(d.onStage, d.model.Name(d.onStage[0].app), true)
	}
	for _, s := range d.sets {
		add(s.apps, s.name, s.staged)
	}
	// By app, and by handle, which stays the same as long as the window: in
	// the z-order they would change places with every use. The minimized come
	// last.
	sorted := make([]*ovTile, 0, len(o.tiles))
	for i := range o.tiles {
		if t := &o.tiles[i]; !t.closing {
			sorted = append(sorted, t)
		}
	}
	slices.SortStableFunc(sorted, func(x, y *ovTile) int {
		return cmp.Or(cmp.Compare(b2f(x.w.Iconic), b2f(y.w.Iconic)), cmp.Compare(order[x.w.App], order[y.w.App]),
			cmp.Compare(x.name, y.name), cmp.Compare(x.w.HWND, y.w.HWND))
	})
	byStage := make([][]*ovTile, len(o.stages))
	var rest []*ovTile
	for _, t := range sorted {
		if i, ok := of[t.w.App]; ok && !t.free {
			byStage[i] = append(byStage[i], t)
		} else {
			rest = append(rest, t)
		}
	}
	// A stage whose windows are all closing has nothing to show.
	kept := o.stages[:0]
	var tiles [][]*ovTile
	for i, s := range o.stages {
		if len(byStage[i]) > 0 {
			kept, tiles = append(kept, s), append(tiles, byStage[i])
		}
	}
	o.stages = kept
	sizes := func(ts []*ovTile) []overviewItem {
		out := make([]overviewItem, len(ts))
		for i, t := range ts {
			out[i] = t.size
		}
		return out
	}
	items := make([][]overviewItem, len(tiles))
	for i, ts := range tiles {
		items[i] = sizes(ts)
	}
	l := layoutStages(o.area, items, sizes(rest))
	for i := range o.stages {
		s := &o.stages[i]
		for j, t := range tiles[i] {
			t.slot = o.screen(l.slots[i][j])
			s.tiles = append(s.tiles, t.w.HWND)
		}
		s.shelf, s.to = l.shelves[i], l.panels[i]
		// One window needs no panel, unless there is more to tell of it: its
		// name, or that it is the stage, where that is not simply the first.
		s.toOp = b2f(len(s.tiles) > 1 || s.name != "" || s.staged && a.settings.AllStages)
		s.from, s.fromOp = s.to, 0
		if was == nil {
			s.fromOp = s.toOp
		}
		// It is the one that had most of its windows.
		best, most := -1, 0
		for j, w := range was {
			n := 0
			for _, h := range w.tiles {
				if h != moved && slices.Contains(s.tiles, h) {
					n++
				}
			}
			if n > most {
				best, most = j, n
			}
		}
		if best >= 0 {
			s.from, s.fromOp = was[best].from, was[best].fromOp
			was[best].tiles = nil
		}
	}
	for i, t := range rest {
		t.slot = o.screen(l.rest[i])
	}
	o.rule = l.rule
}

// spreadOut sends every window to its place, from where it is.
func (o *overview) spreadOut() {
	for i := range o.tiles {
		t := &o.tiles[i]
		if t.closing {
			// Its window closed: it stays out of sight.
			t.to, t.toOp, t.toSh = coast(t.from, t.vel, overviewTime), 0, t.fromSh
			continue
		}
		t.to, t.toOp, t.toSh = t.slot, 1, overviewShade
	}
}

// arrive has the windows and the panels rest where they went.
func (o *overview) arrive() {
	for i := range o.tiles {
		t := &o.tiles[i]
		t.from, t.vel, t.fromOp, t.fromSh = t.to, pose{}, t.toOp, t.toSh
	}
	for i := range o.stages {
		s := &o.stages[i]
		s.from, s.fromOp = s.to, s.toOp
	}
	o.spreadFrom = o.spreadTo
}

// tileOf is the tile of window h, or nil.
func (o *overview) tileOf(h winapi.HWND) *ovTile {
	if i := slices.IndexFunc(o.tiles, func(t ovTile) bool { return t.w.HWND == h }); i >= 0 {
		return &o.tiles[i]
	}
	return nil
}

// stageOf is the stage window h is in, or -1.
func (o *overview) stageOf(h winapi.HWND) int {
	return slices.IndexFunc(o.stages, func(s ovStage) bool { return slices.Contains(s.tiles, h) })
}

// movable reports whether t can be dragged to another stage. The windows of
// none cannot, nor those minimized, which are on no stage until they are back.
func (o *overview) movable(t *ovTile) bool {
	return !t.free && !t.w.Iconic && !t.closing && o.stageOf(t.w.HWND) >= 0
}

// carried is the window dragged, if it is t.
func (o *overview) carried(t *ovTile) *ovCarry {
	if c := o.carry; c != nil && c.h == t.w.HWND {
		return c
	}
	return nil
}

// drag follows the pointer with window h, pressed: past dragSlop, it comes
// along, and letting go of it is no click.
func (o *overview) drag(h winapi.HWND) {
	t := o.tileOf(h)
	if t == nil || !o.phase.live() {
		return
	}
	if o.carry == nil {
		// Called off with Escape, it does not start again.
		if o.dragged || !strayed(o.v.at, o.v.pressAt, dragSlop) {
			return
		}
		g := o.glide(time.Now())
		at, _, _ := t.at(g, g.eased(!o.turned))
		x, y, w, hh := o.local(at)
		part := func(d, size float32) float32 { return min(max(d/max(size, 1), 0), 1) }
		o.dragged = true
		o.carry = &ovCarry{h: h, gx: part(o.v.pressAt.X-x, w), gy: part(o.v.pressAt.Y-y, hh), at: at}
	}
	o.v.redraw()
}

// release lets go of window h where it is.
func (o *overview) release(h winapi.HWND, canceled bool) {
	c := o.carry
	if c == nil || c.h != h || c.put {
		return
	}
	to := o.dropAt(o.v.at)
	if canceled {
		to = ovDrop{}
	}
	c.put = true
	post(func() {
		if o.carry == c {
			o.drop(h, to)
		}
	})
}

// calledOff sends the window dragged back to its place, if there is one, and
// reports whether there was.
func (o *overview) calledOff() bool {
	if o.carry == nil {
		return false
	}
	if !o.carry.put {
		o.sort(0)
	}
	return true
}

// dropAt is where the window dragged goes, let go with the pointer at p.
func (o *overview) dropAt(p ui.Point) ovDrop {
	c := o.carry
	if c == nil || o.d == nil {
		return ovDrop{}
	}
	k := float32(o.scale)
	if !(ui.Rect{W: float32(o.rect.W()) / k, H: float32(o.rect.H()) / k}).Contains(p) {
		return ovDrop{}
	}
	own := o.stageOf(c.h)
	if own < 0 {
		return ovDrop{}
	}
	for i := range o.stages {
		if o.stages[i].to.Contains(p) {
			return ovDrop{into: o.stages[i].app, ok: i != own}
		}
	}
	// The windows of its app that are minimized go wherever it goes.
	if !slices.ContainsFunc(o.stages[own].tiles, func(h winapi.HWND) bool {
		t := o.tileOf(h)
		return h != c.h && t != nil && !t.w.Iconic
	}) {
		// It has a stage of its own.
		return ovDrop{}
	}
	// In the order the stages are read: before the first one below the
	// pointer, or right of it in its row.
	for i := range o.stages {
		s := &o.stages[i]
		if p.Y < s.shelf.Y || p.Y < s.shelf.Y+s.shelf.H && p.X < s.to.X+s.to.W/2 {
			for _, h := range s.tiles {
				// Not itself, which leaves.
				if t := o.tileOf(h); h != c.h && t != nil && !t.w.Iconic {
					return ovDrop{below: t.w.App, ok: true}
				}
			}
		}
	}
	return ovDrop{ok: true}
}

// drop puts window h where the user dropped it, and has every window go to
// the place that leaves it.
func (o *overview) drop(h winapi.HWND, to ovDrop) {
	a, d := o.a, o.d
	t := o.tileOf(h)
	if t == nil || !o.phase.live() || a.quitting {
		return
	}
	if !to.ok || !o.movable(t) {
		o.sort(0)
		return
	}
	// The user points at a window, so that one goes, without the others of
	// its app.
	same := 0
	for _, w := range a.windows {
		if w.App == t.w.App && a.displayOf(w) == d {
			same++
		}
	}
	if same > 1 {
		t.w.App = a.standAlone(d, t.w)
		for i := range a.windows {
			if a.windows[i].HWND == h {
				a.windows[i].App = t.w.App
			}
		}
	}
	now := time.Now()
	did := false
	if to.into != "" {
		did = d.model.Join(t.w.App, to.into, now)
	} else {
		did = d.model.Alone(t.w.App, to.below, now)
	}
	debugf("overview: %x dropped on %q, below %q: moved %v, stage %v", h, to.into, to.below, did, d.model.Stage())
	groups := a.groupsOf(d)
	if p := o.tileOf(o.picked); p != nil && p.w.Iconic && !p.free {
		// Picked before the overview was called back, it is on the stage.
		groups = joinGroups(groups, p.w, p.name)
	}
	o.groups = groups
	a.arrange(d, groups, now)
	a.redraw()
	o.sort(h)
}

// sort has every window go to its place as the stages are now, those
// unmoved too: moved, the one dropped, may have made them make room.
func (o *overview) sort(moved winapi.HWND) {
	start := o.halt(time.Now())
	if o.phase != ovSorting && !o.to(ovSorting) {
		return
	}
	o.plan(moved)
	o.spreadOut()
	o.setOff(start)
}

// carriedTo is where the window dragged shows, in DIPs of the window, w by h
// at its place: under the pointer, by the point it was taken at.
func (o *overview) carriedTo(c *ovCarry, w, h float32) (x, y, cw, ch float32) {
	k := o.v.to(ovPart{c.h, "carry"}, carryScale, precise(springFollow, 0.0005))
	if c.put {
		return o.local(c.at)
	}
	cw, ch = w*k, h*k
	x, y = o.v.at.X-c.gx*cw, o.v.at.Y-c.gy*ch
	c.at = o.screen(ui.Rect{X: x, Y: y, W: cw, H: ch})
	return x, y, cw, ch
}

// drawStages draws the panels behind the windows, e of the way and spread
// out as far as spread says; to is where the window dragged would go.
func (o *overview) drawStages(e, spread float32, to ovDrop) {
	v := o.v
	for i := range o.stages {
		s := &o.stages[i]
		r, op := s.at(e)
		aim := v.to(ovPart{s.tiles[0], "aim"}, b2f(to.ok && to.into == s.app), fadeQuick)
		if op = max(op, aim) * spread; op < 0.01 {
			continue
		}
		fill, line, width := stageFill, stageLine, float32(1)
		if s.staged {
			fill, line, width = hereFill, hereLine, 1.5
		}
		ui.Box().Style(posRect(r), style.Radius(panelRadius), style.Background(fill.Mix(hereFill, aim)),
			style.BorderWidth(width+1.5*aim), style.BorderColor(line.Mix(ringColor, aim)), style.Opacity(op))
		if s.name != "" {
			ui.Row().Style(pos(r.X+panelRadius, r.Y-panelRise, r.W-2*panelRadius, 2*panelRise), style.Align(style.Center), style.Opacity(op)).Children(func() {
				ui.Text(s.name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(white), style.MaxLines(1),
					style.MaxWidth(r.W-2*panelRadius), style.Background(nameTagColor), style.Padding(3, 10), style.Radius(panelRise))
			})
		}
	}
	if o.rule.H > 0 {
		ui.Box().Style(posRect(o.rule), style.Background(ruleColor), style.Opacity(spread))
	}
}
