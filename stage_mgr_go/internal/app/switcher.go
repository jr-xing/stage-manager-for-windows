package app

import (
	"math"
	"slices"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// choice is what the keys go through while they are held: the stages of a
// display (stagetabs.go), or the windows on its stage
// (stagekeys.go). Each press moves on, and letting go of the keys goes to
// the one chosen, as in Windows' own switcher.
type choice struct {
	d      *display
	stages bool
	// items are in the order the keys go through them, as they were when it
	// began: a refresh meanwhile reorders nothing under the user's fingers.
	items []choiceItem
	at    int // the one chosen, or -1 before the first step
	// key is the one it was opened with, as the settings have it.
	key string
	// held reports whether the keys that keep it open are down. It asks for
	// them rather than wait to be told, as neither a hook nor a hot key sees
	// them go up on the lock screen or over an elevated window: the choice
	// cannot be left hanging.
	held func() bool
}

// hotKey reports whether the choice was opened with a hot key, rather than
// with Alt+Tab, whose hook takes Escape itself.
func (ch *choice) hotKey() bool { return ch.key != "" && ch.key != settings.AltTab }

// choiceItem is a stage, by the key of its card, or a window.
type choiceItem struct {
	key string
	h   winapi.HWND
}

// stageSet is the card of the apps on the stage: that of the strip, if it
// lists every stage (settings.AllStages), else one made for the occasion.
func (d *display) stageSet() *set {
	for _, s := range d.sets {
		if s.staged {
			return s
		}
	}
	if len(d.onStage) == 0 {
		return nil
	}
	s := newSet(d.onStage)
	s.staged, s.name = true, d.model.Name(s.key)
	return s
}

// set is the i-th item as a card: a stage, or a window as a set of its own,
// as the list of the stage's windows asks for it. It is nil once gone.
func (ch *choice) set(i int) *set {
	if i < 0 || i >= len(ch.items) {
		return nil
	}
	it := ch.items[i]
	if ch.stages {
		for _, s := range ch.d.sets {
			if s.key == it.key {
				return s
			}
		}
		if s := ch.d.stageSet(); s != nil && s.key == it.key {
			return s
		}
		return nil
	}
	for _, g := range ch.d.onStage {
		for _, w := range g.windows {
			if w.HWND == it.h {
				return newSet([]*group{{app: g.app, name: g.name, windows: []catalog.Window{w}}})
			}
		}
	}
	return nil
}

// step chooses the next item, or the one before, around the ends, past
// those that have gone since. It reports false when none is left.
func (ch *choice) step(back bool) bool {
	n := len(ch.items)
	for range n {
		switch {
		case !back:
			ch.at = (ch.at + 1) % n
		case ch.at <= 0:
			ch.at = n - 1
		default:
			ch.at--
		}
		if ch.set(ch.at) != nil {
			return true
		}
	}
	return false
}

// stepChoice moves the choice on and shows it.
func (a *App) stepChoice(back bool) {
	ch := a.choice
	if ch == nil {
		return
	}
	if !ch.step(back) {
		a.endChoice()
		return
	}
	debugf("switcher: %d of %d, stages=%v", ch.at+1, len(ch.items), ch.stages)
	a.showSwitcher()
}

// switcherDelay is how long the keys are held before the switcher shows: a
// quick press goes to the next one with nothing flashing up on the way. A
// second press shows it at once.
const switcherDelay = 130 * time.Millisecond

// openChoice begins a choice, in place of any other.
func (a *App) openChoice(ch *choice) {
	a.endChoice()
	a.choice = ch
	a.escapeFor(ch)
	after(switcherDelay, func() {
		if a.choice == ch {
			a.showSwitcher()
		}
	})
}

// escapeFor takes Escape as a choice opened with a hot key begins, and gives
// it back as it ends (syncStageEscape).
func (a *App) escapeFor(ch *choice) {
	if ch.hotKey() {
		a.syncHooks()
	}
}

// pollChoice goes to what is chosen once the keys are let go of. One pressed
// and let go of before the choice even opened ends at once.
func (a *App) pollChoice() {
	ch := a.choice
	switch {
	case ch == nil:
	case !a.live(ch.d):
		a.endChoice()
	case !ch.held():
		a.finishChoice()
	}
}

// finishChoice ends the choice and goes to what is chosen.
func (a *App) finishChoice() {
	if ch := a.choice; ch != nil {
		a.endChoice()
		a.goTo(ch)
	}
}

// goTo brings the stage a choice is at on, or the window in front. The stage
// already there only gets the user back in it, should they be elsewhere, as
// on the taskbar.
func (a *App) goTo(ch *choice) {
	d, s := ch.d, ch.set(ch.at)
	switch {
	case s == nil || !a.live(d):
	case !ch.stages:
		a.request(actFront, d, s)
	case s.staged && slices.Contains(a.heading(d), s.key):
		if w, ok := a.listed(catalog.RootOwner(winapi.Foreground())); !ok || a.stagedOn(w) != d {
			a.request(actFront, d, s)
		}
	default:
		a.request(actPick, d, s)
	}
}

// endChoice leaves everything where it is.
func (a *App) endChoice() {
	ch := a.choice
	if ch == nil {
		return
	}
	a.choice = nil
	a.escapeFor(ch)
	if a.switcher != nil {
		a.switcher.hide()
	}
}

// switcher is the panel in the middle of a display that shows a choice. It
// never takes the keyboard. One serves every display and both kinds.
type switcher struct {
	a       *App
	win     *mygo.Window
	hwnd    winapi.HWND
	v       *surface
	idle    *idleWindow
	visible bool
	ch      *choice // what it shows, nil once put away
	l       switcherLayout
	scale   float64
	// thumbs are DWM's pictures of the windows on the stage, live and at no
	// cost to the apps, as in the list atop the strip (lineup.go). The
	// windows of the other stages are off the desktop, where Windows draws
	// none: those show the still they left with, as their cards do.
	thumbs map[winapi.HWND]winapi.Thumbnail
}

func newSwitcher(a *App) *switcher {
	sw := &switcher{a: a, scale: 1, v: newSurface()}
	sw.win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Width: 400, Height: 200, Content: ui.View(sw.view)})
	sw.hwnd = winapi.HWND(sw.win.NativeHandle())
	sw.win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
		}
	})
	winapi.SetLayered(sw.hwnd)
	winapi.SetTransitionsDisabled(sw.hwnd, true)
	// With many stages it covers most of a display.
	sw.idle = &idleWindow{name: "switcher", win: sw.win, hwnd: sw.hwnd, v: sw.v,
		hidden: func() bool { return !sw.visible && !a.quitting }}
	return sw
}

