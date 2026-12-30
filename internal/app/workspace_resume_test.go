package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	a.settings.RestoreWorkspace = false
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
	a.settings.VisibleSections = []string{"branches", "changes"}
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

// The Branches page comes back with the branch and the commit that were open,
// beside a collapsed commit list too, and when another page was in front.
func TestWorkspaceResumeBranchCommitAfterRestart(t *testing.T) {
	paneCollapseDuration = 200 * time.Millisecond // as in the app: a collapsed list is not made
	t.Cleanup(func() { paneCollapseDuration = 0 })
	root := t.TempDir()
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
	git("commit", "--allow-empty", "-qm", "base")
	git("checkout", "-qb", "topic")
	for _, name := range []string{"one", "two", "three"} {
		for _, side := range []string{"a", "b"} {
			if err := os.WriteFile(filepath.Join(root, name+"-"+side), []byte(name), 0600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		git("commit", "-qm", name)
	}
	want := git("rev-parse", "HEAD~1")
	git("checkout", "-q", "main")

	for _, test := range []struct {
		name            string
		collapsed, away bool
	}{{name: "list shown"}, {name: "list collapsed", collapsed: true}, {name: "left from another page", collapsed: true, away: true}} {
		t.Run(test.name, func(t *testing.T) {
			data := quietTempDir(t)
			open := func() *harness {
				a := newApp(repository.Opener{})
				a.pathUserData = data
				a.path = root
				a.settings.RestoreWorkspace = true
				a.branchCommitsCollapsed = test.collapsed
				h := &harness{app: a, updates: newUpdates()}
				a.update = h.updates.update
				h.tester = ui.NewTester(a.view, 1700, 800)
				reopenForResume(t, h)
				return h
			}
			closeView := func(h *harness) {
				h.app.shutdown()
				h.tester.Close()
			}
			first := open()
			a := first.app
			a.setWorkspaceTab(sectionBranches)
			a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, "topic")
			a.syncBranchRow()
			first.refresh()
			first.waitFor(t, "the branch's commits", func() bool { return len(a.branchCommits) == 4 && !a.branchCommitsLoading })
			a.branchCommitList.Choose(1)
			first.refresh()
			first.waitFor(t, "the commit's files", func() bool { return a.branchCommitFilesHash == want && len(a.branchCommitFiles) == 2 })
			a.selectedBranchCommitFile = 1
			first.refresh()
			if test.away {
				a.setWorkspaceTab(sectionChanges)
				first.refresh()
			}
			closeView(first)

			second := open()
			defer closeView(second)
			b := second.app
			if test.away {
				if b.workspaceTab != sectionChanges {
					t.Fatalf("page = %d", b.workspaceTab)
				}
				b.setWorkspaceTab(sectionBranches)
				second.refresh()
			}
			second.waitFor(t, "the commit's files again", func() bool { return len(b.branchCommitFiles) == 2 && !b.branchCommitFilesLoading })
			branch := b.snapshot.Branches[b.selectedBranch].Name
			if got := commitHashAt(b.branchCommits, b.selectedBranchCommit); b.workspaceTab != sectionBranches || branch != "topic" || got != want || b.selectedBranchCommitFile != 1 {
				t.Fatalf("page %d, branch %s, commit %s, file %d; want topic at %s, file 1", b.workspaceTab, branch, got, b.selectedBranchCommitFile, want)
			}
		})
	}
}

// A refresh while the commit to come back to is still being read keeps it.
func TestRefreshKeepsTheCommitBeingRestored(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.workspaceTab = sectionBranches
	a.resume = workspaceResume{workspacePosition: workspacePosition{BranchCommit: "wanted"}, branchCommitPending: true}
	a.branchCommits, a.selectedBranchCommit, a.branchCommitsBranch = nil, -1, "main"
	was := signSnapshot(a.snapshot)
	next := a.snapshot
	next.HeadHash = "moved"
	now := was
	now.refs = "moved"
	a.applyQuietSnapshot(next, was, now)
	if a.branchCommitsKeep != "wanted" {
		t.Fatalf("the refresh keeps %q", a.branchCommitsKeep)
	}
}

// Coming back never reads a long history again: a commit deeper than
// resumeDepth leaves the list at its top, with its first page alone.
func TestWorkspaceResumeStartsAtTheTopFromDeepInAList(t *testing.T) {
	for _, target := range []int{sectionHistory, sectionGraph, sectionBranches} {
		for _, test := range []struct {
			row, first         int
			wantRow, wantFirst int
			keeps              bool
		}{
			{499, 490, 499, 490, true},
			{500, 490, 0, 0, false},
			{10000, 9990, 0, 0, false},
			{3, 10000, 0, 0, false}, // scrolled away from the chosen commit
		} {
			h := menuTestApp(t)
			a := h.app
			a.pathUserData = t.TempDir()
			y := 40.0
			saved := workspacePosition{Section: workspaceSectionIDs[target], Commit: "chosen", FirstCommit: "top", CommitFile: "a.txt", Row: test.row, FirstRow: test.first, DiffY: &y}
			if target == sectionBranches {
				saved.BranchCommit, saved.BranchCommitRow, saved.BranchCommitFile = saved.Commit, saved.Row, saved.CommitFile
			}
			if err := writeWorkspaceData(a.workspaceDataPath("position"), saved); err != nil {
				t.Fatal(err)
			}
			p := loadWorkspacePosition(a.pathUserData, a.session, a.snapshot, a.path)
			if !p.active || p.Row != test.wantRow || p.FirstRow != test.wantFirst || (p.Commit != "") != test.keeps || (p.CommitFile != "") != test.keeps || (p.DiffY != nil) != test.keeps {
				t.Errorf("%s, row %d from %d: came back to %+v", workspaceSections[target], test.row, test.first, p.workspacePosition)
			}
			if target == sectionBranches && ((p.BranchCommit != "") != test.keeps || p.BranchCommitRow != test.wantRow) {
				t.Errorf("row %d: the branch came back to %q at %d", test.row, p.BranchCommit, p.BranchCommitRow)
			}
			if limit := pageLimit(p.Row, p.FirstRow); limit > resumeDepth+repository.SnapshotCommitLimit || !test.keeps && limit != repository.SnapshotCommitLimit {
				t.Errorf("row %d reads %d commits", test.row, limit)
			}
		}
	}
}

func TestWorkspaceResumeDeepHistoryOpensOnTheNewestCommit(t *testing.T) {
	root := t.TempDir()
	var commits []repository.Commit
	for i := range 700 {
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
	a.commitList.Choose(620)
	a.commitList.ScrollTo(615, s.Start)
	h.refresh()
	reopenForResume(t, h)
	if first, _ := a.commitList.Visible(); a.workspaceTab != sectionHistory || a.selectedCommit != 0 || first != 0 {
		t.Fatalf("page %d opened on row %d with %d at the top", a.workspaceTab, a.selectedCommit, first)
	}
	if a.historyFilter.limit > repository.SnapshotCommitLimit {
		t.Fatalf("it read %d commits", a.historyFilter.limit)
	}
}

// What the last visit showed may be gone: the page then opens on the main
// branch, or on the branch checked out, at its newest commit.
func TestWorkspaceResumeWhenWhatWasOpenIsGone(t *testing.T) {
	root := t.TempDir()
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
	git("commit", "--allow-empty", "-qm", "base")
	git("commit", "--allow-empty", "-qm", "main tip")
	mainTip := git("rev-parse", "HEAD")
	git("checkout", "-qb", "work")
	git("commit", "--allow-empty", "-qm", "work one")
	git("commit", "--allow-empty", "-qm", "work two")
	workTip := git("rev-parse", "HEAD")
	gone := strings.Repeat("ab", 20)

	for _, test := range []struct {
		name   string
		saved  workspacePosition
		commit string
	}{
		{"branch", workspacePosition{Section: "branches", Branch: "deleted", BranchSearch: "deleted", BranchFilter: repository.CommitFilter{Author: "Nobody"},
			Commit: gone, Row: 3, BranchCommit: gone, BranchCommitRow: 3}, mainTip},
		{"remote branch", workspacePosition{Section: "branches", RemoteBranch: "origin/deleted", BranchCommit: gone, Commit: gone}, mainTip},
		{"commit of a branch", workspacePosition{Section: "branches", Branch: "work", BranchCommit: gone, BranchCommitRow: 2, Commit: gone, Row: 2}, workTip},
		{"history branch", workspacePosition{Section: "history", History: repository.CommitFilter{Branch: "deleted"}, GraphDefault: true, Commit: gone, Row: 2}, workTip},
		{"history base", workspacePosition{Section: "history", History: repository.CommitFilter{Branch: "work", Base: "deleted"}, GraphDefault: true}, workTip},
		{"graph branch", workspacePosition{Section: "graph", Graph: repository.CommitFilter{Branch: "deleted"}, HistoryDefault: true, Commit: gone}, workTip},
		{"history commit", workspacePosition{Section: "history", HistoryDefault: true, GraphDefault: true, Commit: gone, Row: 2, FirstRow: 2, FirstCommit: gone}, workTip},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newApp(repository.Opener{})
			a.pathUserData = quietTempDir(t)
			a.path = root
			a.settings.RestoreWorkspace = true
			h := &harness{app: a, updates: newUpdates()}
			a.update = h.updates.update
			h.tester = ui.NewTester(a.view, 1280, 800)
			defer h.tester.Close()
			defer a.shutdown()
			reopenForResume(t, h)
			file := a.workspaceDataPath("position")
			// The reopen writes where the page is; closed, it leaves the file.
			a.shutdown()
			if err := writeWorkspaceData(file, test.saved); err != nil {
				t.Fatal(err)
			}
			a.path = root
			reopenForResume(t, h)
			if got := workspaceSectionIDs[a.workspaceTab]; got != test.saved.Section {
				t.Fatalf("page = %s", got)
			}
			chosen := func() string {
				if a.workspaceTab == sectionBranches {
					return commitHashAt(a.branchCommits, a.selectedBranchCommit)
				}
				return commitHashAt(a.visibleCommits(), a.selectedCommit)
			}
			h.waitFor(t, "a commit", func() bool { return chosen() != "" })
			h.refresh()
			if got := chosen(); got != test.commit {
				t.Errorf("opened on %s, want %s", got, test.commit)
			}
			if a.workspaceTab == sectionBranches {
				if a.selectedBranchCommit != 0 || a.branchCommitsError != "" || a.branchSearch != "" || commitFilterNarrows(a.branchFilter) {
					t.Errorf("row %d, error %q, search %q, filter %+v", a.selectedBranchCommit, a.branchCommitsError, a.branchSearch, a.branchFilter)
				}
				return
			}
			first, _ := a.commitList.Visible()
			if q := a.commitQueryFor(a.workspaceTab); first != 0 || a.selectedCommit != 0 || q.err != "" || !q.defaulted || q.applied.Branch != "work" {
				t.Errorf("top %d, row %d, error %q, following %v %+v", first, a.selectedCommit, q.err, q.defaulted, q.applied)
			}
		})
	}
}

