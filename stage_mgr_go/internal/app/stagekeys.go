package app

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// keyAction is what one of the keys of the settings does.
type keyAction uint8

const (
	noKey       keyAction = iota
	windowsKey            // goes through the windows of the stage
	stagesKey             // goes through the stages of the display
	newStageKey           // gives a window a stage of its own (newstagekey.go)
)

// keySetting is where the settings keep the key of an action, and whether
// it is on.
func keySetting(s *settings.Settings, k keyAction) (key *string, on *bool) {
	switch k {
	case stagesKey:
		return &s.StagesKey, &s.SwitchStages
	case newStageKey:
		return &s.NewStageKey, &s.NewStage
	}
	return &s.StageKey, &s.StageKeys
}

// giveKey gives an action a key. Should another action have it, or it with
// Shift, the two trade keys: the one just asked for wins, and neither is
// left without. Alt+Tab only goes through things, and a key with the Win key
// that newStageKey had may be one only it can have (newstagekey.go): neither
// is traded, and the one left without takes another.
func giveKey(s *settings.Settings, k keyAction, name string) {
	if k == newStageKey && name == settings.AltTab {
		return
	}
	mine, _ := keySetting(s, k)
	was := *mine
	if k == newStageKey && strings.Contains(was, "Win+") {
		was = "Alt+Shift+N"
	}
	*mine = name
	for _, o := range []keyAction{windowsKey, stagesKey, newStageKey} {
		if theirs, _ := keySetting(s, o); o != k && withShift(name) == withShift(*theirs) {
			*theirs = was
		}
	}
	s.NewStageKey = settings.NewStageKeyBeside(s.NewStageKey, s.StageKey, s.StagesKey)
}

// hotKey is the key of an action while it is taken, "" otherwise. lost is
// set while another program has the one asked for.
type hotKey struct {
	key  string
	lost bool
}

// wantedKey is the key an action asks for now, "" for none: while the
// settings turn it on and there is a stage to go through. None is asked for
// while the settings wait for one to be pressed.
func (a *App) wantedKey(k keyAction) string {
	key, on := keySetting(&a.settings, k)
	if !*on || a.keying || a.recordingKey || a.quitting || !slices.ContainsFunc(a.displays, a.managed) {
		return ""
	}
	return *key
}

// syncStageKeys takes the keys that go through the windows of the stage and
// through the stages, and each with Shift to go back, while they are asked
// for, and gives them back otherwise. They are plain hot keys rather than a
// hook as Win+Tab's: the shell does not keep them for itself, and Windows
// lets the program a hot key goes to change the foreground. Alt+Tab, which it
// does keep, is left to syncAltTab.
func (a *App) syncStageKeys() {
	var want [stagesKey + 1]string
	// All that go are given back first, as the two may trade keys.
	for _, k := range []keyAction{windowsKey, stagesKey} {
		h := &a.hotKeys[k]
		if want[k] = a.wantedKey(k); want[k] == settings.AltTab {
			want[k] = ""
		}
		if want[k] == h.key {
			h.lost = false
		} else if h.key != "" {
			mygo.GlobalShortcut.Unregister(h.key)
			mygo.GlobalShortcut.Unregister(withShift(h.key))
			h.key = ""
		}
	}
	for _, k := range []keyAction{windowsKey, stagesKey} {
		h, key := &a.hotKeys[k], want[k]
		if key == h.key {
			h.lost = false
			continue
		}
		// Another program may have the keys already. The settings say so,
		// and the next sync tries again.
		if err := mygo.GlobalShortcut.Register(key, func() { a.pressKey(k, key, false) }); err != nil {
			log.Println("stagebar: taking "+key+":", err)
			h.lost = true
			continue
		}
		h.key, h.lost = key, false
		// A key that has Shift in it already leaves none to go back with.
		if back := withShift(key); back != key {
			if err := mygo.GlobalShortcut.Register(back, func() { a.pressKey(k, key, true) }); err != nil {
				log.Println("stagebar: taking "+back+":", err)
			}
		}
	}
}

// pressKey carries out a hot key.
func (a *App) pressKey(k keyAction, key string, back bool) {
	// Each press is masked, as a choice may end with any of them: Alt let go
	// of alone would open a menu.
	winapi.MaskAlt()
	a.goThrough(k, key, back)
}

// goThrough moves on, or back, by one of what an action goes through. key is
// the one pressed for it.
func (a *App) goThrough(k keyAction, key string, back bool) {
	switch k {
	case windowsKey:
		a.nextWindow(key, back)
	case stagesKey:
		a.nextStage(key, back)
	}
}

// syncStageEscape takes Escape with what is held of the key that opened the
// switcher, for as long as there is a choice to leave: Alt+Escape is a key
// of Windows' own, which sends the window in front to the back. With Alt+Tab
// the hook takes it.
func (a *App) syncStageEscape() {
	want := ""
	if a.choice != nil && a.choice.hotKey() {
		want = a.choice.key[:keyAt(a.choice.key)] + "Escape"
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
		// Letting go goes to the one chosen, then, and nothing else.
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
// call them. Tab, Escape and Enter are left out: windows live on them. Alt+Tab
// may be one all the same, which the hook tells of (tabKey).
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
func (a *App) nextWindow(key string, back bool) {
	// While windows fly or are spread out, the stage is not settled: the
	// switch activates a window of its own as it ends.
	if !a.ready || a.busy() || len(a.minimizing) > 0 {
		debugf("stage key: not now, hold=%v", a.hold)
		return
	}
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
	cur, held := catalog.RootOwner(fg), modsHeld(key)
	// A key with nothing to hold ends its choice at every press: from the
	// window last used on, it would only ever swap two.
	if a.settings.RecentWindows && held != nil {
		ws = recentFirst(ws, a.used, cur)
	}
	w, ok := windowAfter(ws, cur, back)
	if !ok {
		return
	}
	debugf("stage key: %x %q of %d", w.HWND, w.Title, len(ws))
	if held == nil || !held() {
		// Nothing is held to choose with, or no longer.
		a.bringForward(w)
		return
	}
	ch := &choice{d: d, key: key, held: held}
	for i, x := range ws {
		ch.items = append(ch.items, choiceItem{h: x.HWND})
		if x.HWND == w.HWND {
			ch.at = i
		}
	}
	a.openChoice(ch)
}

// noteUsed puts the window the user came to before those they were in
// earlier. The z-order would do, were it not for windows kept on top, which
// are always first in it.
func (a *App) noteUsed(h winapi.HWND) {
	a.used = slices.DeleteFunc(a.used, func(x winapi.HWND) bool { return x == h })
	a.used = slices.Insert(a.used, 0, h)
	// Those closed since fall off the end.
	a.used = a.used[:min(len(a.used), 100)]
}

// recentFirst is ws in the order Alt+Tab has windows in: cur, the one the
// user is in, those in used, and the ones not used yet by their place in the
// z-order.
func recentFirst(ws []catalog.Window, used []winapi.HWND, cur winapi.HWND) []catalog.Window {
	rank := func(w catalog.Window) int {
		if w.HWND == cur {
			return -1
		}
		if i := slices.Index(used, w.HWND); i >= 0 {
			return i
		}
		return len(used)
	}
	ws = slices.Clone(ws)
	slices.SortStableFunc(ws, func(x, y catalog.Window) int {
		if d := rank(x) - rank(y); d != 0 {
			return d
		}
		return frontFirst(x, y)
	})
	return ws
}

// turns is the windows on a display's stage in the order of the stage's
// list, for the keys to go through: that of the list atop the strip, whose ring then moves tile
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
