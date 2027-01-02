package app

import (
	"math"

	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

// Strip geometry in DIPs of the strip window. The cards share one left
// edge and are centered as a group; they shrink as apps are added so the
// whole strip fits, and scroll past that. A strip on the right of its
// display is the mirror image of one on the left: everything that keeps to
// the display's edge there, the cards' outer edges, the axis they turn
// about and the icons, keeps to the right edge, and the windows behind a
// card peek out toward the stage.
const (
	stripPadLeft  = 18
	stripPadRight = 12 // a turned card shows narrower than its place, which adds to this; a flat one still has room to grow under the pointer and shake
	stripMargin   = 28
	minCardScale  = 0.46
	tiltStep      = 4 // degrees a resting card turns for each step of the tilt setting: the default 6 turns it 24°
	maxStacked    = 3
	// The cards keep clear of a band at the bottom of the strip, where the
	// panel that opens the overview shows, footerInset above the strip's
	// bottom edge and as far below the cards.
	footerInset = 14
	// A card is no taller than maxCardHeight, and grows by cardHoverLift
	// under the pointer: together, the most a still in it shows at. Growing
	// is all a card does there, by as much as measured on macOS (6 to 7%).
	maxCardHeight = 172
	cardHoverLift = 1.065
)

// panel is the size of the panel that opens the overview, as the settings
// give it: its width a share of the cards', and its height in DIPs.
type panel struct{ share, h float32 }

// cardTilts returns the degrees a card in the strip turns at a tilt setting,
// the pointer over it or not, as on macOS, and one being dragged, which
// turns a quarter of that to face the user.
func cardTilts(level int) (rest, dragged float32) {
	rest = float32(level) * tiltStep
	return rest, rest / 4
}

// mirror reflects r across the middle of within, as a strip on the right
// is the one on the left reflected.
func mirror(r, within ui.Rect) ui.Rect {
	r.X = 2*within.X + within.W - r.X - r.W
	return r
}

// turnSign is which way the cards of a strip turn: those on the right turn
// the other way, about their right edge.
func turnSign(right bool) float32 {
	if right {
		return -1
	}
	return 1
}

// turnedCard projects a w×h card turned deg degrees about its left edge,
// seen from dist away: its right edge, gone back, comes to rx from the left
// one, and rh above and below the middle.
func turnedCard(w, h, deg, dist float32) (rx, rh float32) {
	sin, cos := math.Sincos(float64(deg) * math.Pi / 180)
	k := dist / (dist + w*float32(sin))
	return w * float32(cos) * k, h / 2 * k
}

// stripLayout places n cards in a strip of the given size, gap DIPs apart
// at full size; the gap shrinks with the cards.
type stripLayout struct {
	cards   []ui.Rect // the area each card's windows take, top first
	scale   float32   // how much the cards shrank to fit, 1 at full size
	content float32   // height of all cards, for scrolling
	extent  float32   // distance from one card to the next
}

// head is how far from the top the cards keep clear of the list of the
// stage's windows (layoutLineup), 0 with none, and at is where the middle of
// the cards goes, as a share of the way down (settings.CardsAt).
func layoutStrip(n int, width, height, scroll, gap float32, p panel, head, at float32, right bool) stripLayout {
	pw := max(width-stripPadLeft-stripPadRight, 40)
	ph := min(pw*0.66, maxCardHeight)
	extent := ph + gap
	// The highest a card may start, below the list, and the lowest it may
	// end: above the panel's band.
	top := max(stripMargin, head)
	foot := p.h + footerInset
	bottom := height - stripMargin - foot
	avail := max(bottom-top, 1)
	s := float32(1)
	if n > 0 {
		s = min(max(avail/(float32(n)*extent-gap), minCardScale), 1)
	}
	l := stripLayout{scale: s, extent: extent * s}
	total := float32(n)*extent*s - gap*s
	l.content = total + top + stripMargin + foot
	// The cards' middle goes at of the way down the strip, between its
	// margins: at 0.5 they are centered on the display, as on macOS, and
	// lower they are nearer to hand. Should that come within a card's
	// distance of the list, they go down as far as keeps that distance, but
	// no further than at of the way down the room below the list, so as not
	// to leave the top bare instead. Few cards, or a short list, leave the
	// cards where they are as the list comes and goes; when they do move,
	// they slide there (cardMotion). Nor do they reach the band.
	down := func(from float32) float32 { return from + at*(height-stripMargin-from) - total/2 }
	clear := min(top+l.extent, down(top))
	y0 := max(min(max(down(stripMargin), clear), bottom-total), top)
	if total > avail {
		y0 = top - scroll
	}
	for i := 0; i < n; i++ {
		card := ui.Rect{X: stripPadLeft, Y: y0 + float32(i)*extent*s, W: pw * s, H: ph * s}
		if right {
			card = mirror(card, ui.Rect{W: width})
		}
		l.cards = append(l.cards, card)
	}
	return l
}

// slotAt is the slot a card dropped at height y goes into: before the
// first card whose middle is below it.
func (l stripLayout) slotAt(y float32) int {
	for i, c := range l.cards {
		if y < c.Y+c.H/2 {
			return i
		}
	}
	return len(l.cards)
}

// nearestSlot is the slot whose card's middle is nearest to height y: where
// a card of the strip dragged to there goes.
func (l stripLayout) nearestSlot(y float32) int {
	best, dist := 0, float32(math.MaxFloat32)
	for i, c := range l.cards {
		if d := float32(math.Abs(float64(c.Y + c.H/2 - y))); d < dist {
			best, dist = i, d
		}
	}
	return best
}

// passCard is how far past the middle of another card, as a share of the
// distance between two, a card dragged up or down the strip goes before
// that one makes way for it. Short of it, it is over the card, and may be
// dropped into it.
const passCard = 0.15

// overCard tells what card from of the strip is over, dragged to height y,
// with room made for it at slot room: the card it may be dropped into, or -1
// for none, and the slot room is made at now, right before that card, which
// so stays where it is, or at y. Pass is passCard, or more to keep over the
// card longer.
func (l stripLayout) overCard(from, room int, y, pass float32) (slot, over int) {
	to := l.nearestSlot(y)
	if to == room {
		return room, -1
	}
	before, way := to-1, float32(1)
	if to < room {
		before, way = to+1, -1
	}
	if c := l.cards[to]; (y-(c.Y+c.H/2))*way > pass*l.extent {
		return to, -1
	}
	slots, _ := makeRoom(len(l.cards), from, before)
	for i, at := range slots {
		if i != from && at == to {
			return before, i
		}
	}
	return to, -1
}

// makeRoom places the n cards of a strip as it makes room at slot to for
// a card: card from of its own on its way there, the others closing up
// behind it and parting before it, or, with from -1, a card coming in from
// another strip; to -1 makes none. It returns the slot each card shows in
// and how many slots the strip lays out.
func makeRoom(n, from, to int) (slots []int, total int) {
	slots = make([]int, n)
	for i := range slots {
		slots[i] = i
	}
	switch {
	case to < 0:
		return slots, n
	case from < 0:
		for i := to; i < n; i++ {
			slots[i]++
		}
		return slots, n + 1
	}
	for i := range slots {
		j := i
		if j > from {
			j--
		}
		if j >= to {
			j++
		}
		slots[i] = j
	}
	slots[from] = to
	return slots, n
}

// maxScroll is how far a strip with this layout scrolls.
func (l stripLayout) maxScroll(height float32) float32 {
	return max(0, l.content-height)
}

// scrollTo returns the scroll that shows card i of a strip laid out at scroll
// whole, between the list of the stage's windows (head, as in layoutStrip) and
// the band of the overview's panel: the one it has if the card is in view
// already, else just far enough to bring it to the nearer edge. A strip whose
// cards all fit does not scroll.
func (l stripLayout) scrollTo(i int, scroll, height float32, p panel, head float32) float32 {
	if i < 0 || i >= len(l.cards) {
		return scroll
	}
	top := max(stripMargin, head)
	bottom := height - stripMargin - p.h - footerInset
	c := l.cards[i]
	switch {
	case c.Y < top:
		scroll -= top - c.Y
	case c.Y+c.H > bottom:
		scroll += c.Y + c.H - bottom
	}
	return min(max(scroll, 0), l.maxScroll(height))
}

// stackWindows places up to three windows of an app in a card, front
// first. Every window gets the same height, as in Alt+Tab, so wide windows
// are not thin strips; the ones behind step up and toward the stage: to
// the right, or to the left in a strip on the right.
func stackWindows(card ui.Rect, aspects []float64, right bool) []ui.Rect {
	n := min(len(aspects), maxStacked)
	out := make([]ui.Rect, n)
	// Room for the windows behind to peek out above and to the right.
	step := card.H * 0.08
	room := step * float32(n-1)
	var frontTop, frontH float32
	for i := 0; i < n; i++ {
		k := float32(i)
		sc := 1 - 0.1*k
		h := (card.H - room) * sc
		if i > 0 {
			h = frontH * sc // never taller than the window in front
		}
		w := h * float32(aspects[i])
		if maxW := (card.W - room*1.4) * sc; w > maxW {
			w = maxW
			h = w / float32(aspects[i])
		}
		if i == 0 {
			frontTop, frontH = card.Y+(card.H-h-room)/2+room, h
		}
		out[i] = ui.Rect{X: card.X + step*k*1.4, Y: frontTop - step*k, W: w, H: h}
		if right {
			out[i] = mirror(out[i], card)
		}
	}
	return out
}

// stack places the windows a set's card shows in card, front first.
func (s *set) stack(card ui.Rect, right bool) []ui.Rect {
	ws := s.stacked()
	aspects := make([]float64, len(ws))
	for i, w := range ws {
		aspects[i] = w.Aspect()
	}
	return stackWindows(card, aspects, right)
}

// markRect is where the dashed outline of the stage last left goes around
// the windows of its card, stack, front first: a little out from all of
// them, its corners rounding as far again as the front window's do.
func markRect(stack []ui.Rect) (ui.Rect, float32) {
	x0, y0 := stack[0].X, stack[0].Y
	x1, y1 := x0+stack[0].W, y0+stack[0].H
	for _, r := range stack[1:] {
		x0, y0 = min(x0, r.X), min(y0, r.Y)
		x1, y1 = max(x1, r.X+r.W), max(y1, r.Y+r.H)
	}
	pad := max(stack[0].H*0.07, 6)
	r := ui.Rect{X: x0 - pad, Y: y0 - pad, W: x1 - x0 + 2*pad, H: y1 - y0 + 2*pad}
	return r, stillRadius(stack[0].H) + pad
}

// stillRadius rounds the corners of a window's still h DIPs tall, in a
// card and in flight alike: a flight lands in its card's still, and any
// difference shows as the corners jumping. Windows 11 rounds a window's
// corners by 8 pixels; a small still is rounded less, as a small card.
// Windows 10 leaves them square, and so are its stills.
func stillRadius(h float32) float32 {
	if !roundWindows {
		return 0
	}
	return max(min(h*0.045, windowRadius), 3)
}

// windowRadius is how far Windows 11 rounds the corners of a window, in
// DIPs.
const windowRadius = 8

// badgeRect places the badge that marks the card of the stage: a small
// circle over the inner bottom corner of the frame markRect puts round the
// card's windows (stack), as the app's icon is over the outer one, a little
// way out of the corner along both its edges. It keeps within, the strip's
// window in the card's own coordinates, as the card may sit nearer the
// window's edge than the badge reaches past it.
func badgeRect(stack []ui.Rect, card ui.Rect, iconScale float32, right bool, within ui.Rect) ui.Rect {
	icon := min(max(card.H*0.34, 22), 52) * iconScale
	size := icon * badgeShare
	// Out of the corner by the same measure whatever the badge's size, so that
	// a smaller one is where a larger was.
	reach := icon * 0.36
	r, _ := markRect(stack)
	x := r.X + r.W + reach
	if right {
		x = r.X - reach
	}
	// The center, kept a hair off the window's edge by the circle's radius.
	room := size/2 + 2
	x = min(max(x, within.X+room), within.X+within.W-room)
	y := r.Y + r.H - reach
	return ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}
}

