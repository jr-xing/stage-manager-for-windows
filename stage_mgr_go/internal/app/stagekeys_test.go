package app

import (
	"slices"
	"testing"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

func TestWindowAfter(t *testing.T) {
	ws := []catalog.Window{{HWND: 1, Z: 2}, {HWND: 2, Z: 0}, {HWND: 3, Z: 1}}
	for _, c := range []struct {
		name string
		ws   []catalog.Window
		cur  winapi.HWND
		back bool
		want winapi.HWND // 0 for none
	}{
		{"next", ws, 1, false, 2},
		{"next around the end", ws, 3, false, 1},
		{"back", ws, 3, true, 2},
		{"back around the start", ws, 1, true, 3},
		{"from outside, the front-most", ws, 9, false, 2},
		{"from outside, back too", ws, 9, true, 2},
		{"the only window, in it", ws[:1], 1, false, 0},
		{"the only window, from outside", ws[:1], 9, false, 1},
		{"an empty stage", nil, 9, false, 0},
	} {
		w, ok := windowAfter(c.ws, c.cur, c.back)
		if w.HWND != c.want || ok != (c.want != 0) {
			t.Errorf("%s: %d %v, want %d", c.name, w.HWND, ok, c.want)
		}
	}
}

// pressStageKey goes to the next window and puts it in front, as Windows
// does, changing the z-order the windows are listed in.
func pressStageKey(a *App, d *display, cur winapi.HWND) winapi.HWND {
	w, _ := windowAfter(a.turns(d), cur, false)
	for _, g := range d.onStage {
		for i := range g.windows {
			if g.windows[i].HWND == w.HWND {
				g.windows[i].Z = -1
			}
			g.windows[i].Z++
		}
		slices.SortFunc(g.windows, frontFirst)
	}
	return w.HWND
}

// Every window has its turn, though each press changes the z-order, with
// the list of the stage's windows or without it.
func TestStageKeyReachesEveryWindow(t *testing.T) {
	for _, list := range []bool{true, false} {
		s, _, tt := testLineup(t)
		s.a.settings.StageList = list
		frame(tt)
		cur := winapi.HWND(10)
		var got []winapi.HWND
		for range 4 {
			cur = pressStageKey(s.a, s.d, cur)
			got = append(got, cur)
			frame(tt)
		}
		if want := []winapi.HWND{11, 20, 10, 11}; !slices.Equal(got, want) {
			t.Errorf("list %v: went through %v, want %v", list, got, want)
		}
	}
}

func TestKeyName(t *testing.T) {
	for _, c := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want string
		back string
	}{
		{ui.Alt, ui.KeyBackquote, settings.DefaultStageKey, "Alt+Shift+`"},
		{ui.Ctrl | ui.Alt, ui.KeyW, "Ctrl+Alt+W", "Ctrl+Alt+Shift+W"},
		{ui.Super | ui.Shift, ui.Key3, "Win+Shift+3", "Win+Shift+3"},
		{0, ui.KeyF8, "F8", "Shift+F8"},
		{ui.Alt, ui.KeyF4, "", ""},
		{ui.Alt, ui.KeyTab, "", ""},
		{ui.Shift, ui.KeyA, "", ""},
		{0, ui.KeyBackquote, "", ""},
	} {
		got := keyName(c.mods, c.key)
		if got != c.want {
			t.Errorf("%v %v: %q, want %q", c.mods, c.key, got, c.want)
		}
		if got != "" && withShift(got) != c.back {
			t.Errorf("%q back: %q, want %q", got, withShift(got), c.back)
		}
	}
}

// The settings take a new key as it is pressed, and give the old one back
// for as long as they wait for it.
func TestKeyField(t *testing.T) {
	sw, tt := settingsTester(t, shortcutsTab)
	a := sw.a
	tt.Frame()
	press := func() {
		t.Helper()
		if err := tt.Click(sw.s.StageKey); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if sw.keying != windowsKey || !a.keying || !tt.HasText(a.tr().PressKey) {
			t.Fatal("not waiting for a key once clicked")
		}
	}
	press()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if sw.keying != noKey || a.keying || sw.s.StageKey != settings.DefaultStageKey {
		t.Fatalf("after Escape: waiting %v, key %q", sw.keying, sw.s.StageKey)
	}
	press()
	tt.ClickAt(ui.Point{X: 400, Y: 990})
	tt.Frame()
	if sw.keying != noKey || a.keying {
		t.Fatal("still waiting after a click elsewhere")
	}
	press()
	// One that would take plain typing is not a key.
	tt.Key(ui.Shift, ui.KeyA)
	tt.Frame()
	if sw.keying != windowsKey {
		t.Fatal("stopped waiting at Shift+A")
	}
	// Nor is that of the exceptions, nor it with Shift or without.
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyD)
	tt.Key(ui.Ctrl, ui.KeyD)
	tt.Frame()
	if sw.keying != windowsKey || sw.s.StageKey != settings.DefaultStageKey {
		t.Fatalf("took the shortcut for exceptions: %q", sw.s.StageKey)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyW)
	tt.Frame()
	if sw.keying != noKey || a.keying || a.settings.StageKey != "Ctrl+Alt+W" || !tt.HasText("Ctrl+Alt+W") {
		t.Fatalf("recorded %q, waiting %v: %q", a.settings.StageKey, sw.keying, tt.Texts())
	}
	// The shortcut for exceptions is not to be one of these either.
	if !sw.stageKeyHas("Ctrl+Alt+Shift+W") || sw.stageKeyHas("Ctrl+Alt+E") {
		t.Fatal("does not tell the keys of the stages")
	}
}