// Closing a repository before its lists were read keeps the place for next time.
func TestWorkspacePositionSurvivesAnEarlyClose(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.settings.RestoreWorkspace = true
	a.setWorkspaceTab(sectionHistory)
	a.historyFilter.matches = nil
	want := workspacePosition{Section: "history", Branch: "topic", BranchCommit: "b", BranchCommitRow: 4, Commit: "c", CommitFile: "f", Row: 7, FirstCommit: "d", FirstRow: 5}
	a.resume = workspaceResume{workspacePosition: want, active: true, branchPending: true, commitToken: a.historyFilter.token}
	if want := a.resume.commitToken; want == 0 {
		t.Fatal("no read to wait for")
	}
	a.saveWorkspacePosition()
	got := loadWorkspacePosition(a.pathUserData, a.session, a.snapshot, a.path)
	if got.Branch != "topic" || got.BranchCommit != "b" || got.BranchCommitRow != 4 || got.Commit != "c" || got.CommitFile != "f" || got.Row != 7 || got.FirstCommit != "d" || got.FirstRow != 5 {
		t.Fatalf("saved %+v", got.workspacePosition)
	}
}

// Rows of a list that let its newest commits go count from the list's top.
func TestWorkspacePositionCountsTheCommitsLetGo(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	a.settings.RestoreWorkspace = true
	a.setWorkspaceTab(sectionHistory)
	h.waitFor(t, "commits", func() bool { return len(a.historyFilter.matches) > 0 && !a.historyFilter.loading })
	a.commitList.Choose(0)
	a.historyFilter.base = 60_000
	a.saveWorkspacePosition()
	if got := loadWorkspacePosition(a.pathUserData, a.session, a.snapshot, a.path); !got.active || got.Commit != "" || got.Row != 0 {
		t.Fatalf("came back to %+v", got.workspacePosition)
	}
}

