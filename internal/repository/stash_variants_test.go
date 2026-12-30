package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stashVariantRepository has one file with a staged change, one with an
// unstaged change and one file changed both ways.
func stashVariantRepository(t *testing.T) (string, FullSession) {
	t.Helper()
	dir, session := newHistoryEditingSession(t)
	for _, name := range []string{"staged.txt", "unstaged.txt", "both.txt"} {
		writeHistoryCommit(t, dir, name, name+"\n", "add "+name)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("staged.txt", "staged edit\n")
	runGit(t, dir, "add", "staged.txt")
	write("unstaged.txt", "unstaged edit\n")
	write("both.txt", "both staged\n")
	runGit(t, dir, "add", "both.txt")
	write("both.txt", "both staged\nboth unstaged\n")
	return dir, session
}

func TestStashUnstagedChangesLeavesTheIndexAndHEADAlone(t *testing.T) {
	t.Parallel()
	dir, session := stashVariantRepository(t)
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := session.StashUnstagedChanges(context.Background(), "only unstaged"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != head {
		t.Fatalf("HEAD moved from %s to %s", head, got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "both.txt\nstaged.txt" {
		t.Fatalf("staged files = %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--name-only")); got != "" {
		t.Fatalf("unstaged changes remain: %q", got)
	}
	if got := gitOutput(t, dir, "show", ":both.txt"); got != "both staged\n" {
		t.Fatalf("the index lost its version of both.txt: %q", got)
	}
	if got := gitOutput(t, dir, "stash", "list"); !strings.Contains(got, "only unstaged") {
		t.Fatalf("stash list = %q", got)
	}
	if got := gitOutput(t, dir, "stash", "show", "--name-only", "stash@{0}"); strings.Contains(got, "staged.txt") && !strings.Contains(got, "unstaged.txt") {
		t.Fatalf("the stash holds the wrong files: %q", got)
	}
}

func TestStashUnstagedChangesRefusesWhenThereIsNothingToSeparate(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "a.txt", "a\n", "initial")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := session.StashUnstagedChanges(context.Background(), ""); err == nil {
		t.Fatal("stashed unstaged changes with nothing staged")
	}
	runGit(t, dir, "add", "a.txt")
	if err := session.StashUnstagedChanges(context.Background(), ""); err == nil {
		t.Fatal("stashed unstaged changes with none present")
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != head {
		t.Fatalf("a refused stash moved HEAD to %s", got)
	}
}

func TestStashKeepingIndexLeavesTheStagedWorkInTheTree(t *testing.T) {
	t.Parallel()
	dir, session := stashVariantRepository(t)
	if err := session.StashKeepingIndex(context.Background(), "keep index"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "both.txt\nstaged.txt" {
		t.Fatalf("staged files = %q", got)
	}
	content, err := os.ReadFile(filepath.Join(dir, "unstaged.txt"))
	if err != nil || string(content) != "unstaged.txt\n" {
		t.Fatalf("the unstaged edit was not stashed away: %q, %v", content, err)
	}
	if got := gitOutput(t, dir, "stash", "list"); !strings.Contains(got, "keep index") {
		t.Fatalf("stash list = %q", got)
	}
}

// Stashing chosen files and keeping the index leaves their staged changes
// staged, takes their unstaged edits, and does not touch other files.
func TestStashFilesKeepingIndexKeepsTheChosenFilesStaged(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	for name, text := range map[string]string{"a.txt": "a\n", "b.txt": "b\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "a staged\n")
	runGit(t, dir, "add", "a.txt")
	write("a.txt", "a staged\nand more\n")
	write("b.txt", "b changed\n")
	if err := session.(*gitSession).StashFilesKeepingIndex(ctx, "keep", []File{{Path: "a.txt", Tracked: true, Staged: true, Unstaged: true}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "a staged\n" {
		t.Fatalf("a.txt is %q, want only its staged text", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "b.txt")); string(got) != "b changed\n" {
		t.Fatalf("an unchosen file was touched: %q", got)
	}
	if out, _ := exec.Command("git", "-C", dir, "diff", "--cached", "--name-only").Output(); strings.TrimSpace(string(out)) != "a.txt" {
		t.Fatalf("staged after the stash: %q", out)
	}
	if out, _ := exec.Command("git", "-C", dir, "stash", "list").Output(); !strings.Contains(string(out), "keep") {
		t.Fatalf("no stash entry: %q", out)
	}
}

// An untracked chosen file is stashed too, and nothing else untracked is.
func TestStashFilesKeepingIndexTakesAnUntrackedChosenFile(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "a\n")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write("new.txt", "new\n")
	write("other.txt", "other\n")
	if err := session.(*gitSession).StashFilesKeepingIndex(ctx, "new", []File{{Path: "new.txt"}}); err != nil {
		t.Fatalf("stash failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("the chosen untracked file is still in the tree")
	}
	if _, err := os.Stat(filepath.Join(dir, "other.txt")); err != nil {
		t.Fatal("an unchosen untracked file was stashed")
	}
}

// Stashing files and applying the stash straight back leaves the files as they
// were and a copy in the stash.
func TestStashThenApplyKeepsTheChangesAndACopy(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "a\n")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write("a.txt", "a changed\n")
	write("new.txt", "new\n")
	files := []File{{Path: "a.txt", Tracked: true, Unstaged: true}, {Path: "new.txt"}}
	if err := session.(*gitSession).StashSelectedFiles(ctx, "copy", files, true); err != nil {
		t.Fatal(err)
	}
	if err := session.(*gitSession).ApplyStash(ctx, 0, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.txt": "a changed\n", "new.txt": "new\n"} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Fatalf("%s is %q, want %q", name, got, want)
		}
	}
	if out, _ := exec.Command("git", "-C", dir, "stash", "list").Output(); !strings.Contains(string(out), "copy") {
		t.Fatalf("no stash copy: %q", out)
	}
}

// Stashing one file leaves every other staged change staged, and out of the
// stash, whether it is a change, a new file or a deletion.
func TestStashOneFileLeavesOtherStagedChangesAlone(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"one.txt", "mod.txt", "gone.txt"} {
		write(name, name+"\n")
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write("mod.txt", "mod changed\n")
	write("added.txt", "added\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	write("one.txt", "one changed\n")
	if err := session.(*gitSession).StashSelectedFiles(ctx, "one", []File{{Path: "one.txt", Tracked: true, Unstaged: true}}, true); err != nil {
		t.Fatal(err)
	}
	status, _ := exec.Command("git", "-C", dir, "status", "--porcelain=v1").Output()
	if got, want := strings.TrimSpace(string(status)), "A  added.txt\nD  gone.txt\nM  mod.txt"; got != want {
		t.Fatalf("status after the stash:\n%s\nwant:\n%s", got, want)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "one.txt")); string(got) != "one.txt\n" {
		t.Fatalf("one.txt is %q", got)
	}
	files, _ := exec.Command("git", "-C", dir, "stash", "show", "--name-only", "stash@{0}").Output()
	if strings.TrimSpace(string(files)) != "one.txt" {
		t.Fatalf("the stash holds %q, want only one.txt", files)
	}
}

// Saving files to a stash records them as they are and leaves the tree and the
// index exactly as they were; popping the entry elsewhere brings the same
// content back.
func TestSaveFilesToStashLeavesTheTreeAndIndexUntouched(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "a\n")
	write("b.txt", "b\n")
	write("gone.txt", "gone\n")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write("a.txt", "a staged\n")
	runGit(t, dir, "add", "a.txt")
	write("a.txt", "a staged\nand edited\n")
	write("b.txt", "b edited\n")
	write("new.txt", "brand new\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	statusBefore, _ := exec.Command("git", "-C", dir, "status", "--porcelain=v1").Output()
	files := []File{
		{Path: "a.txt", Tracked: true, Staged: true, Unstaged: true},
		{Path: "b.txt", Tracked: true, Unstaged: true},
		{Path: "gone.txt", Tracked: true, Unstaged: true},
		{Path: "new.txt"},
	}
	if err := session.(*gitSession).SaveFilesToStash(ctx, "copy", files); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if statusAfter, _ := exec.Command("git", "-C", dir, "status", "--porcelain=v1").Output(); string(statusAfter) != string(statusBefore) {
		t.Fatalf("the status changed:\n%s\nwas:\n%s", statusAfter, statusBefore)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "a staged\nand edited\n" {
		t.Fatalf("a.txt is %q", got)
	}
	if out, _ := exec.Command("git", "-C", dir, "stash", "list").Output(); !strings.Contains(string(out), "On main: copy") {
		t.Fatalf("stash list: %q", out)
	}
	// The entry holds the files as they were: pop it onto a clean tree.
	runGit(t, dir, "reset", "--hard", "-q")
	runGit(t, dir, "clean", "-fdq")
	if out, err := exec.Command("git", "-C", dir, "stash", "pop", "-q").CombinedOutput(); err != nil {
		t.Fatalf("pop: %v: %s", err, out)
	}
	for name, want := range map[string]string{"a.txt": "a staged\nand edited\n", "b.txt": "b edited\n", "new.txt": "brand new\n"} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Fatalf("%s after the pop is %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "gone.txt")); !os.IsNotExist(err) {
		t.Fatal("the deletion was not saved")
	}
}

// Stashing chosen files moves them out of the tree whatever their kind, leaves
// every other change as it was, and the entry brings them back.
func TestStashSelectedFilesDirectlyTakesEachKindAndKeepsTheRest(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"mod.txt", "gone.txt", "both.txt", "keep.txt", "other.txt"} {
		write(name, name+"\n")
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write("mod.txt", "mod edited\n")
	write("both.txt", "both staged\n")
	runGit(t, dir, "add", "both.txt")
	write("both.txt", "both staged\nand edited\n")
	write("staged-new.txt", "added\n")
	runGit(t, dir, "add", "staged-new.txt")
	write("sub/fresh.txt", "fresh\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	write("keep.txt", "keep edited\n")
	runGit(t, dir, "add", "keep.txt")
	write("other.txt", "other edited\n")

	files := []File{
		{Path: "mod.txt", Tracked: true, Unstaged: true},
		{Path: "both.txt", Tracked: true, Staged: true, Unstaged: true},
		{Path: "staged-new.txt", Tracked: true, Staged: true, Status: "A "},
		{Path: "sub/fresh.txt"},
		{Path: "gone.txt", Tracked: true, Unstaged: true},
	}
	if err := session.StashSelectedFiles(ctx, "direct", files, false); err != nil {
		t.Fatalf("stash failed: %v", err)
	}
	status, _ := exec.Command("git", "-C", dir, "status", "--porcelain=v1", "-uall").Output()
	if got, want := strings.TrimSpace(string(status)), "M  keep.txt\n M other.txt"; got != want {
		t.Fatalf("status after the stash:\n%s\nwant:\n%s", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Fatal("the emptied folder was left behind")
	}
	if out, _ := exec.Command("git", "-C", dir, "stash", "list").Output(); !strings.Contains(string(out), "On main: direct") {
		t.Fatalf("stash list: %q", out)
	}
	if err := session.ApplyStash(ctx, 0, true); err != nil {
		t.Fatalf("pop: %v", err)
	}
	for name, want := range map[string]string{"mod.txt": "mod edited\n", "both.txt": "both staged\nand edited\n", "staged-new.txt": "added\n", "sub/fresh.txt": "fresh\n"} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Fatalf("%s after the pop is %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "gone.txt")); !os.IsNotExist(err) {
		t.Fatal("the deletion was not restored by the pop")
	}
}
