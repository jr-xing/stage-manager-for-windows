package app

import (
	"slices"
	"testing"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

// Exactly the windows picked go, whichever app they are of: an app goes whole
// only when all its windows do.
func TestChosen(t *testing.T) {
	stage := []*group{
		{app: "chrome", windows: []catalog.Window{{HWND: 1, App: "chrome"}, {HWND: 2, App: "chrome"}, {HWND: 3, App: "chrome"}}},
		{app: "code", windows: []catalog.Window{{HWND: 4, App: "code"}}},
	}
	for _, c := range []struct {
		hs    []winapi.HWND
		whole []string
		parts []winapi.HWND
		stays bool
	}{
		{[]winapi.HWND{2}, nil, []winapi.HWND{2}, true},
		{[]winapi.HWND{4}, []string{"code"}, nil, true},
		{[]winapi.HWND{1, 3, 4}, []string{"code"}, []winapi.HWND{1, 3}, true},
		{[]winapi.HWND{1, 2, 3}, []string{"chrome"}, nil, true},
		{[]winapi.HWND{1, 2, 3, 4}, []string{"chrome", "code"}, nil, false},
		{[]winapi.HWND{9}, nil, nil, true},
	} {
		whole, parts, stays := chosen(stage, c.hs)
		var hs []winapi.HWND
		for _, w := range parts {
			hs = append(hs, w.HWND)
		}
		if !slices.Equal(whole, c.whole) || !slices.Equal(hs, c.parts) || stays != c.stays {
			t.Errorf("%v: whole %v, parts %v, stays %v", c.hs, whole, hs, stays)
		}
	}
}

// A window told apart keeps its place on the stage until the switch, which
// leaves the others together, name and all.
func TestStandAlone(t *testing.T) {
	a := &App{settings: settings.Default(), alone: map[winapi.HWND]bool{}, seen: map[winapi.HWND]sighting{7: {app: "chrome"}}}
	d := newDisplay(winapi.Monitor{})
	now := time.Now()
	d.model.Init("chrome", now)
	d.model.Switch([]string{"chrome", "code"}, now)
	d.model.SetName("chrome", "work")
	unit := a.standAlone(d, catalog.Window{HWND: 7, App: "chrome", Program: "chrome"})
	if unit != catalog.Unit("chrome", 7) || !a.alone[7] || a.seen[7].app != unit || !d.model.OnStage(unit) {
		t.Fatalf("unit %q, alone %v, stage %v", unit, a.alone, d.model.Stage())
	}
	(&switchRequest{d: d, next: []string{unit}, unname: []string{unit}}).commit(now)
	if got := d.model.SetOf("code"); !slices.Equal(got, []string{"chrome", "code"}) || d.model.Name("code") != "work" || d.model.Name(unit) != "" {
		t.Fatalf("left %v named %q; the new stage is named %q", got, d.model.Name("code"), d.model.Name(unit))
	}
}

// Ctrl+click selects tiles, whose menu and buttons then act on all of them;
// on a tile that is not selected, on it alone. A plain click lets go of them.
func TestLineupPick(t *testing.T) {
	s, got, tt := testLineup(t)
	var sets [][]winapi.HWND
	s.a.act = func(act action, _ *display, g *set) {
		*got = append(*got, request{act, g.key})
		hs := g.handles()
		slices.Sort(hs)
		sets = append(sets, hs)
	}
	tiles := s.testLineupLayout().tiles
	ctrl := func(i int) {
		p := middle(tiles[i])
		tt.Press(p, ui.Ctrl)
		tt.Release(p)
		tt.Frame()
	}
	ctrl(0)
	ctrl(2)
	if want := []winapi.HWND{10, 20}; !slices.Equal(s.line.picked, want) || len(*got) != 0 {
		t.Fatalf("picked %v, requests %v", s.line.picked, *got)
	}
	choose := func(i int, item string) {
		t.Helper()
		tt.RightClickAt(middle(tiles[i]))
		tt.Frame()
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	tr := s.a.tr()
	choose(2, tr.MoveApart)
	choose(1, tr.MoveApart)
	choose(0, tr.CloseWindows)
	if want := [][]winapi.HWND{{10, 20}, {11}, {10, 20}}; !slices.EqualFunc(sets, want, slices.Equal[[]winapi.HWND]) {
		t.Fatalf("acted on %v, want %v", sets, want)
	}
	if want := []request{{actApart, "code"}, {actApart, "code"}, {actClose, "code"}}; !slices.Equal(*got, want) {
		t.Fatalf("requests %v", *got)
	}
	ctrl(2)
	if want := []winapi.HWND{10}; !slices.Equal(s.line.picked, want) {
		t.Fatalf("picked %v after a second Ctrl+click", s.line.picked)
	}
	// With every window selected there is nothing to part from.
	ctrl(1)
	ctrl(2)
	tt.RightClickAt(middle(tiles[0]))
	tt.Frame()
	if slices.Contains(tt.Menu(), tr.MoveApart) {
		t.Fatal("the whole stage can move to a new stage")
	}
	tt.CloseMenu()
	tt.ClickAt(middle(tiles[1]))
	tt.Frame()
	if len(s.line.picked) != 0 || (*got)[len(*got)-1] != (request{actFront, "code"}) {
		t.Fatalf("picked %v after a click, requests %v", s.line.picked, *got)
	}
}

// The button in the place of the window's number gives it its own stage, and
// does not bring it forward as a click on the tile does.
func TestLineupApartButton(t *testing.T) {
	s, got, tt := testLineup(t)
	tile := s.testLineupLayout().tiles[2]
	tt.MoveTo(middle(tile))
	tt.Frame()
	tt.Frame()
	tt.ClickAt(ui.Point{X: tile.X + lineupInset + 1 + 10, Y: tile.Y + lineupCaption/2})
	tt.Frame()
	if len(*got) != 1 || (*got)[0] != (request{actApart, "chrome"}) {
		t.Fatalf("requests %v", *got)
	}
}

// middle is the middle of r.
func middle(r ui.Rect) ui.Point {
	x, y := center(r)
	return ui.Point{X: x, Y: y}
}

// dragTileTo drags tile i of the list to x, y, a step at a time, and returns
// where the strip says it would go just before it is let go.
func dragTileTo(s *strip, tt *ui.Tester, i int, x, y float32) dropSpot {
	x0, y0 := center(s.testLineupLayout().tiles[i])
	tt.MoveTo(ui.Point{X: x0, Y: y0})
	tt.Frame()
	tt.Press(ui.Point{X: x0, Y: y0}, 0)
	tt.Frame()
	for k := float32(1); k <= 8; k++ {
		tt.MoveTo(ui.Point{X: x0 + (x-x0)*k/8, Y: y0 + (y-y0)*k/8})
		tt.Frame()
	}
	to := s.drop
	tt.Release(ui.Point{X: x, Y: y})
	tt.Frame()
	return to
}

func TestLineupDrag(t *testing.T) {
	s, got, tt := testLineup(t)
	card := s.d.layout.cards[1]
	x, y := center(card)
	if to := dragTileTo(s, tt, 0, x, y); to != (dropSpot{ok: true, into: "notes"}) {
		t.Fatalf("over a card: %+v", to)
	}
	if want := []request{{actDrop, "code"}}; !slices.Equal(*got, want) {
		t.Fatalf("requests %v, want %v", *got, want)
	}
	if s.drop.ok || s.dragging || s.line.drag.h != 0 {
		t.Fatalf("still dragging once let go: %+v", s.line.drag)
	}
	tt.Advance(time.Second)
	if to := dragTileTo(s, tt, 2, x, card.Y-2); to != (dropSpot{ok: true, at: 1}) {
		t.Fatalf("between the cards: %+v", to)
	}
	tt.Advance(time.Second)
	*got = nil
	// Back over the list, or out of the strip, it goes nowhere.
	if to := dragTileTo(s, tt, 0, x, y-1000); to.ok {
		t.Fatalf("out of the strip: %+v", to)
	}
	tt.Advance(time.Second)
	if to := dragTileTo(s, tt, 0, x, s.testLineupLayout().tiles[1].Y+20); to.ok || len(*got) != 0 {
		t.Fatalf("over the list: %+v, requests %v", to, *got)
	}
}

func TestDropAt(t *testing.T) {
	s, _, tt := testStrip(t)
	cards := s.d.layout.cards
	x, y := center(cards[0])
	for _, c := range []struct {
		x, y float32
		want dropSpot
	}{
		{x, y, dropSpot{ok: true, into: "mail"}},
		{x, cards[0].Y + 2, dropSpot{ok: true, at: 0}},
		{x, cards[0].Y + cards[0].H - 2, dropSpot{ok: true, at: 1}},
		{x, 890, dropSpot{ok: true, at: 2}},
		{-5, y, dropSpot{}},
		{205, y, dropSpot{}},
	} {
		if got := s.dropAt(c.x, c.y); got != c.want {
			t.Errorf("at %v, %v: %+v, want %+v", c.x, c.y, got, c.want)
		}
	}
	// The stage's own card takes nothing: the window is there already.
	s.d.sets[0].staged = true
	frame(tt)
	if got := s.dropAt(x, y); got.ok {
		t.Errorf("on the stage's card: %+v", got)
	}
}

func TestAtSnapEdge(t *testing.T) {
	mon := winapi.Rect{Left: 1000, Right: 3000, Bottom: 1000}
	for _, c := range []struct {
		p    winapi.Point
		want bool
	}{
		{winapi.Point{X: 1000, Y: 500}, true},
		{winapi.Point{X: 1005, Y: 500}, true},
		{winapi.Point{X: 1006, Y: 500}, false},
		{winapi.Point{X: 2994, Y: 500}, true},
		{winapi.Point{X: 1100, Y: 3}, true},
		{winapi.Point{X: 1100, Y: 998}, false},
	} {
		if got := atSnapEdge(c.p, mon, 6); got != c.want {
			t.Errorf("%v: %v", c.p, got)
		}
	}
}

func TestResized(t *testing.T) {
	from := winapi.Rect{Right: 960, Bottom: 1040}
	for name, c := range map[string]struct {
		to   winapi.Rect
		want bool
	}{
		"moved":                    {winapi.Rect{Left: 50, Top: 20, Right: 1010, Bottom: 1060}, false},
		"right edge":               {winapi.Rect{Right: 900, Bottom: 1040}, true},
		"top left corner":          {winapi.Rect{Left: 30, Top: 40, Right: 960, Bottom: 1040}, true},
		"dragged loose from there": {winapi.Rect{Left: -300, Top: 200, Right: 500, Bottom: 800}, false},
	} {
		if got := resized(from, c.to); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Every key the settings may keep with the Win key is known to the hook by the
// same name.
func TestChords(t *testing.T) {
	c, ok := chordOf(settings.DefaultNewStageKey)
	if !ok || c != (winapi.Chord{VK: 'W'}) {
		t.Fatalf("%s is %+v, %v", settings.DefaultNewStageKey, c, ok)
	}
	for key := range keyNames {
		name := keyName(ui.Super|ui.Ctrl|ui.Shift, key)
		if c, ok := chordOf(name); !ok || chordName(c) != name {
			t.Errorf("%q is %+v, %v, named %q", name, c, ok, chordName(c))
		}
	}
	for _, name := range []string{"Alt+Shift+N", "F8", settings.AltTab} {
		if _, ok := chordOf(name); ok {
			t.Errorf("%q is taken for one with the Win key", name)
		}
	}
	if name := chordName(winapi.Chord{VK: 0x5B}); name != "" {
		t.Errorf("the Win key by itself is %q", name)
	}
}

// The key of a new stage never clashes with the others, nor is Alt+Tab.
func TestGiveNewStageKey(t *testing.T) {
	for _, c := range []struct {
		k                         keyAction
		press                     string
		windows, stages, newStage string
	}{
		{newStageKey, "Ctrl+Alt+N", "Alt+`", "Alt+Tab", "Ctrl+Alt+N"},
		{newStageKey, "Alt+Tab", "Alt+`", "Alt+Tab", "Win+W"},
		{newStageKey, "Alt+Shift+`", "Alt+Shift+N", "Alt+Tab", "Alt+Shift+`"},
		{windowsKey, "Win+W", "Win+W", "Alt+Tab", "Alt+`"},
		{stagesKey, "Win+Shift+W", "Alt+`", "Win+Shift+W", "Alt+Shift+N"},
	} {
		s := settings.Default()
		giveKey(&s, c.k, c.press)
		if s.StageKey != c.windows || s.StagesKey != c.stages || s.NewStageKey != c.newStage {
			t.Errorf("%v given %s: windows %q, stages %q, new stage %q", c.k, c.press, s.StageKey, s.StagesKey, s.NewStageKey)
		}
	}
}

// A window that stands alone stays where it is as the windows of other apps
// come to be told apart, while the rest of its app goes by the settings.
func TestUnitsNow(t *testing.T) {
	unit := func(h winapi.HWND) string { return catalog.Unit("chrome", h) }
	alone := map[winapi.HWND]bool{1: true}
	shared := []catalog.Window{{HWND: 1, App: unit(1), Program: "chrome"}, {HWND: 2, App: "chrome", Program: "chrome"}}
	if got := unitsNow(shared, alone, "chrome"); !slices.Equal(got, []string{"chrome"}) {
		t.Errorf("the rest of the app is %v", got)
	}
	if got := unitsNow(shared, alone, unit(1)); !slices.Equal(got, []string{unit(1)}) {
		t.Errorf("the window alone is %v", got)
	}
	// Told apart no more, it merges into its app again.
	merged := []catalog.Window{{HWND: 1, App: "chrome", Program: "chrome"}}
	if got := unitsNow(merged, nil, unit(1)); !slices.Equal(got, []string{"chrome"}) {
		t.Errorf("merged, it is %v", got)
	}
}
