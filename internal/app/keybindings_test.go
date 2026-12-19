package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUnrelatedUpdateKeepsShortcutRows(t *testing.T) {
	a := newApp(fakeOpener{})
	tt := ui.NewTester(func() {
		newUI()
		a.keybindingsBody()
	}, 960, 720)
	t.Cleanup(tt.Close)
	tt.Frame()
	before := tt.Stats()

	redraw()
	tt.Frame()
	if made := tt.Stats().Made - before.Made; made != 0 {
		t.Fatalf("an unrelated update rebuilt %d shortcut elements", made)
	}
	requireClean(t, tt)
}

// The header's keyboard icon opens a reference of every shortcut, grouped by
// where it acts, and its filter narrows the list to matching actions.
func TestKeybindingsModalListsAndFiltersShortcuts(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("Keyboard shortcuts"); err != nil {
		t.Fatalf("the picker offers no shortcut list: %v", err)
	}
	tt.Frame()
	if !a.keybindingsOpen {
		t.Fatal("the shortcut list did not open")
	}
	texts := strings.Join(tt.Texts(), " ")
	for _, want := range []string{
		"Keyboard shortcuts",
		"Everywhere",
		"Commit the staged changes",
		"Check out the chosen branch",
		"Ctrl+Enter",
		"Ctrl+~",
		"Enable keyboard shortcuts",
		"Done",
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("the shortcut list does not show %q: %v", want, tt.Texts())
		}
	}

	if err := tt.Click("Filter shortcuts"); err != nil {
		t.Fatalf("focus the filter: %v", err)
	}
	tt.Type("branch")
	tt.Frame()
	texts = strings.Join(tt.Texts(), " ")
	if !strings.Contains(texts, "Check out the chosen branch") {
		t.Fatalf("the filter dropped the branch shortcuts: %v", tt.Texts())
	}
	if strings.Contains(texts, "Commit the staged changes") {
		t.Fatalf("the filter kept a shortcut that does not match: %v", tt.Texts())
	}

	// Done closes the list and clears the filter for the next visit.
	if err := tt.Click("Done"); err != nil {
		t.Fatalf("close the shortcut list: %v", err)
	}
	tt.Frame()
	if a.keybindingsOpen {
		t.Fatal("Done did not close the shortcut list")
	}
	if a.keybindingFilter != "" {
		t.Fatalf("the filter survived closing: %q", a.keybindingFilter)
	}
}

func TestKeybindingsFooterKeepsDoneButtonBesideTheSwitches(t *testing.T) {
	a := newApp(fakeOpener{})
	tester := ui.NewTester(a.keybindingsFooter, 716, 140)
	t.Cleanup(tester.Close)
	tester.Frame()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "keybindings-footer", tester)
	}

	if _, found := tester.Find("The header icons keep every action reachable."); found {
		t.Fatal("the shortcut footer still shows the redundant hint")
	}
	done, found := tester.AccessByRole(ui.RoleButton, "Done")
	if !found {
		t.Fatal("the shortcut footer Done button is missing")
	}
	if done.Bounds.X+done.Bounds.W > 716 {
		t.Errorf("the shortcut footer Done button escaped the row: %+v", done.Bounds)
	}
}

// Question mark opens the whole list scrolled to the active page's section,
// which F1 opens from the top.
func TestQuestionMarkOpensCurrentPageShortcuts(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionBranches
	h.refresh()
	h.tester.Key(ui.Shift, ui.KeySlash)
	h.refresh()
	h.tester.Frame()

	texts := strings.Join(h.tester.Texts(), " ")
	for _, want := range []string{"Everywhere", "Workspace", "Branches", "Check out the chosen branch", "Commit the staged changes", "Jumped to Branches."} {
		if !strings.Contains(texts, want) {
			t.Errorf("the list does not hold %q: %v", want, h.tester.Texts())
		}
	}
	dialog, ok := h.tester.Find("Keyboard shortcuts")
	row, rowOK := h.tester.Find("Check out the chosen branch")
	other, otherOK := h.tester.Find("Commit the staged changes")
	if !ok || !rowOK || !otherOK {
		t.Fatalf("missing dialog or rows: %v %v %v", ok, rowOK, otherOK)
	}
	inView := func(y float32) bool { return y >= dialog.Y && y < dialog.Y+dialog.H }
	if !inView(row.Y) {
		t.Errorf("the Branches section is not scrolled into view: row at %v, dialog %+v", row.Y, dialog)
	}
	if inView(other.Y) {
		t.Errorf("the Changes section is still in view at %v: the list did not scroll to Branches", other.Y)
	}
}

