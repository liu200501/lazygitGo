package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFitTabs(t *testing.T) {
	tabs := []int{1, 2, 3, 4, 5, 6}
	width := func(int) (float32, float32) { return 32, 60 }
	const step = 32 + cardTabGap
	all := 6*step - cardTabGap
	more := iconButtonWidth + cardTabGap
	for _, test := range []struct {
		name               string
		room               float32
		chosen             int
		shown, named, more []int
	}{
		{"everything with its name", all + 360, 1, tabs, tabs, nil},
		{"the first ones with their names", all + 130, 5, tabs, []int{5, 1}, nil},
		{"only the chosen one named", all + 60, 5, tabs, []int{5}, nil},
		{"the last behind More", all + 59, 1, []int{1, 2, 3, 4, 5}, []int{1}, []int{6}},
		{"one more", all + 60 + more - 2*step - 0, 1, []int{1, 2, 3, 4}, []int{1}, []int{5, 6}},
		{"the chosen one stays", all + 60 + more - 2*step, 6, []int{1, 2, 3, 6}, []int{6}, []int{4, 5}},
		{"the name goes before the third tab", 3*step - cardTabGap + more, 2, []int{1, 2, 3}, nil, []int{4, 5, 6}},
		{"next to nothing", 40, 4, []int{4}, nil, []int{1, 2, 3, 5, 6}},
	} {
		got := fitTabs(test.room, tabs, test.chosen, width)
		if !slices.Equal(got.shown, test.shown) || !slices.Equal(got.named, test.named) || !slices.Equal(got.more, test.more) {
			t.Errorf("%s: %+v", test.name, got)
		}
	}
}

// The card has the tags, the reflog and the comparison. As it gets narrower its
// tabs go behind the More button one by one, from which each can be chosen, and
// all buttons of the bar stay in it.
func TestTerminalsCardTabsGoBehindMore(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	c.setOpen(true)
	wait("the card", a.cardFocused)
	inBar := func() (shown int) {
		t.Helper()
		for range 3 {
			redraw()
			tt.Frame()
		}
		last, _ := tt.Find("Open in its own tab")
		right := float32(0)
		for _, section := range a.cardTabsShown() {
			at, ok := tt.Find("Show " + a.sectionLabel(section))
			if !ok {
				continue
			}
			shown++
			if at.X < right || at.X+at.W > last.X {
				t.Errorf("%s at %+v overlaps: after %.0f, before %.0f", a.sectionLabel(section), at, right, last.X)
			}
			right = at.X + at.W
		}
		more, ok := tt.Find("More tabs")
		if ok != (shown < len(a.cardTabsShown())) {
			t.Errorf("%d of %d tabs, More %v", shown, len(a.cardTabsShown()), ok)
		}
		if ok && (more.X < right || more.X+more.W > last.X) {
			t.Errorf("More is at %+v, after %.0f and before %.0f", more, right, last.X)
		}
		return shown
	}
	before := len(cardSections)
	steps := 0
	for width := 1700; width >= 900; width -= 20 {
		tt.Resize(float32(width), 800)
		now := inBar()
		// The chosen tab's name makes way before the third tab, for one more.
		chosen, _ := tt.Find("Show Changes")
		if now > before && (chosen.W > 60 || now > before+1) {
			t.Errorf("%d tabs at %d, %d in a wider window", now, width, before)
		}
		if now < before {
			steps++
		}
		before = now
		if width == 1700 || width == 1280 || width == 1000 {
			cardShot(t, tt, "card-more-"+strconvCount(width))
		}
	}
	if steps < 4 {
		t.Errorf("the tabs went in %d steps", steps)
	}
	tt.Resize(1280, 800)
	inBar()
	if err := tt.Click("More tabs"); err != nil {
		t.Fatal(err)
	}
	wait("the menu", func() bool { return tt.HasText("Compare refs") })
	cardShot(t, tt, "card-more-menu")
	if err := tt.Click("Compare refs"); err != nil {
		t.Fatal(err)
	}
	wait("the comparison", func() bool { return a.workspaceTab == sectionCompare && a.onCard == c })
	inBar()
	if _, ok := tt.Find("Show Compare refs"); !ok {
		t.Error("the chosen tab is not in the bar")
	}
	cardShot(t, tt, "card-compare")
	for _, section := range []int{sectionTags, sectionReflog} {
		c.show(section)
		wait(a.sectionLabel(section), func() bool { return a.workspaceTab == section && a.onCard == c })
		inBar()
		cardShot(t, tt, "card-"+workspaceSectionIDs[section])
	}
	if a.compareListWidth() != &c.listW || a.sideListWidth() != &c.listW {
		t.Error("the lists in the card have the width of the page's")
	}
	tt.Key(0, ui.KeyEscape)
}
