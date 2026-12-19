package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// stashFlowRepo is a clean repository with a tracked file of twelve lines and
// one more tracked file to rename.
func stashFlowRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGitIn(t, dir, "init", "-b", "main")
	runGitIn(t, dir, "config", "user.name", "Test")
	runGitIn(t, dir, "config", "user.email", "test@example.invalid")
	writeStashFlowFile(t, dir, "lines.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n")
	writeStashFlowFile(t, dir, "old.txt", "moves\nwithout\nchanging\n")
	runGitIn(t, dir, "add", ".")
	runGitIn(t, dir, "commit", "-m", "initial")
	return dir
}

func writeStashFlowFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readStashFlowFile(t *testing.T, dir, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func stashFlowApp(t *testing.T, dir string, section int) *harness {
	t.Helper()
	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.workspaceTab = section
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	return h
}

// runStashFlow starts an action, accepts its confirmation if it asks for one,
// and waits for Git to finish.
func runStashFlow(t *testing.T, h *harness, action func()) {
	t.Helper()
	action()
	if h.app.confirm != nil {
		h.app.acceptConfirm()
	}
	h.waitFor(t, "the stash action", func() bool { return !h.app.actionBusy })
	h.settle(t)
}

func TestStashFlowsFromChanges(t *testing.T) {
	type flow struct {
		run           func(t *testing.T, h *harness)
		left, stashed string
	}
	// Every flow starts with staged.txt staged, lines.txt changed and new.txt
	// untracked.
	file := func(t *testing.T, h *harness, path string) repository.File {
		for _, f := range h.app.snapshot.Files {
			if f.Path == path {
				return f
			}
		}
		t.Fatalf("no changed file %s", path)
		return repository.File{}
	}
	for name, f := range map[string]flow{
		"staged": {func(t *testing.T, h *harness) { runStashFlow(t, h, h.app.stashStagedChanges) },
			" M lines.txt\n?? new.txt\n", "A\tstaged.txt\n"},
		"unstaged": {func(t *testing.T, h *harness) { runStashFlow(t, h, h.app.stashUnstagedChanges) },
			"A  staged.txt\n?? new.txt\n", "M\tlines.txt\n"},
		"keeping staged": {func(t *testing.T, h *harness) { runStashFlow(t, h, h.app.stashKeepingStaged) },
			"A  staged.txt\n?? new.txt\n", "M\tlines.txt\nA\tstaged.txt\n"},
		"all": {func(t *testing.T, h *harness) { runStashFlow(t, h, h.app.beginStashChanges) },
			"?? new.txt\n", "M\tlines.txt\nA\tstaged.txt\n"},
		"all with untracked": {func(t *testing.T, h *harness) {
			h.app.stashIncludeUntracked = true
			runStashFlow(t, h, h.app.beginStashChanges)
		}, "", "M\tlines.txt\nA\tnew.txt\nA\tstaged.txt\n"},
		"one tracked file": {func(t *testing.T, h *harness) {
			h.app.openSelectedFileStash(file(t, h, "lines.txt"))
			runStashFlow(t, h, h.app.beginStashChanges)
		}, "A  staged.txt\n?? new.txt\n", "M\tlines.txt\n"},
		"one untracked file": {func(t *testing.T, h *harness) {
			h.app.openSelectedFileStash(file(t, h, "new.txt"))
			runStashFlow(t, h, h.app.beginStashChanges)
		}, " M lines.txt\nA  staged.txt\n", "A\tnew.txt\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := stashFlowRepo(t)
			writeStashFlowFile(t, dir, "staged.txt", "staged\n")
			runGitIn(t, dir, "add", "staged.txt")
			writeStashFlowFile(t, dir, "lines.txt", "1\nTWO\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n")
			writeStashFlowFile(t, dir, "new.txt", "new\n")
			h := stashFlowApp(t, dir, sectionChanges)
			h.app.stashMessage = ""
			f.run(t, h)
			status := runGitIn(t, dir, "status", "--porcelain")
			if sortedLines(status) != sortedLines(f.left) {
				t.Fatalf("left in the tree:\n%s\nwant:\n%s\ntoasts: %v", status, f.left, h.app.pendingToasts)
			}
			stashed := runGitIn(t, dir, "stash", "show", "--include-untracked", "--name-status", "stash@{0}")
			if sortedLines(stashed) != sortedLines(f.stashed) {
				t.Fatalf("stashed:\n%s\nwant:\n%s", stashed, f.stashed)
			}
		})
	}
}

func TestStashSelectedLinesFromChanges(t *testing.T) {
	dir := stashFlowRepo(t)
	writeStashFlowFile(t, dir, "lines.txt", "1\nTWO\n3\n4\n5\n6\n7\n8\n9\n10\nELEVEN\n12\n")
	h := stashFlowApp(t, dir, sectionChanges)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil && !h.app.diffLoading })
	h.app.startLineSelection()
	h.refresh()
	clickDiffLine(t, h, editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	h.app.openLineStash()
	if !h.app.showStashForm {
		t.Fatalf("no stash form for the selected line: %v", h.app.pendingToasts)
	}
	runStashFlow(t, h, h.app.beginStashChanges)
	left := readStashFlowFile(t, dir, "lines.txt")
	stashed := runGitIn(t, dir, "show", "stash@{0}:lines.txt")
	if strings.Contains(left, "TWO") != strings.Contains(stashed, "ELEVEN") || strings.Contains(left, "TWO") == strings.Contains(stashed, "TWO") {
		t.Fatalf("the two changes were not split.\ntree:\n%s\nstash:\n%s", left, stashed)
	}
	if !strings.Contains(left, "ELEVEN") || !strings.Contains(stashed, "TWO") {
		t.Fatalf("the selected line was not the one saved.\ntree:\n%s\nstash:\n%s", left, stashed)
	}
}