// Re-enabling shortcuts inside the reference immediately restores ? and F1;
// closing and reopening the dialog must not be part of enabling the keyboard.
func TestQuestionMarkWorksAfterReenablingShortcutsInReference(t *testing.T) {
	h := menuTestApp(t)
	h.tester.Key(0, ui.KeyF1)
	h.tester.Frame()
	for i := 0; i < 2; i++ {
		if err := h.tester.Click("Enable keyboard shortcuts"); err != nil {
			t.Fatalf("toggle the shortcut switch: %v", err)
		}
		h.tester.Frame()
	}
	if h.app.settings.DisableShortcuts {
		t.Fatal("the second toggle did not re-enable shortcuts")
	}

	h.tester.Key(ui.Shift, ui.KeySlash)
	h.tester.Frame()
	if !h.app.keybindingsOpen || !h.app.keybindingsCurrentOnly {
		t.Fatalf("? did not switch the open reference to current-page shortcuts after re-enabling; filter=%q texts=%q", h.app.keybindingFilter, h.tester.Texts())
	}
	h.tester.Key(0, ui.KeyF1)
	h.tester.Frame()
	if !h.app.keybindingsOpen || h.app.keybindingsCurrentOnly {
		t.Fatal("F1 did not restore the complete reference")
	}
}

