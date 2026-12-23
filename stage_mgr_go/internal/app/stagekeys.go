package app

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// syncStageKeys takes the key that goes through the windows of the stage
// (settings.StageKey), and it with Shift to go back, while the settings ask
// for them and there is a stage to go through, and gives them back otherwise.
// Alt+Tab lists every window there is, those parked in the strips among them;
// these stay on the stage, as Command+` on macOS stays in an app. They are
// plain hot keys rather than a hook as Win+Tab's: the shell does not keep
// them for itself, and Windows lets the program a hot key goes to change
// the foreground.
func (a *App) syncStageKeys() {
	want := ""
	if a.settings.StageKeys && !a.stageKeyOff && !a.quitting && slices.ContainsFunc(a.displays, a.managed) {
		want = a.settings.StageKey
	}
	if want == a.stageKey {
		a.stageKeyLost = false
		return
	}
	if a.stageKey != "" {
		mygo.GlobalShortcut.Unregister(a.stageKey)
		mygo.GlobalShortcut.Unregister(withShift(a.stageKey))
		a.stageKey = ""
	}
	if want == "" {
		a.stageKeyLost = false
		return
	}
	// Another program may have the keys already. The settings say so, and the
	// next sync tries again.
	if err := mygo.GlobalShortcut.Register(want, func() { a.nextWindow(false) }); err != nil {
		log.Println("stagebar: taking "+want+":", err)
		a.stageKeyLost = true
		return
	}
	a.stageKey, a.stageKeyLost = want, false
	// A key that has Shift in it already leaves none to go back with.
	if back := withShift(want); back != want {
		if err := mygo.GlobalShortcut.Register(back, func() { a.nextWindow(true) }); err != nil {
			log.Println("stagebar: taking "+back+":", err)
		}
	}
}

// syncStageEscape takes Escape with what is held of the key that goes through
// the windows, for as long as there is a choice to leave: Alt+Escape is a key
// of Windows' own, which sends the window in front to the back. With Alt+Tab
// the hook takes it.
func (a *App) syncStageEscape() {
	want := ""
	if a.choice != nil && !a.choice.stages && a.stageKey != "" {
		want = a.stageKey[:keyAt(a.stageKey)] + "Escape"
	}
	if want == a.stageEscape {
		return
	}
	if a.stageEscape != "" {
		mygo.GlobalShortcut.Unregister(a.stageEscape)
		a.stageEscape = ""
	}
	if want == "" {
		return
	}
	if err := mygo.GlobalShortcut.Register(want, a.endChoice); err != nil {
		// Letting go goes to the window chosen, then, and nothing else.
		debugf("stage key: taking %s: %v", want, err)
		return
	}
	a.stageEscape = want
}

// keyAt is where in a key, as keyName writes it, what goes with its
// modifiers begins.
func keyAt(key string) int { return strings.LastIndex(strings.TrimSuffix(key, "+"), "+") + 1 }

// modsHeld is a function that reports whether the modifiers of a key are
// still held, or nil for a key without any. Shift does not count: it only
// tells which way to go.
func modsHeld(key string) func() bool {
	mods := key[:keyAt(key)]
	win, ctrl, alt := strings.Contains(mods, "Win+"), strings.Contains(mods, "Ctrl+"), strings.Contains(mods, "Alt+")
	if !win && !ctrl && !alt {
		return nil
	}
	return func() bool { return winapi.ModsDown(win, ctrl, alt) }
}

// withShift is a key, as keyName writes it, pressed with Shift too.
func withShift(key string) string {
	if strings.Contains(key, "Shift+") {
		return key
	}
	at := keyAt(key)
	return key[:at] + "Shift+" + key[at:]
}

// keyNames are the keys that may go with Ctrl, Alt or Win as a key of the
// settings, besides letters, digits and F1 to F12, as MyGo's accelerators
// call them. Tab, Escape and Enter are left out: windows live on them.
var keyNames = map[ui.Key]string{
	ui.KeySpace: "Space", ui.KeyInsert: "Insert", ui.KeyDelete: "Delete", ui.KeyBackspace: "Backspace",
	ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
	ui.KeyLeft: "Left", ui.KeyRight: "Right", ui.KeyUp: "Up", ui.KeyDown: "Down",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/",
	ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]",
	ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
}

