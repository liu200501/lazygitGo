package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestHarnessWaitForAllowsWorkAfterUnrelatedUpdates(t *testing.T) {
	h := &harness{
		tester:  ui.NewTester(func() {}, 100, 100),
		updates: newUpdates(),
	}
	t.Cleanup(h.tester.Close)
	ready := false
	checks := 0
	h.waitFor(t, "work published after unrelated updates", func() bool {
		checks++
		if checks <= 8 {
			// Unrelated redraws are not progress toward the condition.
			h.updates.update(func() {})
		} else if checks == 9 {
			// The real result can arrive immediately after all eight redraws.
			h.updates.update(func() { ready = true })
		}
		return ready
	})
}

func TestFileRowContextMenu(t *testing.T) {
	h := menuTestApp(t)
	h.app.selectedFile = 0

	h.rightClick(t, "one.txt")
	h.requireMenuLabels(t, "Open in built-in editor", "Unstage", "Blame", "Find file histories", "Discard changes", "Copy relative path", "Copy absolute path")
	if slices.Contains(h.texts(), "Stage") {
		t.Errorf("a staged file offers Stage in its menu: %q", h.texts())
	}
	h.press(t, ui.KeyEscape)

	h.rightClick(t, "two.txt")
	h.requireMenuLabels(t, "Open in built-in editor", "Stage", "Find file histories", "Discard changes", "Copy relative path", "Copy absolute path")

	// The menu acts on the row clicked, not on the row selected: the details
	// pane follows it, and the discard confirmation it opens names it.
	h.chooseMenuItem(t, "Discard changes")
	change, ok := h.app.selectedChange()
	if !ok || change.file.Path != "two.txt" {
		t.Fatalf("the menu should select the row clicked, selectedFile=%d", h.app.selectedFile)
	}
	if h.app.confirm == nil {
		t.Fatal("Discard started no confirmation")
	}
}

// Every file menu offers both ways to copy its path, and each item copies the
// path it names: the relative one Git shows, and the absolute one a terminal
// or editor can open. The commit file list offers the same pair.
func TestFileMenusOfferBothPaths(t *testing.T) {
	h := menuTestApp(t)

	h.rightClick(t, "two.txt")
	h.requireMenuLabels(t, "Copy relative path", "Copy absolute path")
	h.chooseMenuItem(t, "Copy relative path")
	if got := h.tester.Clipboard(); got != "two.txt" {
		t.Fatalf("Copy relative path copied %q", got)
	}

	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Copy absolute path")
	if got := h.tester.Clipboard(); got != filepath.FromSlash("/work/project/one.txt") {
		t.Fatalf("Copy absolute path copied %q", got)
	}

	// The commit file list offers the same pair.
	h.openSection(t, sectionHistory)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.rightClick(t, "one.txt")
	h.requireMenuLabels(t, "Open in built-in editor", "Find file histories", "Copy relative path", "Copy absolute path")
	h.chooseMenuItem(t, "Copy relative path")
	if got := h.tester.Clipboard(); got != "one.txt" {
		t.Fatalf("the commit file menu copied %q", got)
	}
}

func TestBranchRowContextMenu(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionBranches)

	h.rightClick(t, "feature")
	h.requireMenuLabels(t, "Checkout", "Force checkout", "Merge into current", "Rebase current onto this", "Rename", "Check out new branch from here", "Copy branch name", "Delete branch")
	h.press(t, ui.KeyEscape)

	// The checked-out branch has no Checkout, Merge or Delete.
	h.rightClick(t, "main (local)")
	h.requireMenuLabels(t, "Rename", "Copy branch name")
	for _, label := range []string{"Checkout", "Merge into current", "Delete branch"} {
		if slices.Contains(h.texts(), label) {
			t.Errorf("the current branch offers %q: %q", label, h.texts())
		}
	}
	h.press(t, ui.KeyEscape)

	// The menu acts on the row clicked: the new branch starts there, not at
	// the branch selected.
	h.app.selectedBranch = 0
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Check out new branch from here")
	if !h.app.showBranchForm || h.app.newBranchBase != "feature" {
		t.Fatalf("New branch here… opened %v from %q", h.app.showBranchForm, h.app.newBranchBase)
	}
}

