package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGitCommandAllowedInJJ(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"git", "status", "--porcelain=v2"}, true},
		{[]string{"git", "-c", "core.quotepath=false", "log", "--all"}, true},
		{[]string{"git", "--no-optional-locks", "diff", "HEAD"}, true},
		{[]string{"git", "fetch", "origin"}, false},
		{[]string{"git", "push", "origin", "main"}, false},
		{[]string{"git", "push", "origin", "--delete", "main"}, false},
		{[]string{"git", "push", "origin", "tag", "v1"}, true},
		{[]string{"git", "fetch", "origin", "refs/heads/main:refs/heads/main"}, false},
		{[]string{"git", "remote", "remove", "origin"}, false},
		{[]string{"git", "remote", "-v"}, true},
		{[]string{"git", "tag", "-a", "v1", "-m", "v1"}, true},
		{[]string{"git", "config", "--local", "--get-regexp", "^remote"}, true},
		{[]string{"git", "config", "user.name", "x"}, false},
		{[]string{"git", "branch", "--list"}, true},
		{[]string{"git", "branch", "--contains", "abc"}, true},
		{[]string{"git", "branch", "feature"}, false},
		{[]string{"git", "branch", "-D", "feature"}, false},
		{[]string{"git", "stash", "list"}, true},
		{[]string{"git", "stash", "push"}, false},
		{[]string{"git", "worktree", "list", "--porcelain"}, true},
		{[]string{"git", "worktree", "add", "x"}, false},
		{[]string{"git", "apply", "--check", "p.patch"}, true},
		{[]string{"git", "apply", "--cached", "p.patch"}, false},
		{[]string{"git", "hash-object", "-w", "--stdin"}, false},
		{[]string{"git", "symbolic-ref", "HEAD"}, true},
		{[]string{"git", "symbolic-ref", "HEAD", "refs/heads/x"}, false},
		{[]string{"git", "commit", "-m", "x"}, false},
		{[]string{"git", "add", "a.txt"}, false},
		{[]string{"git", "checkout", "main"}, false},
		{[]string{"git", "rebase", "main"}, false},
		{[]string{"git", "update-ref", "refs/x", "abc"}, false},
		{[]string{"git", "--version"}, true},
		{[]string{"jj", "log"}, true},
	}
	for _, c := range cases {
		if got := gitCommandAllowedInJJ(c.args); got != c.want {
			t.Errorf("gitCommandAllowedInJJ(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

// newJJRepository makes a colocated jj repository with one described commit
// under the bookmark main and an uncommitted new file in the working copy.
func newJJRepository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("LAZYGITGO_TEST_REQUIRE_JJ") == "1" {
			t.Fatalf("jj is required: %v", err)
		}
		t.Skip("jj is not installed")
	}
	config := filepath.Join(t.TempDir(), "jj.toml")
	if err := os.WriteFile(config, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JJ_CONFIG", config)
	t.Setenv("JJ_USER", "Test User")
	t.Setenv("JJ_EMAIL", "test@example.com")
	dir := t.TempDir()
	runJJ(t, dir, "git", "init", "--colocate")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	runJJ(t, dir, "commit", "-m", "first")
	runJJ(t, dir, "bookmark", "create", "main", "-r", "@-")
	writeFile(t, filepath.Join(dir, "new.txt"), "n\n")
	return dir
}

func runJJ(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("jj", append([]string{"--quiet"}, args...)...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("jj %v: %v\n%s", args, err, output)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func openJJ(t *testing.T, dir string, enabled bool) FullSession {
	t.Helper()
	SetJJEnabled(enabled)
	t.Cleanup(func() { SetJJEnabled(false) })
	session, err := Opener{}.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return session.(FullSession)
}

func TestJJSessionReadsHistoryWithJJ(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()

	if !session.(*gitSession).JJ() {
		t.Fatal("JJ() = false in a colocated jj repository")
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "main" {
		t.Errorf("Branch = %q, want main, the bookmark of the working copy's parent", snapshot.Branch)
	}
	if !slices.ContainsFunc(snapshot.Files, func(f File) bool { return f.Path == "new.txt" }) {
		t.Errorf("Files = %+v, want new.txt from the working-copy commit", snapshot.Files)
	}
	if len(snapshot.Commits) != 2 {
		t.Fatalf("Commits = %+v, want the working-copy commit and its parent", snapshot.Commits)
	}
	wc, first := snapshot.Commits[0], snapshot.Commits[1]
	if !wc.WorkingCopy || wc.ChangeID() == "" || wc.Empty || !slices.Contains(wc.Parents, first.Hash) {
		t.Errorf("working-copy commit = %+v", wc)
	}
	if first.Subject != "first" || !slices.Contains(first.Refs(), CommitRef{Name: "main", Kind: CommitRefBranch}) {
		t.Errorf("first commit = %+v", first)
	}
	if len(snapshot.Reflog) == 0 || snapshot.Reflog[0].Subject == "" {
		t.Errorf("Reflog = %+v, want jj's operation log", snapshot.Reflog)
	}

	page, err := session.RecentCommits(ctx, 1, 1)
	if err != nil || len(page) != 1 || page[0].Hash != first.Hash {
		t.Errorf("RecentCommits(1, 1) = %+v, %v; want the parent commit", page, err)
	}
	if len(snapshot.Reflog) > 0 {
		if snapshot.Reflog[0].OperationID() == "" || snapshot.Reflog[0].Hash != "" {
			t.Errorf("Reflog[0] = %+v, want an operation entry", snapshot.Reflog[0])
		}
		// The ID of an operation names no Git object: no files, and no Git error.
		operation := snapshot.Reflog[0]
		if files, err := session.CommitFiles(ctx, operation); err != nil || files == nil || len(files) != 0 {
			t.Errorf("CommitFiles(operation) = %+v, %v; want none", files, err)
		}
		if files, err := session.(AllCommitFilesSession).CommitFilesAll(ctx, operation); err != nil || len(files) != 0 {
			t.Errorf("CommitFilesAll(operation) = %+v, %v; want none", files, err)
		}
		if files, large, err := session.(CappedCommitFilesSession).CommitFilesCapped(ctx, operation); err != nil || large || len(files) != 0 {
			t.Errorf("CommitFilesCapped(operation) = %+v, %v, %v; want none", files, large, err)
		}
		if count, err := session.(CommitFileCountSession).CommitFileCount(ctx, operation); err != nil || count != 0 {
			t.Errorf("CommitFileCount(operation) = %d, %v; want 0", count, err)
		}
	}
	files, err := session.CommitFiles(ctx, wc)
	if err != nil || !slices.ContainsFunc(files, func(f CommitFile) bool { return f.Path == "new.txt" }) {
		t.Errorf("CommitFiles(@) = %+v, %v; Git reads the jj commit by its hash", files, err)
	}
}

func TestJJSessionRefusesGitMutations(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(ctx); !errors.Is(err, ErrJJReadOnly) {
		t.Errorf("StageAll = %v, want ErrJJReadOnly", err)
	}
	if err := session.CreateBranch(ctx, "feature", snapshot.Commits[0].Hash); !errors.Is(err, ErrJJReadOnly) {
		t.Errorf("CreateBranch = %v, want ErrJJReadOnly", err)
	}
	if err := session.CreateTag(ctx, "v1", "", "", false); err != nil {
		t.Errorf("CreateTag = %v, want tags to stay allowed", err)
	}
}

func TestJJSessionOffReadsWithGit(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, false)
	if session.(*gitSession).JJ() {
		t.Fatal("JJ() = true with jj turned off")
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range snapshot.Commits {
		if commit.ChangeID() != "" {
			t.Fatalf("commit %+v has a change ID with jj turned off", commit)
		}
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Errorf("StageAll = %v, want Git to stage with jj turned off", err)
	}
}

// An app started from Finder or the Dock gets a short PATH without the
// package manager folders; jj must still be found there.
func TestJJSessionFindsJJOutsidePATH(t *testing.T) {
	dir := newJJRepository(t)
	// Only a jj in a fallback folder counts: one reached through PATH alone,
	// as CI installs it, is not found once PATH is cut.
	found := ""
	for _, directory := range jjDirectories() {
		if path, err := exec.LookPath(filepath.Join(directory, "jj")); err == nil {
			found = path
			break
		}
	}
	if found == "" {
		t.Skip("jj is not in a fallback folder")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(found) == filepath.Dir(git) {
		// macOS ships its own git in /usr/bin.
		git, _ = exec.LookPath("/usr/bin/git")
	}
	if git == "" || filepath.Dir(found) == filepath.Dir(git) {
		t.Skip("jj and git share a folder, so PATH cannot leave jj out")
	}
	t.Setenv("PATH", filepath.Dir(git))
	session := openJJ(t, dir, true)
	if !session.(*gitSession).JJ() {
		t.Fatalf("jj at %s was not found with PATH=%s", found, filepath.Dir(git))
	}
}

func TestJJViewKeepsHistoryAndReflogOnOneOperation(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()
	before, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	old := before.Commits[1]
	runJJ(t, dir, "describe", "-r", "main", "-m", "rewritten & kept")
	after, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Commits[1].Hash == old.Hash || after.Commits[1].ChangeID() != old.ChangeID() {
		t.Fatalf("rewrite did not retain the change ID: before %v, after %v", old, after.Commits[1])
	}

	filters := []CommitFilter{
		{Query: "first", Limit: 10},
		{Query: old.Hash, Limit: 10, Order: CommitOrderTopological},
		{Query: "rewritten & kept", Author: "test user", Path: "a.txt", Limit: 10},
		{Branch: "refs/heads/main", Limit: 10},
		{Branch: "@", Limit: 10, Order: CommitOrderTopological},
	}
	want := []int{0, 0, 1, 1, 2}
	search := session
	for i, filter := range filters {
		commits, err := search.SearchCommits(after.ReadContext(ctx), filter)
		if err != nil || len(commits) != want[i] {
			t.Errorf("search %+v: %v, %v, want %d results", filter, commits, err, want[i])
		}
		if slices.ContainsFunc(commits, func(commit Commit) bool { return commit.Hash == old.Hash }) {
			t.Errorf("search %+v leaked a hidden commit", filter)
		}
	}
	explicit, err := search.SearchCommits(after.ReadContext(ctx), CommitFilter{Query: old.Hash, OnlyCommit: true, Limit: 10})
	if err != nil || len(explicit) != 1 || explicit[0].Hash != old.Hash {
		t.Errorf("explicit old version: %v, %v", explicit, err)
	}
	page, err := session.RecentCommits(before.ReadContext(ctx), 1, 1)
	if err != nil || len(page) != 1 || page[0].Hash != old.Hash {
		t.Errorf("older page moved after rewrite: %v, %v", page, err)
	}
	reflog, err := session.(ReflogSession).Reflog(before.ReadContext(ctx), 1, 0)
	if err != nil || len(reflog) != 1 || reflog[0].OperationID() != before.Reflog[0].OperationID() {
		t.Fatalf("operation page moved after rewrite: %v, %v", reflog, err)
	}
	detail, err := session.(OperationDetailsSession).OperationDetails(after.ReadContext(ctx), reflog[0].OperationID())
	if err != nil || !strings.Contains(detail, reflog[0].Subject) {
		t.Errorf("operation detail: %q, %v", detail, err)
	}
}

func TestJJChangesUsesMergedParentsAndNativeConflicts(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "new", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "left\n")
	writeFile(t, filepath.Join(dir, "left.txt"), "left only\n")
	runJJ(t, dir, "commit", "-m", "left")
	runJJ(t, dir, "bookmark", "create", "left", "-r", "@-")
	runJJ(t, dir, "new", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "right\n")
	writeFile(t, filepath.Join(dir, "right.txt"), "right only\n")
	runJJ(t, dir, "commit", "-m", "right")
	runJJ(t, dir, "bookmark", "create", "right", "-r", "@-")
	runJJ(t, dir, "new", "left", "right")
	writeFile(t, filepath.Join(dir, "both: & parents.txt"), "merge edit\n")

	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Files) != 2 {
		t.Fatalf("got %+v, want only the merge edit and conflict", snapshot.Files)
	}
	view := snapshot.ReadContext(ctx)
	compared, err := session.CompareFiles(view, "main", "@", DiffOptions{})
	if err != nil || len(compared) != 4 {
		t.Fatalf("conflict comparison paths %+v, %v", compared, err)
	}
	for _, file := range compared {
		if file.LinesSkipped || file.LinesAdded == 0 {
			t.Errorf("missing stats %+v", file)
		}
		if file.Path == "a.txt" {
			patch, err := session.CompareFileDiff(view, "main", "@", file, DiffOptions{})
			if err != nil || !strings.Contains(patch.Patch, "left") || !strings.Contains(patch.Patch, "right") || strings.Contains(patch.Patch, "left.txt") {
				t.Fatalf("single conflict %v %s", err, patch.Patch)
			}
		}
	}
	patch, err := session.CompareDiff(view, "main", "@", DiffOptions{})
	if err != nil || strings.Contains(patch.Patch, ".jjconflict-") || strings.Contains(patch.Patch, "JJ-CONFLICT-README") || !strings.Contains(patch.Patch, "right") {
		t.Fatalf("conflict comparison %v %s", err, patch.Patch)
	}
	if _, err := session.CompareFiles(view, "@-", "@", DiffOptions{}); err == nil {
		t.Error("accepted ambiguous parents")
	}
	for _, file := range snapshot.Files {
		diff, err := session.Diff(ctx, file, DiffOptions{ContextLines: 3})
		if err != nil {
			t.Fatal(err)
		}
		switch file.Path {
		case "a.txt":
			if !file.JJConflict || !strings.Contains(diff.NewText+diff.Patch, "left") || !strings.Contains(diff.NewText+diff.Patch, "right") {
				t.Errorf("conflict file: %+v, diff: %+v", file, diff)
			}
		case "both: & parents.txt":
			if file.Staged || file.LinesAdded != 1 || !strings.Contains(diff.Patch, "+merge edit") {
				t.Errorf("merge edit: %+v, diff: %+v", file, diff)
			}
		default:
			t.Errorf("unexpected parent-only file: %+v", file)
		}
	}
	if len(snapshot.Commits) == 0 || !snapshot.Commits[0].WorkingCopy || len(snapshot.Commits[0].Parents) != 2 {
		t.Fatalf("missing merge working-copy commit: %+v", snapshot.Commits)
	}
	files, err := session.CommitFiles(ctx, snapshot.Commits[0])
	if err != nil || !slices.ContainsFunc(files, func(file CommitFile) bool { return file.Path == "both: & parents.txt" }) {
		t.Errorf("commit files: %+v, %v", files, err)
	}
}

// Code search walks jj's commits: it finds an edit that only the working-copy
// commit has, and it does not find one that was abandoned.
func TestJJHistorySearchReadsJJCommits(t *testing.T) {
	dir := newJJRepository(t)
	writeFile(t, filepath.Join(dir, "wc.txt"), "needle-in-the-working-copy\n")
	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	search := func(query HistoryChangeQuery) HistoryChangePage {
		t.Helper()
		page, err := session.(HistoryChangeSession).SearchHistoryChanges(snapshot.ReadContext(ctx), query, HistoryChangeCursor{}, nil)
		if err != nil {
			t.Fatalf("search %+v: %v", query, err)
		}
		return page
	}
	for _, occurrences := range []bool{false, true} {
		page := search(HistoryChangeQuery{Text: "needle-in-the-working-copy", Occurrences: occurrences})
		if len(page.Hits) != 1 || page.Hits[0].Commit.Hash != snapshot.Commits[0].Hash || page.Hits[0].Path != "wc.txt" {
			t.Errorf("occurrences %v: hits %+v, want the working-copy commit %s", occurrences, page.Hits, snapshot.Commits[0].Hash)
		}
	}
	if page := search(HistoryChangeQuery{Text: "needle-in-the-working-copy", Ref: "main"}); len(page.Hits) != 0 {
		t.Errorf("a search up to main found the working copy's edit: %+v", page.Hits)
	}

	runJJ(t, dir, "new", "main", "-m", "doomed")
	writeFile(t, filepath.Join(dir, "doomed.txt"), "needle-in-an-abandoned-change\n")
	snapshot, err = session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if page := search(HistoryChangeQuery{Text: "needle-in-an-abandoned-change"}); len(page.Hits) != 1 {
		t.Fatalf("the visible change was not found: %+v", page.Hits)
	}
	runJJ(t, dir, "abandon", "@")
	snapshot, err = session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if page := search(HistoryChangeQuery{Text: "needle-in-an-abandoned-change"}); len(page.Hits) != 0 {
		t.Errorf("the search found an abandoned change: %+v", page.Hits)
	}
	if page := search(HistoryChangeQuery{Text: "needle-in-an-abandoned-change", AllBranches: true}); len(page.Hits) != 0 {
		t.Errorf("a search of all branches found an abandoned change: %+v", page.Hits)
	}
}

// A comparison can name the working-copy commit and bookmarks, which Git does
// not know as refs.
func TestJJCompareNamesCommitsWithJJ(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "new", "main", "-m", "side")
	writeFile(t, filepath.Join(dir, "side.txt"), "s\n")
	runJJ(t, dir, "bookmark", "create", "side", "-r", "@")
	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	comparer := session.(*gitSession)
	for _, ends := range [][2]string{{"main", "@"}, {"@-", "@"}, {"main", "side"}, {"refs/heads/main", "HEAD"}} {
		comparison, err := comparer.CompareCommits(snapshot.ReadContext(ctx), ends[0], ends[1], 10)
		if err != nil || len(comparison.Ahead) != 1 || comparison.Ahead[0].Subject != "side" || len(comparison.Behind) != 0 {
			t.Errorf("compare %v: %+v, %v; want one commit, side, ahead", ends, comparison, err)
		}
		files, err := session.CompareFiles(snapshot.ReadContext(ctx), ends[0], ends[1], DiffOptions{})
		if err != nil || len(files) != 1 || files[0].Path != "side.txt" {
			t.Errorf("compare files %v: %+v, %v", ends, files, err)
		}
	}
}

// A file's history in a jj repository continues past a rename, and its
// commits keep their jj change IDs.
func TestJJFileHistoryFollowsRenames(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "new", "main", "-m", "rename")
	if err := os.Rename(filepath.Join(dir, "a.txt"), filepath.Join(dir, "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	runJJ(t, dir, "new", "-m", "edit")
	writeFile(t, filepath.Join(dir, "renamed.txt"), "a\nmore\n")
	session := openJJ(t, dir, true)
	ctx := context.Background()
	if _, err := session.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	commits, err := session.(*gitSession).FileCommits(ctx, "renamed.txt", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, commit := range commits {
		subjects = append(subjects, commit.Subject)
		if commit.ChangeID() == "" {
			t.Errorf("commit %q has no jj change ID", commit.Subject)
		}
	}
	if want := []string{"edit", "rename", "first"}; !slices.Equal(subjects, want) {
		t.Errorf("history of the renamed file = %q, want %q", subjects, want)
	}
}

// The description box writes with jj: Describe keeps the working-copy commit,
// Commit finishes it and starts a new one, and both keep the edits in it.
func TestJJWriteDescribesAndCommitsTheWorkingCopy(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()
	writer := session.(JJWriteSession)
	before := jjTestView(t, session.(*gitSession)).ReadContext(ctx)
	if err := writer.JJDescribe(ctx, "missing view"); !errors.Is(err, ErrJJWorkingCopyChanged) {
		t.Fatalf("unguarded describe = %v", err)
	}
	if err := writer.JJDescribe(before, ""); err == nil {
		t.Error("an empty description was accepted")
	}
	if err := writer.JJDescribe(before, "add the new file"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wc := snapshot.Commits[0]
	if !wc.WorkingCopy || wc.Subject != "add the new file" || wc.Empty {
		t.Fatalf("after Describe the working copy is %+v", wc)
	}
	if err := writer.JJCommit(snapshot.ReadContext(ctx), "add the new file, finished"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Commits) < 3 || !snapshot.Commits[0].WorkingCopy || !snapshot.Commits[0].Empty ||
		snapshot.Commits[1].Subject != "add the new file, finished" || snapshot.Commits[1].ChangeID() != wc.ChangeID() {
		t.Fatalf("after Commit the log is %+v", snapshot.Commits)
	}
	SetJJEnabled(false)
	plain, err := Opener{}.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := plain.(JJWriteSession).JJCommit(ctx, "x"); err == nil {
		t.Error("jj wrote in a repository that Git reads")
	}
}

// A line of a patch that looks like a commit of the report is still a line of
// the patch, and the report keeps the parts a window draws.
func TestParseOperationChangesKeepsPatchLinesApart(t *testing.T) {
	report := strings.Join([]string{
		"13df8ee2f78e user@host default@ 6 hours ago, lasted 14 milliseconds",
		"describe commit 38bf6474daef",
		"args: jj describe -r @ -m 'add'",
		"",
		"Changed commits:",
		"+ pywoztln 54e3dd8b add wip file",
		"- pywoztln/1 38bf6474 (hidden) (empty) real merge",
		"diff --git a/JJ-COMMIT-DESCRIPTION b/JJ-COMMIT-DESCRIPTION",
		"--- JJ-COMMIT-DESCRIPTION",
		"+++ JJ-COMMIT-DESCRIPTION",
		"@@ -1,1 +1,1 @@",
		"-real merge",
		"+ abcdefgh 12345678 looks like a commit",
		"diff --git a/b.txt b/b.txt",
		"new file mode 100644",
		"--- /dev/null",
		"+++ b/b.txt",
		"@@ -0,0 +1,1 @@ context",
		"+line",
		"+ zzzzzzzz deadbeef2 second commit",
		"",
		"Changed working copy default@:",
		"+ pywoztln 54e3dd8b add wip file",
	}, "\n")
	got := parseOperationChanges(report)
	if got.ID != "13df8ee2f78e" || got.Description != "describe commit 38bf6474daef" || got.Args != "jj describe -r @ -m 'add'" {
		t.Fatalf("header = %+v", got)
	}
	if len(got.Commits) != 3 {
		t.Fatalf("commits = %+v", got.Commits)
	}
	first := got.Commits[0]
	if !first.Added || first.ChangeID != "pywoztln" || first.CommitID != "54e3dd8b" || first.Subject != "add wip file" || len(first.Files) != 2 {
		t.Errorf("first commit = %+v", first)
	}
	second := got.Commits[1]
	if second.Added || !second.Hidden || !second.Empty || second.Subject != "real merge" || len(second.Files) != 2 {
		t.Fatalf("second commit = %+v", second)
	}
	if second.Files[0].Path != OperationDescriptionFile || !strings.Contains(second.Files[0].Patch, "+ abcdefgh 12345678 looks like a commit") ||
		second.Files[1].Path != "b.txt" || !strings.Contains(second.Files[1].Patch, "+line") {
		t.Errorf("files = %+v", second.Files)
	}
	if third := got.Commits[2]; !third.Added || third.CommitID != "deadbeef2" && third.CommitID != "deadbeef" {
		t.Errorf("third commit = %+v", third)
	}
	if len(got.Sections) != 1 || got.Sections[0].Title != "Changed working copy default@" || len(got.Sections[0].Lines) != 1 {
		t.Errorf("sections = %+v", got.Sections)
	}
}

// The window can read a jj operation as parts, including the change to a
// description as a file.
func TestJJOperationChangesReadsAnOperation(t *testing.T) {
	dir := newJJRepository(t)
	session := openJJ(t, dir, true)
	ctx := context.Background()
	before := jjTestView(t, session.(*gitSession))
	if err := session.(JJWriteSession).JJDescribe(before.ReadContext(ctx), "a new description"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var describe Commit
	for _, entry := range snapshot.Reflog {
		if strings.HasPrefix(entry.Subject, "describe") {
			describe = entry
			break
		}
	}
	if describe.OperationID() == "" {
		t.Fatalf("no describe operation in %+v", snapshot.Reflog)
	}
	changes, err := session.(OperationChangesSession).OperationChanges(snapshot.ReadContext(ctx), describe.OperationID())
	if err != nil {
		t.Fatal(err)
	}
	if changes.Args == "" || len(changes.Commits) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	var added OperationChange
	for _, commit := range changes.Commits {
		if commit.Added {
			added = commit
		}
	}
	if added.Subject != "a new description" || added.ChangeID == "" {
		t.Errorf("added commit = %+v", added)
	}
	hidden := changes.Commits[0]
	if hidden.Added {
		hidden = changes.Commits[1]
	}
	if !hidden.Hidden || len(hidden.Files) != 1 || hidden.Files[0].Path != OperationDescriptionFile {
		t.Errorf("replaced commit = %+v", hidden)
	}
}

// An operation that changed thousands of commits and files keeps a bounded
// part of them, and counts the rest.
func TestLimitOperationChangesBoundsAHugeOperation(t *testing.T) {
	var changes OperationChanges
	for i := 0; i < MaxOperationCommits+25; i++ {
		commit := OperationChange{Added: true, ChangeID: "x", CommitID: "deadbeef"}
		if i == 0 {
			for f := 0; f < MaxOperationFiles+10; f++ {
				commit.Files = append(commit.Files, OperationFile{Path: "f", Patch: "p"})
			}
			commit.Files[0].Patch = strings.Repeat("line\n", MaxOperationPatch)
		}
		changes.Commits = append(changes.Commits, commit)
	}
	got := limitOperationChanges(changes)
	if len(got.Commits) != MaxOperationCommits || got.MoreCommits != 25 {
		t.Errorf("commits = %d, more %d", len(got.Commits), got.MoreCommits)
	}
	first := got.Commits[0]
	if len(first.Files) != MaxOperationFiles || first.MoreFiles != 10 {
		t.Errorf("files = %d, more %d", len(first.Files), first.MoreFiles)
	}
	if len(first.Files[0].Patch) > MaxOperationPatch || !strings.HasSuffix(first.Files[0].Patch, "\n") {
		t.Errorf("patch is %d bytes", len(first.Files[0].Patch))
	}
}

func TestJJSnapshotReportsSkippedFiles(t *testing.T) {
	dir := newJJRepository(t)
	writeFile(t, filepath.Join(dir, "big.bin"), strings.Repeat("a", 1048577))
	s := openJJ(t, dir, true)
	ctx := context.Background()
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(snap.Warnings, " "), "big.bin") {
		t.Errorf("skipped file not reported: %v", snap.Warnings)
	}
	if err := s.(JJWriteSession).JJCommit(snap.ReadContext(ctx), "small file"); err != nil {
		t.Fatal(err)
	}
	after, err := s.Snapshot(ctx)
	if err != nil || !strings.Contains(strings.Join(after.Warnings, " "), "big.bin") {
		t.Fatalf("after commit: warnings %v, error %v", after.Warnings, err)
	}
}

func TestJJStaleWrite(t *testing.T) {
	dir := newJJRepository(t)
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	runJJ(t, dir, "new", "main", "-m", "new target")
	before, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, write := range []func(context.Context, string) error{s.JJDescribe, s.JJCommit} {
		if err := write(snap.ReadContext(ctx), "old draft"); err == nil {
			t.Error("write to a different @ was accepted")
		}
	}
	after, err := s.Snapshot(ctx)
	if err != nil || before.HeadHash != after.HeadHash {
		t.Fatalf("target changed %s -> %s: %v", before.HeadHash, after.HeadHash, err)
	}
}

func TestJJProbeFailureKeepsGitReadOnly(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "config", "set", "--repo", "revset-aliases.'immutable_heads()'", `"nonexistentref()"`)
	s := openJJ(t, dir, true).(*gitSession)
	snap, err := s.Snapshot(context.Background())
	if err != nil || len(snap.Warnings) == 0 || s.JJ() {
		t.Fatalf("fallback: warning=%v jj=%v err=%v", snap.Warnings, s.JJ(), err)
	}
	if caps := s.Capabilities(); caps.MutateGitWorkspace || caps.SyncCurrentBranch {
		t.Errorf("fallback allows mutations: %+v", caps)
	}
	for _, args := range [][]string{{"git", "add", "a.txt"}, {"git", "tag", "v1"}, {"git", "fetch", "origin"}, {"git", "remote", "remove", "origin"}} {
		if !errors.Is(s.jj.guard(args), ErrJJReadOnly) {
			t.Errorf("fallback allowed %v", args)
		}
	}
}

func TestJJNativeRemoteFetch(t *testing.T) {
	dir := newJJRepository(t)
	src := newJJRepository(t)
	runJJ(t, src, "bookmark", "create", "topic", "-r", "@")
	runJJ(t, dir, "git", "remote", "add", "origin", src)
	s := openJJ(t, dir, true).(*gitSession)
	ctx := context.Background()
	if err := s.FetchRemote(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	if err := s.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.FetchPrune(ctx); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"topic@origin", "origin/topic", "refs/remotes/origin/topic"} {
		files, err := s.CompareFiles(snap.ReadContext(ctx), "main", ref, DiffOptions{})
		if err != nil || len(files) != 1 || files[0].Path != "new.txt" {
			t.Errorf("compare %s: %+v %v", ref, files, err)
		}
	}
	if err := s.FetchRemoteBranchToLocal(ctx, "origin", "topic"); err == nil || s.localBranchExists("topic") {
		t.Error("fetch to local wrote a branch in jj mode")
	}
}

// A merge check reads its refs as jj does: `@` is the working-copy commit, not
// Git's HEAD, and a commit still in conflict is refused.
func TestJJMergeCheckReadsTheWorkingCopyCommit(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "new", "main", "-m", "left")
	writeFile(t, filepath.Join(dir, "a.txt"), "left\n")
	runJJ(t, dir, "bookmark", "create", "left", "-r", "@")
	runJJ(t, dir, "new", "main", "-m", "right")
	writeFile(t, filepath.Join(dir, "a.txt"), "right\n")
	session := openJJ(t, dir, true)
	ctx := context.Background()
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	checker := session.(*gitSession)
	check, err := checker.CheckMerge(snapshot.ReadContext(ctx), "left", "@")
	if errors.Is(err, ErrMergeCheckUnsupported) {
		t.Skip(err)
	}
	if err != nil || len(check.Conflicts) != 1 || check.Conflicts[0].Path != "a.txt" {
		t.Fatalf("check %+v, %v; want a conflict in a.txt", check, err)
	}
	runJJ(t, dir, "new", "left", "@")
	if snapshot, err = session.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.CheckMerge(snapshot.ReadContext(ctx), "main", "@"); err == nil || !strings.Contains(err.Error(), "unresolved conflicts") {
		t.Errorf("a conflicted commit was checked: %v", err)
	}
}
