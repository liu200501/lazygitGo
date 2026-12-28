package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestKeyboardStagesConsecutiveHunksReviewsAndCommits(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	const name = "changes.txt"
	path := filepath.Join(dir, name)
	var lines strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&lines, "line %02d\n", i)
	}
	base := lines.String()
	if err := os.WriteFile(path, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", name)
	runGitIn(t, dir, "commit", "-m", "initial")
	working := strings.NewReplacer("line 05", "leave unstaged", "line 18", "first staged", "line 32", "second staged").Replace(base)
	if err := os.WriteFile(path, []byte(working), 0o600); err != nil {
		t.Fatal(err)
	}
	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.workspaceTab = sectionChanges
	a.path = dir
	h := &harness{app: a, updates: newUpdates(), tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.waitFor(t, "three unstaged hunks", func() bool { return a.diffState != nil && len(a.diffState.Hunks()) == 3 })
	press := func(key ui.Key) {
		h.tester.Key(0, key)
		h.refresh()
	}
	press(ui.KeyEnter)
	if !h.tester.Focused("Diff") {
		t.Fatal("Enter did not focus the diff")
	}
	press(ui.KeyBracketRight)
	press(ui.KeyS)
	h.waitFor(t, "first staged hunk and reloaded diff", func() bool {
		return !a.actionBusy && a.diffState != nil && len(a.diffState.Hunks()) == 2
	})
	h.refresh()
	if hunk, _ := a.diffState.CurrentHunk(); !h.tester.Focused("Diff") || hunk != 1 {
		t.Fatalf("after staging the middle hunk, diff focus = %v, current hunk = %d", h.tester.Focused("Diff"), hunk)
	}
	press(ui.KeyS)
	h.waitFor(t, "second staged hunk and reloaded diff", func() bool {
		return !a.actionBusy && a.diffState != nil && len(a.diffState.Hunks()) == 1
	})
	press(ui.KeyT)
	h.waitFor(t, "staged diff", func() bool { return a.diffKind == "Staged" && a.diffState != nil })
	h.refresh()
	if !h.tester.Focused("Diff") || len(a.diffState.Hunks()) != 2 {
		t.Fatal("t did not keep focus on the two staged hunks")
	}
	press(ui.KeyT)
	h.waitFor(t, "unstaged diff", func() bool { return a.diffKind == "Unstaged" && a.diffState != nil })
	h.refresh()
	press(ui.KeyT)
	h.waitFor(t, "return to staged diff", func() bool { return a.diffKind == "Staged" && a.diffState != nil })
	h.refresh()
	press(ui.KeyC)
	if !h.tester.Focused("Summary") {
		t.Fatal("c did not open and focus the commit summary from the diff")
	}
	h.tester.Type("Commit two hunks")
	press(ui.KeyEnter)
	h.waitFor(t, "commit", func() bool { return !a.actionBusy && !a.showCommitForm })
	if got := runGitIn(t, dir, "log", "-1", "--format=%s"); got != "Commit two hunks\n" {
		t.Fatalf("commit summary = %q", got)
	}
	want := strings.NewReplacer("line 18", "first staged", "line 32", "second staged").Replace(base)
	if got := runGitIn(t, dir, "show", "HEAD:"+name); got != want {
		t.Fatalf("commit included the wrong hunks:\n%s", got)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != working {
		t.Fatalf("working tree after commit = %q (%v)", got, err)
	}
	if got := runGitIn(t, dir, "diff", "--cached"); got != "" {
		t.Fatalf("index after commit = %q", got)
	}
}

func TestKeyboardLaunchOpensRecentRepositoryWithoutMouse(t *testing.T) {
	root := nativePath("/w/project")
	label := "Open " + root
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: root, Branch: "main"}}})
	a.recentRepositories = []recentRepository{{Path: root, LastOpened: timeNow()}}
	h := &harness{app: a, updates: newUpdates()}
	a.update = h.updates.update
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	h.refresh()
	if !h.tester.Focused("Folder path") {
		t.Fatal("launch does not focus repository path")
	}
	for i := 0; i < 40 && !h.tester.Focused(label); i++ {
		h.tester.Key(0, ui.KeyTab)
		h.refresh()
		h.refresh()
		h.refresh()
	}
	if !h.tester.Focused(label) {
		t.Fatal("Tab never reaches recent repository Open action")
	}
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	h.waitFor(t, "recent repository open", func() bool { return a.state == stateReady })
	if a.snapshot.Root != root {
		t.Fatal("keyboard opened the wrong repository")
	}
}

