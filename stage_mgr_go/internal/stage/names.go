package stage

import (
	"slices"
	"strings"
)

// The apps that go on and off the stage together may have a name the user
// gave them: sets of the same programs look alike in the strip, and only the
// user knows which is which. A name is kept by app, the apps of a set all
// holding the same one, so that it goes wherever they go, on the stage and
// back. It is held by reference: two sets given the same words are still
// two names.

// Name returns the name of the set app is in, on the stage or in the
// strip, or "" for none.
func (d *Display) Name(app string) string {
	if n := d.names[app]; n != nil {
		return *n
	}
	return ""
}

// SetName names the set app is in, or takes its name away when name is
// blank. An app the display has nowhere takes none.
func (d *Display) SetName(app, name string) {
	if !d.Has(app) {
		return
	}
	apps := d.SetOf(app)
	for _, a := range apps {
		delete(d.names, a)
	}
	if name = strings.TrimSpace(name); name == "" {
		return
	}
	if d.names == nil {
		d.names = map[string]*string{}
	}
	for _, a := range apps {
		d.names[a] = &name
	}
}

// Unname has app leave the name of its set to the other apps in it, as when
// it is about to go on the stage without them.
func (d *Display) Unname(app string) { delete(d.names, app) }

// claimNames settles who has which name once apps have moved. A name stays
// with one set: when its apps have parted, with those on the stage, else
// with the ones nearest the top of the strip. A set takes the first name
// among its apps, so apps that join a named one come under its name. Names
// of apps that are gone go.
func (d *Display) claimNames() {
	if len(d.names) == 0 {
		return
	}
	kept := map[string]*string{}
	taken := map[*string]bool{}
	claim := func(apps []string) *string {
		for _, a := range apps {
			if n := d.names[a]; n != nil && !taken[n] {
				taken[n] = true
				return n
			}
		}
		return nil
	}
	give := func(apps []string, n *string) {
		if n == nil {
			return
		}
		for _, a := range apps {
			kept[a] = n
		}
	}
	onStage := claim(d.stage)
	give(d.stage, onStage)
	for _, s := range d.sets {
		// A kept strip (Keep) holds the stage as one of its sets.
		if slices.ContainsFunc(s, d.OnStage) {
			give(s, onStage)
			continue
		}
		give(s, claim(s))
	}
	d.names = kept
}