func TestSectionShortcuts(t *testing.T) {
	h := menuTestApp(t)
	if len(sectionKeys) != 10 {
		t.Fatalf("got %d digit shortcuts, want ten", len(sectionKeys))
	}
	if len(workspaceSections) <= len(sectionKeys) {
		t.Fatal("this test must cover sections beyond the available digits")
	}
	// This test walks every section with a digit, including specialist tabs
	// the default set hides. Additional sections remain available in the
	// sidebar rather than reassigning any existing shortcut.
	h.app.settings.VisibleSections = append([]string(nil), workspaceSectionIDs...)
	h.app.applySettingsChange()
	h.refresh()
	for row, key := range sectionKeys {
		tab := h.app.visibleSections()[row]
		h.press(t, key)
		if h.app.workspaceTab != tab {
			t.Fatalf("key %d moved to section %d, want %d", key, h.app.workspaceTab, tab)
		}
	}
}

func TestGraphTabDrawsTheGraph(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionGraph)
	if h.app.workspaceTab != sectionGraph {
		t.Fatalf("the graph shortcut landed on section %d", h.app.workspaceTab)
	}
	if !slices.Contains(h.texts(), "Compact rows") {
		t.Fatalf("the graph section shows no graph: %q", h.texts())
	}
	if !slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the graph lists no commits: %q", h.texts())
	}
	dot := false
	for _, text := range h.texts() {
		if strings.Contains(text, "●") {
			dot = true
		}
	}
	if !dot {
		t.Fatalf("the graph drew no commit dots: %q", h.texts())
	}
}

func TestUnknownAheadBehindShowsNoQuestionMarks(t *testing.T) {
	h := menuTestApp(t)
	for _, text := range h.texts() {
		if strings.Contains(text, "? ahead") || strings.Contains(text, "? behind") {
			t.Fatalf("the header shows a placeholder count: %q", text)
		}
	}

	h.openSection(t, sectionBranches)
	h.waitFor(t, "the branch commits", func() bool {
		return len(h.app.branchCommits) > 0
	})
	for _, text := range h.texts() {
		if strings.Contains(text, "Ahead ?") || strings.Contains(text, "Behind ?") {
			t.Fatalf("the branch pane shows placeholder counts: %q", text)
		}
	}
	if !slices.Contains(h.texts(), "Git cannot tell ahead or behind until origin/main is fetched.") {
		t.Fatalf("the branch pane does not explain the missing counts: %q", h.texts())
	}
}

func TestBranchCommitsBrowseWithoutCheckout(t *testing.T) {
	h := menuTestApp(t)
	h.app.selectedBranch = 1 // feature
	h.openSection(t, sectionBranches)
	h.waitFor(t, "the branch commits", func() bool {
		return h.app.branchCommitsBranch == "feature" && len(h.app.branchCommits) > 0
	})
	if !slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the branch pane lists no commits: %q", h.texts())
	}
	h.waitFor(t, "the commit files", func() bool {
		return len(h.app.branchCommitFiles) > 0
	})
	h.waitFor(t, "the commit diff", func() bool {
		return h.app.branchCommitDiffState != nil || h.app.branchCommitDiffError != ""
	})
	if !slices.Contains(h.texts(), "one.txt") {
		t.Fatalf("the commit pane lists no files: %q", h.texts())
	}
	if h.app.branchCommitDiffState == nil {
		t.Fatalf("the commit file loaded no diff: %q", h.app.branchCommitDiffError)
	}
}

