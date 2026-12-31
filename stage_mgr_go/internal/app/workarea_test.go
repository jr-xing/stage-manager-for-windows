package app

import (
	"testing"

	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// TestFollowWorkAreas: a strip placed before the shell took the taskbar's
// band out of the work area moves clear of it, even when the display's own
// record of the work area is up to date already.
func TestFollowWorkAreas(t *testing.T) {
	mons := winapi.Monitors()
	if len(mons) == 0 {
		t.Skip("no display")
	}
	m := mons[0]
	a := &App{settings: settings.Default()}
	a.settings.Mode = settings.Floating
	d := newDisplay(m)
	stale := m.Work
	stale.Top -= 48
	d.strip = &strip{a: a, d: d, rect: stale, work: stale}
	a.displays = []*display{d}

	a.followWorkAreas()
	if s := d.strip; s.rect.Top != m.Work.Top || s.rect.Bottom != m.Work.Bottom || s.work != m.Work {
		t.Fatalf("strip at %+v in %+v, want it within %+v", s.rect, s.work, m.Work)
	}

	// Nothing changed since: the strip is left where it is.
	moved := d.strip.rect.Offset(1, 0)
	d.strip.rect = moved
	a.followWorkAreas()
	if d.strip.rect != moved {
		t.Fatal("a strip in an unchanged work area was placed again")
	}
}
