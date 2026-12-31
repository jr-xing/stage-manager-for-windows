package app

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lineup is the list of the windows on a display's stage at the top of its
// strip (settings.StageList). The strip shows what is off the stage; once
// the stage holds several windows, one in front hides the others, and the
// list keeps them in sight: a small live picture of each, the active one
// ringed, to bring forward with a click.
//
// The pictures are DWM thumbnails of the windows, drawn by DWM over the
// strip's own drawing: live, as the windows change, and costing the apps
// nothing. A still would ask each app to draw itself (PrintWindow), which
// some apps flash at, and be out of date at once.
type lineup struct {
	// order is the windows as listed, kept from frame to frame so that a
	// click, which changes the z-order, does not shuffle the list under
	// the pointer.
	order []winapi.HWND
	// known are the windows already listed, which new ones fade in among.
	known  map[winapi.HWND]bool
	thumbs map[winapi.HWND]*lineThumb
	// failed are windows DWM would not show, which keep the still or icon
	// the strip draws under where the picture would be.
	failed map[winapi.HWND]bool
	shown  bool // the list showed in the last frame
	// tints are the colors of the tiles of windows that show one
	// (tint.go), from their pictures as the screen shows them; sampling
	// is set while those are read, and wake is set to look again.
	tints    map[winapi.HWND]lineTint
	sampling bool
	wake     *time.Timer
	// picked are the windows selected with Ctrl, for the key and the tiles'
	// buttons and menus to act on together (apart.go).
	picked []winapi.HWND
	// drag is the tile held, if any.
	drag tileDrag
}

// tileDrag is a tile of the list dragged down the strip, to a card or to a
// gap between two (dropspot.go).
type tileDrag struct {
	h      winapi.HWND // 0 for none
	dx, dy float32     // how far it is dragged
	moved  bool        // the press became a drag, so it is no click
}

// lineTint is the background and the edge of the tile of a window, of the
// color the window mostly shows.
type lineTint struct{ bg, edge style.Color }

// A tile's color is read from its picture once DWM has drawn the picture
// in its place, and again now and then, as windows change what they show.
const (
	lineupSettle   = 250 * time.Millisecond
	lineupResample = 3 * time.Second
	tintFade       = 400 * time.Millisecond
)

// lineThumb is DWM's picture of a listed window, where it last put it.
type lineThumb struct {
	t         winapi.Thumbnail
	dest, src winapi.Rect
	op        float64
	visible   bool
	next      time.Time // when to read its colors again
}

// thumbAt is where a frame wants a window's picture: the area, in DIPs of
// the strip, it is fitted in, and how opaque it is.
type thumbAt struct {
	area ui.Rect
	op   float32
}

// stageWindows returns the windows on a display's stage, as its list shows
// them: by app, in the order the apps came on the stage, each app's
// windows in the order they were first listed and new ones after, front
// first. It returns none with the list turned off.
func (s *strip) stageWindows() []catalog.Window {
	if !s.a.settings.StageList || !s.a.ready {
		s.line.order = s.line.order[:0]
		return nil
	}
	out := orderWindows(s.d.onStage, s.line.order)
	s.line.order = s.line.order[:0]
	for _, w := range out {
		s.line.order = append(s.line.order, w.HWND)
	}
	return out
}

// orderWindows returns the windows of the apps in groups, app by app, each
// app's windows as known has them, and new ones after, front first.
func orderWindows(groups []*group, known []winapi.HWND) []catalog.Window {
	pos := make(map[winapi.HWND]int, len(known))
	for i, h := range known {
		pos[h] = i
	}
	var out []catalog.Window
	for _, g := range groups {
		ws := slices.Clone(g.windows)
		slices.SortStableFunc(ws, func(x, y catalog.Window) int {
			px, okx := pos[x.HWND]
			py, oky := pos[y.HWND]
			switch {
			case okx && oky:
				return px - py
			case okx:
				return -1
			case oky:
				return 1
			}
			return frontFirst(x, y)
		})
		out = append(out, ws...)
	}
	return out
}