// showSwitcher shows the choice under way, or draws it again. The first
// press waits for switcherDelay (openChoice).
func (a *App) showSwitcher() {
	ch := a.choice
	if ch == nil {
		return
	}
	if a.switcher == nil {
		a.switcher = newSwitcher(a)
	}
	a.switcher.show(ch)
}

func (sw *switcher) show(ch *choice) {
	if sw.ch == ch {
		sw.v.redraw()
		return
	}
	sw.idle.stop()
	sw.dropThumbs()
	sw.ch = ch
	work := ch.d.mon.Work
	sw.scale = ch.d.mon.Scale()
	sw.l = layoutSwitcher(len(ch.items), float32(float64(work.W())/sw.scale)*0.9, float32(float64(work.H())/sw.scale)*0.85)
	if !ch.stages {
		sw.thumbs = map[winapi.HWND]winapi.Thumbnail{}
		for _, it := range ch.items {
			if t, ok := winapi.RegisterThumbnail(sw.hwnd, it.h); ok {
				sw.thumbs[it.h] = t
			}
		}
	}
	w, h := int32(math.Ceil(float64(sw.l.w)*sw.scale)), int32(math.Ceil(float64(sw.l.h)*sw.scale))
	place := func() {
		winapi.SetWindowPos(sw.hwnd, winapi.HwndTopmost, work.Left+(work.W()-w)/2, work.Top+(work.H()-h)/2, w, h, winapi.SwpNoActivate)
	}
	// Placed again once shown, as on a display of another scale the window
	// is resized for it.
	place()
	if !sw.visible {
		sw.win.ShowInactive()
		sw.visible = true
	}
	place()
	winapi.SetExStyleBits(sw.hwnd, 0, winapi.WsExTransparent)
	sw.v.redraw()
}

// switcherLinger is how long the window stays, empty and letting clicks
// through, once it is put away: hidden at once, it would keep its last
// picture and flash it the next time it shows.
const switcherLinger = 150 * time.Millisecond

func (sw *switcher) hide() {
	if sw.ch == nil {
		return
	}
	sw.ch = nil
	sw.dropThumbs()
	winapi.SetExStyleBits(sw.hwnd, winapi.WsExTransparent, 0)
	sw.v.redraw()
	after(switcherLinger, func() {
		if sw.ch == nil && sw.visible {
			sw.win.Hide()
			sw.visible = false
			sw.idle.hid()
		}
	})
}

