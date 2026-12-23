package app

import (
	"slices"
	"testing"
	"time"

	"github.com/e1roy/stage_manager_for_windows/internal/settings"
	"github.com/e1roy/stage_manager_for_windows/internal/winapi"
)

// testTabs is a display of the apps a to d that was on a, then c, then b.
func testTabs(t *testing.T, allStages bool) (*App, *display, *[]request) {
	t.Helper()
	var got []request
	a := &App{settings: settings.Default(), media: newMedia(), queued: map[*display]*switchRequest{}}
	a.settings.AllStages, a.settings.SwitchStages = allStages, true
	a.act = func(act action, _ *display, s *set) { got = append(got, request{act, s.key}) }
	d := newDisplay(winapi.Monitor{})
	d.strip = &strip{a: a, d: d, shown: true, visible: true, scale: 1}
	a.displays = []*display{d}
	groups, now := groupsOfApps("a", "b", "c", "d"), time.Now()
	d.model.Init("a", now)
	a.arrange(d, groups, now)
	for _, app := range []string{"c", "b"} {
		d.model.Switch([]string{app}, now)
		a.arrange(d, groups, now)
	}
	a.ready = true
	a.shareTabs()
	return a, d, &got
}

func TestTabOrder(t *testing.T) {
	for _, c := range []struct {
		all    bool
		want   []string
		listed bool
	}{
		{true, []string{"b", "c", "a", "d"}, true},
		{false, []string{"b", "c", "a", "d"}, true},
	} {
		a, d, _ := testTabs(t, c.all)
		ch := a.stagesOf(d)
		var got []string
		for i, it := range ch.items {
			got = append(got, it.key)
			if s := ch.set(i); s == nil || s.staged != (it.key == "b") {
				t.Errorf("every stage listed %v: %s is %+v", c.all, it.key, s)
			}
		}
		listed := ch.at == 0
		if !slices.Equal(got, c.want) || listed != c.listed {
			t.Errorf("every stage listed %v: %v %v, want %v", c.all, got, listed, c.want)
		}
	}
	// Pressed again while the switch to d has yet to change the model, the
	// first press goes back to b, the stage being left.
	a, d, _ := testTabs(t, true)
	a.queued[d] = &switchRequest{d: d, next: []string{"d"}}
	if got, _ := tabOrder(d.sets, a.heading(d), d.model.Stage(), d.model.Recent()); !slices.Equal(got, []string{"d", "b", "c", "a"}) {
		t.Errorf("on the way to d: %v", got)
	}
}

func TestTabsGoToTheStageChosen(t *testing.T) {
	for _, c := range []struct {
		name  string
		all   bool
		steps []bool // back or not
		want  string // "" for no switch
	}{
		{"once, to the stage before", true, []bool{false}, "c"},
		{"once, the stage not listed", false, []bool{false}, "c"},
		{"on", true, []bool{false, false}, "a"},
		{"back, to the last", true, []bool{true}, "d"},
		{"back, the stage not listed", false, []bool{true}, "d"},
		{"past the stage's own", true, []bool{true, true, true, true, true}, "d"},
		{"there and back again", true, []bool{false, true, true}, "d"},
		{"around, not listed", false, []bool{false, false, false, false, false}, "c"},
	} {
		a, d, got := testTabs(t, c.all)
		a.choice = a.stagesOf(d)
		for _, back := range c.steps {
			a.choice.step(back)
		}
		a.finishChoice()
		if len(*got) != 1 || (*got)[0] != (request{actPick, c.want}) {
			t.Errorf("%s: %v, want %s", c.name, *got, c.want)
		}
		if a.choice != nil {
			t.Errorf("%s: still choosing", c.name)
		}
	}
}

// A card that goes while choosing is passed over, and Escape goes nowhere.
func TestChoicePassesGoneCards(t *testing.T) {
	a, d, got := testTabs(t, true)
	a.choice = a.stagesOf(d)
	d.sets = slices.DeleteFunc(d.sets, func(s *set) bool { return s.key == "c" })
	a.choice.step(false)
	if at := a.choice.items[a.choice.at].key; at != "a" {
		t.Fatalf("chose %q", at)
	}
	a.tabKey(winapi.AltTabCancel)
	if a.choice != nil || len(*got) > 0 {
		t.Fatalf("after Escape: choosing %v, requests %v", a.choice != nil, *got)
	}
	// With none of them left, there is nothing to choose.
	ch := a.stagesOf(d)
	d.sets, d.onStage = nil, nil
	if ch.step(false) {
		t.Fatal("chose a card that is gone")
	}
}

// With the stage empty, the first press goes to the stage last left.
func TestChoiceFromTheDesktop(t *testing.T) {
	a, d, _ := testTabs(t, false)
	d.model.Switch(nil, time.Now())
	a.arrange(d, groupsOfApps("a", "b", "c", "d"), time.Now())
	ch := a.stagesOf(d)
	if ch.step(false); ch.items[ch.at].key != "b" || len(ch.items) != 4 {
		t.Fatalf("chose %q of %v", ch.items[ch.at].key, ch.items)
	}
}

// Let go of, the keys bring the window chosen in front.
func TestChoiceOfWindows(t *testing.T) {
	a, d, got := testTabs(t, true)
	a.choice = &choice{d: d, items: []choiceItem{{h: 2}}, held: func() bool { return true }}
	a.pollChoice()
	if a.choice == nil {
		t.Fatal("ended with the keys held")
	}
	a.choice.held = func() bool { return false }
	a.pollChoice()
	if a.choice != nil || len(*got) != 1 || (*got)[0] != (request{actFront, "b"}) {
		t.Fatalf("choosing %v, requests %v", a.choice != nil, *got)
	}
}

func TestSwitcherFits(t *testing.T) {
	for _, area := range [][2]float32{{1700, 850}, {1100, 600}, {3400, 1200}} {
		for n := 1; n <= 40; n++ {
			l := layoutSwitcher(n, area[0], area[1])
			if len(l.cells) != n || l.w > area[0] || l.h > area[1] {
				t.Fatalf("%d in %v: %d tiles, %v by %v", n, area, len(l.cells), l.w, l.h)
			}
			for i, r := range l.cells {
				if r.X < 0 || r.Y < 0 || r.X+r.W > l.w || r.Y+r.H > l.h {
					t.Fatalf("%d in %v: tile %d at %v, out of %v by %v", n, area, i, r, l.w, l.h)
				}
				if i > 0 && r.Y == l.cells[i-1].Y && r.X < l.cells[i-1].X+l.cells[i-1].W {
					t.Fatalf("%d in %v: tiles %d and %d overlap", n, area, i-1, i)
				}
			}
		}
	}
	if l := layoutSwitcher(5, 1700, 850); l.cells[4].Y != l.cells[0].Y || l.cells[0].W != switcherCell {
		t.Fatalf("5 with room for a row: %v", l.cells)
	}
}

// Alt+Tab stays Windows' where there is no other stage, and while the
// overview is out.
func TestTabsShared(t *testing.T) {
	a, d, _ := testTabs(t, true)
	has := func() bool { return (*a.tabsShared.Load())[d.mon.Handle] }
	if !has() {
		t.Fatal("not taken with stages to go to")
	}
	a.take(holdOverview, nil)
	if has() {
		t.Fatal("taken from the overview")
	}
	a.letGo(holdOverview)
	d.sets = d.sets[1:2]
	a.shareTabs()
	if !d.sets[0].staged || has() {
		t.Fatal("taken with only the stage's own card")
	}
}
