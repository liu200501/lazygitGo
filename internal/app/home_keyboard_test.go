package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// The Home page answers the arrows as the other pages do: down the left
// column, Right into the recent repositories and on to a repository's
// actions, Up and Down on those choose another repository, Up from the first
// leaves the list, Left goes back to the left column, and Up from the top
// reaches the window's tab strip.
func TestHomePageArrowKeys(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	a := s.activeApp()
	a.recentRepositories = []recentRepository{{Path: "/work/lazygitGo", Name: "lazygitGo"}, {Path: "/work/lazygit", Name: "lazygit"}}
	tt.Resize(1400, 800)
	frames := func() {
		for i := 0; i < 8; i++ {
			redraw()
			tt.Frame()
		}
	}
	frames()
	focused := func() string {
		name := ""
		for _, info := range tt.AccessAll() {
			if info.Focused && info.Name != "" && info.Role != ui.RoleGroup {
				name = info.Name
			}
		}
		return name
	}
	press := func(key ui.Key, want string) {
		t.Helper()
		from := focused()
		tt.Key(0, key)
		frames()
		if got := focused(); got != want {
			t.Fatalf("%v from %q went to %q, want %q", key, from, got, want)
		}
	}
	// Every region of the page is reachable with the arrows.
	if missed := unreachableRegions(a, a.regionFocused); len(missed) > 0 {
		t.Errorf("from %s the arrows never reach: %s", a.regionFocused, strings.Join(missed, "; "))
	}
	// The path field has the focus first.
	if got := focused(); got != "Folder path" {
		t.Fatalf("the Home page opened with the focus on %q, want the path field", got)
	}
	tt.Key(0, ui.KeyTab)
	frames()
	if got := focused(); got != "Browse folder" {
		t.Fatalf("Tab from the path field went to %q, want Browse folder", got)
	}
	press(ui.KeyUp, "Folder path")
	tt.Key(0, ui.KeyTab)
	frames()
	press(ui.KeyRight, "Open /work/lazygitGo")
	press(ui.KeyDown, "Open /work/lazygit")
	// The row is one button to assistive technology, so its actions are
	// told by the button the keyboard put the focus on.
	tt.Key(0, ui.KeyRight)
	frames()
	if !a.focusButtonHad || a.focusButtonRect.W > 40 || a.focusButtonRect.X < a.homeListRect.X+a.homeListRect.W/2 {
		t.Fatalf("Right from the chosen repository did not go on to its actions (focus at %v)", a.focusButtonRect)
	}
	// Up on a repository's actions chooses the repository above.
	press(ui.KeyUp, "Open /work/lazygitGo")
	// Up from the first repository leaves the list for its header.
	tt.Key(0, ui.KeyUp)
	frames()
	if got := focused(); got == "Open /work/lazygitGo" || got == "" {
		t.Fatalf("Up from the first repository stayed on %q", got)
	}
	// Left goes back to the left column.
	press(ui.KeyDown, "Open /work/lazygitGo")
	tt.Key(0, ui.KeyLeft)
	frames()
	if r, ok := a.regionRects()[a.regionFocused]; !ok || r.X > a.homeListRect.X {
		t.Fatalf("Left from the list went to %q", focused())
	}
	// Right comes back to the list, and Up from its first repository climbs
	// past the sort header, the filter and the header's buttons to the tab
	// strip.
	tt.Key(0, ui.KeyRight)
	frames()
	if !strings.HasPrefix(focused(), "Open /work/") {
		t.Fatalf("Right from the left column went to %q, not the list", focused())
	}
	var path []string
	for i := 0; i < 10 && focused() != "Home"; i++ {
		path = append(path, focused())
		tt.Key(0, ui.KeyUp)
		frames()
	}
	if focused() != "Home" {
		t.Fatalf("Up never reached the window's tab strip: %s", strings.Join(path, " → "))
	}
}