// badgeShare is the badge's size against the app's icon: it only says where
// the stage is, so it is well under the icon, which says which app.
const badgeShare = 0.55

// lifted is r, in card, scaled by lift around the middle of the card's
// outer edge, as the card scales.
func lifted(card, r ui.Rect, lift float32, right bool) ui.Rect {
	x, mid := card.X, card.Y+card.H/2
	if right {
		x += card.W
	}
	return ui.Rect{X: x + (r.X-x)*lift, Y: mid + (r.Y-mid)*lift, W: r.W * lift, H: r.H * lift}
}

// iconRect places an app's icon over the outer bottom corner of its front
// window: the bottom-left one, or the bottom-right in a strip on the right.
func iconRect(front ui.Rect, card ui.Rect, iconScale float32, right bool) ui.Rect {
	size := min(max(card.H*0.34, 22), 52) * iconScale
	r := ui.Rect{X: front.X - size*0.22, Y: front.Y + front.H - size*0.7, W: size, H: size}
	if right {
		r = mirror(r, front)
	}
	return r
}

// iconRow places the icons of a card's first n apps, which overlap a
// little, from the first app's in the corner toward the stage. More than the
// card is wide enough for overlap further, to end where it does.
func iconRow(front ui.Rect, card ui.Rect, n int, iconScale float32, right bool) []ui.Rect {
	ir := iconRect(front, card, iconScale, right)
	step := ir.W * 0.62
	if n > 1 {
		room := card.X + card.W - ir.X - ir.W
		if right {
			room = ir.X - card.X
		}
		step = min(step, max(room, 0)/float32(n-1))
	}
	step *= turnSign(right)
	out := make([]ui.Rect, n)
	for i := range out {
		out[i] = ir
		out[i].X += float32(i) * step
	}
	return out
}

