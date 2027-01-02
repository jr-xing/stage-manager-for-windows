package app

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/parking"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

// The windows of overviewApp, none of them real.
const (
	hEditor winapi.HWND = 0x7ff00001 + iota
	hMail
	hGame     // an exception's
	hGameMin  // an exception's, minimized
	hPaintMin // of an app with no other window, minimized
	hMailMin  // of an app in the strip, minimized
	hFloat    // always on top
	hUnknown  // minimized, its program unknown
)

// overviewApp has the editor on the stage, mail in the strip, and windows of
// every kind Stage Manager does not arrange. all lists them front first.
func overviewApp(t *testing.T) (a *App, d *display, all []catalog.Window) {
	r := winapi.Rect{Left: 100, Top: 100, Right: 900, Bottom: 700}
	win := func(h winapi.HWND, app string) catalog.Window {
		return catalog.Window{HWND: h, App: app, Program: app, Title: app, Exe: `C:\Apps\` + app + ".exe", Rect: r, Frame: r}
	}
	iconic := func(w catalog.Window) catalog.Window { w.Iconic = true; return w }
	float := win(hFloat, "player")
	float.Floating = true
	unknown := iconic(win(hUnknown, "frame:PHOTOS"))
	unknown.Exe = ""
	all = []catalog.Window{float, win(hGame, "game"), win(hEditor, "editor"), iconic(win(hGameMin, "game")),
		iconic(win(hPaintMin, "paint")), win(hMail, "mail"), iconic(win(hMailMin, "mail")), unknown}
	for i := range all {
		all[i].Z = i
	}

	a = &App{settings: settings.Default(), park: parking.New(t.TempDir()), media: newMedia(), cat: catalog.New(), ready: true}
	a.alone = map[winapi.HWND]bool{}
	a.settings.Companions = []string{"game"}
	a.settings.HideInactive = true
	a.flights = newFlights(a)
	d = newDisplay(winapi.Monitor{Handle: winapi.MonitorFromRect(r), Device: "one", DPI: 96})
	a.displays = []*display{d}
	a.sortOut([]catalog.Window{all[1], all[2], all[5]})
	d.model.Init("editor", time.Now())
	a.arrange(d, a.groupsOf(d), time.Now())
	return a, d, all
}

// The overview shows every window: with those on the stage and of the
// cards, those of the exceptions, always on top, and minimized.
func TestOverviewShowsEveryWindow(t *testing.T) {
	a, d, all := overviewApp(t)
	var got []winapi.HWND
	for _, w := range a.overviewWindows(d, all) {
		got = append(got, w.HWND)
	}
	want := []winapi.HWND{hFloat, hGame, hEditor, hMail, hGameMin, hPaintMin, hMailMin, hUnknown}
	if !slices.Equal(got, want) {
		t.Fatalf("the overview shows %x, want %x", got, want)
	}
	// In a strip that lists every stage, those of the stage show once.
	a.settings.AllStages = true
	a.arrange(d, a.groupsOf(d), time.Now())
	if n := len(a.overviewWindows(d, all)); n != len(want) {
		t.Fatalf("with every stage listed it shows %d windows, want %d", n, len(want))
	}
	// None of another display.
	other := newDisplay(winapi.Monitor{Device: "two"})
	if ws := a.overviewWindows(other, all); len(ws) != 0 {
		t.Fatalf("another display shows %v", ws)
	}
}

// Picked in the overview, a window goes on the stage if Stage Manager
// arranges it, minimized or not, and comes in front of the stage as it is
// if not. The minimized ones not picked stay so.
func TestOverviewPick(t *testing.T) {
	for _, c := range []struct {
		name  string
		pick  winapi.HWND
		stage string
		home  []winapi.HWND // those that close onto the desktop
	}{
		{"nothing", 0, "editor", []winapi.HWND{hFloat, hGame, hEditor}},
		{"on the stage", hEditor, "editor", []winapi.HWND{hFloat, hGame, hEditor}},
		{"a card", hMail, "mail", []winapi.HWND{hFloat, hGame, hMail}},
		{"an exception", hGame, "editor", []winapi.HWND{hFloat, hGame, hEditor}},
		{"an exception minimized", hGameMin, "editor", []winapi.HWND{hFloat, hGame, hEditor, hGameMin}},
		{"always on top", hFloat, "editor", []winapi.HWND{hFloat, hGame, hEditor}},
		{"minimized", hPaintMin, "paint", []winapi.HWND{hFloat, hGame, hPaintMin}},
		{"minimized, of an app in the strip", hMailMin, "mail", []winapi.HWND{hFloat, hGame, hMail, hMailMin}},
		{"minimized, of an unknown app", hUnknown, "editor", []winapi.HWND{hFloat, hGame, hEditor, hUnknown}},
	} {
		for _, every := range []bool{false, true} {
			a, d, all := overviewApp(t)
			a.settings.AllStages = every
			a.arrange(d, a.groupsOf(d), time.Now())
			o := &overview{a: a, d: d, v: newSurface(), scale: 1, phase: ovOpen, groups: a.groupsOf(d)}
			d.ov = o
			var pick *ovTile
			for _, w := range a.overviewWindows(d, all) {
				p := poseOf(w.Frame)
				o.tiles = append(o.tiles, ovTile{w: w, ov: o, free: a.leftAlone(w), slot: p, from: p, to: p, toOp: 1})
			}
			for i := range o.tiles {
				if o.tiles[i].w.HWND == c.pick {
					pick = &o.tiles[i]
				}
			}
			o.close(pick)
			if got := d.model.Stage(); !slices.Equal(got, []string{c.stage}) {
				t.Errorf("%s: the stage is %v, want %s", c.name, got, c.stage)
			}
			var home []winapi.HWND
			for _, tl := range o.tiles {
				if tl.home {
					home = append(home, tl.w.HWND)
				}
				if tl.w.Iconic && !tl.home && tl.toOp != 0 {
					t.Errorf("%s: %x, still minimized, does not fade", c.name, tl.w.HWND)
				}
			}
			if !slices.Equal(home, c.home) {
				t.Errorf("%s: %x go to the desktop, want %x", c.name, home, c.home)
			}
			if c.pick != 0 && o.focus != c.pick {
				t.Errorf("%s: %x is activated", c.name, o.focus)
			}
		}
	}
}

// spreadApp is the overview of overviewApp, spread out.
func spreadApp(t *testing.T) (*App, *overview) {
	a, d, all := overviewApp(t)
	d.strip = &strip{a: a, d: d, scale: 1, shown: true}
	o := &overview{a: a, d: d, v: newSurface(), scale: 1, phase: ovOpen, spreadFrom: 1, spreadTo: 1, groups: a.groupsOf(d), prev: hEditor}
	d.ov = o
	for i, w := range a.overviewWindows(d, all) {
		p := pose{x: float64(1000 + 100*i), y: 50, w: 80, h: 60}
		o.tiles = append(o.tiles, ovTile{w: w, ov: o, free: a.leftAlone(w), slot: p, from: p, to: p, fromOp: 1, toOp: 1})
	}
	return a, o
}

func (o *overview) tile(h winapi.HWND) *ovTile {
	return &o.tiles[slices.IndexFunc(o.tiles, func(t ovTile) bool { return t.w.HWND == h })]
}

// Asked for again as it closes, the overview turns where it is: nothing
// jumps, every window goes back to its place, and closed once more the
// window picked before still has the stage.
func TestOverviewTurnsBack(t *testing.T) {
	for _, picked := range []winapi.HWND{hMail, hPaintMin} {
		a, o := spreadApp(t)
		a.closeOverviews(o.tile(picked))
		stage := o.d.model.Stage()
		o.start = time.Now().Add(-overviewTime / 3)
		at := func() (pose, float32) {
			g := o.glide(time.Now())
			p, op, _ := o.tile(picked).at(g, g.eased(!o.turned))
			return p, op
		}
		before, opBefore := at()
		if !a.reopen(a.displays) || o.phase != ovOpening {
			t.Fatalf("asked for again, it is %v", o.phase)
		}
		after, opAfter := at()
		if math.Abs(after.x-before.x) > 40 || math.Abs(after.w-before.w) > 40 || math.Abs(float64(opAfter-opBefore)) > 0.1 {
			t.Errorf("turning, the window jumps from %v (%v) to %v (%v)", before, opBefore, after, opAfter)
		}
		for _, tl := range o.tiles {
			if tl.to != tl.slot || tl.toOp != 1 {
				t.Errorf("%x goes to %v, not to its place %v", tl.w.HWND, tl.to, tl.slot)
			}
		}
		if o.spreadTo != 1 {
			t.Error("the desktop stays bright")
		}
		o.close(nil)
		if got := o.d.model.Stage(); !slices.Equal(got, stage) || !o.tile(picked).home {
			t.Errorf("closed again, the stage is %v, want %v; the window picked comes home: %v", got, stage, o.tile(picked).home)
		}
	}
}

// While its windows change places with the real ones, the overview is asked
// for again only once they did; while it is open, not at all.
func TestOverviewOpensAgainAfterLanding(t *testing.T) {
	for _, p := range []overviewPhase{ovLanding, ovLanded} {
		a, o := spreadApp(t)
		o.phase = p
		if !a.reopen(a.displays) || o.phase != p || !slices.Equal(a.again, a.displays) {
			t.Errorf("%v: it is %v, to open again on %d displays", p, o.phase, len(a.again))
		}
	}
	a, o := spreadApp(t)
	if a.reopen(a.displays) || o.phase != ovOpen || a.again != nil {
		t.Error("open, it was called back")
	}
}

// A window whose app draws it later than the overview waits for shows as a
// plain pane, and takes its picture as it comes, the overview open.
func TestOverviewTakesLateStills(t *testing.T) {
	a, d, all := overviewApp(t)
	early := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 8, 6)))
	o := &overview{a: a, d: d, v: newSurface(), scale: 1, phase: ovOpen}
	o.tiles = []ovTile{{w: all[2], ov: o}, {w: all[5], ov: o, still: early}}
	o.fillStills()
	if o.tiles[0].still != nil || o.v.dirty {
		t.Fatal("a picture of nothing")
	}
	a.media.take([]shot{{h: hEditor, img: image.NewRGBA(image.Rect(0, 0, 80, 60)), card: image.NewRGBA(image.Rect(0, 0, 8, 6))}})
	o.fillStills()
	if o.tiles[0].still == nil || o.tiles[0].still != a.media.still(hEditor).fly || !o.v.dirty {
		t.Fatal("the late picture does not show")
	}
	if o.tiles[1].still != early {
		t.Fatal("a window that had its picture lost it")
	}
}

// sortingApp is an overview laid out: chrome, with two windows, and mail on
// the stage, notes and code in a card, and music in another; then a window
// of an exception and a minimized one of mail's. The handles count from 1.
func sortingApp(t *testing.T, every bool) (*App, *overview) {
	r := winapi.Rect{Left: 100, Top: 100, Right: 900, Bottom: 700}
	var all []catalog.Window
	for i, app := range []string{"chrome", "chrome", "mail", "notes", "code", "music", "game", "mail"} {
		all = append(all, catalog.Window{HWND: winapi.HWND(0x7ff10001 + i), App: app, Program: app, Title: app, Exe: app + ".exe", Rect: r, Frame: r, Z: i, Iconic: i == 7})
	}
	a := &App{settings: settings.Default(), park: parking.New(t.TempDir()), media: newMedia(), cat: catalog.New(), ready: true, alone: map[winapi.HWND]bool{}}
	a.settings.Companions, a.settings.HideInactive, a.settings.AllStages = []string{"game"}, true, every
	a.flights = newFlights(a)
	d := newDisplay(winapi.Monitor{Handle: winapi.MonitorFromRect(r), Device: "one", DPI: 96})
	a.displays = []*display{d}
	a.sortOut(all[:7])
	d.model.Init("chrome", time.Now())
	a.arrange(d, a.groupsOf(d), time.Now())
	d.model.Switch([]string{"chrome", "mail"}, time.Now())
	d.model.Merge("notes", "code")
	a.arrange(d, a.groupsOf(d), time.Now())
	o := &overview{a: a, d: d, v: newSurface(), scale: 1, phase: ovOpen, spreadFrom: 1, spreadTo: 1, groups: a.groupsOf(d),
		rect: winapi.Rect{Right: 1920, Bottom: 1040}, area: ui.Rect{X: 36, Y: 36, W: 1848, H: 968}, prev: all[0].HWND}
	d.ov = o
	for _, w := range a.overviewWindows(d, all) {
		o.tiles = append(o.tiles, ovTile{w: w, ov: o, name: w.App, free: a.leftAlone(w), size: overviewItem{w: 800, h: 600}})
	}
	o.plan(0)
	o.spreadOut()
	o.arrive()
	return a, o
}

// stagesShown lists the stages of an overview by their windows, counted
// from 1, and so the windows of none.
func (o *overview) stagesShown() (out [][]int) {
	for _, s := range o.stages {
		var hs []int
		for _, h := range s.tiles {
			hs = append(hs, int(h-0x7ff10000))
		}
		out = append(out, hs)
	}
	return out
}

func same(a, b [][]int) bool {
	return slices.EqualFunc(a, b, func(x, y []int) bool { return slices.Equal(x, y) })
}

// The windows show by stage, the one the user is on first, or in its slot
// where the strip lists it; those minimized with the others of their app.
func TestOverviewShowsStages(t *testing.T) {
	for _, every := range []bool{false, true} {
		a, o := sortingApp(t, every)
		i := o.stageOf(0x7ff10001)
		if i < 0 || !o.stages[i].staged || !slices.Equal(o.stagesShown()[i], []int{1, 2, 3, 8}) {
			t.Fatalf("every %v: stages %v", every, o.stagesShown())
		}
		if !every && i != 0 {
			t.Errorf("the stage comes at %d", i)
		}
		if every {
			for j, s := range a.displays[0].sets {
				if o.stages[j].app != s.key {
					t.Errorf("stage %d is %s, the strip has %s", j, o.stages[j].app, s.key)
				}
			}
		}
		if o.stageOf(0x7ff10007) >= 0 {
			t.Error("the window of an exception is in a stage")
		}
		for i := range o.tiles {
			tl := &o.tiles[i]
			if h := tl.w.HWND - 0x7ff10000; o.movable(tl) != (h <= 6) {
				t.Errorf("window %d: movable %v", h, o.movable(tl))
			}
		}
		// Used since, in another z-order, they are where they were.
		was := o.stagesShown()
		for i := range o.tiles {
			o.tiles[i].w.Z = -o.tiles[i].w.Z
		}
		slices.Reverse(o.tiles)
		o.plan(0)
		if !same(was, o.stagesShown()) {
			t.Errorf("the windows moved from %v to %v with their z-order", was, o.stagesShown())
		}
	}
}

// Dropped on another stage, a window joins it, alone of its app, and let go
// apart, it has a stage of its own. Closing, each goes where that leaves it.
func TestOverviewDrop(t *testing.T) {
	for _, c := range []struct {
		name  string
		h     int
		to    ovDrop
		want  [][]int
		stage []int // the windows that come home
	}{
		{"one of two of its app, onto a card", 2, ovDrop{into: "code", ok: true}, [][]int{{1, 3, 8}, {2, 4, 5}, {6}}, []int{1, 3}},
		{"from a card onto the stage", 5, ovDrop{into: "chrome", ok: true}, [][]int{{1, 2, 3, 5, 8}, {4}, {6}}, []int{1, 2, 3, 5}},
		{"from a card onto another", 6, ovDrop{into: "notes", ok: true}, [][]int{{1, 2, 3, 8}, {4, 5, 6}}, []int{1, 2, 3}},
		{"off the stage, apart, before a card", 1, ovDrop{below: "music", ok: true}, [][]int{{2, 3, 8}, {4, 5}, {1}, {6}}, []int{2, 3}},
		{"out of a card, apart, at the end", 4, ovDrop{ok: true}, [][]int{{1, 2, 3, 8}, {5}, {6}, {4}}, []int{1, 2, 3}},
		{"back where it was", 4, ovDrop{}, [][]int{{1, 2, 3, 8}, {4, 5}, {6}}, []int{1, 2, 3}},
	} {
		for _, every := range []bool{false, true} {
			_, o := sortingApp(t, every)
			h := winapi.HWND(0x7ff10000 + c.h)
			o.drop(h, c.to)
			got := o.stagesShown()
			want := slices.Clone(c.want)
			for i := range got {
				slices.Sort(got[i])
			}
			if every {
				// In the slots of the strip, then: the same stages all the same.
				slices.SortFunc(got, slices.Compare[[]int])
				slices.SortFunc(want, slices.Compare[[]int])
			}
			if !same(got, want) {
				t.Errorf("%s (every %v): stages %v, want %v", c.name, every, got, want)
			}
			if o.phase != ovSorting || o.carry != nil {
				t.Errorf("%s: it is %v, with %v dragged", c.name, o.phase, o.carry)
			}
			o.arrive()
			o.to(ovOpen)
			o.close(nil)
			var home []int
			for _, tl := range o.tiles {
				if tl.home && !tl.free {
					home = append(home, int(tl.w.HWND-0x7ff10000))
				}
			}
			slices.Sort(home)
			if !slices.Equal(home, c.stage) {
				t.Errorf("%s (every %v): %v come home, want %v", c.name, every, home, c.stage)
			}
			if f := o.tileOf(o.focus); f != nil && !f.home {
				t.Errorf("%s: %x, off the stage, gets the keyboard", c.name, o.focus)
			}
		}
	}
}

// What the pointer is over as the button goes up tells where a window goes.
func TestOverviewDropAt(t *testing.T) {
	_, o := sortingApp(t, false)
	middle := func(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }
	index := func(h winapi.HWND) int { return o.stageOf(h + 0x7ff10000) }
	at := func(h winapi.HWND, p ui.Point) ovDrop {
		o.carry = &ovCarry{h: h + 0x7ff10000}
		return o.dropAt(p)
	}
	cards, stage := o.stages[index(4)], o.stages[0]
	if got := at(1, middle(cards.to)); !got.ok || got.into != cards.app {
		t.Errorf("on a card: %+v", got)
	}
	if got := at(1, middle(stage.to)); got.ok {
		t.Errorf("on its own stage: %+v", got)
	}
	if got := at(1, ui.Point{X: 1900, Y: 1030}); !got.ok || got.into != "" || got.below != "" {
		t.Errorf("in the far corner: %+v", got)
	}
	if got := at(1, ui.Point{X: 5, Y: 5}); !got.ok || got.into != "" || got.below == "" {
		t.Errorf("above them all: %+v", got)
	}
	if got := at(6, ui.Point{X: 5, Y: 5}); got.ok {
		t.Errorf("one that has a stage of its own: %+v", got)
	}
	if got := at(1, ui.Point{X: 2500, Y: 500}); got.ok {
		t.Errorf("on another display: %+v", got)
	}
}

// Dragged, a window follows the pointer, is no click when let go, and takes
// its place where it was dropped; a press that stays is a click still.
func TestOverviewDragFollowsPointer(t *testing.T) {
	_, o := sortingApp(t, false)
	tt := ui.NewTester(o.view, 1920, 1040)
	tt.Frame()
	tl := o.tileOf(0x7ff10004)
	x, y, w, h := o.local(tl.slot)
	from := ui.Point{X: x + w/2, Y: y + h/2}
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X + 3, Y: from.Y})
	if o.carry != nil || o.dragged {
		t.Fatal("a hand that trembles drags")
	}
	to := ui.Point{X: 1900, Y: 1030}
	tt.MoveTo(to)
	tt.Advance(time.Second)
	if o.carry == nil || !o.dragged {
		t.Fatal("it is not dragged")
	}
	if cx, cy, cw, ch := o.local(o.carry.at); math.Abs(float64(cw-w*carryScale)) > 1 || math.Abs(float64(cx+cw/2-to.X)) > 1 || math.Abs(float64(cy+ch/2-to.Y)) > 1 {
		t.Errorf("under the pointer at %v it shows at %v,%v %vx%v", to, cx, cy, cw, ch)
	}
	// Escape calls it off, and the overview stays.
	at := o.carry.at
	if !o.calledOff() || o.carry != nil || o.phase != ovSorting || tl.from != at || tl.to != tl.slot {
		t.Errorf("called off, it is %v, from %v to %v", o.phase, tl.from, tl.to)
	}
	tt.MoveTo(ui.Point{X: 900, Y: 1030})
	if o.carry != nil {
		t.Error("called off, it is dragged again with the same press")
	}
	tt.Advance(time.Second)
	if o.phase != ovOpen {
		t.Errorf("a second later it is %v", o.phase)
	}
}
