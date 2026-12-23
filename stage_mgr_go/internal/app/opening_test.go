package app

import (
	"slices"
	"testing"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/parking"
	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// openingApp has "code" and "files" on the stage, and "mail" in the strip.
func openingApp(t *testing.T) (*App, *display) {
	t.Helper()
	d := newDisplay(winapi.Monitor{Handle: winapi.MonitorFromRect(winapi.Rect{Right: 800, Bottom: 600})})
	a := &App{
		settings: settings.Default(), park: parking.New(t.TempDir()), displays: []*display{d},
		seen: map[winapi.HWND]sighting{}, away: map[winapi.HWND][]string{}, queued: map[*display]*switchRequest{},
	}
	a.settings.JoinStage = true
	now := time.Now()
	d.model.Init("code", now)
	d.model.Strip([]string{"code", "files", "mail"})
	d.model.Switch([]string{"code", "files"}, now)
	return a, d
}

func opened(h winapi.HWND, app string) catalog.Window {
	return catalog.Window{HWND: h, App: app, Program: app, Exe: `C:\Apps\` + app + ".exe", Frame: winapi.Rect{Right: 800, Bottom: 600}}
}

func TestNewWindowsJoinTheStage(t *testing.T) {
	a, d := openingApp(t)
	w := opened(1, "chrome")
	if got := a.opensOn(d, w); !slices.Equal(got, []string{"code", "files", "chrome"}) {
		t.Fatalf("opens on %v", got)
	}
	// An app of the strip that opens a window comes along with it.
	if got := a.opensOn(d, opened(2, "mail")); !slices.Equal(got, []string{"code", "files", "mail"}) {
		t.Fatalf("an app of the strip opens on %v", got)
	}
	// One of an app listed as taking the stage, or listed before, does not.
	a.settings.OwnStage = []string{"chrome"}
	if got := a.opensOn(d, w); got != nil {
		t.Fatalf("an app on its own stage opens on %v", got)
	}
	a.settings.OwnStage = nil
	a.seen[1] = sighting{}
	if got := a.opensOn(d, w); got != nil {
		t.Fatalf("a window seen before opens on %v", got)
	}
	delete(a.seen, 1)
	// Nor does any by default, nor a companion, which joins by its own rule.
	a.settings.Companions = []string{"chrome"}
	if got := a.opensOn(d, w); got != nil {
		t.Fatalf("a companion opens on %v", got)
	}
	a.settings = settings.Default()
	if got := a.opensOn(d, w); got != nil {
		t.Fatalf("by default a window opens on %v", got)
	}
}

// Several windows that open at once join together, and each only once.
func TestNoteWindows(t *testing.T) {
	a, d := openingApp(t)
	a.windows = []catalog.Window{opened(1, "chrome"), opened(2, "code"), opened(3, "notes")}
	now := time.Now()
	stages := a.noteWindows(now)
	if len(stages) != 1 || !slices.Equal(stages[d], []string{"code", "files", "notes", "chrome"}) {
		t.Fatalf("stages %v", stages)
	}
	if again := a.noteWindows(now.Add(time.Second)); len(again) != 0 {
		t.Fatalf("they open again: %v", again)
	}
	if s := a.seen[1]; s.at != now || s.app != "chrome" || s.d != d {
		t.Fatalf("seen %+v", s)
	}
	// Closed, a window is forgotten.
	a.windows = a.windows[:1]
	a.noteWindows(now)
	if len(a.seen) != 1 || len(a.away) != 0 {
		t.Fatalf("seen %v, away %v", a.seen, a.away)
	}
}

// A window back from the taskbar goes to the apps it was with, not to
// whatever is on the stage by then.
func TestRestoredWindowGoesBack(t *testing.T) {
	a, d := openingApp(t)
	w := opened(1, "chrome")
	w.Foreground = true
	a.away[1] = []string{"gone", "files"}
	if got := a.opensOn(d, w); !slices.Equal(got, []string{"code", "files", "chrome"}) {
		t.Fatalf("with its set on the stage it goes to %v", got)
	}
	d.model.Switch([]string{"mail"}, time.Now())
	if got := a.opensOn(d, w); !slices.Equal(got, []string{"code", "files", "chrome"}) {
		t.Fatalf("with its set in the strip it goes to %v", got)
	}
	w.Foreground = false
	if got := a.opensOn(d, w); got != nil {
		t.Fatalf("restored in the background it changes the stage to %v", got)
	}
	// Alone before, it is alone again.
	w.Foreground, a.away[1] = true, nil
	if got := a.opensOn(d, w); got != nil {
		t.Fatalf("alone before, it goes to %v", got)
	}
}
