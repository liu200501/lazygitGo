package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func homeKeyboardHarness(t *testing.T) (*ui.Tester, *app) {
	t.Helper()
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	a.recentRepositories = []recentRepository{
		{Path: "/w/one", LastOpened: timeNow()},
		{Path: "/w/two", LastOpened: timeNow() - 10},
		{Path: "/w/three", LastOpened: timeNow() - 20},
		{Path: "/w/four", LastOpened: timeNow() - 30},
	}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	for i := 0; i < 8; i++ {
		redraw()
		tt.Frame()
	}
	return tt, a
}

// The Home page is two blocks, the launcher on the left and the recent
// repositories on the right, and the arrows carry the focus between and within
// them.
func TestKeyboardHomeArrowsBetweenLauncherAndRecent(t *testing.T) {
	tt, _ := homeKeyboardHarness(t)
	press := func(mods ui.Modifiers, key ui.Key) {
		tt.Key(mods, key)
		for i := 0; i < 8; i++ {
			redraw()
			tt.Frame()
		}
	}
	toBrowse := func() {
		for i := 0; i < 12 && !tt.Focused("Browse folder"); i++ {
			press(0, ui.KeyTab)
		}
		if !tt.Focused("Browse folder") {
			t.Fatal("Tab never reaches Browse folder")
		}
	}
	toBrowse()
	press(0, ui.KeyDown)
	if !tt.Focused("Clone repository") {
		t.Fatal("Down from Browse folder did not reach Clone repository")
	}
	press(0, ui.KeyUp)
	press(0, ui.KeyRight)
	if !tt.Focused("Open /w/one") {
		t.Fatal("Right from the launcher did not reach the chosen recent repository")
	}
	press(0, ui.KeyDown)
	if !tt.Focused("Open /w/two") {
		t.Fatal("Down did not move to the next repository")
	}
	press(0, ui.KeyRight)
	if !tt.Focused("Open worktree /w/two") {
		t.Fatal("Right from a repository did not reach its first action")
	}
	press(0, ui.KeyRight)
	if !tt.Focused("Open /w/two in editor") {
		t.Fatal("Right did not walk the repository's actions")
	}
	press(0, ui.KeyLeft)
	press(0, ui.KeyLeft)
	if !tt.Focused("Open /w/two") {
		t.Fatal("Left did not come back to the repository")
	}
	press(0, ui.KeyLeft)
	if tt.Focused("Open /w/two") || tt.Focused("Open worktree /w/two") {
		t.Fatal("Left from a repository did not go back to the launcher")
	}
	// Up from the first repository leaves the list for the filter and sort row.
	toBrowse()
	press(0, ui.KeyRight)
	press(0, ui.KeyUp)
	if !tt.Focused("Open /w/one") {
		t.Fatal("Up did not return to the first repository")
	}
	press(0, ui.KeyUp)
	if tt.Focused("Open /w/one") {
		t.Fatal("Up from the first repository did not leave the list")
	}
}

// Tab visits the recent list as one stop, not one per repository.
func TestKeyboardHomeTabTreatsRecentListAsOneStop(t *testing.T) {
	tt, _ := homeKeyboardHarness(t)
	rows := 0
	for i := 0; i < 40; i++ {
		tt.Key(0, ui.KeyTab)
		for j := 0; j < 4; j++ {
			redraw()
			tt.Frame()
		}
		for _, p := range []string{"/w/one", "/w/two", "/w/three", "/w/four"} {
			if tt.Focused("Open " + p) {
				rows++
			}
		}
	}
	// 40 Tabs go round the page more than once: the list is visited a few
	// times, not once per repository each round.
	if rows == 0 || rows > 6 {
		t.Fatalf("the recent list took %d Tab stops in 40 presses", rows)
	}
}

// Enter on a repository's More actions button opens its menu; it does not open
// the repository.
func TestKeyboardHomeEnterOnMoreActionsOpensMenuNotRepository(t *testing.T) {
	tt, a := homeKeyboardHarness(t)
	press := func(key ui.Key) {
		tt.Key(0, key)
		for i := 0; i < 8; i++ {
			redraw()
			tt.Frame()
		}
	}
	for i := 0; i < 12 && !tt.Focused("Browse folder"); i++ {
		press(ui.KeyTab)
	}
	press(ui.KeyRight) // the chosen repository
	press(ui.KeyRight) // its first action
	press(ui.KeyRight) // editor
	press(ui.KeyRight) // More actions
	if !tt.Focused("More actions /w/one") {
		t.Fatal("Right did not reach More actions")
	}
	press(ui.KeyEnter)
	if a.state == stateLoading || a.path == "/w/one" {
		t.Fatal("Enter on More actions opened the repository")
	}
	// The menu is drawn in the window.
	if _, open := tt.AccessByRole(ui.RoleMenuItem, "Open in editor"); !open {
		t.Fatal("Enter on More actions did not open its menu")
	}
}

// After a click on plain space, Tab goes on from the place that was clicked
// instead of from the start of the page.
func TestKeyboardTabStartsWhereTheUserClicked(t *testing.T) {
	tt, _ := homeKeyboardHarness(t)
	frames := func() {
		for i := 0; i < 8; i++ {
			redraw()
			tt.Frame()
		}
	}
	title, ok := tt.Find("Open a workspace")
	if !ok {
		t.Skip("the heading is not on screen")
	}
	tt.ClickAt(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
	frames()
	tt.Key(0, ui.KeyTab)
	frames()
	// The heading sits above the launcher's first control, so Tab lands on that
	// one, not on the first control of the page.
	if !tt.Focused("Browse folder") {
		t.Fatal("Tab started from the first control of the page, not from the click")
	}
}