func TestStashViewFlowsOnARealRepository(t *testing.T) {
	dir := stashFlowRepo(t)
	runGitIn(t, dir, "mv", "old.txt", "renamed.txt")
	writeStashFlowFile(t, dir, "extra.txt", "extra\n")
	runGitIn(t, dir, "stash", "push", "--include-untracked", "-m", "rename and untracked")
	writeStashFlowFile(t, dir, "lines.txt", "changed\n")
	runGitIn(t, dir, "stash", "push", "-m", "change lines")
	h := stashFlowApp(t, dir, sectionStash)
	h.waitFor(t, "two stashes", func() bool { return len(h.app.snapshot.Stashes) == 2 })
	newest, older := h.app.snapshot.Stashes[0], h.app.snapshot.Stashes[1]

	// The message filter keeps the matching stash only.
	h.app.stashFilter = "rename and"
	if got := h.app.visibleStashes(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("search result = %v", got)
	}
	h.app.stashFilter = ""

	// So does the filter panel's Message field, until Clear.
	click := func(labels ...string) {
		for _, label := range labels {
			h.refresh()
			if err := h.tester.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		h.refresh()
	}
	click("Filter commits", "Message")
	h.tester.Type("RENAME")
	click("Apply filter")
	if got := h.app.visibleStashes(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("message filter result = %v", got)
	}
	click("Filter commits", "Clear")
	if got := h.app.visibleStashes(); len(got) != 2 {
		t.Fatalf("after Clear = %v", got)
	}

	// The list pane folds away and comes back.
	click("Collapse list pane")
	if !h.app.workspacePaneCollapsed[sectionStash] || h.tester.HasText("Saved work") {
		t.Fatalf("the list did not fold away: %q", h.texts())
	}
	h.app.workspacePaneCollapsed[sectionStash] = false
	h.refresh()

	// Download patch writes what was saved, and cancelling writes nothing.
	target := filepath.Join(t.TempDir(), "saved.patch")
	previous := chooseSavePath
	defer func() { chooseSavePath = previous }()
	chooseSavePath = func(mygo.SaveDialogOptions) (string, error) { return target, nil }
	h.app.downloadStashPatch(newest)
	h.waitFor(t, "the patch file", func() bool { _, err := os.Stat(target); return err == nil && !h.app.actionBusy })
	h.settle(t)
	if patch := readStashFlowFile(t, filepath.Dir(target), "saved.patch"); !strings.Contains(patch, "+changed") {
		t.Fatalf("patch = %q", patch)
	}

	// Copy stash names, then apply both, from the batch menu.
	h.app.toggleStashForBatch(newest.Hash)
	h.app.toggleStashForBatch(older.Hash)
	h.refresh()
	for _, label := range []string{"Batch actions", "Copy stash names"} {
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	if got := h.tester.Clipboard(); !strings.Contains(got, "change lines") || !strings.Contains(got, "rename and untracked") {
		t.Fatalf("copied %q", got)
	}
	runStashFlow(t, h, func() { h.app.confirmApplySelectedStashes(h.app.selectedStashesForBatch()) })
	if got := readStashFlowFile(t, dir, "lines.txt"); got != "changed\n" {
		t.Fatalf("lines.txt = %q; %v", got, h.app.pendingToasts)
	}
	for _, name := range []string{"renamed.txt", "extra.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was not restored: %v; %v", name, err, h.app.pendingToasts)
		}
	}
	if got := strings.Count(runGitIn(t, dir, "stash", "list"), "\n"); got != 2 {
		t.Fatalf("applying kept %d stashes", got)
	}
}

// An untracked file and a renamed one can each be applied by itself.
func TestStashApplyOneUntrackedOrRenamedFile(t *testing.T) {
	for _, path := range []string{"extra.txt", "renamed.txt"} {
		t.Run(path, func(t *testing.T) {
			dir := stashFlowRepo(t)
			runGitIn(t, dir, "mv", "old.txt", "renamed.txt")
			writeStashFlowFile(t, dir, "extra.txt", "extra\n")
			writeStashFlowFile(t, dir, "lines.txt", "changed\n")
			runGitIn(t, dir, "stash", "push", "--include-untracked", "-m", "three")
			h := stashFlowApp(t, dir, sectionStash)
			h.waitFor(t, "the stash files", func() bool { return len(h.app.stashFiles) == 3 })
			stash := h.app.snapshot.Stashes[0]
			for _, f := range h.app.stashFiles {
				if f.Path == path {
					runStashFlow(t, h, func() { h.app.applyStashFile(stash, f) })
				}
			}
			want := map[string]string{"extra.txt": "?? extra.txt\n", "renamed.txt": "R  old.txt -> renamed.txt\n"}[path]
			status := runGitIn(t, dir, "status", "--porcelain")
			if !strings.Contains(status, path) || strings.Contains(status, "lines.txt") {
				t.Fatalf("status = %q, want like %q; %v", status, want, h.app.pendingToasts)
			}
			t.Logf("applying %s left %q", path, status)
		})
	}
}
