package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/catalog"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

// TestCaptureAsksOnceAtATime: a window whose app does not answer holds the
// capture it is in, and one capture slot with it. Asked again with every
// switch away from it, it would take the slots one by one until no window
// could be captured at all.
func TestCaptureAsksOnceAtATime(t *testing.T) {
	m := newMedia()
	var calls atomic.Int32
	release := make(chan struct{})
	defer close(release)
	m.shoot = func(winapi.HWND, int) *image.RGBA {
		calls.Add(1)
		<-release
		return nil
	}
	const h = winapi.HWND(0x7ffffff0)
	for range cap(m.sem) + 1 {
		m.capture([]winapi.HWND{h}, false, time.Millisecond, nil)
	}
	time.Sleep(50 * time.Millisecond)
	if n := calls.Load(); n != 1 {
		t.Fatalf("asked the window %d times, want once", n)
	}
	// Another window still gets a slot.
	m.capture([]winapi.HWND{h + 1}, false, time.Millisecond, nil)
	time.Sleep(50 * time.Millisecond)
	if n := calls.Load(); n != 2 {
		t.Fatalf("another window was not captured: %d calls", n)
	}
}

// TestForgetDropsPending: a window that closed while captured is not
// waited for any longer.
func TestForgetDropsPending(t *testing.T) {
	m := newMedia()
	m.pending[1] = true
	m.forget(map[winapi.HWND]bool{})
	if m.pending[1] {
		t.Error("a gone window is still counted as being captured")
	}
}

// writeIcon writes an .ico of one color, last written at mod.
func writeIcon(t *testing.T, path string, c color.Color, mod time.Time) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	var pic, ico bytes.Buffer
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	// The header of a file with one icon, then its entry: 256 by 256 pixels,
	// written as 0, in 32 bits, right after the 22 bytes of the two.
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, 1})
	ico.Write([]byte{0, 0, 0, 0})
	binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})
	binary.Write(&ico, binary.LittleEndian, []uint32{uint32(pic.Len()), 22})
	ico.Write(pic.Bytes())
	if err := os.WriteFile(path, ico.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

// TestWindowIcons: windows of one browser that name the icons of their
// profiles each show their own, and the others that of the app.
func TestWindowIcons(t *testing.T) {
	m := newMedia()
	app := ui.NewBitmap(image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	m.icons["BROWSER"] = app
	dir, now := t.TempDir(), time.Now()
	files := map[winapi.HWND]string{1: filepath.Join(dir, "1.ico"), 2: filepath.Join(dir, "2.ico")}
	writeIcon(t, files[1], color.White, now)
	writeIcon(t, files[2], color.Black, now)
	m.iconFile = func(h winapi.HWND) string { return files[h] }
	win := func(h winapi.HWND) catalog.Window {
		return catalog.Window{HWND: h, App: "BROWSER", Program: "BROWSER"}
	}

	one, two := m.icon(win(1)), m.icon(win(2))
	if one == nil || two == nil || one == two || one == app || two == app {
		t.Fatal("windows of two profiles do not show an icon each")
	}
	if m.icon(win(3)) != app || m.appIcon(win(1)) != app {
		t.Error("the app's icon is not its own")
	}
	if m.cachedIcon(win(1)) != one || m.icon(win(1)) != one {
		t.Error("the icon is not kept")
	}
	// The profile gets another picture.
	writeIcon(t, files[1], color.Black, now.Add(time.Minute))
	again := m.icon(win(1))
	if again == one || again == app || m.cachedIcon(win(1)) != again {
		t.Error("a file written again is not read again")
	}
	// A file that is gone leaves what it showed; one never there, the app's.
	os.Remove(files[1])
	if m.icon(win(1)) != again {
		t.Error("the icon went with its file")
	}
	files[4] = filepath.Join(dir, "4.ico")
	if m.icon(win(4)) != app || m.cachedIcon(win(4)) != app {
		t.Error("a missing file hides the app's icon")
	}
	m.forget(map[winapi.HWND]bool{})
	if len(m.iconFiles) != 0 {
		t.Error("gone windows are still known")
	}
}

// TestDepartWaitsForNoOldStill: a switch flies the windows leaving with the
// stills there are, however old, and takes new ones meanwhile; only a window
// with none is waited for.
func TestDepartWaitsForNoOldStill(t *testing.T) {
	const h = winapi.HWND(0x7ffffff0)
	for _, c := range []struct {
		name  string
		age   time.Duration // of the still, negative for none
		renew bool
		now   bool // it is ready at once
		asked int32
	}{
		{"fresh", 0, true, true, 0},
		{"old", time.Minute, true, true, 1},
		{"old, with windows in the air", time.Minute, false, true, 0},
		{"none", -1, true, false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newMedia()
			var calls atomic.Int32
			release := make(chan struct{})
			defer close(release)
			m.shoot = func(winapi.HWND, int) *image.RGBA {
				calls.Add(1)
				<-release
				return nil
			}
			if c.age >= 0 {
				img := noisy(300, 200)
				m.take([]shot{{h: h, img: img, card: img, full: true}})
				m.stills[h].at = time.Now().Add(-c.age)
			}
			var ready atomic.Bool
			m.depart([]winapi.HWND{h}, nil, c.renew, nil, func() { ready.Store(true) })
			if ready.Load() != c.now {
				t.Errorf("ready at once: %v, want %v", ready.Load(), c.now)
			}
			time.Sleep(30 * time.Millisecond)
			if n := calls.Load(); n != c.asked {
				t.Errorf("the window was asked %d times, want %d", n, c.asked)
			}
			if c.age >= 0 && m.picture(h) == nil {
				t.Error("the old still is gone before the new one came")
			}
		})
	}
}
