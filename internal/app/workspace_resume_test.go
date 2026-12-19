package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func reopenForResume(t *testing.T, h *harness) {
	t.Helper()
	a := h.app
	before := a.generation
	a.beginOpen()
	h.refresh()
	h.waitFor(t, "repository reopen", func() bool {
		return a.generation > before && a.state == stateReady && !a.repositoryDetailsLoading && !a.graphFilter.loading && !a.historyFilter.loading
	})
	h.refresh()
}

func TestWorkspaceResumeCommitAndFile(t *testing.T) {
	for _, target := range []int{sectionHistory, sectionGraph, sectionBranches} {
		t.Run(workspaceSections[target], func(t *testing.T) {
			h := menuTestApp(t)
			a := h.app
			a.pathUserData = t.TempDir()
			a.settings.RestoreWorkspace = true
			a.setWorkspaceTab(target)
			if target == sectionBranches {
				a.selectedBranch = 1
				a.syncBranchRow()
			}
			a.openCommitFilter(target)
			a.commitFilterDraft().Author = "Ada"
			a.applyCommitFilter()
			h.refresh()
			commits := func() []repository.Commit {
				if target == sectionBranches {
					return a.branchCommits
				}
				return a.visibleCommits()
			}
			h.waitFor(t, "filtered list", func() bool { return len(commits()) == 2 })
			if target == sectionBranches {
				a.branchCommitList.Choose(1)
			} else {
				a.commitList.Choose(1)
			}
			want := commits()[1].Hash
			h.refresh()
			h.waitFor(t, "files for the selected commit", func() bool {
				if target == sectionBranches {
					return a.branchCommitFilesHash == want && len(a.branchCommitFiles) == 2 && !a.branchCommitFilesLoading
				}
				return a.commitFilesHash == want && len(a.commitFiles) == 2 && !a.commitFilesLoading
			})
			if target == sectionBranches {
				a.selectedBranchCommitFile = 1
			} else {
				a.selectedCommitFile = 1
			}
			h.refresh()
			reopenForResume(t, h)
			if a.workspaceTab != target {
				t.Fatalf("page = %v, want %v", a.workspaceTab, target)
			}
			h.waitFor(t, "reopened commit details", func() bool {
				if target == sectionBranches {
					return len(a.branchCommitFiles) > 0 && !a.branchCommitFilesLoading
				}
				return len(a.commitFiles) > 0 && !a.commitFilesLoading
			})
			if target == sectionBranches {
				if a.selectedBranch != 1 || a.selectedBranchCommit != 1 || a.selectedBranchCommitFile != 1 || a.branchFilter.Author != "Ada" {
					t.Fatalf("branch %d commit %d file %d filter %+v", a.selectedBranch, a.selectedBranchCommit, a.selectedBranchCommitFile, a.branchFilter)
				}
			} else if a.commitQueryFor(target).applied.Author != "Ada" || a.selectedCommit != 1 || a.selectedCommitFile != 1 {
				t.Fatalf("commit %d file %d filter %+v, resume %+v", a.selectedCommit, a.selectedCommitFile, a.commitQueryFor(target).applied, a.resume)
			}
			requireClean(t, h.tester)
		})
	}
}

func TestWorkspaceResumeChangesAndOptOut(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.setWorkspaceTab(sectionChanges)
	a.saveWorkspacePosition()
	if _, err := os.Stat(a.workspaceDataPath("position")); !os.IsNotExist(err) {
		t.Fatalf("opt-out still wrote a file: %v", err)
	}
	a.settings.RestoreWorkspace = true
	a.fileSearch = "two"
	a.fileStatusFilter = changesStatusUnstaged
	a.syncChangesPane()
	reopenForResume(t, h)
	row, ok := a.selectedChange()
	if !ok || row.file.Path != "two.txt" || row.staged || a.fileSearch != "two" || a.fileStatusFilter != changesStatusUnstaged {
		t.Fatalf("selection: %+v, search: %q, status: %v", row, a.fileSearch, a.fileStatusFilter)
	}
	a.settings.RestoreWorkspace = false
	reopenForResume(t, h)
	if a.resume.active || a.fileSearch != "" || a.fileStatusFilter != changesStatusAll {
		t.Fatal("resume should be off")
	}
}

func TestWorkspaceResumeScrolledHistory(t *testing.T) {
	root := t.TempDir()
	var commits []repository.Commit
	for i := 0; i < 150; i++ {
		commits = append(commits, repository.Commit{Hash: fmt.Sprintf("%040x", i+1), Subject: fmt.Sprintf("Commit %d", i), AuthorName: "Ada"})
	}
	a := newApp(fakeOpener{calls: &callRecorder{}, result: openResult{snapshot: repository.Snapshot{Root: root, Branch: "main", HeadHash: commits[0].Hash, Branches: []repository.Branch{{Name: "main", Head: true}}, Commits: commits}}})
	a.pathUserData = t.TempDir()
	a.path = root
	a.settings.RestoreWorkspace = true
	h := &harness{app: a, updates: newUpdates()}
	a.update = h.updates.update
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	h.open(t)
	a.setWorkspaceTab(sectionHistory)
	a.clearCommitFilter(sectionHistory)
	h.refresh()
	a.commitList.Choose(77)
	a.commitList.ScrollTo(70, s.Start)
	h.refresh()
	first, _ := a.commitList.Visible()
	if first < 50 {
		t.Fatalf("setup did not scroll: %d", first)
	}
	reopenForResume(t, h)
	got, _ := a.commitList.Visible()
	if a.selectedCommit != 77 || got < first-1 || got > first+1 {
		t.Fatalf("after reopen row=%d top=%d want row 77 top=%d, pending=%v", a.selectedCommit, got, first, a.commitList.pending)
	}
}