func TestKeyboardF6CyclesVisiblePanelsBothDirections(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.waitFor(t, "diff", func() bool { return h.app.diffState != nil })
	h.refresh()
	if !h.tester.Focused("Changes") {
		t.Fatal("workspace did not focus its file list")
	}
	h.tester.Key(0, ui.KeyF6)
	h.refresh()
	if !h.tester.Focused("Diff") {
		t.Fatalf("F6 did not move from file list to diff: %v", h.texts())
	}
	h.tester.Key(ui.Shift, ui.KeyF6)
	h.refresh()
	if !h.tester.Focused("Changes") {
		t.Fatal("Shift+F6 did not return to files")
	}
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if !h.tester.Focused("Diff") {
		t.Fatal("Enter did not focus diff")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if !h.tester.Focused("Changes") {
		t.Fatal("Escape did not return to files")
	}
}

func TestKeyboardPaneOutlineFollowsInputModality(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.waitFor(t, "diff", func() bool { return h.app.diffState != nil })
	h.refresh()
	if !h.tester.Focused("Changes") || h.app.keyboardFocusVisible {
		t.Fatal("automatic initial focus drew a keyboard pane outline")
	}

	h.tester.Key(0, ui.KeyF6)
	h.refresh()
	if !h.tester.Focused("Diff") || !h.app.keyboardFocusVisible {
		t.Fatal("F6 did not show the outline of its keyboard-focused pane")
	}
	h.tester.Key(ui.Shift, ui.KeyF6)
	h.refresh()
	if !h.tester.Focused("Changes") || !h.app.keyboardFocusVisible {
		t.Fatal("Shift+F6 did not keep the keyboard pane outline visible")
	}

	if err := h.tester.Click("changed.txt"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.Focused("Changes") || h.app.keyboardFocusVisible {
		t.Fatal("pointer selection left a keyboard outline on the file pane")
	}
	h.tester.Key(0, ui.KeyJ)
	h.refresh()
	if !h.tester.Focused("Changes") || !h.app.keyboardFocusVisible {
		t.Fatal("using the list from the keyboard did not restore its outline")
	}
}

func TestKeyboardJKMovesSelectedFileAndUsesItsMenu(t *testing.T) {
	h, calls := changesTestApp(t, []repository.File{{Path: "first.txt", Status: " M", Tracked: true, Unstaged: true}, {Path: "second.txt", Status: " M", Tracked: true, Unstaged: true}})
	h.tester.Key(0, ui.KeyJ)
	h.refresh()
	selected, ok := h.app.selectedChange()
	if !ok || selected.file.Path != "second.txt" {
		t.Fatalf("j selected wrong file: %+v", selected)
	}
	h.tester.Key(ui.Shift, ui.KeyF10)
	h.refresh()
	h.requireMenuLabels(t, "Stage", "Discard changes")
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.tester.Key(0, ui.KeySpace)
	h.refresh()
	h.waitFor(t, "stage selected file", func() bool { return calls.has("stage:second.txt") })
}

func TestKeyboardScopeProtectsFilePanelFromCommitDrop(t *testing.T) {
	h, calls := historyHarness(t)
	h.app.selectedCommit = 0
	h.refresh()
	h.waitFor(t, "commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if !h.tester.Focused("Commit files") {
		t.Fatal("Enter did not focus commit files")
	}
	h.tester.Key(0, ui.KeyD)
	h.refresh()
	if h.app.confirm != nil || calls.has("drop:c2c2c2c2") {
		t.Fatal("d in commit files attempted to drop the commit")
	}
	h.tester.Key(ui.Shift, ui.KeyF10)
	h.refresh()
	h.requireMenuLabels(t, "Copy relative path")
}

func TestKeyboardTextInputKeepsLetters(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.focusActiveSearch()
	h.refresh()
	h.tester.Key(0, ui.KeyP)
	h.tester.Type("p")
	h.tester.Key(0, ui.KeyJ)
	h.tester.Type("j")
	h.refresh()
	if h.app.fileSearch != "pj" || h.app.confirm != nil {
		t.Fatalf("letters triggered operations instead of typing: %q", h.app.fileSearch)
	}
}

func TestKeyboardLazygitPullPushAndCopyPaste(t *testing.T) {
	h, calls := historyHarness(t)
	h.app.settings.PullWithoutAsking = false
	h.app.selectedCommit = 0
	h.refresh()
	h.tester.Key(0, ui.KeyP)
	h.refresh()
	if h.app.confirm == nil || h.app.confirm.title != "Pull" {
		t.Fatal("p did not ask to pull")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.tester.Key(ui.Shift, ui.KeyP)
	h.waitFor(t, "push confirmation", func() bool { return h.app.confirm != nil })
	if h.app.confirm == nil || h.app.confirm.title != "Push" {
		t.Fatal("P did not ask to push")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.tester.Key(ui.Shift, ui.KeyC)
	h.refresh()
	if len(h.app.keyboardCopied) != 1 {
		t.Fatal("C did not copy selected commit")
	}
	h.tester.Key(ui.Shift, ui.KeyV)
	h.refresh()
	if h.app.confirm == nil || !strings.Contains(h.app.confirm.message, "Cherry-pick") {
		t.Fatal("V did not ask to cherry-pick copied commits")
	}
	if calls.has("batch-cherry-pick:c2c2c2c2") {
		t.Fatal("cherry-pick ran before confirmation")
	}
}

func TestKeyboardDiffSelectionStagesOnlySelectedLines(t *testing.T) {
	h, calls := changesTestApp(t, unstagedTrackedFile())
	h.waitFor(t, "diff", func() bool { return h.app.diffState != nil })
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	h.tester.Key(0, ui.KeyV)
	h.refresh()
	h.tester.Key(ui.Shift, ui.KeyDown)
	h.refresh()
	selected, ok := h.app.diffState.SelectedLines()
	if !ok || selected.End < 1 {
		t.Fatalf("keyboard did not extend line selection: %+v %v", selected, ok)
	}
	h.tester.Key(0, ui.KeySpace)
	h.refresh()
	h.waitFor(t, "partial stage", func() bool { return findCall(calls, "apply-patch:false:") != "" })
	patch := findCall(calls, "apply-patch:false:")
	if !strings.Contains(patch, "+TWO") || strings.Contains(patch, "FOUR") {
		t.Fatalf("wrong selected patch: %s", patch)
	}
}

func TestKeyboardFullscreenPaneTraversalAndReturn(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.waitFor(t, "diff", func() bool { return h.app.diffState != nil })
	h.app.openDiffFullscreen()
	h.refresh()
	for i := 0; i < 3 && !h.tester.Focused("Diff"); i++ {
		h.tester.Key(0, ui.KeyF6)
		h.refresh()
	}
	if !h.tester.Focused("Diff") || h.app.crash != "" {
		t.Fatalf("fullscreen diff cannot be focused: %s", h.app.crash)
	}
	h.tester.Key(ui.Shift, ui.KeyF6)
	h.refresh()
	if !h.tester.Focused("Changed files") {
		t.Fatal("fullscreen pane traversal escaped into background sidebar")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.diffFullscreen {
		t.Fatal("Escape did not close fullscreen review")
	}
}

func TestKeyboardComposeAndCommitWithoutMouse(t *testing.T) {
	for _, mods := range []ui.Modifiers{0, ui.Ctrl} {
		t.Run(map[bool]string{true: "CtrlEnter", false: "Enter"}[mods != 0], func(t *testing.T) {
			h, calls := menuTestAppWithCalls(t)
			h.tester.Key(0, ui.KeyC)
			h.refresh()
			if !h.tester.Focused("Summary") {
				t.Fatal("commit form did not focus the summary")
			}
			h.tester.Type("keyboard commit")
			h.refresh()
			h.tester.Key(mods, ui.KeyEnter)
			h.refresh()
			h.waitFor(t, "commit", func() bool { return calls.has("commit:keyboard commit") })
		})
	}
}

func TestKeyboardTextInputKeepsDigitsAndQuestionMark(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.focusActiveSearch()
	h.refresh()
	h.tester.Key(0, ui.Key3)
	h.tester.Type("3")
	h.tester.Key(ui.Shift, ui.KeySlash)
	h.tester.Type("?")
	h.tester.Key(0, ui.KeySlash)
	h.tester.Type("/")
	h.refresh()
	if h.app.workspaceTab != sectionChanges || h.app.keybindingsOpen || h.app.fileSearch != "3?/" {
		t.Fatalf("text keys triggered commands: section=%d help=%v text=%q", h.app.workspaceTab, h.app.keybindingsOpen, h.app.fileSearch)
	}
	if nativeHelpAvailable(h.app) {
		t.Fatal("native ? accelerator would intercept text input")
	}
}

func TestKeyboardCommandReferenceMatchesDispatch(t *testing.T) {
	groups := map[string][]keyBinding{}
	for _, g := range keyBindingGroups() {
		groups[g.title] = g.bindings
	}
	seen := map[string]bool{}
	for _, command := range keyboardCommands() {
		id := command.group + ":" + command.keys
		if seen[id] {
			t.Fatalf("duplicate keyboard command: %s", id)
		}
		seen[id] = true
		found := false
		for _, binding := range groups[command.group] {
			if binding.keys == command.keys && binding.label == command.label {
				found = true
			}
		}
		if !found {
			t.Errorf("shortcut reference omits %s", id)
		}
	}
}

func TestKeyboardCanFocusAndActivateRepositoryTabs(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	home := s.activeTab()
	readyShellTab(s, "/work/keyboard-project")
	s.active = 1
	redraw()
	tt.Frame()
	for i := 0; i < 80 && !tt.Focused("Home"); i++ {
		tt.Key(0, ui.KeyTab)
		redraw()
		tt.Frame()
	}
	if !tt.Focused("Home") {
		t.Fatal("Tab did not reach the Home repository tab")
	}
	tt.Key(0, ui.KeyEnter)
	redraw()
	tt.Frame()
	if s.activeTab() != home {
		t.Fatal("Enter did not activate the focused repository tab")
	}
}

func TestKeyboardTabLeavesLargeGraphForRightPanels(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	commits := make([]repository.Commit, 200)
	for i := range commits {
		commits[i] = repository.Commit{Hash: fmt.Sprintf("%040x", i+1), ShortHash: fmt.Sprintf("%07x", i+1), Subject: fmt.Sprintf("Commit %d", i), AuthorName: "Ada"}
		if i < len(commits)-1 {
			commits[i].Parents = []string{fmt.Sprintf("%040x", i+2)}
		}
	}
	h.app.snapshot.Commits = commits
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter = commitQuery{}
	h.app.selectedCommit = 1
	h.refresh()
	h.waitFor(t, "graph details", func() bool { return h.app.commitDiffState != nil })
	if !h.tester.Focused("Commits") {
		t.Fatal("graph list is not focused")
	}
	// Tab leaves the list for the first button of the details panel, then walks
	// its rows of buttons and panes in reading order until the files list.
	tabTo := func(label string, mods ui.Modifiers) bool {
		for i := 0; i < 10; i++ {
			h.tester.Key(mods, ui.KeyTab)
			h.refresh()
			if h.tester.Focused(label) {
				return true
			}
		}
		return false
	}
	h.tester.Key(0, ui.KeyTab)
	h.refresh()
	if h.tester.Focused("Commits") {
		t.Fatal("Tab stayed in graph rows instead of moving to the right-hand panel")
	}
	if !tabTo("Commit files", 0) {
		t.Fatal("Tab never reached the files list")
	}
	if h.app.selectedCommit != 1 {
		t.Fatal("panel traversal changed the selected commit")
	}
	if !tabTo("Diff", 0) {
		t.Fatal("Tab did not move from files to the diff")
	}
	if !tabTo("Commit files", ui.Shift) {
		t.Fatal("Shift+Tab did not return to files")
	}
	if !tabTo("Commits", ui.Shift) {
		t.Fatal("Shift+Tab did not return to graph")
	}
}

func TestKeyboardTabLeavesListRowCheckbox(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.selectedCommit = 0
	h.refresh()
	h.waitFor(t, "history details", func() bool { return len(h.app.commitFiles) > 0 })
	if err := h.tester.Click("Select multiple commits"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Select commit for batch actions"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	reached := false
	for i := 0; i < 10 && !reached; i++ {
		h.tester.Key(0, ui.KeyTab)
		h.refresh()
		reached = h.tester.Focused("Commit files")
	}
	if !reached {
		t.Fatalf("Tab was trapped among commit-row controls: commit=%v files=%v toolbar=%v pending=%q group=%q", h.tester.Focused("Commits"), h.tester.Focused("Commit files"), h.tester.Focused("Fetch"), h.app.keyboardFocus, h.app.keyboardCurrentGroup)
	}
}

func TestKeyboardConfirmationEscapeCancelsAndYContinues(t *testing.T) {
	for _, focusProceed := range []bool{false, true} {
		t.Run(map[bool]string{false: "CancelFocused", true: "ProceedFocused"}[focusProceed], func(t *testing.T) {
			h, _ := historyHarness(t)
			runs := 0
			h.app.askConfirm(confirmRequest{
				title:        "Review",
				confirmLabel: "Proceed",
				destructive:  true,
				run:          func() { runs++ },
			})
			h.refresh()
			if !h.tester.Focused("Cancel") {
				t.Fatal("confirmation did not start safely focused on Cancel")
			}
			if focusProceed {
				h.tester.Key(0, ui.KeyTab)
				h.refresh()
				if !h.tester.Focused("Proceed") {
					t.Fatal("could not focus Proceed")
				}
			}

			h.tester.Key(0, ui.KeyEscape)
			h.refresh()
			if h.app.confirm != nil || runs != 0 {
				t.Fatalf("Escape must cancel without running: open=%v runs=%d", h.app.confirm != nil, runs)
			}

			h.app.askConfirm(confirmRequest{
				title:        "Review",
				confirmLabel: "Proceed",
				destructive:  true,
				run:          func() { runs++ },
			})
			h.refresh()
			h.tester.Key(0, ui.KeyEnter)
			h.refresh()
			if h.app.confirm != nil || runs != 0 {
				t.Fatalf("Enter on Cancel must not run: open=%v runs=%d", h.app.confirm != nil, runs)
			}
			h.app.askConfirm(confirmRequest{
				title:        "Review",
				confirmLabel: "Proceed",
				destructive:  true,
				run:          func() { runs++ },
			})
			h.refresh()
			if focusProceed {
				h.tester.Key(0, ui.KeyTab)
				h.refresh()
				h.tester.Key(0, ui.KeyEnter)
			} else {
				h.tester.Key(0, ui.KeyY)
			}
			h.refresh()
			if h.app.confirm != nil || runs != 1 {
				t.Fatalf("Y or the red button must continue exactly once: open=%v runs=%d", h.app.confirm != nil, runs)
			}
		})
	}
}

func TestKeyboardTabStillTraversesToolbarAndConfirmationControls(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.keyboardFocus = "toolbar"
	h.refresh()
	h.tester.Key(0, ui.KeyTab)
	h.refresh()
	if !h.tester.Focused("Fetch") {
		t.Fatal("Tab no longer enters toolbar controls")
	}
	// The toolbar is one stop of Tab; the arrows walk along its buttons.
	h.tester.Key(0, ui.KeyRight)
	h.refresh()
	if !h.tester.Focused("Pull") {
		t.Fatal("Right did not move along the toolbar controls")
	}
	h.app.askConfirm(confirmRequest{title: "Review", confirmLabel: "Proceed", destructive: true})
	h.refresh()
	if !h.tester.Focused("Cancel") {
		t.Fatal("confirmation did not focus Cancel")
	}

	h.tester.Key(0, ui.KeyTab)
	h.refresh()
	if !h.tester.Focused("Proceed") {
		t.Fatalf("Tab escaped the confirmation instead of focusing Proceed: cancel=%v proceed=%v pending=%q modal=%v", h.tester.Focused("Cancel"), h.tester.Focused("Proceed"), h.app.keyboardFocus, h.app.confirm != nil)
	}
	h.tester.Key(ui.Shift, ui.KeyTab)
	h.refresh()
	if !h.tester.Focused("Cancel") {
		t.Fatal("Shift+Tab escaped the confirmation")
	}
}

// Escape closes an open menu before it goes back a pane. In the tabbed shell
// the page's own scope is in the focus chain, ahead of the menu's overlay, so
// Back must be the window's Escape or the menu could not be closed with it.
func TestEscapeClosesAnOpenMenuBeforeGoingBack(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	readyShellTab(s, "/work/one")
	s.active = len(s.tabs) - 1
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if err := tt.Click("Theme"); err != nil {
		t.Fatalf("%v %q", err, tt.Texts())
	}
	redraw()
	tt.Frame()
	if _, ok := tt.Find("Customize theme"); !ok {
		t.Fatalf("theme menu not open: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if _, ok := tt.Find("Customize theme"); ok {
		t.Fatal("Escape left the theme menu open")
	}
}

// A click that opens a menu leaves the focus in the menu. The app moves the
// focus after a click to the stop nearest to it, so that Tab goes on from
// there; taken out of the menu, the focus left its keys to that stop, and what
// was typed after Escape closed the menu went to the stop, not the editor.
func TestClickThatOpensAMenuLeavesTheFocusInIt(t *testing.T) {
	h := menuTestApp(t)
	h.refresh()
	r, ok := h.tester.Find("Theme")
	if !ok {
		t.Fatalf("no Theme button: %q", h.tester.Texts())
	}
	h.tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	for range 4 {
		h.refresh()
	}
	if _, ok := h.tester.Find("Customize theme"); !ok {
		t.Fatal("the Theme menu did not open")
	}
	// The menu's first item may share the opener's name, so the focus is asked
	// where it is, not what it is called: it must be inside the open menu.
	if !h.app.keyWindow.FocusInOverlay() {
		for _, info := range h.tester.AccessAll() {
			if info.Focused {
				t.Fatalf("the focus left the open menu for %q", info.Name)
			}
		}
		t.Fatal("the focus left the open menu")
	}
}
