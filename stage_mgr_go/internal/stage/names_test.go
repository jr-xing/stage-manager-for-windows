package stage

import (
	"slices"
	"testing"
)

// named builds a display with a, b on the stage, named "Site", and c, d as
// one card of the strip, named "Paper"; e waits on its own.
func named(keep bool) *Display {
	d := &Display{}
	d.Keep(keep)
	d.Init("c", t0)
	d.Strip([]string{"c", "a", "b", "d", "e"})
	d.Switch([]string{"c", "d"}, t0)
	d.Switch([]string{"a", "b"}, t0)
	d.SetName("b", " Site ")
	d.SetName("d", "Paper")
	return d
}

func wantNames(t *testing.T, d *Display, want map[string]string) {
	t.Helper()
	for _, a := range []string{"a", "b", "c", "d", "e", "new"} {
		if got := d.Name(a); got != want[a] {
			t.Errorf("%s is named %q, want %q (stage %v, strip %v)", a, got, want[a], d.stage, d.sets)
		}
	}
}

func eachStrip(t *testing.T, f func(t *testing.T, d *Display)) {
	t.Run("plain", func(t *testing.T) { f(t, named(false)) })
	t.Run("kept", func(t *testing.T) { f(t, named(true)) })
}

var all = []string{"a", "b", "c", "d", "e"}

// A set keeps its name off the stage and back on it.
func TestNameFollowsItsSet(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		want := map[string]string{"a": "Site", "b": "Site", "c": "Paper", "d": "Paper"}
		wantNames(t, d, want)
		for _, next := range [][]string{{"c", "d"}, {"e"}, nil, {"a", "b"}} {
			d.Switch(next, t0)
			d.Strip(all)
			wantNames(t, d, want)
		}
	})
}

// Apps joining a named stage come under its name; one that leaves, leaves
// the name to those that stay.
func TestNameStaysWithTheStage(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		d.Switch([]string{"a", "b", "new"}, t0)
		wantNames(t, d, map[string]string{"a": "Site", "b": "Site", "new": "Site", "c": "Paper", "d": "Paper"})
		d.Switch([]string{"b", "new"}, t0)
		wantNames(t, d, map[string]string{"b": "Site", "new": "Site", "c": "Paper", "d": "Paper"})
		// A named card joining it gives its name up, and does not get it back.
		d.Switch([]string{"b", "new", "c", "d"}, t0)
		d.Switch([]string{"c", "d"}, t0)
		wantNames(t, d, map[string]string{"c": "Site", "d": "Site"})
	})
}

// An app that goes off for a stage of its own leaves the name behind.
func TestUnname(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		d.Unname("a")
		d.Switch([]string{"a"}, t0)
		wantNames(t, d, map[string]string{"b": "Site", "c": "Paper", "d": "Paper"})
	})
}

// A stage with no name takes that of a card joining it.
func TestUnnamedStageTakesAName(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		d.SetName("a", "")
		d.Switch([]string{"a", "b", "c", "d"}, t0)
		wantNames(t, d, map[string]string{"a": "Paper", "b": "Paper", "c": "Paper", "d": "Paper"})
	})
}

// Two sets of the same name are still two: each keeps its own.
func TestSameWordsTwoNames(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		d.SetName("c", "Site")
		d.Switch([]string{"e"}, t0)
		wantNames(t, d, map[string]string{"a": "Site", "b": "Site", "c": "Site", "d": "Site"})
	})
}

func TestNamesEnd(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		// Ungrouped, the apps are no longer what the name told.
		d.Split("c")
		wantNames(t, d, map[string]string{"a": "Site", "b": "Site"})
		// Closed one by one, the set keeps its name to the last app.
		d.Switch([]string{"e"}, t0)
		d.Strip([]string{"b", "e"})
		wantNames(t, d, map[string]string{"b": "Site"})
		d.Strip([]string{"e"})
		d.Strip(all)
		wantNames(t, d, nil)
		// Nothing to name.
		d.SetName("gone", "Site")
		if len(d.names) != 0 {
			t.Errorf("names %v", d.names)
		}
	})
}

// A name goes with its windows as they are told apart, and back.
func TestRekeyKeepsNames(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		d.SetName("e", "Mail")
		d.Rekey(func(app string) []string { return []string{app + "#1", app + "#2"} }, t0)
		for app, want := range map[string]string{"a#1": "Site", "b#1": "Site", "c#1": "Paper", "c#2": "Paper", "d#2": "Paper", "e#1": "Mail", "e#2": ""} {
			if got := d.Name(app); got != want {
				t.Errorf("%s is named %q, want %q", app, got, want)
			}
		}
		d.Rekey(func(app string) []string { return []string{app[:1]} }, t0)
		if d.Name("a") != "Site" || d.Name("c") != "Paper" || d.Name("e") != "Mail" {
			t.Errorf("back together: %q, %q, %q", d.Name("a"), d.Name("c"), d.Name("e"))
		}
	})
}

// A card moved into the strip leaves no name behind on apps it was not of.
func TestInsertKeepsNames(t *testing.T) {
	eachStrip(t, func(t *testing.T, d *Display) {
		d.Insert([]string{"new"}, 0)
		d.SetName("new", "Trip")
		if got := d.Strip(append(slices.Clone(all), "new")); len(got) == 0 {
			t.Fatal("no strip")
		}
		wantNames(t, d, map[string]string{"a": "Site", "b": "Site", "c": "Paper", "d": "Paper", "new": "Trip"})
	})
}