// Given the other's key, or it with Shift, the two trade, Alt+Tab among them;
// given one of its own, the other keeps its key.
func TestGiveKey(t *testing.T) {
	for _, c := range []struct {
		k               keyAction
		press           string
		windows, stages string
	}{
		{windowsKey, "Alt+Tab", "Alt+Tab", "Alt+`"},
		{stagesKey, "Alt+Shift+`", "Alt+Tab", "Alt+Shift+`"},
		{windowsKey, "F8", "F8", "Alt+Tab"},
		{stagesKey, "Ctrl+Alt+W", "Alt+`", "Ctrl+Alt+W"},
		{windowsKey, "Alt+`", "Alt+`", "Alt+Tab"},
	} {
		s := settings.Default()
		giveKey(&s, c.k, c.press)
		if s.StageKey != c.windows || s.StagesKey != c.stages {
			t.Errorf("%v given %s: windows %q, stages %q", c.k, c.press, s.StageKey, s.StagesKey)
		}
	}
}

// Alt+Tab goes through what the settings have it go through, where there is
// something to go to, and is Windows' otherwise.
func TestAltTabDoesEither(t *testing.T) {
	a, d, _ := testTabs(t, false)
	shared := func() bool { a.shareTabs(); return (*a.tabsShared.Load())[d.mon.Handle] }
	if a.tabAction() != stagesKey || !shared() {
		t.Fatalf("stages: %v, taken %v", a.tabAction(), shared())
	}
	a.settings.StageKey, a.settings.StagesKey = settings.AltTab, settings.DefaultStageKey
	if a.tabAction() != windowsKey || shared() {
		t.Fatalf("one window on the stage: %v, taken %v", a.tabAction(), shared())
	}
	d.onStage[0].windows = append(d.onStage[0].windows, catalog.Window{HWND: 99})
	if !shared() {
		t.Fatal("two windows on the stage, and Alt+Tab is Windows'")
	}
	a.settings.StageKeys = false
	if a.tabAction() != noKey || shared() {
		t.Fatalf("turned off: %v, taken %v", a.tabAction(), shared())
	}
}

// Pressed and let go of, the key goes back and forth between the two windows
// last used; held, it goes through every one. A window kept on top, first in
// the z-order, waits its turn as any other.
func TestRecentFirst(t *testing.T) {
	ws := []catalog.Window{{HWND: 1, Z: 3}, {HWND: 2, Z: 0}, {HWND: 3, Z: 2}, {HWND: 4, Z: 1}}
	a := &App{}
	for _, h := range []winapi.HWND{2, 9, 3, 1, 3, 1} {
		a.noteUsed(h)
	}
	if want := []winapi.HWND{1, 3, 9, 2}; !slices.Equal(a.used, want) {
		t.Fatalf("used %v, want %v", a.used, want)
	}
	order := func(cur winapi.HWND) (got []winapi.HWND) {
		for _, w := range recentFirst(ws, a.used, cur) {
			got = append(got, w.HWND)
		}
		return got
	}
	for _, c := range []struct {
		cur  winapi.HWND
		want []winapi.HWND
	}{
		{1, []winapi.HWND{1, 3, 2, 4}},
		// Its focus not told of yet.
		{4, []winapi.HWND{4, 1, 3, 2}},
		// From outside the stage.
		{9, []winapi.HWND{1, 3, 2, 4}},
	} {
		if got := order(c.cur); !slices.Equal(got, c.want) {
			t.Errorf("in %d: %v, want %v", c.cur, got, c.want)
		}
	}
	if ws[0].HWND != 1 || ws[1].HWND != 2 {
		t.Error("the stage's own order changed")
	}
	cur := winapi.HWND(1)
	var got []winapi.HWND
	for range 4 {
		w, _ := windowAfter(recentFirst(ws, a.used, cur), cur, false)
		cur = w.HWND
		a.noteUsed(cur)
		got = append(got, cur)
	}
	if want := []winapi.HWND{3, 1, 3, 1}; !slices.Equal(got, want) {
		t.Errorf("quick presses went %v, want %v", got, want)
	}
}