// The switch in the shortcut list turns the keyboard off: section digits, F5
// and the list's own F1 stop firing, while the header icons still work.
func TestDisablingAllShortcutsStopsTheKeyboard(t *testing.T) {
	h := menuTestApp(t)
	h.tester.Key(0, ui.Key4)
	h.tester.Frame()
	if h.app.workspaceTab != sectionGraph {
		t.Fatalf("Key4 did not switch to the graph: tab=%v", h.app.workspaceTab)
	}

	if err := h.tester.Click("Keyboard shortcuts"); err != nil {
		t.Fatalf("open the shortcut list: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Enable keyboard shortcuts"); err != nil {
		t.Fatalf("click the disable switch: %v", err)
	}
	h.tester.Frame()
	if !h.app.settings.DisableShortcuts {
		t.Fatal("the switch did not reach the settings")
	}
	if err := h.tester.Click("Done"); err != nil {
		t.Fatalf("close the shortcut list: %v", err)
	}
	h.tester.Frame()

	h.tester.Key(0, ui.Key1)
	h.tester.Frame()
	if h.app.workspaceTab != sectionGraph {
		t.Fatalf("a section digit still fired with shortcuts off: tab=%v", h.app.workspaceTab)
	}
	h.tester.Key(0, ui.KeyF1)
	h.tester.Frame()
	if h.app.keybindingsOpen {
		t.Fatal("F1 still opened the shortcut list with shortcuts off")
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.tester.Frame()
	if h.app.settingsUI.open {
		t.Fatal("Ctrl+, still opened the settings with shortcuts off")
	}

	if err := h.tester.Click("Keyboard shortcuts"); err != nil {
		t.Fatalf("the status bar must keep the list reachable: %v", err)
	}
}

// One shortcut, or several ticked together, can be switched off without the
// action leaving its menus; an action whose shortcut is off stops answering to
// its key until it is switched on again.
func TestShortcutsCanBeSwitchedOffOneByOneAndInBulk(t *testing.T) {
	h := menuTestApp(t)
	keys := h.app.keysOf("global/command-log")
	if len(keys) != 1 {
		t.Fatalf("the command log has keys %v", keys)
	}
	h.app.setShortcutsDisabled([]string{"global/command-log", "global/settings", "no/such/action"}, true)
	if got := h.app.settings.DisabledKeys; len(got) != 2 {
		t.Fatalf("disabled = %v, want the two real actions", got)
	}
	if len(h.app.keysOf("global/command-log")) != 0 || !h.app.keyResolution().disabled["global/settings"] {
		t.Fatal("the switched-off shortcuts still have keys")
	}
	ref, _ := keyCommandRefByID("global/command-log")
	if got := h.app.keyResolution().keys(ref); got != tr("Disabled") {
		t.Fatalf("the list shows %q for a switched-off shortcut", got)
	}
	h.tester.Frame()
	h.tester.Key(keys[0].mods, keys[0].key)
	h.tester.Frame()
	if h.app.commandLogOpen {
		t.Fatal("a switched-off shortcut still fired")
	}
	h.app.setShortcutsDisabled([]string{"global/command-log"}, false)
	h.tester.Frame()
	h.tester.Key(keys[0].mods, keys[0].key)
	h.tester.Frame()
	if !h.app.commandLogOpen {
		t.Fatal("the shortcut did not come back after it was switched on")
	}
}

// The shortcut list ticks rows for a bulk change: Select all shown, then
// Disable selected, then Enable selected.
func TestShortcutListBulkSwitch(t *testing.T) {
	h := menuTestApp(t)
	if err := h.tester.Click("Keyboard shortcuts"); err != nil {
		t.Fatal(err)
	}
	if err := h.tester.Click("Customize keys"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		button string
		off    bool
	}{{"Select all shown", false}, {"Disable selected", true}, {"Enable selected", false}, {"Unselect all", false}} {
		if err := h.tester.Click(step.button); err != nil {
			t.Fatalf("click %q: %v", step.button, err)
		}
		h.tester.Frame()
		if got := len(h.app.settings.DisabledKeys) > 0; got != step.off {
			t.Fatalf("after %q the disabled list is %v", step.button, h.app.settings.DisabledKeys)
		}
	}
	if len(h.app.keyEdit.selected) != 0 {
		t.Fatalf("Unselect all left %d ticked", len(h.app.keyEdit.selected))
	}
	if !h.tester.HasText("Select all shown") {
		t.Fatal("the button did not go back to Select all shown")
	}
}

// ? opens the whole list, scrolled to the section of the page the user is on,
// and ? inside the open list closes it again.
func TestQuestionMarkOpensEverySectionAndScrollsToThePage(t *testing.T) {
	a, tt, _ := recentTester(t)
	a.openCurrentKeybindings()
	redraw()
	tt.Frame()
	if got := a.helpGroupTitle(); got != "Home" {
		t.Fatalf("Home's help section is %q", got)
	}
	groups := a.visibleKeyBindingGroups()
	titles := map[string]bool{}
	for _, group := range groups {
		titles[group.title] = true
	}
	for _, want := range []string{"Home", "Workspace", "Changes", "Branches", "Everywhere"} {
		if !titles[want] {
			t.Errorf("? lists no %q section: %v", want, titles)
		}
	}
	if a.keybindingsReveal != "" {
		t.Errorf("the list did not scroll to its section: %q", a.keybindingsReveal)
	}
	tt.Key(ui.Shift, ui.KeySlash)
	redraw()
	tt.Frame()
	if a.keybindingsOpen {
		t.Fatal("? inside the open list did not close it")
	}
}

// The scroll bar of the list can be dragged: a press on it inside the dialog
// is not swallowed by the modal layer.
func TestShortcutListScrollBarDrags(t *testing.T) {
	a, tt, _ := recentTester(t)
	a.openKeybindings()
	redraw()
	tt.Frame()
	tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 100)
	row := func() float32 { r, _ := tt.Find("Pull from the upstream branch"); return r.Y }
	for x := float32(980); x <= 1000; x += 2 {
		for y := float32(140); y <= 740; y += 10 {
			before := row()
			tt.MoveTo(ui.Point{X: x, Y: y})
			tt.Frame()
			tt.Press(ui.Point{X: x, Y: y}, 0)
			tt.MoveTo(ui.Point{X: x, Y: y + 40})
			tt.Frame()
			moved := row() != before
			tt.Release(ui.Point{X: x, Y: y + 40})
			if moved {
				return
			}
		}
	}
	t.Fatal("dragging the list's scroll bar thumb did not scroll it")
}

// Opening the list leaves no button focused: the focus rests on the dialog.
func TestShortcutListOpensWithoutAFocusedButton(t *testing.T) {
	a, tt, _ := recentTester(t)
	a.openKeybindings()
	redraw()
	tt.Frame()
	tt.Frame()
	for _, name := range []string{"Customize keys", "Close keyboard shortcuts"} {
		if tt.Focused(name) {
			t.Errorf("%q has the focus as the list opens", name)
		}
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if a.keybindingsOpen {
		t.Fatal("Escape did not close the list")
	}
}

// The sidebar has one icon per section, in the sections' order: an extra or a
// missing entry gives every later section its neighbour's icon.
func TestSectionIconsMatchTheSections(t *testing.T) {
	if len(sectionIcons) != len(workspaceSections) {
		t.Fatalf("%d icons for %d sections", len(sectionIcons), len(workspaceSections))
	}
	for section, icon := range map[int]*ui.SVG{
		sectionBranches: branchesIcon, sectionCompare: compareIcon, sectionReflog: reflogIcon, sectionPullRequests: pullRequestIcon,
	} {
		if sectionIcons[section] != icon {
			t.Errorf("section %q has the wrong icon", workspaceSections[section])
		}
	}
}
