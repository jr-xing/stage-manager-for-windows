package app

import (
	"slices"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// Where the windows that open go. As on macOS, one takes the stage, and the
// apps there go to the strip; with settings.JoinStage it joins them instead,
// and a stage changes only as the user moves windows between stages. A
// window is new only the first time it shows: one that was minimized, or on
// another virtual desktop, comes back rather than opens.

// sighting is what is known of a window the catalog lists.
type sighting struct {
	at  time.Time // when it was first listed
	app string    // its app, and the display it was on, as last listed
	d   *display
}

// opensOn returns the apps on the stage of display d once window w, which
// just showed there, has joined it under settings.JoinStage; nil when the
// window goes by the usual rules, as one listed before does. A window back
// from the taskbar goes to the apps it was with, wherever they are, and is
// on its own if it was: the stage it left may not be the one there now.
func (a *App) opensOn(d *display, w catalog.Window) []string {
	if _, seen := a.seen[w.HWND]; seen || !a.settings.Joins(w.Exe) || a.hidden(w) {
		return nil
	}
	with, back := a.away[w.HWND]
	if !back {
		return withApps(a.heading(d), w.App)
	}
	for _, app := range with {
		// Restored behind the others, it is no reason to change stages.
		if d.model.OnStage(app) || w.Foreground && d.model.Has(app) {
			return withApps(d.model.SetOf(app), w.App)
		}
	}
	return nil
}

// withApps returns the apps of a stage with more, each once.
func withApps(stage []string, more ...string) []string {
	for _, app := range more {
		if !slices.Contains(stage, app) {
			stage = append(stage, app)
		}
	}
	return stage
}

// noteWindows brings what is known of the windows up to date with those
// listed now, and returns, per display, the stage the windows that just
// opened make, for the displays where some join it.
func (a *App) noteWindows(now time.Time) map[*display][]string {
	alive := make(map[winapi.HWND]bool, len(a.windows))
	stages := map[*display][]string{}
	for _, w := range a.windows {
		alive[w.HWND] = true
		d := a.displayOf(w)
		s, ok := a.seen[w.HWND]
		if !ok {
			s.at = now
			if d != nil && a.managed(d) && !d.model.OnStage(w.App) {
				if next := a.opensOn(d, w); next != nil {
					stages[d] = withApps(next, stages[d]...)
				}
			}
			delete(a.away, w.HWND)
		}
		s.app, s.d = w.App, d
		a.seen[w.HWND] = s
	}
	for h, s := range a.seen {
		if alive[h] {
			continue
		}
		delete(a.seen, h)
		// One that hid, as an app closed to the tray does, opens again.
		switch {
		case winapi.IsIconic(h):
			a.away[h] = nil
			if s.d != nil {
				a.away[h] = slices.DeleteFunc(s.d.model.SetOf(s.app), func(app string) bool { return app == s.app })
			}
		case winapi.IsCloaked(h):
			// The virtual desktop was left, with every window on it.
			a.away[h] = nil
		}
	}
	for h := range a.away {
		if !winapi.IsWindow(h) {
			delete(a.away, h)
		}
	}
	for h := range a.alone {
		if !winapi.IsWindow(h) {
			delete(a.alone, h)
		}
	}
	return stages
}

// openOnStages has the windows that just opened join the stages noteWindows
// found for them. It reports whether any did: the switch that takes them in
// refreshes once more.
func (a *App) openOnStages(stages map[*display][]string) bool {
	fg := catalog.RootOwner(winapi.Foreground())
	for d, next := range stages {
		focus := winapi.HWND(0)
		if w, ok := a.listed(fg); ok && slices.Contains(next, w.App) && a.displayOf(w) == d {
			focus = fg
		}
		debugf("opened on %s: stage %v", d.mon.Device, next)
		a.switchStage(d, next, focus, false, true)
	}
	return len(stages) > 0
}
