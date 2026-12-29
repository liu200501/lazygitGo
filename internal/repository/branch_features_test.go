package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func headName(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
}

func TestBackupBranchCopiesWithoutCheckoutAndRefusesConflicts(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	backup := session.(BranchBackupSession)
	tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "main"))

	if err := backup.BackupBranch(ctx, "main", "backup/main"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/backup/main")); got != tip {
		t.Fatalf("backup tip = %s, want %s", got, tip)
	}
	if head := headName(t, dir); head != "main" {
		t.Fatalf("HEAD moved to %s", head)
	}
	if upstream := exec.Command("git", "-C", dir, "rev-parse", "backup/main@{upstream}"); upstream.Run() == nil {
		t.Fatal("backup branch must not track anything")
	}
	for name, want := range map[string]string{
		"backup/main": "already exists",
		"backup":      "", // folder clash: git itself refuses
		"bad name":    "not a valid branch name",
		"-x":          "not a valid branch name",
	} {
		err := backup.BackupBranch(ctx, "main", name)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("BackupBranch(%q) error = %v, want %q", name, err, want)
		}
	}
	if err := backup.BackupBranch(ctx, "missing", "backup/missing"); err == nil || !strings.Contains(err.Error(), "not a local branch") {
		t.Fatalf("missing source error = %v", err)
	}
}

func TestAddBranchStaysOnTheCurrentBranch(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	adder := session.(BranchBackupSession)
	first := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "branch", "other")
	runGit(t, dir, "commit", "--allow-empty", "-m", "second")
	second := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	// A tag with a branch's name does not stand in for the branch.
	runGit(t, dir, "tag", "other", second)
	if err := os.WriteFile(filepath.Join(dir, "unsaved.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	status := gitOutput(t, dir, "status", "--porcelain")
	for _, test := range []struct{ name, base, want string }{
		{"from-branch", "other", first}, {"from-commit", first, first}, {"from-head", "", second},
	} {
		if err := adder.AddBranch(ctx, test.name, test.base); err != nil {
			t.Fatalf("AddBranch(%q, %q): %v", test.name, test.base, err)
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/"+test.name)); got != test.want {
			t.Errorf("%s starts at %s, want %s", test.name, got, test.want)
		}
	}
	if head := headName(t, dir); head != "main" {
		t.Fatalf("HEAD moved to %s", head)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != status {
		t.Fatalf("the working tree changed: %q, was %q", got, status)
	}
	if err := adder.AddBranch(ctx, "from-head", "other"); err == nil || !strings.Contains(err.Error(), "create branch: a branch named") {
		t.Fatalf("existing name error = %v", err)
	}
	if err := adder.AddBranch(ctx, "lost", "missing"); err == nil || !strings.Contains(err.Error(), "not a branch or a commit") {
		t.Fatalf("missing base error = %v", err)
	}
}

// An ignored file whose name is not a portable recovery path used to make every
// journaled branch action fail.
func TestBackupAndDeleteBranchSurviveAnIgnoredNonPortableFile(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".gitignore")
	runGit(t, dir, "commit", "-m", "ignore")
	if err := os.WriteFile(filepath.Join(dir, `amqp\api.d`), []byte("x"), 0o600); err != nil {
		t.Skip("filesystem cannot hold a backslash in a name")
	}
	if err := session.(BranchBackupSession).BackupBranch(ctx, "main", "backup/main"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "backup/main"))
	if err := session.DeleteBranch(ctx, "backup/main", true); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if exec.Command("git", "-C", dir, "show-ref", "--verify", "--quiet", "refs/heads/backup/main").Run() == nil {
		t.Fatal("branch still exists")
	}
	record := onlyOperation(t, session)
	if record.Kind != OperationBranchDelete || record.Snapshot != nil || record.BeforeState != "" || record.AfterState != "" {
		t.Fatalf("branch delete should be a ref-only record, got %#v", record)
	}
	// The worktree changes before the undo; recreating a branch does not care.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.UndoOperation(ctx, record.ID); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/backup/main")); got != tip {
		t.Fatalf("recreated branch = %s, want %s", got, tip)
	}
}