// lineupFor lays out the list of a display's stage in a strip of the given
// size, as stageWindows lists it.
func (s *strip) lineupFor(width, height float32) lineupLayout {
	return layoutLineup(len(s.stageWindows()), width, height, s.right())
}

// activeOf is the window of the list to ring: the one the user is in, or,
// while they are in none of them, as in the taskbar, the front-most.
func (s *strip) activeOf(ws []catalog.Window) winapi.HWND {
	if h := s.a.fg.prev; slices.ContainsFunc(ws, func(w catalog.Window) bool { return w.HWND == h }) {
		return h
	}
	front := ws[0]
	for _, w := range ws[1:] {
		if w.Z < front.Z {
			front = w
		}
	}
	return front.HWND
}

// A tile is dark and see-through, as the strip's pills are; lighter under
// the pointer, and tinted with the accent while its window is the active one.
var (
	lineupTile    = style.RGBA(18, 18, 22, 0.66)
	lineupTileHot = style.RGBA(44, 44, 52, 0.8)
	lineupTileOn  = style.RGBA(30, 30, 38, 0.82)
	lineupEdge    = style.RGBA(255, 255, 255, 0.12)
	lineupMuted   = style.RGBA(255, 255, 255, 0.62)
)

// lineupView draws the list of the windows on the stage, laid out in l,
// with dx the strip's slide in or out. It returns where it takes the
// pointer, empty where it does not show.
func (s *strip) lineupView(l lineupLayout, ws []catalog.Window, dx float32) ui.Rect {
	a, d := s.a, s.d
	want := map[winapi.HWND]thumbAt{}
	defer func() {
		s.thumbWant = want
		s.placeThumbs(want, dx)
	}()
	if l.box.W <= 0 || d.inOverview {
		s.line.shown, s.line.picked = false, nil
		s.endTileDrag()
		return ui.Rect{}
	}
	gone := func(h winapi.HWND) bool {
		return !slices.ContainsFunc(ws, func(w catalog.Window) bool { return w.HWND == h })
	}
	s.line.picked = slices.DeleteFunc(s.line.picked, gone)
	if h := s.line.drag.h; h != 0 && gone(h) {
		s.endTileDrag()
	}
	if !s.line.shown {
		// The list comes in as the stage gets its second window, every
		// tile fading in, rather than being there all at once.
		s.line.known = nil
	}
	s.line.shown = true
	accent, _ := a.accent()
	active := s.activeOf(ws)
	names := map[string]string{}
	for _, g := range d.onStage {
		names[g.app] = g.name
	}
	// The tile being dragged comes last, over the others.
	order := make([]int, len(l.tiles))
	for i := range order {
		order[i] = i
	}
	held := s.line.drag.h
	slices.SortStableFunc(order, func(x, y int) int {
		return int(b2f(ws[x].HWND == held)) - int(b2f(ws[y].HWND == held))
	})
	for _, i := range order {
		w := ws[i]
		op, area := s.lineTile(w, names[w.App], i, ws, l.tiles[i], l.thumbs[i], w.HWND == active, accent)
		want[w.HWND] = thumbAt{area: area, op: op}
	}
	if l.more.W > 0 {
		s.lineMore(l.more, len(ws)-len(l.tiles))
	}
	listed := map[winapi.HWND]bool{}
	for _, w := range ws {
		listed[w.HWND] = true
	}
	s.line.known = listed
	if !s.shown {
		return ui.Rect{}
	}
	return l.box
}

// lineupLift is how much a tile grows under the pointer, as the Dock's
// icons do, so that the window a click would bring forward stands out of
// the column. Around its center, a tile of the tallest pictures grows by
// less than half the gap on either side, and never reaches its neighbors.
const lineupLift = 0.06

