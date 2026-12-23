//go:build windows

package winapi

import (
	"slices"
	"testing"
)

// pressAltTab sets the hook up as HookAltTab does, with the given keys held
// and no key sent or read for real. got collects what fn is asked for.
func pressAltTab(t *testing.T, held map[uintptr]bool, want *bool, mask func()) (got *[]AltTabKey) {
	t.Helper()
	got = new([]AltTabKey)
	fn := func(k AltTabKey) { *got = append(*got, k) }
	wants := func() bool { return *want }
	reset := func() {
		altTab.tab.Store(false)
		altTab.escape.Store(false)
		altTab.open.Store(false)
	}
	reset()
	altTab.fn.Store(&fn)
	altTab.want.Store(&wants)
	keyIsDown = func(vk uintptr) bool { return held[vk] }
	sendMask = mask
	t.Cleanup(func() {
		altTab.fn.Store(nil)
		altTab.want.Store(nil)
		reset()
		keyIsDown, sendMask = keyHeld, maskWinKey
	})
	return got
}

// altTabPress runs a key going down through the hook, and what it asks for.
func altTabPress(key uint32) bool {
	taken, fire := altTabKey(key, true)
	if fire != nil {
		fire()
	}
	return taken
}

func TestAltTabTakesPressRepeatsAndRelease(t *testing.T) {
	want, masks := true, 0
	held := map[uintptr]bool{vkMenu: true}
	got := pressAltTab(t, held, &want, func() { masks++ })
	if !altTabPress(vkTab) || !altTabPress(vkTab) {
		t.Fatal("the press or its repeat was not taken")
	}
	if taken, _ := altTabKey(vkTab, false); !taken {
		t.Fatal("the release was not taken")
	}
	// Once choosing, it goes on, whatever want says by now.
	want, held[vkShift] = false, true
	if !altTabPress(vkTab) {
		t.Fatal("Alt+Shift+Tab was not taken while choosing")
	}
	altTabKey(vkTab, false)
	if !altTabPress(vkEscape) {
		t.Fatal("Escape was not taken while choosing")
	}
	if taken, _ := altTabKey(vkEscape, false); !taken {
		t.Fatal("Escape's release was not taken")
	}
	if !slices.Equal(*got, []AltTabKey{AltTabNext, AltTabBack, AltTabCancel}) || masks != 2 {
		t.Fatalf("asked for %v, %d masks", *got, masks)
	}
	// Alt goes through, always.
	if taken, _ := altTabKey(vkLMenu, false); taken {
		t.Fatal("Alt's release was taken")
	}
}

func TestAltTabLeavesOtherChordsToWindows(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		name string
		held map[uintptr]bool
		want *bool
		key  uint32
	}{
		{"Tab alone", map[uintptr]bool{}, &yes, vkTab},
		{"Ctrl+Alt+Tab", map[uintptr]bool{vkMenu: true, vkControl: true}, &yes, vkTab},
		{"Win+Alt+Tab", map[uintptr]bool{vkMenu: true, vkLWin: true}, &yes, vkTab},
		{"nothing to switch", map[uintptr]bool{vkMenu: true}, &no, vkTab},
		{"Alt+Escape, not choosing", map[uintptr]bool{vkMenu: true}, &yes, vkEscape},
		{"Alt+another key", map[uintptr]bool{vkMenu: true}, &yes, vkD},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := pressAltTab(t, c.held, c.want, func() { t.Error("the mask was sent") })
			if altTabPress(c.key) || len(*got) > 0 {
				t.Fatal("taken")
			}
		})
	}
}

// Let go of quickly, Tab and Alt go up while the mask is on its way.
func TestAltTabReleasesWhileMaskGoesOut(t *testing.T) {
	want := true
	var released bool
	got := pressAltTab(t, map[uintptr]bool{vkMenu: true}, &want, func() {
		released, _ = altTabKey(vkTab, false)
		altTabKey(vkMenu, false)
	})
	within(t, func() { altTabPress(vkTab) })
	if !released || len(*got) != 1 {
		t.Fatalf("release taken %v, asked for %v", released, *got)
	}
	if altTab.open.Load() || altTab.tab.Load() {
		t.Fatal("still held after both keys went up")
	}
}
