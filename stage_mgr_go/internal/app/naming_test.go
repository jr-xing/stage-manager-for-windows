package app

import (
	"slices"
	"testing"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// A name shows on its card all the time, and the label of the apps only
// under the pointer; a card's menu asks for the name.
func TestNamedCard(t *testing.T) {
	s, got, tt := testStrip(t)
	s.a.settings.Language = i18n.English
	if tt.HasText("Trip") {
		t.Fatal("a name before any was given")
	}
	s.d.sets[1].name = "Trip"
	frame(tt)
	if !tt.HasText("Trip") {
		t.Fatalf("the name does not show: %v", tt.Texts())
	}
	tt.RightClickAt(middle(s.d.layout.cards[1]))
	tt.Frame()
	if err := tt.ChooseMenuItem(i18n.For(i18n.English).NameStage); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Contains(*got, request{actName, "notes"}) {
		t.Fatalf("requests %v", *got)
	}
}

// Typing a name and pressing Enter names the set, even once the app the
// name was asked for has closed.
func TestNaming(t *testing.T) {
	s, _, _ := testStrip(t)
	a, d := s.a, s.d
	now := time.Now()
	groups := groupsOfApps("mail", "notes", "code")
	a.arrange(d, groups, now)
	d.model.Switch([]string{"mail", "notes"}, now)
	d.model.Switch([]string{"code"}, now)
	a.arrange(d, groups, now)
	n := &namer{a: a, d: d, apps: []string{"gone", "mail", "notes"}, text: ui.NewSignal("")}
	tt := ui.NewTester(n.view, namerWidth, namerHeight)
	tt.Frame()
	tt.Type("Trip")
	tt.Frame()
	if n.text.Peek() != "Trip" {
		t.Fatalf("typed %q: the field has no focus", n.text.Peek())
	}
	a.setName(d, n.apps, n.text.Peek())
	if d.model.Name("notes") != "Trip" || d.model.Name("code") != "" || d.sets[0].name != "Trip" {
		t.Fatalf("names %q and %q, card %q", d.model.Name("notes"), d.model.Name("code"), d.sets[0].name)
	}
	// It is there still once the strip is arranged anew.
	a.arrange(d, groups, now)
	if d.sets[0].name != "Trip" {
		t.Fatalf("card %q", d.sets[0].name)
	}
	a.setName(d, n.apps, "  ")
	if d.model.Name("mail") != "" || d.sets[0].name != "" {
		t.Fatal("a blank name does not take it away")
	}
}

// Given a stage of its own, an app leaves the name to the others.
func TestApart(t *testing.T) {
	now := time.Now()
	d := &display{}
	d.model.Init("a", now)
	d.model.Switch([]string{"a", "b"}, now)
	d.model.SetName("a", "Trip")
	(&switchRequest{d: d, next: []string{"a"}, unname: []string{"a"}}).commit(now)
	if d.model.Name("a") != "" || d.model.Name("b") != "Trip" || !slices.Equal(d.model.Stage(), []string{"a"}) {
		t.Fatalf("a %q, b %q, stage %v", d.model.Name("a"), d.model.Name("b"), d.model.Stage())
	}
}