// footerButton is where the panel shows: under the cards and centered on
// them, its share of their width.
func footerButton(width, height float32, p panel, right bool) ui.Rect {
	cw := max(width-stripPadLeft-stripPadRight, 40)
	w := cw * p.share
	r := ui.Rect{X: stripPadLeft + (cw-w)/2, Y: height - footerInset - p.h, W: w, H: p.h}
	if right {
		r = mirror(r, ui.Rect{W: width})
	}
	return r
}

// footerBand is where the pointer brings up the panel, and a click opens
// the overview: the panel and footerInset around it, down to the strip's
// bottom edge. A narrow panel leaves the rest of the bottom to the desktop.
func footerBand(width, height float32, p panel, right bool) ui.Rect {
	r := footerButton(width, height, p, right)
	x0, x1 := max(r.X-footerInset, 0), min(r.X+r.W+footerInset, width)
	return ui.Rect{X: x0, Y: r.Y - footerInset, W: x1 - x0, H: height - r.Y + footerInset}
}

// jointButton is where the panel shows when the corner button below it
// joins it into one (corner.go): flush with the strip's left and bottom
// edges, which are the display's left edge and the taskbar's top, and out
// to where the panel ends on its own. The corner button is as wide.
func jointButton(width, height float32, p panel) ui.Rect {
	r := footerButton(width, height, p, false)
	return ui.Rect{X: 0, Y: height - p.h, W: r.X + r.W, H: p.h}
}

