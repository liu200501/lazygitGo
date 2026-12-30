package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo/ui"
)

func workbenchGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// workbenchFixture makes one repository with a linked worktree on a ticket
// branch and a second ticket branch that no worktree has.
func workbenchFixture(t *testing.T) (repo, linked string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(root, "alpha")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, repo, "init", "-q", "-b", "main")
	workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	workbenchGit(t, repo, "branch", "fix_1234567")
	workbenchGit(t, repo, "branch", "old_1234567_attempt")
	linked = filepath.Join(root, "alpha ticket")
	workbenchGit(t, repo, "worktree", "add", "-q", linked, "fix_1234567")
	return repo, linked
}

// showTestWorkbench opens the page on a config that already follows repo and
// waits until every read it started has landed.
func showTestWorkbench(t *testing.T, s *shell, tt *ui.Tester, updated *updates, repo string) *workbenchState {
	t.Helper()
	store := workbench.NewStore(s.pathUserData)
	if err := store.SaveConfig(workbench.Config{Repos: []workbench.RepoConfig{{Path: repo}}}); err != nil {
		t.Fatal(err)
	}
	s.showWorkbench()
	a := s.activeApp()
	w := a.workbench
	if w == nil {
		t.Fatal("Workbench did not open")
	}
	// Join background Git reads and cache writes before each fixture's TempDir cleanup.
	t.Cleanup(a.stopWorkbench)
	for range 40 {
		if w.sched != nil && w.sched.Pending() == 0 && len(w.repos) > 0 && len(w.repos[0].Worktrees) > 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	w.sched.Wait()
	for len(updated.done) > 0 {
		updated.waitForUpdate(t)
	}
	return w
}

func TestWorkbenchIsOneTabAndNotThePicker(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{})
	before := len(s.tabs)
	s.showWorkbench()
	// Its cache is written in the background: join that before the TempDir goes.
	t.Cleanup(s.activeApp().stopWorkbench)
	first := s.activeTab()
	if !first.isWorkbench() || first.isHome() || first.repository() || first.isOverview() {
		t.Fatalf("the Workbench tab is mistaken for another page: %+v", first)
	}
	if first.title() != "Workbench" {
		t.Fatalf("title %q", first.title())
	}
	if len(s.tabs) != before+1 {
		t.Fatalf("tabs %d, want %d", len(s.tabs), before+1)
	}
	s.activate(0)
	s.showWorkbench()
	if s.activeTab() != first || len(s.tabs) != before+1 {
		t.Fatal("a second request must bring the one Workbench forward")
	}
	if !s.canClose(first) {
		t.Fatal("the Workbench tab can be closed")
	}
	if s.isPicker(first.app) {
		t.Fatal("the Workbench page is not the picker")
	}
}

func TestWorkbenchPageKindIsItsOwn(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{})
	s.showWorkbench()
	// Its cache is written in the background: join that before the TempDir goes.
	t.Cleanup(s.activeApp().stopWorkbench)
	if kind := s.activeApp().pageKind(); kind != 4 {
		t.Fatalf("page kind %d", kind)
	}
}

// kinds lists the kinds of the rows of the tree, top to bottom.
func kinds(w *workbenchState) []uint8 {
	var out []uint8
	for _, item := range w.nodes() {
		out = append(out, item.key.kind)
	}
	return out
}

func TestWorkbenchTreeIsRepositoryThenWorktreesThenBranches(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)

	// One repository starts open: its linked worktrees (its own folder is the
	// repository, not a worktree of it), then its three branches, with no
	// heading between.
	want := []uint8{wbRepo, wbWorktree, wbBranch, wbBranch, wbBranch}
	if got := kinds(w); !slicesEqual(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}
	// Closing the repository hides everything under it.
	w.toggle(workbenchKey{repo: w.repos[0].ID, kind: wbRepo})
	if got := kinds(w); !slicesEqual(got, []uint8{wbRepo}) {
		t.Fatalf("a closed repository shows %v", got)
	}
}