// linePart keys a value a tile of the list animates, and the targets of
// the tile (part "") and of its buttons.
type linePart struct {
	h    winapi.HWND
	part string
}

// lineTile draws the tile of w, the i-th window of the list ws, at r, its
// picture to show at thumb, and handles its input. It returns how far it
// has faded in, which its picture follows, and where the picture goes as
// the tile grows under the pointer.
func (s *strip) lineTile(w catalog.Window, name string, i int, ws []catalog.Window, r, thumb ui.Rect, active bool, accent style.Color) (float32, ui.Rect) {
	a, d, v, n := s.a, s.d, s.v, len(ws)
	tr := a.tr()
	part := func(p string) linePart { return linePart{w.HWND, p} }
	key := part("")
	if !s.line.known[w.HWND] {
		v.jump(part("op"), 0)
	}
	op := v.to(part("op"), 1, fadeQuick)
	drag := &s.line.drag
	dragged := drag.h == w.HWND && drag.moved
	// The buttons are the tile's too. While a tile is dragged, none shows
	// its own, nor does a card carried over the list light one up.
	hovered := (v.hovered(key) || v.hovered(part("close")) || v.hovered(part("apart"))) && !drag.moved
	hot := v.to(part("hot"), b2f(hovered || dragged), fadeQuick)
	on := v.to(part("on"), b2f(active), fadeQuick)
	picked := slices.Contains(s.line.picked, w.HWND)
	sel := v.to(part("sel"), b2f(picked), fadeQuick)
	// The tile takes its window's color once it is known, fading into it;
	// a window of none, or of none yet, keeps the plain one. The active
	// tile's edge is the accent either way.
	base, rim := lineupTile.Mix(lineupTileOn.Mix(accent, 0.3), on), lineupEdge
	if tint, ok := s.line.tints[w.HWND]; ok {
		base, rim = tint.bg, tint.edge
	}
	base, rim = v.fadeColor(part("bg"), base), v.fadeColor(part("edge"), rim)
	// Selected, it is filled with the accent, as a selected file is.
	base = base.Mix(accent, 0.75*sel)
	bg := base.Mix(style.RGBA(255, 255, 255, float32(base.A)/255), 0.12*hot)
	edge := rim.Mix(accent, max(on, sel))
	// The tile grows around its center, and DWM's picture, which is not
	// drawn with it, is grown the same way; lifted, it casts a deeper
	// shadow.
	k := 1 + lineupLift*hot
	// Held, it moves with the pointer, inside the strip; let go where nothing
	// takes it, it slides back.
	var ox, oy float32
	if dragged {
		ox, oy = s.keepIn(r, drag.dx, drag.dy, k)
		ox, oy = v.jump(part("dx"), ox), v.jump(part("dy"), oy)
	} else {
		ox, oy = v.to(part("dx"), 0, cardBack), v.to(part("dy"), 0, cardBack)
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	// shown is where a part of the tile shows, grown and moved with it.
	shown := func(p ui.Rect) ui.Rect {
		p = grown(p, k, cx, cy)
		p.X, p.Y = p.X+ox, p.Y+oy
		return p
	}
	lifted := shown(thumb)
	title := w.Title
	if title == "" {
		title = name
	}

	// A card's request takes this window as a set of its own. The menu and
	// the buttons act on every window selected, should this be one of them, as
	// they do on files.
	one := func() *set {
		return newSet([]*group{{app: w.App, windows: []catalog.Window{w}}})
	}
	all := func() *set { return s.pickedWith(w, ws) }
	many, closing := 1, tr.CloseWindow
	if picked {
		many = len(s.line.picked)
	}
	if many > 1 {
		closing = tr.CloseWindows
	}
	// It takes the pointer where it shows, grown and dragged.
	t := v.target(key, shown(r))
	t.cursor = style.CursorPointer
	t.press = func() { *drag = tileDrag{h: w.HWND} }
	t.drag = func(dx, dy float32) { s.dragTile(w.HWND, dx, dy) }
	t.release = func(canceled bool) { s.dropTile(w, ws, canceled) }
	t.click = func(mods ui.Modifiers) {
		if drag.moved {
			// Dropped, not clicked: the tile is still under the pointer.
			drag.moved = false
			return
		}
		if mods&ui.Ctrl != 0 {
			s.pick(w.HWND)
			return
		}
		debugf("lineup: %x %q clicked", w.HWND, title)
		s.line.picked = nil
		s.redrawFront()
		a.request(actFront, d, one())
	}
	t.menu = func(m *ui.Menu) {
		m.Item(tr.BringToFront).OnClick(func() { a.request(actFront, d, one()) })
		m.Item(tr.SendToStrip).OnClick(func() { a.request(actUnstage, d, all()) })
		if many < n {
			m.Item(tr.MoveApart).OnClick(func() { a.request(actApart, d, all()) })
		}
		m.Separator()
		m.Item(tr.NameStage).OnClick(func() { a.request(actName, d, one()) })
		m.Separator()
		m.Item(closing).OnClick(func() { a.request(actClose, d, all()) })
	}

	// No tooltip: MyGo draws those in the window, where DWM's pictures
	// would cover them. The caption shows the title, and assistive
	// technology reads it whole.
	ui.Box().Style(posRect(r), style.Radius(8), style.Background(bg), style.BorderWidth(1+on), style.BorderColor(edge),
		style.Shadow(style.BoxShadow{Y: 4 + 4*hot, Blur: 14 + 8*hot, Color: style.RGBA(0, 0, 0, 0.3+0.15*hot)}),
		style.Scale(k), style.Translate(ox, oy), style.Opacity(op)).Description(title).Children(func() {
		// The caption: the window's place in the list, as 1/2, a check once
		// it is selected, and its title. While the pointer is on the tile, a
		// button in the place of the first gives the window a stage of its
		// own, and another at the caption's end closes it: far apart, neither
		// is hit for the other. The latter keeps out of the row: a title,
		// which does not shrink below its text, would push it off the tile.
		place := fmt.Sprintf("%d/%d", i+1, n)
		placeW := float32(8 + 6*len(place))
		row := r.W - 2*lineupInset - 2
		titleW := row - placeW - 5
		if hovered {
			titleW -= lineupCloseSize + 5
		}
		ui.Row().Style(pos(lineupInset+1, 0, row, lineupCaption), style.Align(style.Center), style.Gap(5)).Children(func() {
			if hovered && many < n {
				hit := shown(ui.Rect{X: r.X + lineupInset + 1, Y: r.Y + float32(lineupCaption-lineupCloseSize)/2, W: placeW, H: lineupCloseSize})
				apartButton(v, part("apart"), hit, placeW, accent, tr.MoveApart, func() { a.request(actApart, d, all()) })
			} else {
				ui.Row().Style(style.Width(placeW), style.Height(14), style.NoShrink(true), style.Radius(4),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(style.RGBA(255, 255, 255, 0.14).Mix(accent, on))).Children(func() {
					if picked {
						ui.Icon(checkIcon).Style(style.FontSize(12), style.TextColor(white))
					} else {
						ui.Text(place).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(white), style.MaxLines(1))
					}
				})
			}
			weight := style.FontWeight(style.Regular)
			if active {
				weight = style.FontWeight(style.Bold)
			}
			ui.Text(title).Style(style.FontSize(11), style.TextColor(lineupMuted.Mix(white, max(on, hot, sel))), style.MaxLines(1),
				style.MaxWidth(max(titleW, 0)), style.Shrink(1), weight)
		})
		if hovered {
			bx, by := r.W-lineupInset-1-lineupCloseSize, float32(lineupCaption-lineupCloseSize)/2
			hit := shown(ui.Rect{X: r.X + bx, Y: r.Y + by, W: lineupCloseSize, H: lineupCloseSize})
			closeButton(v, part("close"), func() ui.Rect { return hit }, lineupCloseSize, style.RGBA(255, 255, 255, 0.12), closing,
				func() { a.request(actClose, d, all()) }, pos(bx, by, lineupCloseSize, lineupCloseSize))
		}
		// Under the picture, which covers it, the still the window last
		// left, or its icon: what shows where DWM would not show it, and
		// in the headless tests.
		if s.line.thumbs[w.HWND] == nil {
			pic := thumb
			pic.X -= r.X
			pic.Y -= r.Y
			if st := a.media.still(w.HWND); st != nil {
				ui.Image(st.card).Fit(ui.FillBox).Style(posRect(fitIn(pic, w.Aspect())), style.Radius(min(stillRadius(pic.H), 3)))
			} else if icon := a.media.cachedIcon(w); icon != nil {
				sz := min(pic.H*0.6, 28)
				ui.Image(icon).Style(pos(pic.X+(pic.W-sz)/2, pic.Y+(pic.H-sz)/2, sz, sz), style.Opacity(0.8))
			}
		}
		// The app's icon, in the tile's outer bottom corner as on the
		// cards: the bottom-left, or the bottom-right in a strip on the
		// right. The picture's area keeps clear of it (layoutLineup), since
		// DWM would draw the picture over it.
		if icon := a.media.cachedIcon(w); icon != nil {
			x := float32(lineupInset)
			if s.right() {
				x = r.W - lineupInset - lineupIcon
			}
			ui.Image(icon).Style(pos(x, r.H-lineupInset-lineupIcon, lineupIcon, lineupIcon))
		}
	})
	return op, lifted
}