// keyName is the accelerator of a key pressed with mods, as "Ctrl+Alt+W", or
// "" for one that would take ordinary typing from every app, or that closes
// windows (Alt+F4).
func keyName(mods ui.Modifiers, key ui.Key) string {
	name := keyNames[key]
	fkey := key >= ui.KeyF1 && key <= ui.KeyF12
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		name = string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		name = string(rune('0' + key - ui.Key0))
	case fkey:
		name = fmt.Sprintf("F%d", key-ui.KeyF1+1)
	}
	if name == "" || !fkey && mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 || key == ui.KeyF4 && mods&ui.Alt != 0 {
		return ""
	}
	out := ""
	for _, m := range []struct {
		mod  ui.Modifiers
		name string
	}{{ui.Super, "Win"}, {ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}} {
		if mods&m.mod != 0 {
			out += m.name + "+"
		}
	}
	return out + name
}

// nextWindow chooses the window after the one the user is in, or before it,
// of those on the stage of the display they are on: it comes forward as the
// keys are let go of (switcher.go), or at once for a key with none to hold.
func (a *App) nextWindow(back bool) {
	// While windows fly or are spread out, the stage is not settled: the
	// switch activates a window of its own as it ends.
	if !a.ready || a.busy() || len(a.minimizing) > 0 {
		debugf("stage key: not now, hold=%v", a.hold)
		return
	}
	// Each press is masked, as the choice may end with any of them.
	winapi.MaskAlt()
	if a.choice != nil && !a.choice.stages {
		a.stepChoice(back)
		return
	}
	fg, mon := userMonitor()
	d := a.displayByHandle(mon)
	if d == nil || !a.managed(d) {
		return
	}
	ws := slices.DeleteFunc(a.turns(d), func(w catalog.Window) bool {
		return a.hidden(w) || !winapi.IsWindow(w.HWND)
	})
	w, ok := windowAfter(ws, catalog.RootOwner(fg), back)
	if !ok {
		return
	}
	debugf("stage key: %x %q of %d", w.HWND, w.Title, len(ws))
	held := modsHeld(a.stageKey)
	if held == nil || !held() {
		// Nothing is held to choose with, or no longer.
		a.bringForward(w)
		return
	}
	ch := &choice{d: d, held: held}
	for i, x := range ws {
		ch.items = append(ch.items, choiceItem{h: x.HWND})
		if x.HWND == w.HWND {
			ch.at = i
		}
	}
	a.openChoice(ch)
}

// turns is the windows on a display's stage in the order the keys go
// through them: that of the list atop the strip, whose ring then moves tile
// by tile. With the list turned off the order is remembered here, as the
// z-order changes with every press and would only ever swap the front two.
func (a *App) turns(d *display) []catalog.Window {
	known := d.turns
	if a.settings.StageList && d.strip != nil {
		known = d.strip.line.order
	}
	ws := orderWindows(d.onStage, known)
	d.turns = d.turns[:0]
	for _, w := range ws {
		d.turns = append(d.turns, w.HWND)
	}
	return ws
}

// windowAfter is the window that follows cur in ws, or precedes it, around
// the ends. From outside ws, as from the taskbar, it is the front-most: the
// one the user was last in. There is none when that leaves them where they
// are.
func windowAfter(ws []catalog.Window, cur winapi.HWND, back bool) (catalog.Window, bool) {
	if len(ws) == 0 {
		return catalog.Window{}, false
	}
	i := slices.IndexFunc(ws, func(w catalog.Window) bool { return w.HWND == cur })
	switch {
	case i < 0:
		return slices.MinFunc(ws, frontFirst), true
	case len(ws) == 1:
		return catalog.Window{}, false
	case back:
		i += len(ws) - 1
	default:
		i++
	}
	return ws[i%len(ws)], true
}
