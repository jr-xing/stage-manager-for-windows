package app

import (
	"slices"

	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// namer is the small window that asks for the name of a set. The strip
// never takes the focus, so there is no typing on the card itself.
type namer struct {
	a    *App
	d    *display
	apps []string // the set's, as they were when it was asked for
	text *ui.Signal[string]
	hint string // what the card is called without a name
	win  *mygo.Window
	// back is the window the user was in, which gets the focus again.
	back winapi.HWND
}

// The size of the window that asks for a name, in DIPs.
const namerWidth, namerHeight = 340, 64

// askName asks for the name of the set s is of, on display d: a card, or
// a window of the stage, which stands for the stage.
func (a *App) askName(d *display, s *set) {
	if !a.live(d) {
		return
	}
	back := a.fg.prev
	if n := a.namer; n != nil {
		back = n.back
		n.win.Destroy()
	}
	n := &namer{a: a, d: d, apps: d.model.SetOf(s.key), text: ui.NewSignal(d.model.Name(s.key)), hint: s.title(), back: back}
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title: a.tr().NameStageTitle, Width: namerWidth, Height: namerHeight, UseContentSize: true,
		DisableResize: true, DisableMinimize: true, DisableMaximize: true, SkipTaskbar: true, AlwaysOnTop: true,
		Content: ui.View(n.view),
	})
	if a.trayIcon != nil {
		n.win.SetIcon(a.trayIcon)
	}
	n.win.OnClosed(func() {
		if a.namer == n {
			a.namer = nil
			n.leave()
		}
	})
	a.namer = n
	// On the display of the card, wherever new windows go. A display of
	// another scale resizes it as it gets there, so it is centered twice.
	h := winapi.HWND(n.win.NativeHandle())
	for range 2 {
		r, work := winapi.WindowRect(h), d.mon.Work
		winapi.SetWindowPos(winapi.HWND(n.win.NativeHandle()), 0, work.Left+(work.W()-r.W())/2, work.Top+(work.H()-r.H())/3, 0, 0,
			winapi.SwpNoSize|winapi.SwpNoZOrder|winapi.SwpNoActivate)
	}
	winapi.Activate(h)
}

// leave puts the user back in the window they were in: Windows would pick
// one itself, and it may be one parked, whose stage would come with it.
func (n *namer) leave() {
	if n.a.quitting || n.a.busy() {
		return
	}
	if w, ok := n.a.listed(n.back); ok && !n.a.hidden(w) {
		winapi.Activate(n.back)
		return
	}
	// They came from none, as from the menu that asked for this: the front
	// window of the stage, as the windows are listed front first.
	for _, w := range n.a.windows {
		if !n.a.hidden(w) && n.a.stagedOn(w) == n.d {
			winapi.Activate(w.HWND)
			return
		}
	}
}

func (n *namer) view() {
	tr := n.a.tr()
	leave := func() { post(n.win.Close) }
	save := func() {
		n.a.setName(n.d, n.apps, n.text.Peek())
		leave()
	}
	ui.Row().Style(fillWindow, style.Align(style.Center), style.Gap(8), style.Padding(0, 14)).
		OnShortcut(0, ui.KeyEscape, leave).Children(func() {
		in := ui.TextInput(n.text).Placeholder(n.hint).OnSubmit(save)
		in.Label(tr.NameStageTitle).AutoFocus().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
		ui.PrimaryButton(tr.Save).OnClick(save)
	})
}

// setName names the set of apps, by the first of them still around: some
// may have closed, or the set changed, while the name was typed. A blank
// name takes it away.
func (a *App) setName(d *display, apps []string, name string) {
	i := slices.IndexFunc(apps, d.model.Has)
	if i < 0 {
		return
	}
	d.model.SetName(apps[i], name)
	for _, s := range d.sets {
		s.name = d.model.Name(s.key)
	}
	debugf("name of %q on %s: %q", apps[i], d.mon.Device, d.model.Name(apps[i]))
	a.redraw()
}
