package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A whole commit without the mouse: stage from the list, open the commit form,
// type the message and commit.
func TestKeyboardOnlyStageAndCommit(t *testing.T) {
	h, calls := changesTestApp(t, []repository.File{
		{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "b.txt", Status: "M ", Tracked: true, Staged: true},
	})
	h.press(t, ui.KeySpace)
	h.waitFor(t, "stage", func() bool { return calls.hasPrefix("stage:") || calls.hasPrefix("unstage:") })
	h.press(t, ui.KeyC)
	if !h.app.showCommitForm {
		t.Fatalf("c did not open the commit form: %v", h.texts())
	}
	h.tester.Type("Keyboard commit")
	h.refresh()
	h.tester.Key(ui.Ctrl, ui.KeyEnter)
	h.refresh()
	h.settle(t)
	h.waitFor(t, "commit", func() bool { return calls.has("commit:Keyboard commit") })
}

// The number keys reach every visible section.
func TestKeyboardOnlyDigitsReachEverySection(t *testing.T) {
	h := menuTestApp(t)
	seen := map[int]bool{}
	reachable := min(len(sectionKeys), len(h.app.visibleSections()))
	for i := 0; i < reachable; i++ {
		h.press(t, sectionKeys[i])
		seen[h.app.workspaceTab] = true
	}
	if len(seen) != reachable {
		t.Fatalf("digits reached %d of %d sections", len(seen), reachable)
	}
	t.Logf("%d sections show; the digits reach %d", len(h.app.visibleSections()), reachable)
}

// The command palette runs a catalog command from the keyboard alone.
func TestKeyboardOnlyPaletteRunsACommand(t *testing.T) {
	h, calls := changesTestApp(t, []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}})
	h.refresh()
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	h.refresh()
	h.tester.Type("stage")
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	h.settle(t)
	if len(calls.all()) == 0 {
		t.Fatalf("the palette ran nothing: %v", h.texts())
	}
}

// The shortcut reference must remain discoverable even while ordinary
// application shortcuts are disabled, so there is a keyboard route back to
// the preference that turns them on again.
func TestKeyboardOnlyQuestionMarkIgnoresDisableShortcuts(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.DisableShortcuts = true
	h.refresh()
	before := h.app.workspaceTab
	h.tester.Key(0, ui.Key3)
	h.refresh()
	if h.app.workspaceTab != before {
		t.Fatal("a disabled ordinary shortcut still changed the workspace page")
	}
	h.tester.Key(ui.Shift, ui.KeySlash)
	h.refresh()
	if !h.app.keybindingsOpen {
		t.Fatal("? did not open the keyboard shortcut reference while shortcuts were disabled")
	}
}

// A remapped key runs its action and the old key no longer does.
func TestKeyboardOnlyRemappedKeyRunsAndOldKeyDoesNot(t *testing.T) {
	h, calls := changesTestApp(t, []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}})
	h.app.settings.KeyBindings = map[string][]string{"git/Changes/Stage or unstage all changes": {"x"}}
	h.refresh()
	h.press(t, ui.KeyA)
	if calls.has("stage-all") {
		t.Fatal("the old key still stages everything")
	}
	h.press(t, ui.KeyX)
	h.waitFor(t, "stage all", func() bool { return calls.has("stage-all") })
}

// Sections beyond the ten digits are reached with the next / previous keys.
func TestKeyboardOnlyNextSectionReachesTheLastSection(t *testing.T) {
	h := menuTestApp(t)
	visible := h.app.visibleSections()
	h.press(t, sectionKeys[0])
	for range visible {
		h.refresh()
		h.tester.Key(ui.Alt, ui.KeyPageDown)
		h.refresh()
		h.settle(t)
		if h.app.workspaceTab == visible[len(visible)-1] {
			return
		}
	}
	t.Fatal("Alt+PageDown never reached the last section")
}