// jointBand is where a joined panel takes the pointer: the panel, and
// footerInset above it and to its right, as footerBand.
func jointBand(width, height float32, p panel) ui.Rect {
	r := jointButton(width, height, p)
	return ui.Rect{X: 0, Y: r.Y - footerInset, W: min(r.W+footerInset, width), H: r.H + footerInset}
}

// inside reports whether the point x, y is in r grown by slop on every
// side; an empty r holds no point.
func inside(r ui.Rect, x, y, slop float32) bool {
	return r.W > 0 && x >= r.X-slop && x < r.X+r.W+slop && y >= r.Y-slop && y < r.Y+r.H+slop
}

// glyphAspect is how tall the overview's mark is for its width: four
// windows of a wide display's shape.
const glyphAspect = 0.78

// jointGlyphBox sizes the overview's mark on a joined button width DIPs
// wide, top DIPs of the strip's panel over below DIPs of the corner button,
// and places it from the panel's top (jointGlyph). Each half draws its part
// of the one mark, so both work it out here: apart, the halves would show
// two marks that do not meet. A corner button alone is one with no panel
// over it, top 0.
func jointGlyphBox(top, below, width float32) (g, gh, y float32) {
	g = min(18, (top+below)*0.42, width*0.6)
	gh = g * glyphAspect
	return g, gh, jointGlyph(top, below, gh)
}

// settledNear reports whether a nearness of the pointer, next, is too
// close to cur to be worth drawing a frame for: small steps on the way wait
// for the next, the ends do not, so that a panel or button shows in full
// and goes away entirely.
func settledNear(next, cur float32) bool {
	return next == cur || next != 0 && next != 1 && math.Abs(float64(next-cur)) < 0.03
}

// jointGlyph is the top of the overview's mark, gh tall, in a joined
// button: top DIPs of the strip's panel over below DIPs of the corner
// button, from the panel's top. It is centered on the two, but kept off
// the seam between them, in the taller: the two halves are two windows,
// whose pixels need not meet exactly at every scale.
func jointGlyph(top, below, gh float32) float32 {
	const clear = 2
	y := (top + below - gh) / 2
	if y < top && y+gh > top {
		if below >= top {
			y = min(top+clear, top+below-gh)
		} else {
			y = max(top-clear-gh, 0)
		}
	}
	return y
}

// The overview's panel begins to come in with the pointer panelReach DIPs
// from it and is in full panelFull from it, so it is there by the time the
// pointer gets to it, as the Dock is when it comes up.
const (
	panelReach = 90
	panelFull  = 16
)

// panelNearness is how far the panel shows, 0 to 1, with the pointer dist
// DIPs from it.
func panelNearness(dist float32) float32 { return nearness(dist, panelReach, panelFull) }