// pick selects a window of the list, or no longer, as Ctrl+click does a file.
func (s *strip) pick(h winapi.HWND) {
	if i := slices.Index(s.line.picked, h); i >= 0 {
		s.line.picked = slices.Delete(s.line.picked, i, i+1)
	} else {
		s.line.picked = append(s.line.picked, h)
	}
	debugf("lineup %s: picked %x", s.d.mon.Device, s.line.picked)
	s.redraw()
}

// pickedWith is the windows an action on the tile of w is for, as a set of
// their own: those selected in the list ws, if w is one of them, else w.
func (s *strip) pickedWith(w catalog.Window, ws []catalog.Window) *set {
	in := []catalog.Window{w}
	if slices.Contains(s.line.picked, w.HWND) {
		in = slices.DeleteFunc(slices.Clone(ws), func(x catalog.Window) bool { return !slices.Contains(s.line.picked, x.HWND) })
	}
	var groups []*group
	for i, x := range in {
		if n := len(groups); n > 0 && groups[n-1].app == x.App {
			groups[n-1].windows = append(groups[n-1].windows, x)
			continue
		}
		groups = append(groups, &group{app: x.App, windows: []catalog.Window{x}, z: i})
	}
	return newSet(groups)
}

// dragTile moves the tile of window h, held, by dx and dy as the pointer
// moves.
func (s *strip) dragTile(h winapi.HWND, dx, dy float32) {
	g := &s.line.drag
	if g.h != h {
		return
	}
	g.dx, g.dy = g.dx+dx, g.dy+dy
	if !g.moved && strayed(ui.Point{X: g.dx, Y: g.dy}, ui.Point{}, dragSlop) {
		g.moved = true
		s.setDragging(true)
	}
	if g.moved {
		s.setDrop(s.tileDrop())
		s.redrawFront()
	}
}

