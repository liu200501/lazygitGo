package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// Up keeps climbing past the page's own top row: to the repository toolbar's
// buttons at the window's end, then to the open tab's pill. Left and Right walk
// the pills, and Down comes back to the button Up left.
func TestKeyboardUpClimbsToTheToolbarAndTheTabStrip(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	tab := readyShellTab(s, "/work/project")
	s.activate(s.indexOf(tab))
	a := tab.app
	a.snapshot.Files = []repository.File{
		{Path: "docs/guide.md", Status: " M", Tracked: true, Unstaged: true},
		{Path: "README.md", Status: " M", Tracked: true, Unstaged: true},
	}
	a.workspaceTab = sectionChanges
	a.fileTreeMode = true
	frames := func() {
		for i := 0; i < 6; i++ {
			redraw()
			redraw()
			tt.Frame()
		}
	}
	frames()
	focused := func() ui.AccessInfo {
		var found ui.AccessInfo
		for _, info := range tt.AccessAll() {
			if info.Focused && info.Name != "" && info.Role != ui.RoleGroup {
				found = info
			}
		}
		return found
	}
	r, found := tt.Find("README.md")
	if !found {
		t.Fatal("the Changes list does not show README.md")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	frames()
	var path []string
	toolbar := map[string]bool{"Command Palette": true, "Open in editor": true, "Initialize Git": true, "Theme": true, "Settings": true}
	reachedToolbar := false
	for i := 0; i < 16 && focused().Role != ui.RoleTab; i++ {
		tt.Key(0, ui.KeyUp)
		frames()
		info := focused()
		path = append(path, info.Name)
		reachedToolbar = reachedToolbar || toolbar[info.Name]
	}
	if !reachedToolbar {
		t.Fatalf("Up never reached the repository toolbar: %s", strings.Join(path, " → "))
	}
	pill := focused()
	if pill.Role != ui.RoleTab || pill.Name != tab.title() {
		t.Fatalf("Up did not reach the open tab's pill: %s", strings.Join(path, " → "))
	}
	left := path[len(path)-2]

	tt.Key(0, ui.KeyDown)
	frames()
	if got := focused().Name; got != left {
		t.Fatalf("Down from the tab strip went to %q, want the button Up left, %q", got, left)
	}
	tt.Key(0, ui.KeyUp)
	frames()
	tt.Key(0, ui.KeyLeft)
	frames()
	if info := focused(); info.Role != ui.RoleTab || info.Name == tab.title() {
		t.Fatalf("Left on the tab strip did not move to the other tab's pill: %q", info.Name)
	}
}

// Enter on Maximize panel redraws the layout around the button, so the toolkit
// draws a new one: the focus goes on to it, now Restore panel, and back. A
// button that goes away with what it does leaves the focus on the stop nearest
// to where it was, rather than nowhere, where Tab would start again at the
// window's first control.
func TestKeyboardFocusSurvivesTheButtonEnterRedraws(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	tab := readyShellTab(s, "/work/project")
	s.activate(s.indexOf(tab))
	a := tab.app
	a.snapshot.Files = []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}}
	a.workspaceTab = sectionChanges
	frames := func() {
		for i := 0; i < 8; i++ {
			redraw()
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
	focusLabel := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the page has no %q", label)
		}
		for i, b := range a.buttons {
			if b.rect.X <= r.X+r.W/2 && r.X+r.W/2 <= b.rect.X+b.rect.W && b.rect.Y <= r.Y+r.H/2 && r.Y+r.H/2 <= b.rect.Y+b.rect.H {
				a.focusButton(i, 0)
				break
			}
		}
		frames()
		if focused() != label {
			t.Fatalf("the keyboard could not focus %q", label)
		}
	}
	focusLabel("Maximize panel")
	tt.Key(0, ui.KeyEnter)
	frames()
	if !a.paneMax.on || focused() != "Restore panel" {
		t.Fatalf("after Enter on Maximize panel: maximized=%v, focus on %q, want Restore panel", a.paneMax.on, focused())
	}
	tt.Key(0, ui.KeyEnter)
	frames()
	if a.paneMax.on || focused() != "Maximize panel" {
		t.Fatalf("after Enter on Restore panel: maximized=%v, focus on %q, want Maximize panel", a.paneMax.on, focused())
	}

	// A click does the same: the focus stays in the panel, on the button in
	// its other state, and Tab goes on from there.
	clickLabel := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the page has no %q", label)
		}
		tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		frames()
	}
	clickLabel("Maximize panel")
	if !a.paneMax.on || focused() != "Restore panel" {
		t.Fatalf("after clicking Maximize panel: maximized=%v, focus on %q, want Restore panel", a.paneMax.on, focused())
	}
	if a.keyboardFocusVisible {
		t.Fatal("a click left the keyboard's focus ring on Restore panel")
	}
	tt.Key(0, ui.KeyTab)
	frames()
	if got := focused(); got == "" || got == s.tabs[0].title() {
		t.Fatalf("Tab after clicking Maximize panel went to %q, the window's start", got)
	}
	clickLabel("Restore panel")
	if a.paneMax.on || focused() != "Maximize panel" {
		t.Fatalf("after clicking Restore panel: maximized=%v, focus on %q, want Maximize panel", a.paneMax.on, focused())
	}

	// The layout changing under a focused button by other means drops that
	// button; the focus stays on the page.
	a.toggleMaximizePane()
	frames()
	if focused() == "" {
		t.Fatal("the focus was lost with the button the layout change redrew")
	}
	tt.Key(0, ui.KeyTab)
	frames()
	if got := focused(); got == "" || got == s.tabs[0].title() {
		t.Fatalf("Tab after the layout change went to %q, the window's start", got)
	}
}