// Every control of the Home page can be reached by Tab alone.
func TestKeyboardOnlyHomePageTabReachesEveryAction(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	a.recentRepositories = []recentRepository{{Path: "/w/project", LastOpened: timeNow()}}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	want := []string{"Browse folder", "Clone repository", "SSH or Docker", "Keyboard shortcuts"}
	reached := map[string]bool{}
	note := func() {
		for _, label := range want {
			if tt.Focused(label) {
				reached[label] = true
			}
		}
	}
	frames := func() {
		redraw()
		tt.Frame()
		redraw()
		tt.Frame()
		redraw()
		tt.Frame()
	}
	// Tab goes from stop to stop, and Right walks along the row it landed on.
	for i := 0; i < 40; i++ {
		note()
		tt.Key(0, ui.KeyTab)
		frames()
	}
	for i := 0; i < 40; i++ {
		note()
		tt.Key(0, ui.KeyTab)
		frames()
		for j := 0; j < 3; j++ {
			note()
			tt.Key(0, ui.KeyRight)
			frames()
		}
		tt.Key(0, ui.KeyTab)
		frames()
	}
	for _, label := range want {
		if !reached[label] {
			t.Errorf("Tab never focuses %q", label)
		}
	}
}

// A context-menu item shows and answers to the key the user gave its action.
func TestKeyboardOnlyMenuItemFollowsRemappedKey(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	a.settings.KeyBindings = map[string][]string{
		"git/Changes/Discard the chosen file's changes": {"x"},
		"git/Changes/Blame the chosen file":             {},
	}
	if mods, key := a.menuKey("Changes", 0, ui.KeyD); mods != 0 || key != ui.KeyX {
		t.Fatalf("Discard follows d to %v %v, want x", mods, key)
	}
	if _, key := a.menuKey("Changes", 0, ui.KeyB); key != ui.KeyUnknown {
		t.Fatalf("a cleared action still has key %v", key)
	}
	if mods, key := a.menuKey("Changes", 0, ui.KeyQ); mods != 0 || key != ui.KeyQ {
		t.Fatal("a menu item with no customizable action must keep its key")
	}
}

// The collapse buttons have keys: Alt+B for the list pane, Alt+N for the sidebar.
func TestKeyboardOnlyCollapseKeys(t *testing.T) {
	h := menuTestApp(t)
	h.refresh()
	for _, tc := range []struct {
		key  ui.Key
		flag func() bool
	}{
		{ui.KeyB, func() bool { return h.app.filePaneCollapsed }},
		{ui.KeyN, func() bool { return h.app.navPaneCollapsed }},
	} {
		h.tester.Key(ui.Alt, tc.key)
		h.refresh()
		if !tc.flag() {
			t.Fatalf("Alt+%v did not collapse", tc.key)
		}
		h.tester.Key(ui.Alt, tc.key)
		h.refresh()
		if tc.flag() {
			t.Fatalf("Alt+%v did not expand again", tc.key)
		}
	}
}

// Digits name the section they switch to, and a click that activates a row is
// not recorded as an Enter key press.
func TestKeyboardOnlyShortcutRecordsAreSpecific(t *testing.T) {
	h := menuTestApp(t)
	h.app.attachRepositoryCommandLog(repository.NewCommandLog())
	h.press(t, ui.Key2)
	h.app.lastInputPointer = true
	h.app.invokeShortcut(shortcut("list/x/activate", "Enter", "Open the chosen item in Changes"), nil)
	var labels []string
	for _, entry := range h.app.commandLogEntries() {
		if entry.Shortcut != nil {
			labels = append(labels, entry.Shortcut.Chord+" "+entry.Shortcut.Label)
		}
	}
	if len(labels) != 1 || labels[0] != "2 Switch to "+workspaceSections[h.app.workspaceTab] {
		t.Fatalf("records = %q", labels)
	}
}

// Right takes the focus from the sidebar into the page; Left brings it back.
func TestKeyboardOnlySidebarRightEntersPageAndLeftReturns(t *testing.T) {
	for _, tab := range []int{sectionOverview, sectionChanges} {
		h := menuTestApp(t)
		h.app.fileTreeMode = false
		h.app.setWorkspaceTab(tab)
		h.refresh()
		h.app.keyboardFocus = "sidebar"
		h.refresh()
		h.refresh()
		if !h.tester.Focused("Workspace") {
			t.Fatalf("tab %d: the sidebar did not take the focus: %v", tab, h.texts())
		}
		h.tester.Key(0, ui.KeyRight)
		h.refresh()
		h.refresh()
		if h.tester.Focused("Workspace") {
			t.Fatalf("tab %d: Right left the focus in the sidebar", tab)
		}
		h.tester.Key(0, ui.KeyLeft)
		h.refresh()
		h.refresh()
		if !h.tester.Focused("Workspace") {
			t.Fatalf("tab %d: Left did not return to the sidebar", tab)
		}
	}
}