// nearness is how far something that comes in as the pointer nears it
// shows, 0 to 1, with the pointer dist DIPs from it: nothing from reach
// away, in full from full away, easing in and out of the ends.
func nearness(dist, reach, full float32) float32 {
	k := min(max((reach-dist)/(reach-full), 0), 1)
	return k * k * (3 - 2*k)
}

// rectDist is how far a point is from r, 0 inside it.
func rectDist(r ui.Rect, x, y float32) float32 {
	dx := max(r.X-x, 0, x-r.X-r.W)
	dy := max(r.Y-y, 0, y-r.Y-r.H)
	return float32(math.Hypot(float64(dx), float64(dy)))
}

// The overview (overview.go) shows the windows by stage: those that go on
// the stage together side by side in a block, the blocks in the order of the
// strip, and the windows of no stage below them all, a little smaller.
// Distances are in DIPs.
const (
	// Under each window: its icon, which sticks out of its bottom edge, and
	// its title.
	ovCaption = 50
	// Between the windows of a stage, and from them to the edge of its panel.
	ovGapX      = 24
	ovGapY      = 6
	ovPad       = 16
	ovPadBottom = 4
	// Between the stages, with room for a name on the edge of a panel.
	ovStageGap = 24
	// Between the stages and the windows of none, a line in the middle.
	ovRestGap   = 36
	ovRestScale = 0.7
	// ovDepth is how many rows a stage's windows may take, at most.
	ovDepth = 4
	// ovDeeper is how much larger one more row has to show the windows.
	ovDeeper = 1.2
)

// overviewItem is the size of a window the overview spreads out, in DIPs.
type overviewItem struct{ w, h float32 }

// stagesLayout is where the overview shows the windows.
type stagesLayout struct {
	slots  [][]ui.Rect // the windows of each stage
	panels []ui.Rect   // what each stage takes, captions and all
	// shelves is the row of stages each is in, across the whole area.
	shelves []ui.Rect
	rest    []ui.Rect // the windows of no stage
	rule    ui.Rect   // the line between them and the stages, empty for none
}

// layoutStages spreads windows over area by stage, in the order given, which
// it never changes: a window is found where it was the last time. The stages
// fill rows as words fill lines, and so do the windows of none, below. Every
// window gets the height of the tallest row that lets them all fit, though
// none shows larger than it is. Stages of many windows may stack them in
// several rows, where that shows them all clearly larger.
func layoutStages(area ui.Rect, stages [][]overviewItem, rest []overviewItem) stagesLayout {
	top := float32(1)
	for _, s := range stages {
		for _, it := range s {
			top = max(top, it.h)
		}
	}
	for _, it := range rest {
		top = max(top, it.h/ovRestScale)
	}
	best, depth := float32(0), 1
	for d := 1; d <= ovDepth; d++ {
		lo, hi := float32(0), top
		if _, ok := placeStages(area, area.W, stages, rest, top, d); ok {
			lo = top
		} else {
			for range 20 {
				mid := (lo + hi) / 2
				if _, ok := placeStages(area, area.W, stages, rest, mid, d); ok {
					lo = mid
				} else {
					hi = mid
				}
			}
		}
		// More rows have to be well worth it: the windows would otherwise
		// change about between side by side and stacked as a few come and go.
		if lo > best*ovDeeper {
			best, depth = lo, d
		}
	}
	// With more windows than there is room for, they show tiny, past the edge.
	best = max(best, 8)
	out, _ := placeStages(area, area.W, stages, rest, best, depth)
	// As many rows, but evenly filled, rather than one left over in the last.
	rows := out.rows()
	lo, hi := float32(0), area.W
	for range 12 {
		mid := (lo + hi) / 2
		if l, ok := placeStages(area, mid, stages, rest, best, depth); ok && l.rows() == rows {
			out, hi = l, mid
		} else {
			lo = mid
		}
	}
	return out
}

// rows is how many rows the stages take.
func (l stagesLayout) rows() int {
	n := 0
	for i, s := range l.shelves {
		if i == 0 || s.Y != l.shelves[i-1].Y {
			n++
		}
	}
	return n
}

