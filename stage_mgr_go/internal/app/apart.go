package app

import (
	"os"
	"slices"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// Windows moved off a stage by hand: to a stage of their own with the key,
// the stage's list or its menu, or into the strip by dragging. The user
// points at a window, so exactly that one goes, even where the settings keep
// the windows of its app on one card: it is told apart from the others then
// (App.alone), and has a card of its own until it closes.

// separateWait is how long a move that has to tell windows apart waits for the
// switch running, which names the apps as they were, to end.
const separateWait = time.Second

// chosen sorts the windows hs out of the groups on a stage: the apps all of
// whose windows are among them, which go as they are, the windows that part
// from others of their app, and whether anything stays on the stage.
func chosen(onStage []*group, hs []winapi.HWND) (whole []string, parts []catalog.Window, stays bool) {
	for _, g := range onStage {
		var in []catalog.Window
		for _, w := range g.windows {
			if slices.Contains(hs, w.HWND) {
				in = append(in, w)
			}
		}
		switch len(in) {
		case 0:
			stays = true
		case len(g.windows):
			whole = append(whole, g.app)
		default:
			parts = append(parts, in...)
			stays = true
		}
	}
	return whole, parts, stays
}

// separate finds the apps that stand for the windows hs of display d's stage,
// told apart from the others of their apps, and hands them to then with
// whether anything else is on the stage.
func (a *App) separate(d *display, hs []winapi.HWND, asked time.Time, then func(apps []string, stays bool)) {
	if !a.ready || !a.live(d) {
		return
	}
	if !a.busy() {
		// A window may have come or gone since the last refresh.
		a.windows = a.cat.Windows()
		a.arrange(d, a.groupsOf(d), time.Now())
	}
	apps, parts, stays := chosen(d.onStage, hs)
	if len(parts) > 0 && a.busy() {
		if time.Since(asked) < separateWait {
			after(50*time.Millisecond, func() { a.separate(d, hs, asked, then) })
		}
		return
	}
	for _, w := range parts {
		apps = append(apps, a.standAlone(d, w))
	}
	if len(apps) > 0 {
		then(apps, stays)
	}
}

// standAlone tells window w of display d apart from the others of its app from
// now on, and returns the app it is by itself. Not while a switch runs.
func (a *App) standAlone(d *display, w catalog.Window) string {
	unit := catalog.Unit(w.Program, w.HWND)
	debugf("%x %q stands alone", w.HWND, w.Title)
	a.alone[w.HWND] = true
	d.model.Part(w.App, unit)
	if s, ok := a.seen[w.HWND]; ok {
		s.app = unit
		a.seen[w.HWND] = s
	}
	return unit
}

// toNewStage gives the windows hs of display d's stage a stage of their own,
// and goes there with them: the others leave for the strip, as the set they
// were, name and all. With nothing else on the stage, it is theirs already.
func (a *App) toNewStage(d *display, hs []winapi.HWND) {
	if _, _, stays := chosen(d.onStage, hs); !stays {
		return
	}
	a.separate(d, hs, time.Now(), func(apps []string, stays bool) {
		if !stays {
			return
		}
		focus := a.fg.prev
		if !slices.Contains(hs, focus) {
			focus = 0
		}
		a.start(&switchRequest{d: d, next: apps, focus: focus, activate: true, unname: apps})
	})
}

// sendOff takes the windows hs off display d's stage, where the others stay
// with the user, into a card of their own: where to has it, should they have
// been dropped in the strip. homes is where those dragged go back to
// (switchRequest.homes).
func (a *App) sendOff(d *display, hs []winapi.HWND, to dropSpot, homes map[winapi.HWND]winapi.Rect) {
	a.separate(d, hs, time.Now(), func(apps []string, _ bool) {
		next := slices.DeleteFunc(a.heading(d), func(app string) bool { return slices.Contains(apps, app) })
		a.start(&switchRequest{d: d, next: next, activate: len(next) > 0, homes: homes, drop: to, dropped: apps})
	})
}

// pressNewStage carries out the key that gives windows a stage of their own:
// those selected in a stage's list, or the one the user is in.
func (a *App) pressNewStage() {
	if !a.ready || a.quitting || a.hold == holdOverview || len(a.minimizing) > 0 || a.cardDrag != nil || a.drag != nil && winapi.LeftButtonDown() {
		return
	}
	fg, mon := userMonitor()
	here := a.displayByHandle(mon)
	if d := a.pickedOn(here); d != nil {
		a.toNewStage(d, slices.Clone(d.strip.line.picked))
		return
	}
	if here == nil || !a.managed(here) {
		return
	}
	a.toNewStage(here, []winapi.HWND{catalog.RootOwner(fg)})
}

// pickedOn is the display whose stage's list has windows selected, first of
// all, should it have some, the one the user is on; nil for none.
func (a *App) pickedOn(first *display) *display {
	has := func(d *display) bool { return d != nil && d.strip != nil && len(d.strip.line.picked) > 0 }
	if has(first) {
		return first
	}
	if i := slices.IndexFunc(a.displays, has); i >= 0 {
		return a.displays[i]
	}
	return nil
}

// unpick lets go of what is selected in the stages' lists.
func (a *App) unpick() {
	for d := a.pickedOn(nil); d != nil; d = a.pickedOn(nil) {
		d.strip.line.picked = nil
		d.strip.redraw()
	}
}

// watchPicked lets go of the selection as the user presses the button in
// another program: a floating strip stays out for as long as there is one,
// and a click in the window they were in already changes no foreground.
func (a *App) watchPicked(cur winapi.Point) {
	if a.pickedOn(nil) == nil || !winapi.LeftButtonDown() {
		return
	}
	// The strip's own menu, which acts on the selection, is ours too.
	if pid, _ := winapi.ProcessID(winapi.WindowFromPoint(cur)); pid != 0 && pid != uint32(os.Getpid()) {
		a.unpick()
	}
}

// handles are the windows of a set.
func (s *set) handles() []winapi.HWND {
	out := make([]winapi.HWND, len(s.windows))
	for i, w := range s.windows {
		out[i] = w.HWND
	}
	return out
}