func TestBranchUnmergedMatchesWhatBranchDeleteRefuses(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	checker := session.(BranchMergeSession)
	runGit(t, dir, "checkout", "-b", "feature")
	writeHistoryCommit(t, dir, "f.txt", "f", "feature work")
	runGit(t, dir, "checkout", "main")

	unmerged, err := checker.BranchUnmerged(ctx, "feature")
	if err != nil || !unmerged {
		t.Fatalf("BranchUnmerged = %v, %v; want true", unmerged, err)
	}
	if err := session.DeleteBranch(ctx, "feature", false); err == nil || !strings.Contains(err.Error(), "not fully merged") {
		t.Fatalf("plain delete error = %v", err)
	}
	runGit(t, dir, "merge", "--no-edit", "feature")
	unmerged, err = checker.BranchUnmerged(ctx, "feature")
	if err != nil || unmerged {
		t.Fatalf("after merge BranchUnmerged = %v, %v; want false", unmerged, err)
	}
	if err := session.DeleteBranch(ctx, "feature", false); err != nil {
		t.Fatalf("merged delete: %v", err)
	}
	if _, err := checker.BranchUnmerged(ctx, "nope"); err == nil {
		t.Fatal("a missing branch must be an error")
	}
}

// remoteFixture is a clone with an origin holding main and feature.
func remoteFixture(t *testing.T) (dir string, session FullSession) {
	t.Helper()
	dir, session = recoveryRepository(t)
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, dir, "init", "--bare", "--initial-branch=main", bare)
	runGit(t, dir, "remote", "add", "origin", bare)
	runGit(t, dir, "checkout", "-b", "feature")
	writeHistoryCommit(t, dir, "f.txt", "one", "feature one")
	runGit(t, dir, "push", "-u", "origin", "main", "feature")
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "branch", "-D", "feature")
	return dir, session
}

func TestFetchRemoteBranchToLocalCreatesAndFastForwardsWithoutCheckout(t *testing.T) {
	t.Parallel()
	dir, session := remoteFixture(t)
	ctx := context.Background()
	fetcher := session.(RemoteBranchFetchSession)

	if err := fetcher.FetchRemoteBranchToLocal(ctx, "origin", "feature"); err != nil {
		t.Fatal(err)
	}
	remoteTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/feature"))
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature")); got != remoteTip {
		t.Fatalf("local feature = %s, want %s", got, remoteTip)
	}
	if head := headName(t, dir); head != "main" {
		t.Fatalf("HEAD moved to %s", head)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "--abbrev-ref", "feature@{upstream}")); got != "origin/feature" {
		t.Fatalf("upstream = %q", got)
	}

	// The remote moves on; a plain fast-forward brings the local branch along.
	runGit(t, dir, "checkout", "feature")
	writeHistoryCommit(t, dir, "f.txt", "two", "feature two")
	runGit(t, dir, "push", "origin", "feature")
	newTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature"))
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "branch", "-f", "feature", remoteTip)
	if err := fetcher.FetchRemoteBranchToLocal(ctx, "origin", "feature"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature")); got != newTip {
		t.Fatalf("fast-forwarded feature = %s, want %s", got, newTip)
	}

	// A local branch with commits of its own is never overwritten.
	runGit(t, dir, "checkout", "feature")
	writeHistoryCommit(t, dir, "g.txt", "local", "local only")
	localTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature"))
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "push", "-f", "origin", remoteTip+":refs/heads/feature")
	if err := fetcher.FetchRemoteBranchToLocal(ctx, "origin", "feature"); err == nil {
		t.Fatal("a diverged local branch must refuse the update")
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature")); got != localTip {
		t.Fatalf("local commits were lost: %s != %s", got, localTip)
	}

	// The checked-out branch is pulled, not fetched over.
	if err := fetcher.FetchRemoteBranchToLocal(ctx, "origin", "main"); err == nil || !strings.Contains(err.Error(), "checked-out") {
		t.Fatalf("checked-out branch error = %v", err)
	}
	if err := fetcher.FetchRemoteBranchToLocal(ctx, "", "x"); err == nil {
		t.Fatal("an empty remote must be an error")
	}
}

func TestFetchAndCheckoutRemoteBranchCreatesOrFastForwardsTheLocalBranch(t *testing.T) {
	t.Parallel()
	dir, session := remoteFixture(t)
	ctx := context.Background()
	fetcher := session.(RemoteBranchFetchSession)
	remoteTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/feature"))

	if err := fetcher.FetchAndCheckoutRemoteBranch(ctx, "origin", "feature"); err != nil {
		t.Fatal(err)
	}
	if head := headName(t, dir); head != "feature" {
		t.Fatalf("HEAD = %s, want feature", head)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "--abbrev-ref", "feature@{upstream}")); got != "origin/feature" {
		t.Fatalf("upstream = %q", got)
	}

	// An existing local branch behind the remote is checked out and fast-forwarded.
	writeHistoryCommit(t, dir, "f.txt", "two", "feature two")
	runGit(t, dir, "push", "origin", "feature")
	newTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature"))
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "branch", "-f", "feature", remoteTip)
	if err := fetcher.FetchAndCheckoutRemoteBranch(ctx, "origin", "feature"); err != nil {
		t.Fatal(err)
	}
	if head := headName(t, dir); head != "feature" {
		t.Fatalf("HEAD = %s, want feature", head)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "feature")); got != newTip {
		t.Fatalf("feature = %s, want fast-forward to %s", got, newTip)
	}
}

