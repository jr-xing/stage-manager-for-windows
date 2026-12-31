package stage

import (
	"slices"
	"testing"
)

// A window told apart from its app stays where the app is, on the stage or in
// its set, under the same name, till it is moved.
func TestPart(t *testing.T) {
	for _, keep := range []bool{false, true} {
		var d Display
		d.Keep(keep)
		d.Init("chrome", t0)
		d.Strip([]string{"chrome", "mail"})
		d.SetName("chrome", "work")
		d.Part("chrome", "chrome#1")
		if got := d.Stage(); !slices.Equal(got, []string{"chrome", "chrome#1"}) || d.Name("chrome#1") != "work" {
			t.Fatalf("keep %v: stage %v, name %q", keep, got, d.Name("chrome#1"))
		}
		d.Unname("chrome#1")
		d.Switch([]string{"chrome#1"}, t0)
		if !d.OnStage("chrome#1") || d.OnStage("chrome") || d.Name("chrome") != "work" || d.Name("chrome#1") != "" {
			t.Fatalf("keep %v: stage %v, names %q %q", keep, d.Stage(), d.Name("chrome"), d.Name("chrome#1"))
		}
		d.Part("gone", "gone#1")
		if d.Has("gone#1") {
			t.Fatal("a window parted from an app that is not there")
		}
	}
	var d Display
	d.Strip([]string{"mail", "code"})
	d.Part("mail", "mail#1")
	if got := d.Strip([]string{"mail", "mail#1", "code"}); !equalSets(got, [][]string{{"mail", "mail#1"}, {"code"}}) {
		t.Fatalf("strip %v", got)
	}
}

// Dropped between two cards, windows leaving the stage come in there, whatever
// slot the switch gave them.
func TestPlace(t *testing.T) {
	all := []string{"a", "b", "x", "y", "z"}
	for _, c := range []struct {
		keep bool
		at   int
		want [][]string
	}{
		{false, 0, [][]string{{"b"}, {"x"}, {"y"}, {"z"}}},
		{false, 1, [][]string{{"x"}, {"b"}, {"y"}, {"z"}}},
		{false, 3, [][]string{{"x"}, {"y"}, {"z"}, {"b"}}},
		{true, 0, [][]string{{"b"}, {"a"}, {"x"}, {"y"}, {"z"}}},
		{true, 2, [][]string{{"a"}, {"x"}, {"b"}, {"y"}, {"z"}}},
		{true, 4, [][]string{{"a"}, {"x"}, {"y"}, {"z"}, {"b"}}},
	} {
		var d Display
		d.Keep(c.keep)
		d.Init("a", t0)
		d.Strip(all)
		d.Switch([]string{"a", "b"}, t0)
		d.Strip(all)
		below := d.Below(c.at, []string{"b"})
		d.Switch([]string{"a"}, t0)
		d.Place([]string{"b"}, below)
		if got := d.Strip(all); !equalSets(got, c.want) {
			t.Errorf("keep %v, slot %d: %v, want %v", c.keep, c.at, got, c.want)
		}
	}
}

// Dropped on a card, they join it, under its name.
func TestGather(t *testing.T) {
	all := []string{"a", "b", "x", "y"}
	var d Display
	d.Init("a", t0)
	d.Strip(all)
	d.Switch([]string{"a", "b"}, t0)
	d.SetName("x", "mail")
	d.Switch([]string{"a"}, t0)
	d.Gather([]string{"b"}, "x")
	if got := d.Strip(all); !equalSets(got, [][]string{{"x", "b"}, {"y"}}) || d.Name("b") != "mail" {
		t.Fatalf("strip %v, name %q", got, d.Name("b"))
	}
	// A card that is gone, or went on the stage meanwhile, takes nothing.
	d.Gather([]string{"y"}, "gone")
	d.Gather([]string{"y"}, "a")
	if got := d.Strip(all); !equalSets(got, [][]string{{"x", "b"}, {"y"}}) {
		t.Fatalf("strip %v", got)
	}
}
