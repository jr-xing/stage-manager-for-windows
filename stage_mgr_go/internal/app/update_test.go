package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/update"
)

// The two checks are apart: news of one stays when it could not be asked
// about, goes when it is no longer news, and leaves the other as it is.
func TestChecked(t *testing.T) {
	a := &App{settings: settings.Default(), checking: true}
	own, up := update.Release{Version: "0.3.0"}, update.Release{Version: "0.2.27"}
	offline := errors.New("offline")
	for i, c := range []struct {
		own, upstream  answer
		newer, unmerge bool
		failed         bool
	}{
		{answer{release: own}, answer{release: up}, false, false, false},
		{answer{release: own}, answer{release: up, newer: true}, false, true, false},
		{answer{release: own, newer: true}, answer{err: offline}, true, true, false},
		{answer{err: offline}, answer{release: up}, true, false, true},
		{answer{release: own}, answer{err: offline}, false, false, false},
	} {
		a.checked(c.own, c.upstream)
		_, newer := a.newer()
		_, unmerged := a.unmerged()
		if newer != c.newer || unmerged != c.unmerge || a.hasNews() != (newer || unmerged) || a.checkFailed != c.failed || a.checking || a.published != own {
			t.Errorf("%d: newer %v, unmerged %v, failed %v, published %+v", i, newer, unmerged, a.checkFailed, a.published)
		}
	}
}

// The tray icon with an update has the red dot at its top right, a clear
// ring around it, and the icon as it was elsewhere.
func TestDotted(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	blue := color.NRGBA{B: 255, A: 255}
	for y := range 256 {
		for x := range 256 {
			src.SetNRGBA(x, y, blue)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	data, err := dotted(buf.Bytes(), dottedSize)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != dottedSize || b.Dy() != dottedSize {
		t.Fatalf("size %v", b)
	}
	at := func(fx, fy float64) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(int(fx*dottedSize), int(fy*dottedSize))).(color.NRGBA)
	}
	if c := at(0.76, 0.24); c != dotColor {
		t.Errorf("middle of the dot %v, want %v", c, dotColor)
	}
	// Just outside the dot, inside the ring: cleared.
	if c := at(0.76, 0.24+0.22+0.035); c.A > 40 {
		t.Errorf("ring %v, want clear", c)
	}
	if c := at(0.25, 0.75); c != blue {
		t.Errorf("rest of the icon %v, want %v", c, blue)
	}
}
