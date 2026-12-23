package app

import (
	"log"
	"slices"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// syncAltTab takes Alt+Tab from Windows' switcher while the settings have it
// go through the stages or the windows on one, and gives it back otherwise.
// It is taken too while they wait for a key to be pressed, which it may be.
func (a *App) syncAltTab() {
	a.shareTabs()
	want := a.tabAction() != noKey || a.keyingAt.Load() != 0 && !a.quitting
	if want == (a.unhookAltTab != nil) {
		return
	}
	if !want {
		a.unhookAltTab()
		a.unhookAltTab = nil
		if a.choice != nil && a.choice.key == settings.AltTab {
			a.endChoice()
		}
		return
	}
	// The hook asks and calls on its own thread; the presses come here.
	unhook, err := winapi.HookAltTab(a.tabsHere, func(k winapi.AltTabKey) { post(func() { a.tabKey(k) }) })
	if err != nil {
		log.Println("stagebar: taking Alt+Tab:", err)
		return
	}
	a.unhookAltTab = unhook
}

// tabAction is what Alt+Tab does, if anything.
func (a *App) tabAction() keyAction {
	for _, k := range []keyAction{windowsKey, stagesKey} {
		if a.wantedKey(k) == settings.AltTab {
			return k
		}
	}
	return noKey
}

// shareTabs tells the hook on which displays Alt+Tab has a stage, or another
// window on it, to go to. On the others, and while the overview has the
// windows, it stays Windows'.
func (a *App) shareTabs() {
	m := map[winapi.HMONITOR]bool{}
	k := a.tabAction()
	for _, d := range a.displays {
		if !a.ready || a.hold == holdOverview || !a.managed(d) {
			continue
		}
		switch k {
		case windowsKey:
			n := 0
			for _, g := range d.onStage {
				n += len(g.windows)
			}
			if n > 1 {
				m[d.mon.Handle] = true
			}
		case stagesKey:
			if d.strip != nil && d.waiting() > 0 {
				m[d.mon.Handle] = true
			}
		}
	}
	a.tabsShared.Store(&m)
}

// tabsHere reports whether the display the user is on is one of those of
// shareTabs, or in the settings that wait for a key. It runs on the hook's
// thread, and only asks what answers at once.
func (a *App) tabsHere() bool {
	if h := winapi.HWND(a.keyingAt.Load()); h != 0 {
		return winapi.Foreground() == h
	}
	m := a.tabsShared.Load()
	if m == nil {
		return false
	}
	_, mon := userMonitor()
	return (*m)[mon]
}

// userMonitor is the window in front and the display the user is on: that
// window's, or on the desktop, which spans them all, the pointer's.
func userMonitor() (winapi.HWND, winapi.HMONITOR) {
	fg := winapi.Foreground()
	if fg != 0 && !catalog.IsDesktop(fg) {
		return fg, winapi.MonitorFromWindow(fg)
	}
	return fg, winapi.MonitorFromPoint(winapi.Cursor())
}

// tabKey carries out a key the hook took.
func (a *App) tabKey(k winapi.AltTabKey) {
	if sw := a.settingsUI; sw != nil && sw.keying != noKey {
		if k != winapi.AltTabCancel {
			sw.setKey(settings.AltTab)
		}
		return
	}
	if k == winapi.AltTabCancel {
		a.endChoice()
		return
	}
	a.goThrough(a.tabAction(), settings.AltTab, k == winapi.AltTabBack)
}

// nextStage chooses the stage after the one chosen, or before it: it comes
// on as the keys are let go of (switcher.go), or at once for a key with none
// to hold.
func (a *App) nextStage(key string, back bool) {
	if !a.ready || a.quitting || a.hold == holdOverview || len(a.minimizing) > 0 || a.cardDrag != nil {
		return
	}
	if a.choice != nil && a.choice.stages {
		a.stepChoice(back)
		return
	}
	_, mon := userMonitor()
	d := a.displayByHandle(mon)
	if d == nil || !a.live(d) || d.strip == nil {
		return
	}
	ch := a.stagesOf(d)
	if ch == nil {
		return
	}
	// The first press shows nothing yet (switcherDelay).
	ch.step(back)
	if !a.busy() {
		// A switch is about to follow, as when the pointer comes to the
		// cards.
		a.freshenStage(d)
	}
	ch.key, ch.held = key, modsHeld(key)
	if ch.held == nil || !ch.held() {
		// Nothing is held to choose with, or no longer.
		a.endChoice()
		a.goTo(ch)
		return
	}
	a.openChoice(ch)
}

// stagesOf is the choice of the stages of display d, with the one there
// chosen, if any, for the first step to leave. It is nil with none.
func (a *App) stagesOf(d *display) *choice {
	sets := slices.Clone(d.sets)
	if s := d.stageSet(); s != nil && !slices.Contains(sets, s) {
		sets = append(sets, s)
	}
	order, listed := tabOrder(sets, a.heading(d), d.model.Stage(), d.model.Recent())
	if len(order) == 0 {
		return nil
	}
	ch := &choice{d: d, stages: true, at: -1}
	for _, key := range order {
		ch.items = append(ch.items, choiceItem{key: key})
	}
	if listed {
		ch.at = 0
	}
	return ch
}

// tabOrder is the keys of the cards in the order the key goes through them:
// the stage the display is on its way to, the one it is leaving, those left
// before it, the last first, and the ones not visited yet as the strip has
// them. A single press thus always goes back to the stage before. listed
// tells the first is the stage the display is on, or on its way to, which it
// has none of once the desktop was clicked.
func tabOrder(sets []*set, heading, stage, recent []string) (order []string, listed bool) {
	rank := func(s *set) int {
		best := 2 + len(recent)
		for _, app := range s.names() {
			switch {
			case slices.Contains(heading, app):
				return 0
			case slices.Contains(stage, app):
				best = 1
			}
			if i := slices.Index(recent, app); i >= 0 {
				best = min(best, 2+i)
			}
		}
		return best
	}
	sorted := slices.Clone(sets)
	slices.SortStableFunc(sorted, func(x, y *set) int { return rank(x) - rank(y) })
	for _, s := range sorted {
		order = append(order, s.key)
	}
	return order, len(sorted) > 0 && rank(sorted[0]) == 0
}