func TestCoreSnapshotCarriesTheCurrentBranchCounts(t *testing.T) {
	t.Parallel()
	dir, session := remoteFixture(t)
	ctx := context.Background()
	progressive := session.(ProgressiveSession)

	core, err := progressive.CoreSnapshot(ctx)
	if err != nil || core.HeadBranch == nil {
		t.Fatalf("HeadBranch = %#v, %v", core.HeadBranch, err)
	}
	if b := core.HeadBranch; b.Name != "main" || !b.Head || b.Ahead != "0" || b.Behind != "0" || b.UpstreamRemote != "origin" || b.UpstreamBranch != "main" {
		t.Fatalf("in-sync main = %#v", b)
	}
	writeHistoryCommit(t, dir, "m.txt", "m", "main ahead")
	core, _ = progressive.CoreSnapshot(ctx)
	if b := core.HeadBranch; b.Ahead != "1" || b.Behind != "0" {
		t.Fatalf("one ahead = %#v", b)
	}
	runGit(t, dir, "branch", "solo")
	runGit(t, dir, "checkout", "solo")
	core, _ = progressive.CoreSnapshot(ctx)
	if b := core.HeadBranch; b.Name != "solo" || b.Ahead != "?" || b.Behind != "?" || b.UpstreamRemote != "" {
		t.Fatalf("no upstream must report unknown counts, got %#v", b)
	}
	// The branch-list counts and the quick ones must agree.
	runGit(t, dir, "checkout", "main")
	full, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	core, _ = progressive.CoreSnapshot(ctx)
	for _, b := range full.Branches {
		if b.Head && (b.Ahead != core.HeadBranch.Ahead || b.Behind != core.HeadBranch.Behind) {
			t.Fatalf("list says %s/%s, header says %s/%s", b.Ahead, b.Behind, core.HeadBranch.Ahead, core.HeadBranch.Behind)
		}
	}
	runGit(t, dir, "checkout", "--detach")
	if core, _ = progressive.CoreSnapshot(ctx); core.HeadBranch != nil {
		t.Fatalf("a detached HEAD has no branch counts: %#v", core.HeadBranch)
	}
}

func TestWorktreeStateCommitWorksWithoutGitLFSAndMatchesTheWorktree(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	if runtime.GOOS == "windows" {
		t.Skip("Git for Windows ships git-lfs beside itself, so it cannot be taken away")
	}
	dir, session := recoveryRepository(t)
	// A PATH that holds git and nothing else, so git-lfs is not found even on a
	// machine that has it.
	bin := t.TempDir()
	if err := os.Symlink(gitPath, filepath.Join(bin, "git")); err != nil {
		t.Skip("cannot link git: " + err.Error())
	}
	t.Setenv("PATH", bin)
	if _, err := exec.LookPath("git-lfs"); err == nil {
		t.Fatal("git-lfs is still reachable")
	}
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.bin filter=lfs diff=lfs merge=lfs -text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "config", "filter.lfs.clean", "git-lfs clean -- %f")
	runGit(t, dir, "config", "filter.lfs.process", "git-lfs filter-process")
	runGit(t, dir, "config", "filter.lfs.required", "true")
	runGit(t, dir, "add", ".gitattributes")
	runGit(t, dir, "commit", "-m", "attributes")
	for name, body := range map[string]string{"big.bin": "binary", "a.txt": "edited\n", "untracked.txt": "new\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state, err := session.(interface {
		WorktreeStateCommit(context.Context, string) (string, error)
	}).WorktreeStateCommit(ctx, dir)
	if err != nil {
		t.Fatalf("WorktreeStateCommit: %v", err)
	}
	if got := gitOutput(t, dir, "show", state+":a.txt"); got != "edited\n" {
		t.Fatalf("a.txt in the state commit = %q", got)
	}
	if got := gitOutput(t, dir, "show", state+":untracked.txt"); got != "new\n" {
		t.Fatalf("untracked.txt in the state commit = %q", got)
	}
	// The real index is untouched: nothing was staged by the snapshot.
	if staged := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); staged != "" {
		t.Fatalf("snapshot staged files: %q", staged)
	}
}