func TestCommitWithDescriptionRequiresStagedFiles(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	if err := h.tester.Click("More actions"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.chooseMenuItem(t, "Commit")
	item, ok := h.tester.AccessNamed("Commit with a description")
	if !ok || !item.Disabled {
		t.Fatalf("description commit is enabled without staged files: %+v, found=%v", item, ok)
	}
	h.press(t, ui.KeyEscape)
	h.press(t, ui.KeyEscape)

	h.app.snapshot.Files = []repository.File{{Path: "changed.txt", Status: "M ", Staged: true, Tracked: true}}
	h.refresh()
	if err := h.tester.Click("More actions"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.chooseMenuItem(t, "Commit")
	item, ok = h.tester.AccessNamed("Commit with a description")
	if !ok || item.Disabled {
		t.Fatalf("description commit is disabled with staged files: %+v, found=%v", item, ok)
	}
	h.chooseMenuItem(t, "Commit with a description")
	if !h.app.showCommitForm {
		t.Fatal("the enabled description action did not open its form")
	}
}

func TestShortcutsAreSilentWhileAFormIsOpen(t *testing.T) {
	h := menuTestApp(t)
	if err := h.tester.Click("⋯"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.chooseMenuItem(t, "Commit with a description")
	if !h.app.showCommitForm {
		t.Fatal("the commit form did not open")
	}

	// A section switch would close the form under the user.
	h.press(t, ui.Key2)
	if h.app.workspaceTab != sectionChanges || !h.app.showCommitForm {
		t.Fatalf("section switch leaked into the form: tab %d, form %v", h.app.workspaceTab, h.app.showCommitForm)
	}

	// Letters typed into the form reach it rather than the section's shortcuts.
	h.tester.Click("Summary")
	h.tester.Type("hello")
	h.refresh()
	if h.app.commitSummary != "hello" {
		t.Fatalf("the form took %q, want %q", h.app.commitSummary, "hello")
	}

	h.press(t, ui.KeyEscape)
	if h.app.showCommitForm {
		t.Fatal("Escape did not close the commit form")
	}
}

func TestFileShortcutsActOnTheSelection(t *testing.T) {
	h := menuTestApp(t)
	h.app.selectedFile = 1
	h.press(t, ui.KeySpace)
	if h.app.selectedFile != 1 {
		t.Fatalf("Space moved the selection to %d", h.app.selectedFile)
	}
	if h.app.actionError != "" {
		t.Fatalf("Space failed: %s", h.app.actionError)
	}
}

func TestRefreshShortcut(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.KeyF5)
	if h.app.actionError != "" {
		t.Fatalf("F5 failed: %s", h.app.actionError)
	}
	if !slices.Contains(h.texts(), "project") {
		t.Fatalf("the refresh lost the repository: %q", h.texts())
	}
}

func TestCopyAnnouncesWhatWasCopied(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionBranches)

	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Copy branch name")

	texts := h.texts()
	if !slices.Contains(texts, "Copied branch name") {
		t.Fatalf("the copy showed no notification: %q", texts)
	}
	if !slices.Contains(texts, "feature") {
		t.Fatalf("the notification does not name the value copied: %q", texts)
	}
}

func TestBranchMenuSyncsAndForcesCheckout(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.openSection(t, sectionBranches)

	// The checked-out branch pulls its upstream.
	h.rightClick(t, "main (local)")
	h.requireMenuLabels(t, "Pull latest", "Fast-forward")
	h.chooseMenuItem(t, "Fast-forward")
	h.confirmAttentionForTest(t)
	h.waitFor(t, "the fast-forward", func() bool { return calls.has("fast-forward:main") })
	// Menu items stay disabled until the action finishes.
	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })

	// Another branch can be checked out over the work in the way, once the
	// confirmation says what it discards.
	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Force checkout")
	if h.app.confirm == nil {
		t.Fatal("Force checkout asked no confirmation")
	}
	h.tester.Click("Force checkout")
	h.waitFor(t, "the forced checkout", func() bool { return calls.has("force-checkout:feature") })

	// Rebase asks too, because it rewrites the current branch's commits.
	h.app.confirm = nil
	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Rebase current onto this")
	if h.app.confirm == nil {
		t.Fatal("Rebase asked no confirmation")
	}
	h.tester.Click("Rebase")
	h.waitFor(t, "the rebase", func() bool { return calls.has("rebase-onto:feature") })
}

func TestConfirmCancelRunsNothing(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.selectedFile = 1

	h.rightClick(t, "two.txt")
	h.chooseMenuItem(t, "Discard changes")
	if h.app.confirm == nil {
		t.Fatal("Discard asked no confirmation")
	}
	h.press(t, ui.KeyEscape)
	if h.app.confirm != nil {
		t.Fatal("Escape left the confirmation open")
	}
	if calls.has("discard:two.txt") {
		t.Fatal("cancelling the confirmation still discarded the file")
	}

	// Answering it runs the action.
	h.rightClick(t, "two.txt")
	h.chooseMenuItem(t, "Discard changes")
	if err := h.tester.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the discard", func() bool { return calls.has("discard:two.txt") })
	if h.app.confirm != nil {
		t.Fatal("the confirmation stayed open after it ran")
	}
}

// Shift+F10 on a focused list opens the menu of its chosen row.
func TestShiftF10OpensTheChosenRowsMenu(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionBranches
	h.app.keyboardFocus = "branches"
	h.refresh()
	h.refresh()
	h.tester.Key(ui.Shift, ui.KeyF10)
	h.refresh()
	if _, open := h.tester.AccessByRole(ui.RoleMenuItem, "Open in graph"); !open {
		t.Fatalf("no menu for the chosen branch: %q", h.texts())
	}
}