// placeStages places the windows at most h tall, those of a stage in up to
// depth rows and the rows of stages up to width wide, centered in area, and
// reports whether they all fit.
func placeStages(area ui.Rect, width float32, stages [][]overviewItem, rest []overviewItem, h float32, depth int) (stagesLayout, bool) {
	size := func(it overviewItem, h float32) (w, th float32) {
		th = min(h, max(it.h, 1))
		return th * max(it.w, 1) / max(it.h, 1), th
	}
	l := stagesLayout{slots: make([][]ui.Rect, len(stages)), panels: make([]ui.Rect, len(stages)), shelves: make([]ui.Rect, len(stages))}
	ok := true
	// Each stage by itself, at the origin.
	for i, s := range stages {
		slots := make([]ui.Rect, len(s))
		var rows [][2]int
		n, at := min(depth, len(s)), 0
		for r := range n {
			k := len(s) / n
			if r < len(s)%n {
				k++
			}
			rows = append(rows, [2]int{at, at + k})
			at += k
		}
		widths := make([]float32, n)
		wide, y := float32(0), float32(ovPad)
		for r, row := range rows {
			x, band := float32(0), float32(0)
			for j := row[0]; j < row[1]; j++ {
				w, th := size(s[j], h)
				slots[j] = ui.Rect{X: x, W: w, H: th}
				x += w + ovGapX
				band = max(band, th)
			}
			widths[r] = x - ovGapX
			wide = max(wide, widths[r])
			for j := row[0]; j < row[1]; j++ {
				slots[j].Y = y + (band-slots[j].H)/2
			}
			y += band + ovCaption + ovGapY
		}
		for r, row := range rows {
			for j := row[0]; j < row[1]; j++ {
				slots[j].X += ovPad + (wide-widths[r])/2
			}
		}
		l.slots[i] = slots
		l.panels[i] = ui.Rect{W: wide + 2*ovPad, H: y - ovGapY + ovPadBottom}
	}
	// flow fills rows with boxes from y down and returns where they end.
	flow := func(n int, box func(i int) (w, h float32), width, gapX, gapY, y float32, put func(i int, x float32, row ui.Rect)) float32 {
		for from := 0; from < n; {
			sum, tall, to := float32(0), float32(0), from
			for to < n {
				w, th := box(to)
				if to > from && sum+gapX+w > width {
					break
				}
				if to > from {
					sum += gapX
				}
				sum, tall = sum+w, max(tall, th)
				to++
			}
			ok = ok && sum <= width
			x := area.X + (area.W-sum)/2
			for i := from; i < to; i++ {
				w, _ := box(i)
				put(i, x, ui.Rect{X: area.X, Y: y, W: area.W, H: tall})
				x += w + gapX
			}
			y += tall + gapY
			from = to
		}
		if n > 0 {
			y -= gapY
		}
		return y
	}
	y := flow(len(stages), func(i int) (float32, float32) { return l.panels[i].W, l.panels[i].H }, width, ovStageGap, ovStageGap, area.Y,
		func(i int, x float32, row ui.Rect) {
			p := &l.panels[i]
			p.X, p.Y = x, row.Y+(row.H-p.H)/2
			for j := range l.slots[i] {
				l.slots[i][j].X += p.X
				l.slots[i][j].Y += p.Y
			}
			l.shelves[i] = row
		})
	if len(rest) > 0 {
		if len(stages) > 0 {
			l.rule = ui.Rect{X: area.X, Y: y + ovRestGap/2, W: area.W, H: 1}
			y += ovRestGap
		}
		l.rest = make([]ui.Rect, len(rest))
		y = flow(len(rest), func(i int) (float32, float32) {
			w, th := size(rest[i], h*ovRestScale)
			return w, th + ovCaption
		}, area.W, ovGapX, ovGapY, y, func(i int, x float32, row ui.Rect) {
			w, th := size(rest[i], h*ovRestScale)
			l.rest[i] = ui.Rect{X: x, Y: row.Y + (row.H-ovCaption-th)/2, W: w, H: th}
		})
	}
	ok = ok && y <= area.Y+area.H
	// The whole of it in the middle of the area.
	down := (area.Y + area.H - y) / 2
	for i := range stages {
		l.panels[i].Y += down
		l.shelves[i].Y += down
		for j := range l.slots[i] {
			l.slots[i][j].Y += down
		}
	}
	for i := range l.rest {
		l.rest[i].Y += down
	}
	if l.rule.H > 0 {
		l.rule.Y += down
	}
	return l, ok
}

// The list of the windows on a display's stage (lineup.go) shows at the top
// of its strip, over the column the cards take, once the stage has more
// than one window: a tile for each, with nothing around them. Every tile
// has the same height, a line of its place in the list and title over its
// picture, as Alt+Tab gives windows one height, so the list reads as a
// column rather than a jumble of shapes. Its app's icon sits in the tile's
// outer bottom corner, as on the cards.
const (
	lineupTop      = 12   // from the strip's top edge
	lineupCaption  = 20   // a tile's line of place and title
	lineupInset    = 4    // between a tile's edge and its picture
	lineupIcon     = 18   // the app's icon in a tile's bottom corner
	lineupGap      = 6    // between tiles
	lineupMore     = 24   // the line that counts those with no room
	lineupThumbMax = 64   // a picture's height, at most
	lineupThumbMin = 30   // and at least, before windows go uncounted
	lineupShare    = 0.42 // of the strip's height the list may take: the cards keep the rest
	lineupClear    = 14   // between the list and the first card
)