// A conflict's Result editor shows by default when a merge is open, but it
// owns the letters only while it has the focus; the digits must still switch
// sections otherwise.
func TestKeyboardOnlyDigitsWorkWhileConflictResultShows(t *testing.T) {
	h := menuTestApp(t)
	h.app.conflictState = &conflictState{}
	h.app.conflictStageTab = 3
	h.refresh()
	before := h.app.workspaceTab
	h.press(t, sectionKeys[0])
	if h.app.workspaceTab == before {
		t.Fatal("the digit did nothing while the conflict Result editor was showing")
	}
}

// Right enters the Changes page even when it has no file to list, and Left
// comes back out of it.
func TestKeyboardOnlyRightEntersAnEmptyChangesPage(t *testing.T) {
	for name, files := range map[string][]repository.File{
		"no files":  nil,
		"conflict":  {{Path: "c.txt", Status: "UU", HasMergeConflicts: true, Tracked: true}},
		"one files": {{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}},
	} {
		h, _ := changesTestApp(t, files)
		h.app.fileTreeMode = false
		h.refresh()
		h.app.keyboardFocus = "sidebar"
		h.refresh()
		h.refresh()
		h.tester.Key(0, ui.KeyRight)
		h.refresh()
		h.refresh()
		if h.tester.Focused("Workspace") {
			t.Errorf("%s: Right stayed in the sidebar", name)
		}
		h.tester.Key(0, ui.KeyLeft)
		h.refresh()
		h.refresh()
		if !h.tester.Focused("Workspace") {
			t.Errorf("%s: Left did not return to the sidebar", name)
		}
	}
}

// The shortcut list can be searched by pressing the keys, not only by words.
func TestKeyboardOnlyFindShortcutByPressingIt(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	a.openKeybindings()
	redraw()
	tt.Frame()
	if err := tt.Click("Find a shortcut by pressing it"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyEnter)
	redraw()
	tt.Frame()
	if !tt.HasText("Commit the staged changes") {
		t.Fatalf("Ctrl+Enter did not find its action: %v", tt.Texts())
	}
	if tt.HasText("Check out the chosen branch") {
		t.Fatal("the search kept an action that does not use the pressed keys")
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if !a.keybindingsOpen || a.keyEdit.searchByKey {
		t.Fatal("Escape should stop the key search and leave the list open")
	}
}

// Right and Left walk a page's panes: sidebar -> list -> diff and back.
func TestKeyboardOnlyArrowsWalkListToDiffAndBack(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}})
	h.app.fileTreeMode = false
	h.refresh()
	frames := func() { h.refresh(); h.refresh(); h.refresh() }
	h.app.keyboardFocus = "sidebar"
	frames()
	for _, step := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyRight, "Changes"}, {ui.KeyRight, "Diff"}, {ui.KeyLeft, "Changes"}, {ui.KeyLeft, "Workspace"}} {
		h.tester.Key(0, step.key)
		frames()
		h.settle(t)
		frames()
		if !h.tester.Focused(step.want) {
			t.Fatalf("after %v the focus is not in %q (pending %q)", step.key, step.want, h.app.keyboardFocus)
		}
	}
}

func TestKeyboardParentFollowsWhereTheFocusCameFrom(t *testing.T) {
	a := &app{}
	if got := a.keyboardParent("branch-commits"); got != "branches" {
		t.Fatalf("default parent = %q", got)
	}
	for id, child := range paneChild {
		if id == "remote-branches" || id == "staged" || id == "conflicts" {
			continue
		}
		if parent := paneParent[child]; parent != id && child != "branch-commits" {
			t.Errorf("%s leads to %s, which goes back to %q", id, child, parent)
		}
	}
}