// Down from the repository toolbar at the window's end goes into the middle of
// the page, not straight down across an empty details pane to the status bar.
func TestKeyboardDownFromTheToolbarEntersThePage(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	tab := readyShellTab(s, "/work/project")
	s.activate(s.indexOf(tab))
	a := tab.app
	a.snapshot.Files = []repository.File{{Path: "docs/guide.md", Status: " M", Tracked: true, Unstaged: true}}
	a.workspaceTab = sectionChanges
	a.fileTreeMode = true
	frames := func() {
		for i := 0; i < 8; i++ {
			redraw()
			redraw()
			tt.Frame()
		}
	}
	const height = 900
	tt.Resize(1400, height)
	frames()
	// A folder selected with no file shown before it: the details pane says to
	// pick a file and holds nothing to focus. (After a file, the pane keeps
	// showing that file while a folder is chosen.)
	a.detailPin = nil
	for i, row := range a.changeRows {
		if row.isDirectory() {
			a.selectedFile = i
			break
		}
	}
	frames()
	if _, found := tt.Find("Select a changed file"); !found {
		t.Fatal("the details pane does not stand empty")
	}
	focused := func() ui.AccessInfo {
		var found ui.AccessInfo
		for _, info := range tt.AccessAll() {
			if info.Focused && info.Name != "" && info.Role != ui.RoleGroup {
				found = info
			}
		}
		return found
	}
	for _, label := range []string{"Settings", "Theme", "Fetch"} {
		r, ok := tt.Find(label)
		if !ok {
			continue
		}
		for i, b := range a.buttons {
			if b.rect.X <= r.X+r.W/2 && r.X+r.W/2 <= b.rect.X+b.rect.W && b.rect.Y <= r.Y+r.H/2 && r.Y+r.H/2 <= b.rect.Y+b.rect.H {
				a.focusButton(i, 0)
				break
			}
		}
		frames()
		if focused().Name != label {
			t.Fatalf("the keyboard could not focus %q", label)
		}
		tt.Key(0, ui.KeyDown)
		frames()
		region := a.regionFocused
		at, ok := a.regionRects()[region]
		if !ok || focused().Name == label {
			t.Fatalf("Down from %q did not move the focus (region %q)", label, region)
		}
		// The empty details panel beneath, not the status bar at the foot.
		if at.Y > height/2 {
			t.Fatalf("Down from %q went to %s at y=%v, the foot of the page", label, region, at.Y)
		}
	}
}

// Every page climbs the same way: Up from the Overview's top card goes past
// the cards to the repository toolbar, then to the open tab's pill, and Down
// from the pill comes back to the card.
func TestKeyboardUpClimbsFromTheOverviewCards(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	tab := readyShellTab(s, "/work/project")
	s.activate(s.indexOf(tab))
	a := tab.app
	a.session = overviewShowcaseSession()
	a.workspaceTab = sectionOverview
	a.prepareCockpit()
	tt.Resize(1400, 1800)
	frames := func() {
		for i := 0; i < 8; i++ {
			redraw()
			redraw()
			tt.Frame()
		}
	}
	frames()
	top, topY := "", float32(0)
	for id, r := range a.keyboardRects {
		if strings.HasPrefix(id, "overview-") && (top == "" || r.Y < topY) {
			top, topY = id, r.Y
		}
	}
	if top == "" {
		t.Fatalf("the Overview draws no cards: %q", tt.Texts())
	}
	a.keyboardGo("", top)
	s.invalidate()
	frames()
	focused := func() ui.AccessInfo {
		var found ui.AccessInfo
		for _, info := range tt.AccessAll() {
			if info.Focused && info.Name != "" && info.Role != ui.RoleGroup {
				found = info
			}
		}
		return found
	}
	cardFocused := false
	for _, info := range tt.AccessAll() {
		if info.Focused && info.Bounds.Y == topY {
			cardFocused = true
		}
	}
	if !cardFocused {
		t.Fatalf("the keyboard could not focus the card %s (focus on %q)", top, focused().Name)
	}
	// Down goes into the card, onto the filters on its title row, and Up
	// from them leaves the card for what lies above it.
	card := a.keyboardRects[top]
	tt.Key(0, ui.KeyDown)
	frames()
	if r, ok := a.regionRects()[a.regionFocused]; !ok || !strings.HasPrefix(a.regionFocused, "row:") || !contains(card, r) {
		t.Fatalf("Down from the card %s went to %q, not into the card", top, a.regionFocused)
	}
	tt.Key(0, ui.KeyUp)
	frames()
	if r, ok := a.regionRects()[a.regionFocused]; !ok || !strings.HasPrefix(a.regionFocused, "row:") || r.Y+r.H > card.Y {
		t.Fatalf("Up from the card's filters went to %q (%q), not the toolbar above the card", a.regionFocused, focused().Name)
	}
	for i := 0; i < 4 && focused().Role != ui.RoleTab; i++ {
		tt.Key(0, ui.KeyUp)
		frames()
	}
	if focused().Role != ui.RoleTab {
		t.Fatalf("Up did not go on to the tab strip, stopping at %q", focused().Name)
	}
}