// lineupLayout places the list of the stage's windows in a strip.
type lineupLayout struct {
	box    ui.Rect   // what the list takes, tiles and all; empty with no list
	tiles  []ui.Rect // the windows that have room, top first
	thumbs []ui.Rect // where the picture of each is fitted, in its tile
	more   ui.Rect   // the line that counts the rest; empty when all have room
	extent float32   // how far from the strip's top the cards keep clear, 0 with no list
}

// layoutLineup lays out the list of n windows in a strip of the given
// size. A stage of one window has no list: it would only repeat what is
// on the screen. The pictures shrink to make room for more windows, and
// past the least they shrink to, the rest are counted on a line of their
// own rather than scrolled to, which would hide them as well.
func layoutLineup(n int, width, height float32, right bool) lineupLayout {
	if n < 2 {
		return lineupLayout{}
	}
	cw := max(width-stripPadLeft-stripPadRight, 40)
	room := height * lineupShare
	tile := func(th float32) float32 { return lineupCaption + th + lineupInset }
	th := min(cw*0.45, lineupThumbMax)
	shown := n
	if need := float32(n)*(tile(th)+lineupGap) - lineupGap; need > room {
		th = max((room+lineupGap)/float32(n)-lineupGap-lineupCaption-lineupInset, lineupThumbMin)
		if need = float32(n)*(tile(th)+lineupGap) - lineupGap; need > room {
			shown = min(max(int((room-lineupMore)/(tile(th)+lineupGap)), 1), n-1)
		}
	}
	x := float32(stripPadLeft)
	var l lineupLayout
	y := float32(lineupTop)
	// DWM draws the pictures over the strip, so a picture keeps clear of
	// the icon's corner: its area leaves the icon's column on both sides,
	// which keeps it centered. Wide windows, fitted to the height, rarely
	// reach that far anyway.
	side := float32(lineupInset)
	if cw-2*(lineupInset+lineupIcon+2) >= lineupThumbMin {
		side = lineupInset + lineupIcon + 2
	}
	for i := 0; i < shown; i++ {
		t := ui.Rect{X: x, Y: y, W: cw, H: tile(th)}
		l.tiles = append(l.tiles, t)
		l.thumbs = append(l.thumbs, ui.Rect{X: t.X + side, Y: t.Y + lineupCaption, W: t.W - 2*side, H: th})
		y += t.H + lineupGap
	}
	if shown < n {
		l.more = ui.Rect{X: x, Y: y, W: cw, H: lineupMore}
		y += lineupMore + lineupGap
	}
	l.box = ui.Rect{X: x, Y: lineupTop, W: cw, H: y - lineupGap - lineupTop}
	l.extent = l.box.Y + l.box.H + lineupClear
	if right {
		within := ui.Rect{W: width}
		l.box, l.more = mirror(l.box, within), mirror(l.more, within)
		for i := range l.tiles {
			l.tiles[i], l.thumbs[i] = mirror(l.tiles[i], within), mirror(l.thumbs[i], within)
		}
	}
	return l
}

// A tile of the switcher (switcher.go): the most it is wide, how tall that
// makes its picture, and what is around that.
const (
	switcherCell    = 232
	switcherPic     = 0.62
	switcherPad     = 12
	switcherCaption = 34
	switcherIcon    = 16
	// switcherTitle is what a stage's icons leave of the caption for what it
	// is called, but for the first three.
	switcherTitle  = 64
	switcherGap    = 4
	switcherMargin = 14
	// switcherRow is how many tiles go in a row before a second begins: more
	// are a long way for the eye, though there is room.
	switcherRow = 6
)

// switcherLayout is where the tiles of the switcher go in its panel, w by h
// DIPs.
type switcherLayout struct {
	cells []ui.Rect
	w, h  float32
}