// Right from the sidebar lands on an Overview card; the arrows move between
// cards by position and Left from the leftmost one returns to the sidebar.
func TestKeyboardOnlyOverviewCardsTakeTheArrows(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionOverview)
	h.refresh()
	frames := func() { h.refresh(); h.refresh(); h.refresh() }
	card := func() string {
		for _, title := range []string{"Contributors", "Commit activity", "Languages", "Branch health", "Commit history", "Working tree", "Collaboration", "Recent activity"} {
			if h.tester.Focused(title) {
				return title
			}
		}
		return ""
	}
	h.app.keyboardFocus = "sidebar"
	frames()
	h.tester.Key(0, ui.KeyRight)
	frames()
	first := card()
	if first == "" {
		t.Fatalf("Right did not land on an Overview card (pending %q)", h.app.keyboardFocus)
	}
	// Down goes into a card that has buttons of its own first, then on to
	// the card below.
	second := ""
	for i := 0; i < 4 && (second == "" || second == first); i++ {
		h.tester.Key(0, ui.KeyDown)
		frames()
		second = card()
	}
	if second == "" || second == first {
		t.Fatalf("Down did not move to another card: %q -> %q", first, second)
	}
	for i := 0; i < 8 && !h.tester.Focused("Workspace"); i++ {
		h.tester.Key(0, ui.KeyLeft)
		frames()
	}
	if !h.tester.Focused("Workspace") {
		t.Fatal("Left never returned to the sidebar")
	}
}

// A click on nothing the keyboard knows leaves no pane focused; Right still
// enters the page and Left comes back.
func TestKeyboardOnlyRightWorksAfterClickingBlankSpace(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}})
	h.refresh()
	if err := h.tester.Click("Repository header"); err != nil {
		t.Skip("no blank target:", err)
	}
	for i := 0; i < 3; i++ {
		h.refresh()
	}
	h.tester.Key(0, ui.KeyRight)
	for i := 0; i < 3; i++ {
		h.refresh()
	}
	if !h.tester.Focused("Changes") {
		t.Fatalf("Right did not enter the page (pending %q)", h.app.keyboardFocus)
	}
}

// Up from the top of the diff climbs the rows of buttons above it, Right walks
// along one, and Down comes back to the diff. The arrows work with the
// shortcuts switch off too.
func TestKeyboardOnlyUpClimbsButtonRowsAndDownReturns(t *testing.T) {
	for _, off := range []bool{false, true} {
		h, _ := changesTestApp(t, []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}})
		h.app.settings.DisableShortcuts = off
		h.app.fileTreeMode = false
		h.refresh()
		frames := func() { h.refresh(); h.refresh(); h.refresh() }
		h.app.keyboardFocus = "sidebar"
		frames()
		for _, key := range []ui.Key{ui.KeyRight, ui.KeyRight} {
			h.tester.Key(0, key)
			frames()
			h.settle(t)
		}
		if !h.tester.Focused("Diff") {
			t.Fatalf("off=%v: Right Right did not reach the diff", off)
		}
		h.tester.Key(0, ui.KeyUp)
		frames()
		if h.tester.Focused("Diff") {
			t.Fatalf("off=%v: Up did not leave the diff for the buttons above", off)
		}
		for i := 0; i < 6 && !h.tester.Focused("Toggle diff layout"); i++ {
			h.tester.Key(0, ui.KeyRight)
			frames()
		}
		for i := 0; i < 6 && !h.tester.Focused("Diff"); i++ {
			h.tester.Key(0, ui.KeyDown)
			frames()
		}
		if !h.tester.Focused("Diff") {
			t.Fatalf("off=%v: Down did not return to the diff", off)
		}
	}
}