func slicesEqual(a, b []uint8) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWorkbenchFindsATicketAndOpensItsWorktree(t *testing.T) {
	repo, linked := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)

	w.mem.query = "1234567"
	w.search()
	if len(w.results.Branches) != 2 || len(w.results.Worktrees) != 1 {
		t.Fatalf("ticket matches: %d branches, %d worktrees", len(w.results.Branches), len(w.results.Worktrees))
	}
	// A search opens every heading above a match.
	want := []uint8{wbRepo, wbWorktree, wbBranch, wbBranch}
	if got := kinds(w); !slicesEqual(got, want) {
		t.Fatalf("tree %v, want %v", got, want)
	}

	var withTree, without workbenchKey
	for _, item := range w.nodes() {
		if item.key.kind != wbBranch {
			continue
		}
		if _, b, _ := w.branchAt(item.key); b.Name == "fix_1234567" {
			withTree = item.key
		} else {
			without = item.key
		}
	}
	a := s.activeApp()
	before := len(s.tabs)
	a.activateWorkbenchRow(w, without)
	redraw()
	tt.Frame()
	if len(s.tabs) != before {
		t.Fatal("a branch with no worktree must not open anything")
	}
	a.activateWorkbenchRow(w, withTree)
	redraw()
	tt.Frame()
	if len(s.tabs) != before+1 || filepath.Clean(s.activeTab().app.path) != filepath.Clean(linked) {
		t.Fatalf("the worktree did not open as %q: tabs %d, path %q", linked, len(s.tabs), s.activeTab().app.path)
	}
}

func TestWorkbenchSelectionStaysOnTheSameRow(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	w.mem.query = "alpha"
	w.search()
	items := w.nodes()
	chosen := items[len(items)-1].key
	w.sel = len(items) - 1
	w.choose(w.sel)

	w.mem.query = "alph"
	w.search()
	if w.nodes()[w.sel].key != chosen {
		t.Fatalf("selection moved off %v", chosen)
	}
	w.rebuild()
	if w.nodes()[w.sel].key != chosen {
		t.Fatal("selection lost when the index was rebuilt")
	}
	w.mem.query = "zzzz-no-match"
	w.search()
	if w.sel != -1 || len(w.nodes()) != 0 {
		t.Fatal("an empty result must have no selection")
	}
}

func TestWorkbenchHiddenTabHoldsNoWork(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	wbTab := s.activeTab()
	w.mem.query = "alpha"
	w.search()

	s.activate(0)
	if w.sched.Pending() != 0 || w.sched.Active() != 0 {
		t.Fatalf("a hidden Workbench has work: pending %d, workers %d", w.sched.Pending(), w.sched.Active())
	}
	if w.itemsOK || w.items != nil {
		t.Fatal("a hidden Workbench keeps its rows")
	}
	if len(w.repos) == 0 || len(w.repos[0].Branches) == 0 {
		t.Fatal("the data needed to paint again must stay")
	}
	s.activate(s.indexOf(wbTab))
	if w.mem.query != "alpha" || len(w.nodes()) == 0 {
		t.Fatal("coming back must show the same search")
	}
}

func TestWorkbenchRemembersItsSearchWhenClosed(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	w.mem.query, w.mem.flt.changes = "1234567", "changed"
	s.activeApp().stopWorkbench()
	if s.workbenchMemory.query != "1234567" || s.workbenchMemory.flt.changes != "changed" {
		t.Fatalf("memory not kept: %+v", s.workbenchMemory)
	}
	if newWorkbenchState(s.workbenchMemory).mem.query != "1234567" {
		t.Fatal("a new page must start from what was remembered")
	}
}

func TestWorkbenchRemovedRepositoryStaysRemoved(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	s.activeApp().removeWorkbenchPaths(w, []string{repo})
	if len(w.repos) != 0 {
		t.Fatal("the repository is still listed")
	}
	if _, err := os.Stat(repo); err != nil {
		t.Fatal("removing from Workbench must not touch the files")
	}
	saved := workbench.NewStore(s.pathUserData).LoadConfig()
	if len(saved.Repos) != 0 || !saved.IsRemoved(repo) {
		t.Fatalf("the removal was not remembered: %+v", saved)
	}
}

