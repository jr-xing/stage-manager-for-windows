//go:build windows

package winapi

import "testing"

// pressWinChord sets the hook up to take Win+W, with the given keys held and
// no key sent or read for real. got collects the chords fn is called with.
func pressWinChord(t *testing.T, held map[uintptr]bool, mask func()) (got *[]Chord) {
	t.Helper()
	got = new([]Chord)
	want := func(c Chord) bool { return c == Chord{VK: 'W'} }
	fn := func(c Chord) { *got = append(*got, c) }
	winChord.held.Store(0)
	winChord.want.Store(&want)
	winChord.fn.Store(&fn)
	keyIsDown = func(vk uintptr) bool { return held[vk] }
	sendMask = mask
	t.Cleanup(func() {
		winChord.want.Store(nil)
		winChord.fn.Store(nil)
		winChord.held.Store(0)
		keyIsDown, sendMask = keyHeld, maskWinKey
	})
	return got
}

func TestWinChordTakesPressRepeatsAndRelease(t *testing.T) {
	got := pressWinChord(t, map[uintptr]bool{vkLWin: true}, func() {})
	taken, fire := winChordKey('W', true)
	if !taken || fire == nil {
		t.Fatal("Win+W was not taken")
	}
	fire()
	if taken, fire = winChordKey('W', true); !taken || fire != nil {
		t.Fatal("a repeat was not taken without acting again")
	}
	if taken, _ = winChordKey('E', true); taken {
		t.Fatal("Win+E was taken")
	}
	if taken, fire = winChordKey('W', false); !taken || fire != nil {
		t.Fatal("the release was not taken")
	}
	if taken, _ = winChordKey('W', false); taken {
		t.Fatal("a release nothing pressed was taken")
	}
	if len(*got) != 1 || (*got)[0] != (Chord{VK: 'W'}) {
		t.Fatalf("called with %v", *got)
	}
}

func TestWinChordLeavesOthersToWindows(t *testing.T) {
	for name, held := range map[string]map[uintptr]bool{
		"W alone":     {},
		"Win+Shift+W": {vkLWin: true, vkShift: true},
		"Ctrl+Win+W":  {vkRWin: true, vkControl: true},
		"Win+Alt+W":   {vkLWin: true, vkMenu: true},
	} {
		t.Run(name, func(t *testing.T) {
			pressWinChord(t, held, func() { t.Error("the mask was sent") })
			if taken, _ := winChordKey('W', true); taken {
				t.Fatal("taken")
			}
		})
	}
}

// The mask goes out through the hook, and Windows may hand it the user's
// release while it waits.
func TestWinChordReleaseWhileMaskGoesOut(t *testing.T) {
	var nested bool
	pressWinChord(t, map[uintptr]bool{vkLWin: true}, func() { nested, _ = winChordKey('W', false) })
	var taken bool
	within(t, func() { taken, _ = winChordKey('W', true) })
	if !taken || !nested {
		t.Fatalf("press taken %v, release taken %v", taken, nested)
	}
	if again, fire := winChordKey('W', true); !again || fire == nil {
		t.Fatal("the next press did not act")
	}
}