// The commit page is a stack of rows: Tab leaves the commit list for the first
// icon button, Shift+Tab goes from the file list to the buttons above it, Right
// walks them and on to the diff tabs, and Up climbs the rows one by one.
func TestKeyboardCommitPageRowsOfButtons(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.selectedCommit = 0
	h.refresh()
	h.waitFor(t, "history details", func() bool { return len(h.app.commitFiles) > 0 })
	frames := func() { h.refresh(); h.refresh(); h.refresh() }
	press := func(mods ui.Modifiers, key ui.Key) { h.tester.Key(mods, key); frames() }
	h.app.keyboardFocus = "commits"
	frames()
	// Every row of buttons is a stop: the panel's maximize button first, then
	// the row of commit actions.
	for i := 0; i < 3 && !h.tester.Focused("Cherry-pick this commit"); i++ {
		press(0, ui.KeyTab)
	}
	if !h.tester.Focused("Cherry-pick this commit") {
		t.Fatal("Tab did not go from the commit list on to the rows of buttons of the panel")
	}
	h.app.keyboardFocus = "commit-files"
	frames()
	press(ui.Shift, ui.KeyTab)
	inFilesHeader := false
	for _, label := range []string{"Find a file", "Show files as a flat list", "Show files as tree", "Collapse changed files"} {
		inFilesHeader = inFilesHeader || h.tester.Focused(label)
	}
	if !inFilesHeader || h.tester.Focused("Commit files") {
		t.Fatal("Shift+Tab did not go from the file list to the buttons above it")
	}
	for i := 0; i < 4 && !h.tester.Focused("Find a file"); i++ {
		press(0, ui.KeyLeft)
	}
	if !h.tester.Focused("Find a file") {
		t.Fatal("Left did not walk back along the files header")
	}
	reached, left := false, ""
	for i := 0; i < 4 && !reached; i++ {
		if info, ok := focusedButton(h); ok {
			left = info.Name
		}
		press(0, ui.KeyRight)
		reached = h.tester.Focused("Diff tab one.txt")
	}
	if !reached {
		t.Fatal("Right did not carry the focus from the files header on to the diff tabs")
	}
	h.app.keyboardFocus = "commit-files"
	frames()
	// The header's row remembers the button Right left it from.
	press(0, ui.KeyUp)
	if !h.tester.Focused(left) {
		t.Fatalf("Up from the first file did not go back to %q, the button last left in the header above", left)
	}
	// The author's row, with its Add co-author button, lies between the files
	// header and the hash row; Up climbs through it.
	for i := 0; i < 2 && !h.tester.Focused("Copy commit hash"); i++ {
		press(0, ui.KeyUp)
	}
	if !h.tester.Focused("Copy commit hash") {
		t.Fatal("Up did not climb to the hash row")
	}
}

// On every page the buttons of the header are reachable: Shift+Tab from the
// file list lands on the Changes header's icons, Left and Right walk them, and
// Tab goes on to the next panel.
func TestKeyboardChangesHeaderButtonsAreReachable(t *testing.T) {
	for _, off := range []bool{false, true} {
		h, _ := changesTestApp(t, []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}})
		h.app.settings.DisableShortcuts = off
		h.app.fileTreeMode = false
		h.refresh()
		// A row of disabled buttons is passed over a frame at a time.
		frames := func() {
			for i := 0; i < 6; i++ {
				h.refresh()
			}
		}
		h.app.keyboardFocus = "changes"
		frames()
		if !h.tester.Focused("Changes") {
			t.Fatalf("off=%v: the file list did not take the focus", off)
		}
		header := func() bool {
			for _, label := range []string{"Refresh changes", "Show files as a flat list", "Show files as tree", "Safety journal", "Review mode", "Apply patch", "Stash changes", "More actions ⋯", "More actions", "Collapse file list"} {
				if h.tester.Focused(label) {
					return true
				}
			}
			return false
		}
		if !off {
			// Each Shift+Tab goes up one row of buttons (the section headers
			// first) until the page header's icons.
			for i := 0; i < 8 && !header(); i++ {
				h.tester.Key(ui.Shift, ui.KeyTab)
				frames()
			}
			if !header() {
				t.Fatalf("Shift+Tab never reached the page header's buttons")
			}
		} else {
			// With the shortcuts off Up still climbs to them.
			for i := 0; i < 8 && !header(); i++ {
				h.tester.Key(0, ui.KeyUp)
				frames()
			}
			if !header() {
				t.Fatal("Up did not climb to the header buttons with shortcuts off")
			}
		}
		// The focus lands on the last button of the header; Left walks back
		// along it and Right past its end goes on to the panel beside it.
		// Up lands on the button nearest the column it left, which may be the
		// row's first, so with the shortcuts off walk right first.
		if off {
			h.tester.Key(0, ui.KeyRight)
			frames()
		}
		h.tester.Key(0, ui.KeyLeft)
		frames()
		if !header() {
			t.Fatalf("off=%v: Left did not walk back along the header buttons", off)
		}
		for i := 0; i < 8; i++ {
			h.tester.Key(0, ui.KeyRight)
			frames()
		}
		if header() {
			t.Fatalf("off=%v: Right never left the header for the panel beside it", off)
		}
	}
}

