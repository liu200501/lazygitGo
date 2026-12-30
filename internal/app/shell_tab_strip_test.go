package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestTabLayout(t *testing.T) {
	for _, test := range []struct {
		pinned, rest int
		room         float32
		want         tabLayout
	}{
		{0, 2, 1000, tabLayout{width: tabMaxWidth, strip: 2*tabMaxWidth + tabStripGap}},
		{0, 8, 1000, tabLayout{width: 121.5, strip: 1000}},
		{2, 0, 1000, tabLayout{width: tabMaxWidth, fixed: 2}},
		{0, 50, 1000, tabLayout{width: tabMinWidth, strip: 1000 - tabListRoom, crowded: true}},
		{2, 50, 1000, tabLayout{width: tabMinWidth, fixed: 2, strip: 1000 - tabListRoom - 2*(pinnedTabMinWidth+tabStripGap), crowded: true}},
		{40, 10, 1000, tabLayout{width: tabMinWidth, strip: 1000 - tabListRoom, crowded: true}}, // the pinned ones scroll too
		{0, 50, 0, tabLayout{width: tabMinWidth, strip: 50*(tabMinWidth+tabStripGap) - tabStripGap}},
	} {
		s := &shell{}
		for i := range test.pinned + test.rest {
			s.tabs = append(s.tabs, &tab{pinned: i < test.pinned})
		}
		got := s.tabLayout(test.room)
		if got.width != test.want.width || got.fixed != test.want.fixed || got.strip != test.want.strip || got.crowded != test.want.crowded {
			t.Errorf("%d pinned and %d others in %v: %+v, want %+v", test.pinned, test.rest, test.room, got, test.want)
		}
	}
}

// Tabs that do not fit scroll with their names, the open one in sight and the
// pinned ones in place, and a button lists them all.
func TestManyRepositoryTabsScroll(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	frames := func() {
		for range 6 {
			redraw()
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
		}
	}
	name := func(i int) string { return fmt.Sprintf("repo-%02d", i) }
	for i := range 3 {
		readyShellTab(s, nativePath("/work/"+name(i)))
	}
	frames()
	if _, ok := tt.Find("All tabs"); ok {
		t.Fatal("three tabs have a button to list them")
	}
	for i := 3; i < defaultRepositoryTabs; i++ {
		readyShellTab(s, nativePath("/work/"+name(i)))
	}
	at := func(i int) int {
		return slices.IndexFunc(s.tabs, func(t *tab) bool { return t.title() == name(i) })
	}
	s.togglePin(s.tabs[at(0)])
	inSight := func(what string, i int) {
		t.Helper()
		frames()
		pill := s.tabHandle(s.tabs[at(i)]).Bounds()
		pinned := s.tabHandle(s.tabs[at(0)]).Bounds()
		list, ok := tt.Find("All tabs")
		plus, _ := tt.Find("New tab")
		if !ok || plus.X < list.X+list.W || plus.X+plus.W > 1280 {
			t.Fatalf("%s: the list button is at %+v and + at %+v", what, list, plus)
		}
		if pill.W < tabMinWidth || pill.X < pinned.X+pinned.W || pill.X+pill.W > list.X {
			t.Errorf("%s: the tab is at %+v, between %+v and %+v", what, pill, pinned, list)
		}
	}
	for _, i := range []int{defaultRepositoryTabs - 1, 1, 30, 31, 12} {
		s.activate(at(i))
		inSight(name(i), i)
		hostedShot(t, "repository-tabs-"+name(i), tt)
	}

	// The wheel looks at the others, and choosing one from the list goes there.
	pill := s.tabHandle(s.tabs[at(12)]).Bounds()
	tt.Scroll(ui.Point{X: pill.X + 5, Y: pill.Y + 5}, 0, 1500)
	frames()
	if now := s.tabHandle(s.tabs[at(12)]).Bounds(); now.X > pill.X-500 {
		t.Errorf("the wheel moved the tab from %v to %v", pill.X, now.X)
	}
	if err := tt.Click("All tabs"); err != nil {
		t.Fatal(err)
	}
	frames()
	hostedShot(t, "repository-tabs-list", tt)
	if err := chooseMenuPath(tt, name(28)); err != nil {
		t.Fatal(err)
	}
	if s.activeTab().title() != name(28) {
		t.Fatalf("the list went to %q", s.activeTab().title())
	}
	inSight("chosen from the list", 28)

	// The smallest window still has room for them.
	tt.Resize(720, 480)
	frames()
	hostedShot(t, "repository-tabs-small", tt)
	if pill := s.tabHandle(s.activeTab()).Bounds(); pill.X < 0 || pill.X+pill.W > 720 {
		t.Errorf("in a small window the open tab is at %+v", pill)
	}
}

func TestRepositoryLimitStaysInItsRange(t *testing.T) {
	for chosen, want := range map[int]int{0: 50, 1: 5, 5: 5, 65: 65, 100: 100, 5000: 100} {
		if got := normalizeRepositoryLimit(chosen); got != want {
			t.Errorf("a choice of %d allows %d, want %d", chosen, got, want)
		}
	}
	s := &shell{settings: appSettings{RepositoryLimit: 20}}
	if got := s.repositoryLimit(); got != 20 {
		t.Errorf("the shell allows %d, want the chosen 20", got)
	}
}
