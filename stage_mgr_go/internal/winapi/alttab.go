//go:build windows

package winapi

import (
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	vkEscape = 0x1B
	vkLMenu  = 0xA4
	vkRMenu  = 0xA5
)

// AltTabKey is what a key taken by HookAltTab asks for.
type AltTabKey uint8

const (
	AltTabNext   AltTabKey = iota // Alt+Tab
	AltTabBack                    // Alt+Shift+Tab
	AltTabCancel                  // Escape, before Alt is let go of
)

// altTab is the state of the hook, all atomic for the reason winTab's is.
// tab and escape are set from a press taken till its release, and open from
// an Alt+Tab taken till Alt is let go of: for that long Escape is taken too,
// and Tab whatever want says by then.
var altTab struct {
	fn                atomic.Pointer[func(AltTabKey)]
	want              atomic.Pointer[func() bool]
	tab, escape, open atomic.Bool
}

// altTabKey reports whether a key going down or up is taken from Windows,
// and what it asks for, if anything. Alt+Tab with Ctrl, which keeps Windows'
// switcher open, or with Win is left alone. Alt itself is always let through:
// the window in front has seen it go down, and has to see it go up.
func altTabKey(key uint32, down bool) (taken bool, fire func()) {
	switch key {
	case vkMenu, vkLMenu, vkRMenu:
		if !down {
			altTab.open.Store(false)
		}
		return false, nil
	case vkTab, vkEscape:
	default:
		return false, nil
	}
	held := &altTab.tab
	if key == vkEscape {
		held = &altTab.escape
	}
	if !down {
		return held.Swap(false), nil
	}
	if held.Load() {
		return true, nil
	}
	fn, want := altTab.fn.Load(), altTab.want.Load()
	if fn == nil || want == nil || !keyIsDown(vkMenu) || keyIsDown(vkControl) || keyIsDown(vkLWin) || keyIsDown(vkRWin) {
		return false, nil
	}
	if key == vkEscape {
		if !altTab.open.Swap(false) {
			return false, nil
		}
		held.Store(true)
		return true, func() { (*fn)(AltTabCancel) }
	}
	if !altTab.open.Load() && !(*want)() {
		return false, nil
	}
	act := AltTabNext
	if keyIsDown(vkShift) {
		act = AltTabBack
	}
	// Set before the mask goes out, as the releases of Tab and of Alt may
	// both arrive while it does.
	held.Store(true)
	altTab.open.Store(true)
	sendMask()
	return true, func() { (*fn)(act) }
}

var altTabCallback = syscall.NewCallback(func(code, wParam uintptr, k *kbdllHookStruct) uintptr {
	if int32(code) == hcAction && k.ExtraInfo != maskTag {
		taken, fire := altTabKey(k.VkCode, wParam == wmKeyDown || wParam == wmSysKeyDown)
		if fire != nil {
			fire()
		}
		if taken {
			return 1
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, code, wParam, uintptr(unsafe.Pointer(k)))
	return r
})

// HookAltTab takes Alt+Tab from Windows' switcher while want reports true,
// and calls fn once per press instead. Both run on the hook's thread and must
// not block, as HookWinTab's. Alt being let go of is not reported: a hook
// misses it on the way to the lock screen or an elevated window, so ask
// AltDown instead. Only one hook exists at a time; the returned function
// removes it.
func HookAltTab(want func() bool, fn func(AltTabKey)) (unhook func(), err error) {
	clear := func() {
		altTab.tab.Store(false)
		altTab.escape.Store(false)
		altTab.open.Store(false)
	}
	return runHook(whKeyboardLL, altTabCallback, func() {
		clear()
		altTab.want.Store(&want)
		altTab.fn.Store(&fn)
	}, func() {
		altTab.fn.Store(nil)
		altTab.want.Store(nil)
		clear()
	})
}

// ModsDown reports whether all of the modifiers asked for are held.
func ModsDown(win, ctrl, alt bool) bool {
	return (!win || keyHeld(vkLWin) || keyHeld(vkRWin)) && (!ctrl || keyHeld(vkControl)) && (!alt || keyHeld(vkMenu))
}

// AltDown reports whether an Alt key is held.
func AltDown() bool { return keyHeld(vkMenu) }