// dropTile lets go of the tile of w, and sends its window, or every one
// selected with it, where it was dropped.
func (s *strip) dropTile(w catalog.Window, ws []catalog.Window, canceled bool) {
	g := &s.line.drag
	if g.h != w.HWND {
		return
	}
	moved, to := g.moved, s.drop
	s.endTileDrag()
	// Told to the click that may follow at once, which it is not.
	g.moved = moved && !canceled && s.v.keyAt(s.v.at) == linePart{w.HWND, ""}
	s.redrawFront()
	if moved && to.ok && !canceled {
		s.a.requestDrop(s.d, s.pickedWith(w, ws), to)
	}
}

// tileDrop is where the tile being dragged would go, let go now: nowhere
// over the list it is from.
func (s *strip) tileDrop() dropSpot {
	at := s.v.at
	if s.v.shift != nil {
		d := s.v.shift()
		at.X, at.Y = at.X-d.X, at.Y-d.Y
	}
	if inside(s.lineupHit, at.X, at.Y, 0) {
		return dropSpot{}
	}
	return s.dropAt(at.X, at.Y)
}

// endTileDrag lets go of the tile held, if any.
func (s *strip) endTileDrag() {
	if s.line.drag.h == 0 {
		return
	}
	s.line.drag = tileDrag{}
	s.setDragging(false)
	s.setDrop(dropSpot{})
}