// Backing up the branch you are on lists a stash with every change in the
// working tree, and leaves the working tree and index exactly as they were.
func TestSaveChangesCopyStashesEverythingAndTouchesNothing(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	backup := session.(BranchBackupSession)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".gitignore")
	runGit(t, dir, "commit", "-m", "ignore")
	write("tracked.txt", "one\n")
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "tracked")

	if saved, err := backup.SaveChangesCopy(ctx, "backup/main (uncommitted changes)"); err != nil || saved {
		t.Fatalf("a clean tree saved=%v err=%v", saved, err)
	}

	write("tracked.txt", "one\ntwo\n") // unstaged
	write("staged.txt", "staged\n")
	runGit(t, dir, "add", "staged.txt") // staged
	write("fresh.txt", "fresh\n")       // untracked
	// A backslash is part of the name everywhere but Windows, where it
	// separates folders.
	if runtime.GOOS != "windows" {
		write(".librabbitmq\\amqp_api.d", "ignored\n")
	}
	before := gitOutput(t, dir, "status", "--porcelain=v1", "--untracked-files=all")

	saved, err := backup.SaveChangesCopy(ctx, "backup/main (uncommitted changes)")
	if err != nil || !saved {
		t.Fatalf("saved=%v err=%v", saved, err)
	}
	if after := gitOutput(t, dir, "status", "--porcelain=v1", "--untracked-files=all"); after != before {
		t.Fatalf("the working tree changed:\nbefore %q\nafter  %q", before, after)
	}
	if list := gitOutput(t, dir, "stash", "list"); !strings.Contains(list, "backup/main (uncommitted changes)") {
		t.Fatalf("stash list = %q", list)
	}
	// The stash holds the tracked change, the staged file and the untracked one.
	if got := gitOutput(t, dir, "show", "stash@{0}:tracked.txt"); got != "one\ntwo\n" {
		t.Fatalf("stashed tracked.txt = %q", got)
	}
	if got := gitOutput(t, dir, "show", "stash@{0}:staged.txt"); got != "staged\n" {
		t.Fatalf("stashed staged.txt = %q", got)
	}
	if got := gitOutput(t, dir, "show", "stash@{0}^3:fresh.txt"); got != "fresh\n" {
		t.Fatalf("stashed untracked fresh.txt = %q", got)
	}
	if out, err := exec.Command("git", "-C", dir, "show", "stash@{0}^3:.librabbitmq\\amqp_api.d").CombinedOutput(); err == nil {
		t.Fatalf("an ignored file was stashed: %s", out)
	}
}

// An ignored file whose name recovery cannot record must not stop a journaled
// action such as dropping a stash.
func TestDropStashSurvivesAnIgnoredNonPortableFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a Windows file name cannot hold a backslash")
	}
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".gitignore")
	runGit(t, dir, "commit", "-m", "ignore")
	if err := os.WriteFile(filepath.Join(dir, ".librabbitmq\\amqp_api.d"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("w\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stashes := session.(StashSession)
	if err := stashes.StashChanges(ctx, "to drop", true); err != nil {
		t.Fatal(err)
	}
	if err := stashes.DropStash(ctx, 0); err != nil {
		t.Fatalf("DropStash: %v", err)
	}
	if list := gitOutput(t, dir, "stash", "list"); strings.TrimSpace(list) != "" {
		t.Fatalf("the stash is still listed: %q", list)
	}
}

// A commit's line counts are read apart from its file list, give the same
// numbers, and stop when their context is cancelled.
func TestCommitFileStatsMatchTheListAndStopWhenCancelled(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	if err := os.WriteFile(filepath.Join(dir, "counted.txt"), []byte("a\nb\nc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "counted.txt")
	runGit(t, dir, "commit", "-m", "counted")
	history := session.(HistorySession)
	commits, err := session.(interface {
		SearchCommits(context.Context, CommitFilter) ([]Commit, error)
	}).SearchCommits(context.Background(), CommitFilter{Limit: 1})
	if err != nil || len(commits) != 1 {
		t.Fatalf("commits=%v err=%v", commits, err)
	}
	bare, err := history.CommitFilesWithoutStats(context.Background(), commits[0])
	if err != nil || len(bare) != 1 || bare[0].LinesAdded != 0 {
		t.Fatalf("the list without stats = %+v err=%v", bare, err)
	}
	counts, err := session.(CommitStatsSession).CommitFileStats(context.Background(), commits[0])
	if err != nil || counts["counted.txt"] != (CommitLineCount{Added: 3}) {
		t.Fatalf("counts = %+v err=%v", counts, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.(CommitStatsSession).CommitFileStats(cancelled, commits[0]); err == nil {
		t.Fatal("a cancelled count still ran")
	}
}

// A backslash is an ordinary file-name character on Unix. Discarding such an
// untracked file from Changes must work and be undoable.
func TestDiscardUntrackedFileWithBackslashInName(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	name := `dir\msg.d`
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
		t.Skip("filesystem cannot hold a backslash in a name")
	}
	if err := session.DiscardFiles(ctx, []File{{Path: name, Status: "??", Unstaged: true}}); err != nil {
		t.Fatalf("discard: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
}