func (sw *switcher) dropThumbs() {
	for h, t := range sw.thumbs {
		t.Unregister()
		delete(sw.thumbs, h)
	}
}

// The switcher's colors: the dark glass of the strip's pills, solid enough to
// read over any window.
var (
	switcherBack = style.RGBA(26, 26, 31, 0.94)
	switcherEdge = style.RGBA(255, 255, 255, 0.14)
	switcherOn   = style.RGBA(255, 255, 255, 0.13)
	switcherHot  = style.RGBA(255, 255, 255, 0.06)
)

func (sw *switcher) view() {
	if sw.v == nil {
		sw.v = newSurface()
	}
	ui.Current().Root().Style(style.Background(style.Transparent))
	sw.v.drawing(sw.draw)
}

func (sw *switcher) draw() {
	ch, l := sw.ch, sw.l
	if ch == nil {
		return
	}
	accent, _ := sw.a.accent()
	ui.Box().Style(pos(0, 0, l.w, l.h), style.Radius(14), style.Background(switcherBack),
		style.BorderWidth(1), style.BorderColor(switcherEdge)).Children(func() {
		for i, r := range l.cells {
			if s := ch.set(i); s != nil {
				sw.tile(s, i, r, accent)
			} else if t, ok := sw.thumbs[ch.items[i].h]; ok {
				t.Hide()
			}
		}
	})
}

// switcherTile keys the target of the i-th tile.
type switcherTile int

// tile draws the i-th of the choice in cell r: its windows as its card
// stacks them, and under them its icons and what it is called.
func (sw *switcher) tile(s *set, i int, r ui.Rect, accent style.Color) {
	ch, a := sw.ch, sw.a
	t := sw.v.target(switcherTile(i), r)
	t.cursor = style.CursorPointer
	t.click = func(ui.Modifiers) {
		ch.at = i
		post(a.finishChoice)
	}
	look := style.Of()
	switch {
	case i == ch.at:
		look = style.Of(style.Background(switcherOn), style.BorderWidth(3), style.BorderColor(accent))
	case sw.v.hovered(switcherTile(i)):
		look = style.Background(switcherHot)
	}
	title := s.name
	if title == "" {
		title = s.title()
	}
	if !ch.stages && s.front().Title != "" {
		title = s.front().Title
	}
	pic := ui.Rect{X: switcherPad, Y: switcherPad, W: r.W - 2*switcherPad, H: r.H - switcherPad - switcherCaption}
	ui.Box().Style(posRect(r), style.Radius(10), look).Description(title).Children(func() {
		if t, ok := sw.thumbs[s.front().HWND]; ok {
			src, aspect := pictureOf(s.front().HWND)
			f := fitIn(pic, aspect)
			px := func(v float32) int32 { return int32(math.Round(float64(v) * sw.scale)) }
			x, y := r.X+f.X, r.Y+f.Y
			t.Show(winapi.Rect{Left: px(x), Top: px(y), Right: px(x + f.W), Bottom: px(y + f.H)}, src, 1)
		} else {
			// The stack leans to one side in a card, against the edge of the
			// display; here it goes in the middle.
			stack := s.stack(pic, false)
			x1 := pic.X
			for _, w := range stack {
				x1 = max(x1, w.X+w.W)
			}
			dx := (pic.X + pic.W - x1) / 2
			for j := len(stack) - 1; j >= 0; j-- {
				w := stack[j]
				w.X += dx
				windowStill(a, s, j, w, nil)
			}
		}
		ui.Row().Style(pos(switcherPad, r.H-switcherCaption, pic.W, switcherCaption),
			style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
			left := pic.W
			fit := max(int((pic.W-switcherTitle)/(switcherIcon+6)), 3)
			for _, g := range s.apps[:min(a.cardIcons(s), fit)] {
				if icon := a.media.cachedIcon(g.front()); icon != nil {
					ui.Image(icon).Style(style.Width(switcherIcon), style.Height(switcherIcon), style.NoShrink(true))
					left -= switcherIcon + 6
				}
			}
			words := style.Of(style.TextColor(lineupMuted))
			if i == ch.at {
				words = style.Of(style.TextColor(white), style.FontWeight(style.Bold))
			}
			ui.Text(title).Style(style.FontSize(12), style.MaxLines(1), style.MaxWidth(max(left, 0)), style.Shrink(1), words)
		})
	})
}