func TestMainBranchIndex(t *testing.T) {
	branches := []repository.Branch{{Name: "work", Head: true}, {Name: "main"}, {Name: "develop"}}
	remotes := []repository.Remote{{Name: "fork", DefaultBranch: "main"}, {Name: "origin", DefaultBranch: "develop"}}
	for _, test := range []struct {
		snapshot repository.Snapshot
		want     int
	}{
		{repository.Snapshot{Branches: branches, Remotes: remotes}, 2},
		{repository.Snapshot{Branches: branches}, 1},
		{repository.Snapshot{Branches: []repository.Branch{{Name: "topic"}, {Name: "work", Head: true}}}, 1},
		{repository.Snapshot{}, -1},
	} {
		if got := mainBranchIndex(test.snapshot); got != test.want {
			t.Errorf("%+v: branch %d, want %d", test.snapshot, got, test.want)
		}
	}
}

// Each frame of an open is of the page it ends on: showing the start page until
// Git has named the repository reads as a jump.
func TestReopenNeverShowsAnotherPageFirst(t *testing.T) {
	root, data := t.TempDir(), quietTempDir(t)
	runGitIn(t, root, "init", "-q", "-b", "main")
	open := func() *harness {
		a := newApp(repository.Opener{})
		a.pathUserData, a.path = data, root
		a.settingsLoaded = true
		a.settings.RestoreWorkspace, a.settings.StartSection = true, workspaceSectionIDs[sectionOverview]
		h := &harness{app: a, updates: newUpdates()}
		a.update = h.updates.update
		h.tester = ui.NewTester(a.view, 1280, 800)
		return h
	}
	first := open()
	reopenForResume(t, first)
	first.app.setWorkspaceTab(sectionGraph)
	first.refresh()
	first.app.shutdown()
	first.tester.Close()

	h := open()
	defer h.tester.Close()
	defer h.app.shutdown()
	h.app.beginOpen()
	for h.app.state == stateLoading {
		if got := h.app.openingSection(h.app.openingPreview); got != sectionGraph {
			t.Fatalf("shows %s while it opens", workspaceSectionIDs[got])
		}
		h.updates.waitForUpdate(t)
	}
	if h.app.state != stateReady || h.app.workspaceTab != sectionGraph {
		t.Fatalf("opened in state %v on page %d", h.app.state, h.app.workspaceTab)
	}
}