// apartIcon is the mark of the button that gives a window a stage of its own:
// an arrow out of a window.
var apartIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><path d="M10 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-4"/><path d="M14 4h6v6"/><path d="M20 4l-8.5 8.5"/></svg>`))

// apartButton draws the button that gives a window of the list a stage of its
// own, as wide as the place it stands in for. It takes the pointer as the
// target key of v at hit, in DIPs of the window.
func apartButton(v *surface, key any, hit ui.Rect, width float32, accent style.Color, tip string, move func()) {
	t := v.target(key, hit)
	t.cursor = style.CursorPointer
	t.click = func(ui.Modifiers) { move() }
	hot := v.to(keyPart{key, "hot"}, b2f(v.hovered(key)), fadeQuick)
	ui.Row().Style(style.Width(width), style.Height(lineupCloseSize), style.NoShrink(true), style.Radius(5),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(style.RGBA(255, 255, 255, 0.18).Mix(accent, hot))).Label(tip).Children(func() {
		ui.Icon(apartIcon).Style(style.FontSize(12), style.TextColor(white))
	})
}

// lineupCloseSize is the size of the button that closes a window of the
// list.
const lineupCloseSize = 16

// closeButton draws a round button that closes windows, size DIPs across,
// rest its color until the pointer is on it, when it turns red, placed by
// at. It takes the pointer as the target key of v where hit says, in DIPs
// of the window, or not at all for a nil hit, as it fades away.
func closeButton(v *surface, key any, hit func() ui.Rect, size float32, rest style.Color, tip string, close func(), at style.Attr) {
	if hit != nil {
		t := v.target(key, ui.Rect{})
		t.place = hit
		t.cursor = style.CursorPointer
		t.click = func(ui.Modifiers) { close() }
	}
	// Its red has a key of its own: the caller may fade the button in by
	// key, which heads elsewhere while the pointer is beside it.
	hot := v.to(keyPart{key, "hot"}, b2f(v.hovered(key)), fadeQuick)
	ui.Box().Style(at, style.Radius(size/2), style.Background(rest.Mix(style.RGBA(232, 17, 35, 0.95), hot))).Label(tip).
		Draw(func(p *ui.Painter, r ui.Rect) {
			k := r.W * 0.3
			x0, y0, x1, y1 := r.X+k, r.Y+k, r.X+r.W-k, r.Y+r.H-k
			p.StrokePath(new(ui.Path).MoveTo(x0, y0).LineTo(x1, y1).MoveTo(x1, y0).LineTo(x0, y1), 1.4, white)
		})
}

// lineMore draws the line that counts the windows the list has no room
// for; a click spreads out every window of the display.
func (s *strip) lineMore(r ui.Rect, n int) {
	v := s.v
	const key = "lineup.more"
	t := v.target(key, r)
	t.cursor = style.CursorPointer
	t.click = func(ui.Modifiers) { s.a.requestOverview(s.d) }
	hot := v.to(key, b2f(v.hovered(key)), fadeQuick)
	ui.Row().Style(posRect(r), style.Radius(8), style.Align(style.Center), style.Justify(style.Center),
		style.Background(lineupTile.Mix(lineupTileHot, hot)), style.BorderWidth(1), style.BorderColor(lineupEdge)).Children(func() {
		ui.Textf(s.a.tr().StageListMore, n).Style(style.FontSize(11), style.TextColor(lineupMuted.Mix(white, hot)), style.MaxLines(1))
	})
}

// placeThumbs puts DWM's pictures of the listed windows where the frame
// wants them, dx DIPs across as the strip slides, and takes away those of
// windows no longer listed. A picture keeps to its window's shape, fitted
// in its area. DWM takes the changes in with the next frame it composes.
func (s *strip) placeThumbs(want map[winapi.HWND]thumbAt, dx float32) {
	if s.hwnd == 0 {
		return
	}
	if s.line.thumbs == nil {
		s.line.thumbs = map[winapi.HWND]*lineThumb{}
		s.line.failed = map[winapi.HWND]bool{}
	}
	for h, th := range s.line.thumbs {
		if _, ok := want[h]; ok {
			continue
		}
		if !slices.Contains(s.line.order, h) {
			th.t.Unregister()
			delete(s.line.thumbs, h)
			delete(s.line.tints, h)
		} else if th.visible {
			th.t.Hide()
			th.visible = false
		}
	}
	for h := range s.line.failed {
		if !slices.Contains(s.line.order, h) {
			delete(s.line.failed, h)
		}
	}
	px := func(v float32) int32 { return int32(math.Round(float64(v) * s.scale)) }
	for h, at := range want {
		th := s.line.thumbs[h]
		if th == nil {
			if s.line.failed[h] {
				continue
			}
			t, ok := winapi.RegisterThumbnail(s.hwnd, h)
			if !ok {
				debugf("lineup: no thumbnail of %x", h)
				s.line.failed[h] = true
				continue
			}
			th = &lineThumb{t: t}
			s.line.thumbs[h] = th
			// The still or icon under it goes in the next frame.
			s.redrawFront()
		}
		src, aspect := pictureOf(h)
		f := fitIn(at.area, aspect)
		dest := winapi.Rect{Left: px(f.X + dx), Top: px(f.Y), Right: px(f.X + dx + f.W), Bottom: px(f.Y + f.H)}
		op := float64(at.op)
		if th.visible && dest == th.dest && src == th.src && math.Abs(op-th.op) < 0.004 {
			continue
		}
		if dest != th.dest || src != th.src {
			// Moved or resized, it is read again once DWM has drawn it.
			th.next = time.Now().Add(lineupSettle)
		}
		th.t.Show(dest, src, op)
		th.dest, th.src, th.op, th.visible = dest, src, op, op > 0
	}
	s.sampleTints()
}

// pictureOf is the part of a window its picture shows, in the window's own
// coordinates, and its shape: the visible frame, without the borders it
// resizes by, which are see-through.
func pictureOf(h winapi.HWND) (src winapi.Rect, aspect float64) {
	frame, win := winapi.FrameBounds(h), winapi.WindowRect(h)
	if frame.Empty() {
		frame = win
	}
	return frame.Offset(-win.Left, -win.Top), float64(frame.W()) / float64(max(frame.H(), 1))
}

// sampleTints reads the colors of the windows of the list from their
// pictures, as the screen shows them in the strip, which is above other
// windows: what DWM drew, and nothing asked of the apps. It reads those
// due, on a goroutine, as a screen copy may wait for DWM's next frame, and
// has the strip draw again if a color changed. Not while windows fly, nor
// while the strip is away: something else would be where the pictures
// are.
func (s *strip) sampleTints() {
	if s.line.sampling || !s.visible || !s.shown || s.a.busy() || s.d.inOverview {
		return
	}
	now := time.Now()
	type job struct {
		h winapi.HWND
		r winapi.Rect
	}
	var jobs []job
	var soonest time.Time
	for h, th := range s.line.thumbs {
		if !th.visible || th.op < 0.99 {
			continue
		}
		if now.Before(th.next) {
			if soonest.IsZero() || th.next.Before(soonest) {
				soonest = th.next
			}
			continue
		}
		jobs = append(jobs, job{h, th.dest.Offset(s.rect.Left, s.rect.Top)})
	}
	if !soonest.IsZero() && s.line.wake == nil {
		s.line.wake = after(soonest.Sub(now)+10*time.Millisecond, func() {
			s.line.wake = nil
			if s.win != nil {
				s.redrawFront()
			}
		})
	}
	if len(jobs) == 0 {
		return
	}
	s.line.sampling = true
	go func() {
		type found struct {
			h       winapi.HWND
			r, g, b float64
			ok      bool
		}
		var out []found
		for _, j := range jobs {
			img := winapi.CaptureScreen(j.r)
			if blank(img) {
				// The screen is locked, or the secure desktop is up: the
				// copy shows nothing of the window, which keeps its color.
				continue
			}
			r, g, b, ok := dominantColor(img)
			out = append(out, found{j.h, r, g, b, ok})
		}
		post(func() {
			s.line.sampling = false
			if s.line.tints == nil {
				s.line.tints = map[winapi.HWND]lineTint{}
			}
			changed := false
			for _, j := range jobs {
				if th := s.line.thumbs[j.h]; th != nil {
					th.next = time.Now().Add(lineupResample)
				}
			}
			for _, f := range out {
				if s.line.thumbs[f.h] == nil {
					continue
				}
				old, had := s.line.tints[f.h]
				if !f.ok {
					if had {
						delete(s.line.tints, f.h)
						changed = true
					}
					continue
				}
				var t lineTint
				t.bg, t.edge = tileTint(f.r, f.g, f.b)
				if !had || t != old {
					s.line.tints[f.h] = t
					changed = true
				}
			}
			if changed {
				debugf("lineup %s: tints %d", s.d.mon.Device, len(s.line.tints))
			}
			// Again, for those due, or the wake for the next.
			s.redrawFront()
		})
	}()
}

// fadeColor returns a color that goes to c, under key, as a tile's color
// changes.
func (v *surface) fadeColor(key linePart, c style.Color) style.Color {
	a := fadeOver(tintFade)
	part := func(p string) linePart { return linePart{key.h, key.part + p} }
	r := v.to(part("r"), float32(c.R), a)
	g := v.to(part("g"), float32(c.G), a)
	b := v.to(part("b"), float32(c.B), a)
	al := v.to(part("a"), float32(c.A), a)
	u8 := func(v float32) uint8 { return uint8(min(max(v+0.5, 0), 255)) }
	return style.RGBA(u8(r), u8(g), u8(b), float32(u8(al))/255)
}

// dropThumbs lets go of every picture of the list, as the strip closes.
func (s *strip) dropThumbs() {
	if s.line.wake != nil {
		s.line.wake.Stop()
		s.line.wake = nil
	}
	for h, th := range s.line.thumbs {
		th.t.Unregister()
		delete(s.line.thumbs, h)
	}
}

// overLineup reports whether a screen point is over the list of the
// stage's windows.
func (s *strip) overLineup(p winapi.Point) bool {
	r := s.lineupHit
	x, y := s.toLocal(p)
	return inside(r, x, y, 0)
}

// bringForward brings a window of the stage in front of the others there.
func (a *App) bringForward(w catalog.Window) {
	winapi.Activate(w.HWND)
	a.redraw()
}