func TestWorkspaceResumeMissingAndHidden(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.settings.RestoreWorkspace = true
	a.settingsLoaded = true
	a.settings.StartSection = "changes"
	a.settings.VisibleSections = []string{"history", "changes"}
	a.settings = normalizeSettings(a.settings)
	p := workspacePosition{Section: "graph", Commit: "gone"}
	if err := writeWorkspaceData(a.workspaceDataPath("position"), p); err != nil {
		t.Fatal(err)
	}
	a.resume = loadWorkspacePosition(a.pathUserData, a.session, a.snapshot, a.path)
	a.resumeWorkspace(sectionChanges)
	if a.workspaceTab != sectionChanges || a.resume.Commit != "" {
		t.Fatalf("hidden section was restored: %d", a.workspaceTab)
	}
	if err := os.WriteFile(a.workspaceDataPath("position"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if loadWorkspacePosition(a.pathUserData, a.session, a.snapshot, a.path).active {
		t.Fatal("invalid data accepted")
	}
}

func TestWorkspaceResumeAfterRestart(t *testing.T) {
	// A new page opens a real progressive session with a new commit ahead
	// of the chosen one. The selected object must move with its hash.
	root, data := t.TempDir(), quietTempDir(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := gitRun(t, root, "", args...)
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "a@example.org")
	for _, path := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(strings.Repeat("data\n", 240)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--", "a.txt", "b.txt")
	git("commit", "-qm", "first")
	hash := git("rev-parse", "HEAD")
	open := func() *harness {
		a := newApp(repository.Opener{})
		a.pathUserData = data
		a.path = root
		a.settings.RestoreWorkspace = true
		h := &harness{app: a, updates: newUpdates()}
		a.update = h.updates.update
		h.tester = ui.NewTester(a.view, 1280, 800)
		reopenForResume(t, h)
		return h
	}
	closeView := func(h *harness) {
		h.app.shutdown()
		h.tester.Close()
	}
	original := open()
	a := original.app
	a.setWorkspaceTab(sectionHistory)
	original.refresh()
	original.waitFor(t, "both files", func() bool { return len(a.commitFiles) == 2 })
	a.selectedCommitFile = 1
	original.refresh()
	original.waitFor(t, "diff", func() bool { return a.commitDiffPath == "b.txt" && a.commitDiffState != nil && !a.commitDiffLoading })
	a.commitDiffState.SetScrollY(750)
	original.refresh()
	y := a.commitDiffState.ScrollY()
	if y < 100 {
		t.Fatal("diff never scrolled")
	}
	closeView(original)
	git("commit", "--allow-empty", "-qm", "second")
	reopened := open()
	b := reopened.app
	if b.workspaceTab != sectionHistory || commitHashAt(b.visibleCommits(), b.selectedCommit) != hash || b.selectedCommit != 1 {
		t.Fatalf("expected the old commit in History: page %d row %d, resume=%+v", b.workspaceTab, b.selectedCommit, b.resume)
	}
	reopened.waitFor(t, "restored diff", func() bool { return b.commitDiffState != nil && !b.commitDiffLoading })
	reopened.refresh()
	if b.commitDiffPath != "b.txt" || b.commitDiffState.ScrollY() != y {
		t.Fatalf("restored %s at %f, want b.txt at %f", b.commitDiffPath, b.commitDiffState.ScrollY(), y)
	}
	b.setWorkspaceTab(sectionCode)
	b.openCodeLocation("b.txt", 95, 2)
	reopened.refresh()
	reopened.waitFor(t, "open file", func() bool { return b.activeCodeDocument() != nil && b.activeCodeDocument().loaded })
	b.activeCodeDocument().state.SetScrollY(1200)
	reopened.refresh()
	pos, scroll := b.activeCodeDocument().state.CursorPos(), b.activeCodeDocument().state.ScrollY()
	closeView(reopened)
	code := open()
	defer closeView(code)
	code.waitFor(t, "restored editor", func() bool { return code.app.activeCodeDocument() != nil && code.app.activeCodeDocument().loaded })
	doc := code.app.activeCodeDocument()
	if doc.path != "b.txt" || doc.state.CursorPos() != pos || doc.state.ScrollY() != scroll {
		t.Fatalf("got %s %v at %v, want b.txt %v at %v", doc.path, doc.state.CursorPos(), doc.state.ScrollY(), pos, scroll)
	}
}