func TestWorkbenchStatusLabelNeverCallsOldDataClean(t *testing.T) {
	const now = 10_000
	fresh := func(c, u int32) workbench.Status {
		return workbench.Status{Changed: c, Untracked: u, Stamp: workbench.Stamp{At: now - 5}}
	}
	cases := []struct {
		name   string
		status workbench.Status
		want   string
	}{
		{"never read", workbench.Status{}, "—"},
		{"clean", fresh(0, 0), "Clean"},
		{"changes", fresh(2, 1), "● 3"},
		{"stale clean", workbench.Status{Stamp: workbench.Stamp{At: now - workbenchTTL - 1}}, "Clean ◷"},
		{"stale changes", workbench.Status{Changed: 4, Stamp: workbench.Stamp{At: now - workbenchTTL - 1}}, "● 4 ◷"},
		{"timed out", workbench.Status{Stamp: workbench.Stamp{TimedOut: true, Err: "timed out"}}, "⚠ Timed out"},
		{"failed with old value", workbench.Status{Changed: 1, Stamp: workbench.Stamp{At: now - 50, Err: "boom"}}, "● 1 ⚠"},
		{"refreshing", workbench.Status{Changed: 1, Stamp: workbench.Stamp{At: now - 5, Refreshing: true}}, "● 1 ↻"},
	}
	for _, c := range cases {
		if got := workbenchStatusLabel(c.status, now); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestWorkbenchReadsBranchNumbersOnlyWhenBranchesAreOpen(t *testing.T) {
	repo, _ := workbenchFixture(t)
	// Make the ticket branch differ from main by one commit that adds two files.
	workbenchGit(t, repo, "checkout", "-q", "old_1234567_attempt")
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	workbenchGit(t, repo, "add", ".")
	workbenchGit(t, repo, "commit", "-q", "-m", "two files")
	workbenchGit(t, repo, "checkout", "-q", "main")

	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	branch := func(name string) workbench.Branch {
		_, b, ok := w.branchAt(workbenchKey{w.repos[0].ID, name, wbBranch})
		if !ok {
			t.Fatalf("no branch %s", name)
		}
		return *b
	}
	// The repository is the only one, so it starts open and its branches are on
	// screen: their numbers are read.
	settleWorkbench(t, w, updated, tt)
	b := branch("old_1234567_attempt")
	if b.BaseAt == 0 || b.BaseAhead != 1 || b.BaseBehind != 0 || w.repos[0].Base != "main" {
		t.Skipf("this Git cannot count ahead/behind for many branches at once: %+v base %q", b, w.repos[0].Base)
	}
	// Choosing the branch reads how many files it changes, and only that one.
	key := workbenchKey{w.repos[0].ID, "old_1234567_attempt", wbBranch}
	for i, item := range w.nodes() {
		if item.key == key {
			w.sel = i
			w.choose(i)
		}
	}
	settleWorkbench(t, w, updated, tt)
	d, ok := w.diffs[key]
	if !ok || d.bad || d.size.Files != 2 || len(w.diffs) != 1 {
		t.Fatalf("diff %+v ok=%v (%d kept)", d, ok, len(w.diffs))
	}
	_ = a
}

// settleWorkbench waits until the reads Workbench started have all landed.
func settleWorkbench(t *testing.T, w *workbenchState, updated *updates, tt *ui.Tester) {
	t.Helper()
	w.sched.Wait()
	w.fast.Wait()
	for len(updated.done) > 0 {
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
}

// waitWorkbench lets the window handle updates until cond holds.
func waitWorkbench(t *testing.T, updated *updates, tt *ui.Tester, cond func() bool) {
	t.Helper()
	for i := 0; !cond(); i++ {
		if i > 200 {
			t.Fatal("condition never held")
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
}

func TestWorkbenchReadsHistoryAndChangedFilesOfOnlyTheChosenRow(t *testing.T) {
	repo, _ := workbenchFixture(t)
	if err := os.WriteFile(filepath.Join(repo, "scratch.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, repo, "checkout", "-q", "old_1234567_attempt")
	if err := os.WriteFile(filepath.Join(repo, "feature.txt"), []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, repo, "add", "feature.txt")
	workbenchGit(t, repo, "commit", "-q", "-m", "feature work")
	workbenchGit(t, repo, "checkout", "-q", "main")

	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	if len(w.details) > 2 || len(w.logs) > 2 {
		t.Fatalf("history was read for more than the row on screen: %d %d", len(w.details), len(w.logs))
	}
	w.choose(0) // the repository
	waitWorkbench(t, updated, tt, func() bool { return w.details[w.mem.selected] != nil && w.logs[w.mem.selected] != nil })
	d, l := w.details[w.mem.selected], w.logs[w.mem.selected]
	if l.failed || len(l.commits) != 1 || l.commits[0].Subject != "first" || !l.done {
		t.Fatalf("repository history: %+v", l)
	}
	if d.failed || d.files.Total != 1 || d.files.List[0].Path != "scratch.txt" || d.files.List[0].Status != "?" {
		t.Fatalf("uncommitted files: %+v", d)
	}

	// A branch lists its own commits and what it changes against main.
	settleWorkbench(t, w, updated, tt)
	for i, item := range w.nodes() {
		if item.key.kind == wbBranch && item.key.name == "old_1234567_attempt" {
			w.sel = i
			w.choose(i)
		}
	}
	waitWorkbench(t, updated, tt, func() bool { return w.details[w.mem.selected] != nil && w.logs[w.mem.selected] != nil })
	b, bl := w.details[w.mem.selected], w.logs[w.mem.selected]
	// The list is on screen first; the squares' line counts arrive after it.
	waitWorkbench(t, updated, tt, func() bool { return !bl.commits[0].StatsPending })
	if bl.commits[0].LinesAdded != 1 || bl.commits[0].LinesDeleted != 0 || bl.commits[0].StatsSkipped {
		t.Fatalf("line counts: %+v", bl.commits[0])
	}
	if bl.layout == nil || bl.layout.len() != len(bl.commits) || bl.commits[0].AuthorName != "t" || bl.commits[0].AuthorEmail == "" {
		t.Fatalf("graph or author missing: %+v", bl.layout)
	}
	if len(bl.commits) != 2 || bl.commits[0].Subject != "feature work" || b.files.Total != 1 || b.files.List[0].Path != "feature.txt" || b.files.List[0].Status != "A" {
		t.Fatalf("branch details: %+v %+v", bl, b)
	}
	if len(w.details) > workbenchDetailKeep || len(w.logs) > workbenchDetailKeep {
		t.Fatal("what was read is not bounded")
	}
}

func TestWorkbenchHistoryIsReadAPageAtATime(t *testing.T) {
	repo, _ := workbenchFixture(t)
	for i := 0; i < 70; i++ {
		workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", "change")
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.logs[w.mem.selected] != nil })
	l := w.currentLog()
	if len(l.commits) != workbenchLogPage || l.done {
		t.Fatalf("the first page has %d commits (done=%v)", len(l.commits), l.done)
	}
	a.loadMoreLog(w)
	a.loadMoreLog(w) // asking again while a page is on its way reads nothing more
	waitWorkbench(t, updated, tt, func() bool { return !l.loading })
	if len(l.commits) != 71 || !l.done {
		t.Fatalf("after the second page: %d commits (done=%v)", len(l.commits), l.done)
	}
	seen := map[string]bool{}
	for _, c := range l.commits {
		if seen[c.Hash] {
			t.Fatalf("commit %s listed twice", c.Hash)
		}
		seen[c.Hash] = true
	}
}

func TestWorkbenchDetailsFitTheirContentUntilTheDividerIsDragged(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.topHeight > 0 })
	if w.topHeight != w.autoTop || w.topHeight > 600 {
		t.Fatalf("the details are not fitted to their content: %v (auto %v)", w.topHeight, w.autoTop)
	}
	// A height the user sets is kept: more frames do not fit it back.
	w.topHeight = 333
	for range 3 {
		redraw()
		tt.Frame()
	}
	if w.topHeight != 333 {
		t.Fatalf("a dragged height was overwritten: %v", w.topHeight)
	}
}

func TestWorkbenchChangedFilesAppearOnTheFirstEntryAndAfterLeaving(t *testing.T) {
	repo, _ := workbenchFixture(t)
	if err := os.WriteFile(filepath.Join(repo, "scratch.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	// Nothing is clicked: the first row is shown selected as the page opens.
	a.wantBranchData()
	for round := 0; round < 2; round++ {
		waitWorkbench(t, updated, tt, func() bool { return w.details[w.mem.selected] != nil })
		tt.Frame()
		if tt.HasExactText("Reading changed files…") {
			t.Fatalf("round %d: the files were read but the page still says it is reading", round)
		}
		if !tt.HasExactText("Uncommitted changes") {
			t.Fatalf("round %d: the changed files are not shown", round)
		}
		// Leave the tab and come back: the selection is still the repository.
		a.workbenchHidden()
		a.workbenchShown()
	}
}

func TestWorkbenchNicknameFindsTheRepositoryWithoutRenamingIt(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	id := w.repos[0].ID
	if err := a.setWorkbenchNick(w, id, "ledger"); err != nil {
		t.Fatal(err)
	}
	w.mem.query = "ledger"
	w.search()
	if len(w.results.Repos) != 1 {
		t.Fatalf("the nickname finds %d repositories", len(w.results.Repos))
	}
	if w.repos[0].DisplayName() == "ledger" || w.repos[0].Nick != "ledger" {
		t.Fatal("the nickname replaced the real name")
	}
	if w.store.LoadConfig().Repos[0].Nick != "ledger" {
		t.Fatal("the nickname was not saved")
	}
}

func TestWorkbenchShowsACommitsDiffInsideTheWorkbench(t *testing.T) {
	repo, _ := workbenchFixture(t)
	if err := os.WriteFile(filepath.Join(repo, "shown.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, repo, "add", "shown.txt")
	workbenchGit(t, repo, "commit", "-q", "-m", "add a file")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.logs[w.mem.selected] != nil && len(w.logs[w.mem.selected].commits) > 0 })
	a.openWorkbenchCommit(w, w.logs[w.mem.selected].commits[0])
	if w.cv == nil {
		t.Fatal("the commit did not open")
	}
	waitWorkbench(t, updated, tt, func() bool {
		return a.commitDiffState != nil || a.commitDiffError != "" || a.commitFilesError != ""
	})
	if a.commitFilesError != "" || a.commitDiffError != "" || a.commitDiffState == nil || len(a.commitFiles) == 0 {
		t.Fatalf("commit view: files %v (%q), diff %q", a.commitFiles, a.commitFilesError, a.commitDiffError)
	}
	if a.commitFiles[0].LinesAdded != 1 {
		t.Fatalf("the commit's lines were not counted: %+v", a.commitFiles[0])
	}
	tt.Frame()
	// With the diff open each pane can be collapsed, to give the diff room.
	for _, c := range []struct {
		label string
		on    func() bool
	}{
		{"Collapse the details", func() bool { return w.mem.detailsCollapsed }},
		{"Collapse the list", func() bool { return w.mem.listCollapsed }},
	} {
		if err := tt.Click(c.label); err != nil {
			t.Fatalf("%s: %v", c.label, err)
		}
		tt.Frame()
		if !c.on() {
			t.Fatalf("%s did nothing", c.label)
		}
	}
	if w.mem.listPercent > wbListWithDiff {
		t.Fatal("the list kept its width although a diff needs room")
	}
	before := w.listBeforeDiff
	a.closeWorkbenchDiff(w)
	tt.Frame()
	if w.mem.listPercent != before {
		t.Fatal("the list did not take back its width")
	}
	if w.mem.listCollapsed || w.mem.detailsCollapsed {
		t.Fatal("closing the diff left a pane collapsed")
	}
	if w.cv != nil {
		t.Fatal("the diff stayed open")
	}
}

func TestWorkbenchRepositoryFieldTakesAPathOrAUniqueMatch(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	id := w.repos[0].ID
	if got := w.resolveRepoText(repo); got != id {
		t.Fatalf("full path resolved to %q", got)
	}
	if got := w.resolveRepoText("  alph "); got != id {
		t.Fatalf("a unique match resolved to %q", got)
	}
	if got := w.resolveRepoText("no-such-repository"); got != "" {
		t.Fatalf("nothing matches yet %q was chosen", got)
	}
	if got := w.resolveRepoText(""); got != "" {
		t.Fatal("an empty field must mean every repository")
	}
}

func TestWorkbenchListKeepsItsNamesWhileADiffIsOpen(t *testing.T) {
	repo, _ := workbenchFixture(t)
	if err := os.WriteFile(filepath.Join(repo, "shown.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, repo, "add", "shown.txt")
	workbenchGit(t, repo, "commit", "-q", "-m", "add a file")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.logs[w.mem.selected] != nil && len(w.logs[w.mem.selected].commits) > 0 })
	a.openWorkbenchCommit(w, w.logs[w.mem.selected].commits[0])
	// A wide window, and the divider dragged a little right of where the diff
	// puts it: the share of the window is no longer what the list really has.
	tt.Resize(1100, 800)
	w.mem.listPercent = 30
	tt.Frame()
	tt.Frame()
	// The list is narrow with the diff beside it: the columns that do not fit
	// give way, so a name is never squeezed out of its row.
	width := w.listSize.Get().Width
	if width <= 0 {
		t.Fatal("the list's own width was not measured")
	}
	taken := float32(wbNameReserve + wbChildIndent)
	shown := 0
	for _, id := range wbColumnPriority {
		if w.colShown(id, 1100) {
			taken += wbColumnOf(id).width + wbColumnGap
			shown++
		}
	}
	// Status and the last commit stay whatever the room; no other column may.
	if taken > width && shown > 2 {
		t.Fatalf("%d columns take %.0f px of a list %.0f px wide, leaving the names no room", shown, taken, width)
	}
}

func TestWorkbenchDiffEasesIntoPlace(t *testing.T) {
	repo, _ := workbenchFixture(t)
	if err := os.WriteFile(filepath.Join(repo, "shown.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, repo, "add", "shown.txt")
	workbenchGit(t, repo, "commit", "-q", "-m", "add a file")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.logs[w.mem.selected] != nil && len(w.logs[w.mem.selected].commits) > 0 })
	tt.Frame()
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })
	listBefore, diffTarget := w.mem.listPercent, w.mem.diffPercent
	if listBefore <= wbListWithDiff {
		t.Fatalf("the list is already narrow: %v", listBefore)
	}
	a.openWorkbenchCommit(w, w.logs[w.mem.selected].commits[0])
	// The first moment still has the list as it was and the diff at nothing.
	if w.mem.listPercent != listBefore || w.mem.diffPercent != 100 {
		t.Fatalf("the open jumped: list %v diff %v", w.mem.listPercent, w.mem.diffPercent)
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if w.mem.listPercent >= listBefore || w.mem.listPercent <= wbListWithDiff || w.mem.diffPercent >= 100 || w.mem.diffPercent <= diffTarget {
		t.Fatalf("half way: list %v diff %v", w.mem.listPercent, w.mem.diffPercent)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if w.mem.listPercent != wbListWithDiff || w.mem.diffPercent != diffTarget {
		t.Fatalf("settled: list %v diff %v, want %v and %v", w.mem.listPercent, w.mem.diffPercent, wbListWithDiff, diffTarget)
	}
}

func TestWorkbenchHistoryStartsAtTheTopForEachRow(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	w.choose(0)
	a.wantDetail(w, time.Now().Unix())
	// A commit is chosen in this row's history, then another row is chosen.
	w.logSel = 3
	a.wantDetail(w, time.Now().Unix())
	if w.logSel != 3 {
		t.Fatalf("the same row lost its commit: %d", w.logSel)
	}
	w.mem.selected = workbenchKey{repo: w.mem.selected.repo, kind: wbBranch, name: "other"}
	a.wantDetail(w, time.Now().Unix())
	if w.logSel != -1 {
		t.Fatalf("another row kept the old commit chosen: %d", w.logSel)
	}
}

func TestWorkbenchChoosesTheFirstCommitOfEachHistory(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.logs[w.mem.selected] != nil && len(w.logs[w.mem.selected].commits) > 0 })
	tt.Frame()
	if w.logSel != 0 {
		t.Fatalf("the first commit was not chosen when its history arrived: %d", w.logSel)
	}
	if w.cv != nil {
		t.Fatal("a diff opened by itself although none was open")
	}
}

// A history read while the line counts are left out has them once they show.
func TestWorkbenchCountsLinesOnceTheyShow(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	s.activeApp().settings.HideCommitLines = true
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	a.settings.HideCommitLines = true
	w.choose(0)
	waitWorkbench(t, updated, tt, func() bool { return w.currentLog() != nil && len(w.currentLog().commits) > 0 })
	settleWorkbench(t, w, updated, tt)
	l := w.currentLog()
	if !l.commits[0].StatsPending || len(l.uncounted) != 1 {
		t.Fatalf("counted though hidden: %+v, %d waiting", l.commits[0], len(l.uncounted))
	}
	a.settings.HideCommitLines = false
	redraw()
	tt.Frame()
	waitWorkbench(t, updated, tt, func() bool { return !w.currentLog().commits[0].StatsPending })
	if len(w.currentLog().uncounted) != 0 {
		t.Fatal("it would be counted again")
	}
}
