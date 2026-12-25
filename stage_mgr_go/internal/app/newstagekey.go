package app

import (
	"log"
	"strings"

	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The key that gives a window a stage of its own (apart.go) is Win+W unless
// the settings say otherwise. The shell keeps that one, and most others with
// the Win key, for itself: no hot key is to be had for them, and a hook takes
// them instead, as it does Win+Tab. The settings that wait for a key hear
// nothing of such a one either, and the hook tells them.

// syncNewStageKey takes the key while it is asked for, and gives it back
// otherwise.
func (a *App) syncNewStageKey() {
	h, want := &a.hotKeys[newStageKey], a.wantedKey(newStageKey)
	if h.key != want && h.key != "" {
		if a.winChord.Swap(nil) == nil {
			mygo.GlobalShortcut.Unregister(h.key)
		}
		h.key = ""
	}
	if want == "" {
		h.lost = false
	} else if h.key == "" {
		err := mygo.GlobalShortcut.Register(want, func() { winapi.MaskAlt(); a.pressNewStage() })
		chord, win := chordOf(want)
		switch {
		case err == nil:
			h.key, h.lost = want, false
		case win:
			a.winChord.Store(&chord)
			h.key, h.lost = want, false
		default:
			log.Println("stagebar: taking "+want+":", err)
			h.lost = true
		}
	}
	a.recordChord.Store(!a.quitting && a.settingsUI != nil && a.settingsUI.keying == newStageKey)
	need := a.winChord.Load() != nil || a.recordChord.Load()
	if need == (a.unhookWinChord != nil) {
		return
	}
	if !need {
		a.unhookWinChord()
		a.unhookWinChord = nil
		return
	}
	// The hook asks and calls on its own thread; the presses come here.
	unhook, err := winapi.HookWinChord(a.wantsChord, func(c winapi.Chord) { post(func() { a.chordPressed(c) }) })
	if err != nil {
		log.Println("stagebar: taking "+want+":", err)
		h.lost = want != ""
		return
	}
	a.unhookWinChord, h.lost = unhook, false
}

// wantsChord reports whether a key pressed with the Win key is ours: the one
// asked for, or any that may be one while the settings wait for it. It runs on
// the hook's thread, and only asks what answers at once.
func (a *App) wantsChord(c winapi.Chord) bool {
	if a.recordChord.Load() {
		at := winapi.HWND(a.keyingAt.Load())
		return at != 0 && winapi.Foreground() == at && chordName(c) != ""
	}
	want := a.winChord.Load()
	return want != nil && *want == c
}

// chordPressed carries out a key the hook took.
func (a *App) chordPressed(c winapi.Chord) {
	if sw := a.settingsUI; sw != nil && sw.keying == newStageKey {
		sw.setKey(chordName(c))
		return
	}
	a.pressNewStage()
}

// virtualKeys are the codes Windows has for the keys of keyNames.
var virtualKeys = map[uint32]ui.Key{
	0x20: ui.KeySpace, 0x2D: ui.KeyInsert, 0x2E: ui.KeyDelete, 0x08: ui.KeyBackspace,
	0x24: ui.KeyHome, 0x23: ui.KeyEnd, 0x21: ui.KeyPageUp, 0x22: ui.KeyPageDown,
	0x25: ui.KeyLeft, 0x27: ui.KeyRight, 0x26: ui.KeyUp, 0x28: ui.KeyDown,
	0xBD: ui.KeyMinus, 0xBB: ui.KeyEqual, 0xBC: ui.KeyComma, 0xBE: ui.KeyPeriod, 0xBF: ui.KeySlash,
	0xBA: ui.KeySemicolon, 0xDE: ui.KeyQuote, 0xDB: ui.KeyBracketLeft, 0xDD: ui.KeyBracketRight,
	0xDC: ui.KeyBackslash, 0xC0: ui.KeyBackquote,
}

// keyOf is the key of a code of Windows', among those that may be one of the
// settings.
func keyOf(vk uint32) (ui.Key, bool) {
	switch {
	case vk >= 'A' && vk <= 'Z':
		return ui.KeyA + ui.Key(vk-'A'), true
	case vk >= '0' && vk <= '9':
		return ui.Key0 + ui.Key(vk-'0'), true
	case vk >= 0x70 && vk <= 0x7B:
		return ui.KeyF1 + ui.Key(vk-0x70), true
	}
	k, ok := virtualKeys[vk]
	return k, ok
}

// chordName is what the settings call a key pressed with the Win key, or ""
// for one that may not be theirs.
func chordName(c winapi.Chord) string {
	key, ok := keyOf(c.VK)
	if !ok {
		return ""
	}
	mods := ui.Super
	if c.Shift {
		mods |= ui.Shift
	}
	if c.Ctrl {
		mods |= ui.Ctrl
	}
	if c.Alt {
		mods |= ui.Alt
	}
	return keyName(mods, key)
}

// chordOf is the key the settings call name, and whether it is one with the
// Win key.
func chordOf(name string) (winapi.Chord, bool) {
	mods := name[:keyAt(name)]
	if !strings.Contains(mods, "Win+") {
		return winapi.Chord{}, false
	}
	c := winapi.Chord{Shift: strings.Contains(mods, "Shift+"), Ctrl: strings.Contains(mods, "Ctrl+"), Alt: strings.Contains(mods, "Alt+")}
	for vk := uint32(1); vk < 0xFF; vk++ {
		if c.VK = vk; chordName(c) == name {
			return c, true
		}
	}
	return winapi.Chord{}, false
}
