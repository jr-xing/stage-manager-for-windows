package app

import (
	"testing"

	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
	"github.com/egoist/mygo/ui"
)

func TestUnderTheStrip(t *testing.T) {
	d := &display{}
	s := &strip{d: d, scale: 2, rect: winapi.Rect{Left: 1000, Right: 1400, Bottom: 2000}}
	low := winapi.Rect{Left: 1000, Top: 1500, Right: 3000, Bottom: 2000}
	// Without cards, anywhere on the strip counts.
	if !s.under(low) {
		t.Fatal("a window on a strip without cards is not over it")
	}
	// The cards take the pixels from 400 to 1200.
	d.layout.cards = []ui.Rect{{X: 10, Y: 200, W: 150, H: 150}, {X: 10, Y: 450, W: 150, H: 150}}
	for _, c := range []struct {
		name  string
		frame winapi.Rect
		want  bool
	}{
		{"maximized", winapi.Rect{Left: 1000, Right: 4000, Bottom: 2000}, true},
		{"over the edge of the cards", winapi.Rect{Left: 1390, Top: 500, Right: 2000, Bottom: 900}, true},
		{"beside the strip", winapi.Rect{Left: 1400, Right: 4000, Bottom: 2000}, false},
		{"below the cards", low, false},
	} {
		if got := s.under(c.frame); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