func keyboardRowContainingLabel(t *testing.T, h *harness, label string) string {
	t.Helper()
	bounds, ok := h.tester.Find(label)
	if !ok {
		t.Fatalf("no button shows %q", label)
	}
	h.app.layoutKeys()
	for i, row := range h.app.buttonRows {
		if contains(row.rect, bounds) {
			return rowKey(i)
		}
	}
	t.Fatalf("no keyboard row contains %q at %+v", label, bounds)
	return ""
}

// Up climbs from a file row of the tree, through the section headers and the
// commit box, to the page's top row of icons, and past it never drops the
// focus: the toolbar's frame around rows of buttons has nothing to focus
// itself, so Up goes to a row of buttons or stays.
func TestKeyboardUpFromTheChangesTreeNeverDropsTheFocus(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "docs/guide.md", Status: " M", Tracked: true, Unstaged: true},
		{Path: "internal/app/a.go", Status: " M", Tracked: true, Unstaged: true},
		{Path: "README.md", Status: " M", Tracked: true, Unstaged: true},
	})
	h.app.fileTreeMode = true
	frames := func() {
		for i := 0; i < 6; i++ {
			h.refresh()
		}
	}
	frames()
	r, found := h.tester.Find("docs")
	if !found {
		t.Fatal("the tree has no docs folder")
	}
	h.tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	frames()
	toolbarRow := keyboardRowContainingLabel(t, h, "Refresh changes")
	for i := 0; i < 8 && h.app.focusedRegion() != toolbarRow; i++ {
		h.press(t, ui.KeyUp)
	}
	if h.app.focusedRegion() != toolbarRow {
		t.Fatal("Up did not climb to the page's top row of icons")
	}
	for i := 0; i < 3; i++ {
		h.press(t, ui.KeyUp)
		if _, ok := focusedButton(h); !ok {
			t.Fatalf("Up %d past the top row dropped the focus", i+1)
		}
	}
}

// A button the arrows move the focus to shows the focus ring, even after a
// click turned MyGo's own focus-visible state off; one a click focuses does not.
func TestKeyboardMovedFocusRingsTheButtonAfterAClick(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{{Path: "docs/guide.md", Status: " M", Tracked: true, Unstaged: true}})
	h.app.fileTreeMode = true
	frames := func() {
		for i := 0; i < 6; i++ {
			h.refresh()
		}
	}
	frames()
	r, found := h.tester.Find("docs")
	if !found {
		t.Fatal("the tree has no docs folder")
	}
	h.tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	frames()
	toolbarRow := keyboardRowContainingLabel(t, h, "Refresh changes")
	for i := 0; i < 8 && h.app.focusedRegion() != toolbarRow; i++ {
		h.press(t, ui.KeyUp)
	}
	focused, found := focusedButton(h)
	if !found || h.app.focusedRegion() != toolbarRow {
		t.Fatal("Up did not reach the Changes toolbar")
	}
	button := focused.Bounds
	// The ring lies just inside the button's edge, where a tab strip or a
	// scroll area around the button cannot cut it off.
	band := func() []uint32 {
		img := h.tester.Image()
		var out []uint32
		for x := int(button.X) + 4; x <= int(button.X+button.W)-4; x++ {
			for _, y := range []int{int(button.Y) + 1, int(button.Y + button.H - 2)} {
				r, g, b, _ := img.At(x, y).RGBA()
				out = append(out, r>>8<<16|g>>8<<8|b>>8)
			}
		}
		return out
	}
	ringed := band()
	// The same button without the focus: only the ring differs.
	h.press(t, ui.KeyDown)
	if h.app.focusedRegion() == toolbarRow {
		t.Fatal("the focus did not leave the Changes toolbar")
	}
	plain := band()
	differ := 0
	for i := range ringed {
		if ringed[i] != plain[i] {
			differ++
		}
	}
	if differ < len(ringed)/4 {
		t.Fatalf("the keyboard-focused button looks the same as the clicked one around its edge (%d of %d pixels differ)", differ, len(ringed))
	}
}
