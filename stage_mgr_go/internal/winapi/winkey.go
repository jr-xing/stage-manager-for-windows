//go:build windows

package winapi

import (
	"sync/atomic"
	"syscall"
	"unsafe"
)

// Chord is a key pressed with the Win key, and with those of the other
// modifiers set.
type Chord struct {
	VK               uint32
	Shift, Ctrl, Alt bool
}

// winChord is the state of the hook, all atomic for the reason winTab's is.
// held is the key taken, from its press till its release, so that its
// repeats and its release are taken too, and only the press acts.
var winChord struct {
	want atomic.Pointer[func(Chord) bool]
	fn   atomic.Pointer[func(Chord)]
	held atomic.Uint32
}

// winChordKey reports whether a key going down or up is taken from Windows,
// and returns the function to call for it, if any. It may be called again
// from inside sendMask, and must not wait for anything.
func winChordKey(key uint32, down bool) (taken bool, fire func()) {
	if key == 0 {
		return false, nil
	}
	if !down {
		return winChord.held.CompareAndSwap(key, 0), nil
	}
	if winChord.held.Load() == key {
		return true, nil
	}
	want, fn := winChord.want.Load(), winChord.fn.Load()
	if want == nil || fn == nil || !keyIsDown(vkLWin) && !keyIsDown(vkRWin) {
		return false, nil
	}
	c := Chord{VK: key, Shift: keyIsDown(vkShift), Ctrl: keyIsDown(vkControl), Alt: keyIsDown(vkMenu)}
	if !(*want)(c) {
		return false, nil
	}
	// Held before the mask goes out, as the release may arrive while it does.
	winChord.held.Store(key)
	sendMask()
	return true, func() { (*fn)(c) }
}

var winChordCallback = syscall.NewCallback(func(code, wParam uintptr, k *kbdllHookStruct) uintptr {
	if int32(code) == hcAction && k.ExtraInfo != maskTag {
		taken, fire := winChordKey(k.VkCode, wParam == wmKeyDown || wParam == wmSysKeyDown)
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

// HookWinChord takes from Windows the keys pressed with the Win key that want
// reports true for, as Win+W, which the shell keeps for its widgets and gives
// no hot key for, and calls fn once per press instead. Both run on the hook's
// thread and must not block, as HookWinTab's. Only one hook exists at a time;
// the returned function removes it.
func HookWinChord(want func(Chord) bool, fn func(Chord)) (unhook func(), err error) {
	return runHook(whKeyboardLL, winChordCallback, func() {
		winChord.held.Store(0)
		winChord.want.Store(&want)
		winChord.fn.Store(&fn)
	}, func() {
		winChord.want.Store(nil)
		winChord.fn.Store(nil)
		winChord.held.Store(0)
	})
}
