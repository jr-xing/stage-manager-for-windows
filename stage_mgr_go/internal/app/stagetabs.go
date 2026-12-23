package app

import (
	"log"
	"slices"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// syncAltTab takes Alt+Tab from Windows' switcher for the stages while the
// settings ask for it, and gives it back otherwise.
func (a *App) syncAltTab() {
	want := a.settings.AltTab && !a.quitting && slices.ContainsFunc(a.displays, func(d *display) bool { return d.strip != nil })
	if want == (a.unhookAltTab != nil) {
		return
	}
	if !want {
		a.unhookAltTab()
		a.unhookAltTab = nil
		if a.choice != nil && a.choice.stages {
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

// shareTabs tells the hook on which displays Alt+Tab has a stage to go to.
// On the others, and while the overview has the windows, it stays Windows'.
func (a *App) shareTabs() {
	m := map[winapi.HMONITOR]bool{}
	for _, d := range a.displays {
		if a.ready && a.hold != holdOverview && a.managed(d) && d.strip != nil && d.waiting() > 0 {
			m[d.mon.Handle] = true
		}
	}
	a.tabsShared.Store(&m)
}

// tabsHere reports whether the display the user is on is one of those of
// shareTabs. It runs on the hook's thread, and only asks what answers at once.
func (a *App) tabsHere() bool {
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
	if k == winapi.AltTabCancel {
		a.endChoice()
		return
	}
	if !a.ready || a.quitting || a.hold == holdOverview || len(a.minimizing) > 0 || a.cardDrag != nil {
		return
	}
	if a.choice == nil || !a.choice.stages {
		_, mon := userMonitor()
		d := a.displayByHandle(mon)
		if d == nil || !a.live(d) || d.strip == nil {
			return
		}
		ch := a.stagesOf(d)
		if ch == nil {
			return
		}
		a.openChoice(ch)
		if !a.busy() {
			// A switch is about to follow, as when the pointer comes to
			// the cards.
			a.freshenStage(d)
		}
		// The first press shows nothing yet (switcherDelay).
		ch.step(k == winapi.AltTabBack)
		return
	}
	a.stepChoice(k == winapi.AltTabBack)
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
	ch := &choice{d: d, stages: true, at: -1, held: winapi.AltDown}
	for _, key := range order {
		ch.items = append(ch.items, choiceItem{key: key})
	}
	if listed {
		ch.at = 0
	}
	return ch
}

// tabOrder is the keys of the cards in the order Alt+Tab goes through them:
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