// layoutSwitcher lays out n tiles in rows, the last centered, in a panel of
// maxW by maxH at most. With too many to fit, rows grow longer first, and
// then the tiles smaller.
func layoutSwitcher(n int, maxW, maxH float32) switcherLayout {
	if n <= 0 {
		return switcherLayout{}
	}
	cols, cw, ch := 1, float32(switcherCell), float32(0)
	for ; ; cw -= 8 {
		ch = (cw-2*switcherPad)*switcherPic + switcherPad + switcherCaption
		most := max(int((maxW-2*switcherMargin+switcherGap)/(cw+switcherGap)), 1)
		tall := max(int((maxH-2*switcherMargin+switcherGap)/(ch+switcherGap)), 1)
		cols = min(max((n+tall-1)/tall, min(switcherRow, n)), most)
		if (n+cols-1)/cols <= tall || cw <= 72 {
			break
		}
	}
	rows := (n + cols - 1) / cols
	span := func(k int, size float32) float32 { return float32(k)*(size+switcherGap) - switcherGap }
	l := switcherLayout{w: span(cols, cw) + 2*switcherMargin, h: span(rows, ch) + 2*switcherMargin}
	for i := range n {
		in := cols
		if i/cols == rows-1 {
			in = n - (rows-1)*cols
		}
		x := (l.w - span(in, cw)) / 2
		l.cells = append(l.cells, ui.Rect{X: x + float32(i%cols)*(cw+switcherGap), Y: switcherMargin + float32(i/cols)*(ch+switcherGap), W: cw, H: ch})
	}
	return l
}

// fitIn is the largest rectangle of the given aspect, width over height,
// centered in area.
func fitIn(area ui.Rect, aspect float64) ui.Rect {
	if aspect <= 0 || area.W <= 0 || area.H <= 0 {
		return area
	}
	w, h := area.W, area.W/float32(aspect)
	if h > area.H {
		w, h = area.H*float32(aspect), area.H
	}
	return ui.Rect{X: area.X + (area.W-w)/2, Y: area.Y + (area.H-h)/2, W: w, H: h}
}

// sight is how far, in DIPs, the cards of a display of the given bounds, in
// pixels, are seen from. macOS sees them from about the display's width
// away, turned much further than here, so a larger display leans its cards
// less for their distance from its middle, and as much at its ends. A third
// of the longer side gives the default tilt the slant measured there.
func sight(display winapi.Rect, scale float64) float32 {
	return max(float32(float64(max(display.W(), display.H()))/scale/3), 320)
}

// lean is how far, in degrees, a card turned deg degrees is slanted along the
// vertical for it to show as seen by an eye level with the middle of the
// display, eye DIPs below the card's own middle. macOS sees all the cards of a
// strip with that one eye, so both edges of a card run toward the middle of
// the display, down for the cards above it and up for those below. MyGo sees
// every element from in front of its own origin, which it keeps within the
// element, so each card would narrow toward its own middle; slanted by this
// before it turns, it shows the same as seen from there.
func lean(eye, deg, dist float32) float32 {
	return float32(math.Atan(float64(eye)*math.Sin(float64(deg)*math.Pi/180)/float64(dist)) * 180 / math.Pi)
}

// turnedPoint is where the point (x, y) of a card w wide shows once the card is
// turned deg degrees about its outer edge, as turnedCard has it, the one on the
// left or, with right, on the right: pulled toward the edge and, as it goes
// back, toward the height of the eye that sees it, eye from the card's top.
func turnedPoint(x, y, w, eye, deg, dist float32, right bool) (float32, float32) {
	sin, cos := math.Sincos(math.Abs(float64(deg)) * math.Pi / 180)
	u := x
	if right {
		u = w - x
	}
	k := dist / (dist + u*float32(sin))
	x = u * float32(cos) * k
	if right {
		x = w - x
	}
	return x, eye + (y-eye)*k
}

// flatHeight is turnedPoint the other way for heights: how far down the card
// the point is that shows at (x, y) once it is turned.
func flatHeight(x, y, w, eye, deg, dist float32, right bool) float32 {
	if right {
		x = w - x
	}
	k := 1 - min(max(x, 0), w)*float32(math.Tan(math.Abs(float64(deg))*math.Pi/180))/dist
	return eye + (y-eye)/max(k, 0.1)
}

// seated is where a window at r of a card turned deg degrees about axis, its
// outer edge, is for it to show there turned about its own outer edge, as the
// flight layer turns it: a window behind the front one begins some way along
// the card, which is that much farther from the eye.
func seated(r ui.Rect, axis, eye, deg, dist float32, right bool) ui.Rect {
	in := r.X - axis
	if right {
		in = axis - r.X - r.W
	}
	sin, cos := math.Sincos(math.Abs(float64(deg)) * math.Pi / 180)
	k := dist / (dist + in*float32(sin))
	in *= float32(cos) * k
	out := ui.Rect{X: axis + in, Y: eye + (r.Y-eye)*k, W: r.W * k, H: r.H * k}
	if right {
		out.X = axis - in - out.W
	}
	return out
}
