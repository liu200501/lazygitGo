package repository

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gitCommands "github.com/jesseduffield/lazygit/pkg/commands/git_commands"
)

func TestOpenRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if filepath.Clean(snapshot.Root) != filepath.Clean(dir) {
		t.Errorf("root %q, want %q", snapshot.Root, dir)
	}
	if snapshot.Branch != "main" {
		t.Errorf("branch %q, want main", snapshot.Branch)
	}
	if snapshot.Head != "" {
		t.Errorf("head %q, want no detached HEAD", snapshot.Head)
	}
	if snapshot.ChangeCount() != 1 {
		t.Errorf("change count %d, want 1", snapshot.ChangeCount())
	}
	if snapshot.Files[0].Path != "new.txt" || snapshot.Files[0].Status != "??" {
		t.Errorf("unexpected file snapshot %#v", snapshot.Files[0])
	}
	if snapshot.Files[0].LinesAdded != 1 || snapshot.Files[0].LinesDeleted != 0 {
		t.Errorf("untracked line stats = +%d -%d, want +1 -0",
			snapshot.Files[0].LinesAdded, snapshot.Files[0].LinesDeleted)
	}
	reader := session.(OpeningFileStatsSession)
	opening, err := reader.OpeningSnapshot(context.Background())
	if err != nil || !opening.FileStatsDeferred || len(opening.Files) != 1 || opening.Files[0].LinesAdded != 0 {
		t.Fatalf("opening file list = %+v, deferred = %t, err = %v", opening.Files, opening.FileStatsDeferred, err)
	}
	filled, err := reader.OpeningFileStats(context.Background(), opening.Files)
	if err != nil || !slices.Equal(filled, snapshot.Files) || opening.Files[0].LinesAdded != 0 {
		t.Fatalf("background counts = %+v, original files = %+v, err = %v", filled, opening.Files, err)
	}

}

func TestUntrackedLineStatisticsHandleTextEmptyAndBinaryFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	files := map[string][]byte{
		"text.txt":       []byte(strings.Repeat("added\n", 154)),
		"no-newline.txt": []byte("first\nsecond"),
		"crlf.txt":       []byte("first\r\nsecond\r\n"),
		"empty.txt":      {},
		"binary.dat":     {0, 1, 2},
	}
	for path, content := range files {
		if err := os.WriteFile(filepath.Join(dir, path), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Files) != len(files) {
		t.Fatalf("snapshot has %d files, want %d: %#v", len(snapshot.Files), len(files), snapshot.Files)
	}
	for _, file := range snapshot.Files {
		want := map[string]int{
			"text.txt": 154, "no-newline.txt": 2, "crlf.txt": 2,
		}[file.Path]
		if file.LinesAdded != want || file.LinesDeleted != 0 {
			t.Errorf("%s line stats = +%d -%d, want +%d -0",
				file.Path, file.LinesAdded, file.LinesDeleted, want)
		}
	}
}

func TestStageDiffAndUnstage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file := snapshot.Files[0]

	diff, err := session.Diff(context.Background(), file, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	// A file git does not know is shown as the patch that adds it, so its
	// lines can be staged one by one.
	if !strings.Contains(diff.Patch, "+new file") || diff.Kind != "Untracked" {
		t.Errorf("unexpected untracked diff %#v", diff)
	}

	if err := session.Stage(context.Background(), file); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file = snapshot.Files[0]
	if !file.Staged || file.Unstaged {
		t.Fatalf("unexpected staged file %#v", file)
	}
	diff, err = session.Diff(context.Background(), file, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff.Patch, "+new file") || diff.Kind != "Staged" {
		t.Errorf("unexpected staged diff %#v", diff)
	}

	if err := session.Unstage(context.Background(), file); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Files[0].Staged || !snapshot.Files[0].Unstaged {
		t.Errorf("unexpected unstaged file %#v", snapshot.Files[0])
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.UnstageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Files[0].Staged || !snapshot.Files[0].Unstaged {
		t.Errorf("unexpected file after unstage all %#v", snapshot.Files[0])
	}
}

func TestTrackedLineStatisticsSurviveStageAndUnstageAll(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "tracked.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}

	assertStats := func(stage string, added, deleted int) {
		t.Helper()
		snapshot, err := session.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(snapshot.Files) != 1 {
			t.Fatalf("%s snapshot has %d files, want one", stage, len(snapshot.Files))
		}
		file := snapshot.Files[0]
		if file.LinesAdded != added || file.LinesDeleted != deleted {
			t.Errorf("%s line stats = +%d -%d, want +%d -%d",
				stage, file.LinesAdded, file.LinesDeleted, added, deleted)
		}
	}
	assertSideStats := func(stage string, stagedAdded, stagedDeleted, unstagedAdded, unstagedDeleted int) {
		t.Helper()
		snapshot, err := session.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		file := snapshot.Files[0]
		if file.StagedLinesAdded != stagedAdded || file.StagedLinesDeleted != stagedDeleted ||
			file.UnstagedLinesAdded != unstagedAdded || file.UnstagedLinesDeleted != unstagedDeleted {
			t.Errorf("%s side stats = staged +%d -%d, unstaged +%d -%d; want staged +%d -%d, unstaged +%d -%d",
				stage, file.StagedLinesAdded, file.StagedLinesDeleted, file.UnstagedLinesAdded, file.UnstagedLinesDeleted,
				stagedAdded, stagedDeleted, unstagedAdded, unstagedDeleted)
		}
	}
	assertStats("unstaged", 2, 1)
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertStats("staged", 2, 1)
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nfour\nfive\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// One more unstaged line sits beside the staged patch. The existing total
	// remains HEAD-to-worktree, while each Changes row gets its own diff counts.
	assertStats("staged and unstaged", 3, 1)
	assertSideStats("staged and unstaged", 2, 1, 1, 0)
	// Reversing two of the staged additions in the worktree must not add the
	// cached and uncached numstats: their edits overlap, so only the final
	// HEAD-to-worktree replacement remains.
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertStats("overlapping staged and unstaged", 1, 1)
	assertSideStats("overlapping staged and unstaged", 2, 1, 0, 1)
	if err := session.UnstageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertStats("after unstage all", 1, 1)
}

func TestUntrackedLineStatisticsSkipNonRegularFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	working := session.(*gitSession)
	if err := os.MkdirAll(filepath.Join(dir, "nested", "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"nested", filepath.Join("nested", "lib")} {
		stat, err := working.untrackedLineStats(path)
		if err != nil || stat.added != 0 || stat.deleted != 0 {
			t.Fatalf("directory %q stats = %+v, %v; want a harmless empty result", path, stat, err)
		}
	}

	link := filepath.Join(dir, "lib64")
	if err := os.Symlink(filepath.Join(dir, "nested"), link); err != nil {
		t.Skipf("cannot create a directory symlink on this platform: %v", err)
	}
	stat, err := working.untrackedLineStats("lib64")
	if err != nil || stat.added != 0 || stat.deleted != 0 {
		t.Fatalf("directory symlink stats = %+v, %v; want a harmless empty result", stat, err)
	}
}

type errorInjectedSessionFiles struct {
	localSessionFiles
	statErr, openErr, readErr error
}

func (f errorInjectedSessionFiles) Stat(name string) (os.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	return f.localSessionFiles.Stat(name)
}

func (f errorInjectedSessionFiles) Open(name string) (io.ReadCloser, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	if f.readErr != nil {
		return io.NopCloser(errorReader{err: f.readErr}), nil
	}
	return f.localSessionFiles.Open(name)
}

type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }

func TestUntrackedLineStatisticsAreBestEffort(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	working := session.(*gitSession)
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		path  string
		files sessionFiles
	}{
		{name: "stat error", path: "one.txt", files: errorInjectedSessionFiles{statErr: errors.New("stat unavailable")}},
		{name: "disappeared between stat and open", path: "one.txt", files: errorInjectedSessionFiles{openErr: os.ErrNotExist}},
		{name: "permission denied", path: "one.txt", files: errorInjectedSessionFiles{openErr: os.ErrPermission}},
		{name: "read error", path: "one.txt", files: errorInjectedSessionFiles{readErr: errors.New("read interrupted")}},
	} {
		t.Run(test.name, func(t *testing.T) {
			working.files = test.files
			stat, err := working.untrackedLineStats(test.path)
			if err != nil || stat.added != 0 || stat.deleted != 0 {
				t.Fatalf("optional statistics failed the open boundary: stats=%+v err=%v", stat, err)
			}
		})
	}

	if err := os.Symlink("missing-target", filepath.Join(dir, "broken-link")); err != nil {
		t.Skipf("cannot create a broken symlink on this platform: %v", err)
	}
	working.files = localSessionFiles{}
	stat, err := working.untrackedLineStats("broken-link")
	if err != nil || stat.added != 0 || stat.deleted != 0 {
		t.Fatalf("broken symlink stats = %+v, %v; want a harmless empty result", stat, err)
	}
}

func TestSnapshotIgnoresUnavailableOptionalFilters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for path, content := range map[string]string{
		".gitattributes": "*.custom filter=brokenCustom\n",
		"tracked.custom": "one\ntwo\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(filepath.Join(dir, "tracked.custom"), []byte("one\nTWO\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := "lazygitgo-test-missing-custom-filter"
	runGit(t, dir, "config", "filter.brokenCustom.required", "true")
	runGit(t, dir, "config", "filter.brokenCustom.process", missing+" filter-process")
	runGit(t, dir, "config", "filter.brokenCustom.clean", missing+" clean -- %f")
	runGit(t, dir, "config", "filter.brokenCustom.smudge", missing+" smudge -- %f")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Snapshot(context.Background()); err != nil {
		t.Fatalf("an optional custom filter blocked repository opening: %v", err)
	}
	files, err := session.(*gitSession).statusFiles(gitCommands.GetStatusFileOptions{Background: true})
	if err != nil {
		t.Fatalf("the status command itself was blocked by a custom filter: %v", err)
	}
	if len(files) != 1 || files[0].Path != "tracked.custom" {
		t.Fatalf("status after its safe retry lost the tracked file: %+v", files)
	}
}

func TestTrackedLineStatisticsDoNotMaskAnUnreadableHead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "tracked.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "initial")
	blobOutput, err := exec.Command("git", "-C", dir, "hash-object", "tracked.txt").Output()
	if err != nil {
		t.Fatal(err)
	}
	blob := strings.TrimSpace(string(blobOutput))
	if err := os.WriteFile(path, []byte("changed\ncontent\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	// The old blob only exists in HEAD now. Removing it makes HEAD unreadable
	// while HEAD's commit and branch remain present; this is not an unborn
	// branch and must not silently diff against the empty tree.
	if err := os.Remove(filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Snapshot(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "load tracked line statistics") {
		t.Fatalf("an unreadable HEAD was hidden by the empty-tree fallback: %v", err)
	}
}

func TestSnapshotDoesNotRequireGitLFSExecutable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for path, content := range map[string]string{
		".gitattributes": "*.tar.xz filter=lfs diff=lfs merge=lfs -text\n",
		"tracked.txt":    "one\ntwo\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".gitattributes", "tracked.txt")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("one\nTWO\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Keep an LFS pointer in an untracked, LFS-attributed path. Repository
	// opening needs its statistics but must not need the optional executable.
	lfsPath := filepath.Join(dir, "object.tar.xz")
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nsize 12345\n"
	if err := os.WriteFile(lfsPath, []byte(pointer), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := "lazygitgo-test-git-lfs-that-is-not-installed"
	runGit(t, dir, "config", "filter.lfs.required", "true")
	runGit(t, dir, "config", "filter.lfs.process", missing+" filter-process")
	runGit(t, dir, "config", "filter.lfs.clean", missing+" clean -- %f")
	runGit(t, dir, "config", "filter.lfs.smudge", missing+" smudge -- %f")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("open with an unavailable Git LFS executable: %v", err)
	}
	var untracked *File
	for index := range snapshot.Files {
		if snapshot.Files[index].Path == "object.tar.xz" {
			untracked = &snapshot.Files[index]
		}
		if snapshot.Files[index].Path == "tracked.txt" &&
			(snapshot.Files[index].LinesAdded != 2 || snapshot.Files[index].LinesDeleted != 1) {
			t.Fatalf("ordinary tracked statistics changed: %+v", snapshot.Files[index])
		}
	}
	if untracked != nil && (untracked.LinesAdded != 0 || untracked.LinesDeleted != 0) {
		t.Fatalf("LFS-attributed binary pointer has textual statistics: %+v", untracked)
	}
	if untracked == nil || untracked.Tracked || untracked.Staged {
		t.Fatalf("LFS pointer is not the expected untracked file: snapshot=%+v untracked=%+v", snapshot.Files, untracked)
	}
}

func TestUntrackedDiffDoesNotRequireGitLFSExecutable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.tar.xz filter=lfs diff=lfs merge=lfs -text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".gitattributes")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(filepath.Join(dir, "object.tar.xz"), []byte{'x', 0, 'z'}, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := "lazygitgo-test-git-lfs-that-is-not-installed"
	runGit(t, dir, "config", "filter.lfs.required", "true")
	runGit(t, dir, "config", "filter.lfs.process", missing+" filter-process")
	runGit(t, dir, "config", "filter.lfs.clean", missing+" clean -- %f")
	runGit(t, dir, "config", "filter.lfs.smudge", missing+" smudge -- %f")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	diff, err := session.Diff(context.Background(), File{Path: "object.tar.xz"}, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatalf("preview an untracked LFS-attributed file without git-lfs: %v", err)
	}
	if diff.Kind != "Untracked" || !strings.Contains(diff.Patch, "Binary files") {
		t.Fatalf("unexpected untracked LFS-attributed binary diff: %#v", diff)
	}
}

// ApplyCachedPatch moves only the lines its patch names, forward to stage
// them and backwards to take them out of the index again, and leaves the
// working tree as it was.
func TestApplyCachedPatchStagesAndUnstagesSelectedLines(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "lines.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "lines.txt")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nFOUR\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	// The patch the pane builds for the second line's change, with the fourth
	// line's change left as context.
	patchText := "--- a/lines.txt\n+++ b/lines.txt\n@@ -1,4 +1,4 @@\n one\n-two\n+TWO\n three\n four\n"
	if err := session.ApplyCachedPatch(context.Background(), patchText, false); err != nil {
		t.Fatal(err)
	}
	staged := gitOutput(t, dir, "diff", "--cached", "--", "lines.txt")
	if !strings.Contains(staged, "-two") || !strings.Contains(staged, "+TWO") {
		t.Fatalf("the index misses the selected line: %q", staged)
	}
	if strings.Contains(staged, "FOUR") {
		t.Fatalf("the index took the unselected change: %q", staged)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "one\nTWO\nthree\nFOUR\n" {
		t.Fatalf("the working tree changed: %q %v", content, err)
	}

	if err := session.ApplyCachedPatch(context.Background(), patchText, true); err != nil {
		t.Fatal(err)
	}
	if staged := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--", "lines.txt")); staged != "" {
		t.Fatalf("the reverse left the line staged: %q", staged)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "one\nTWO\nthree\nFOUR\n" {
		t.Fatalf("the reverse changed the working tree: %q %v", content, err)
	}
}

func TestCommitAndAmend(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "initial subject", "initial body", false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "amended subject", "amended body", true); err != nil {
		t.Fatal(err)
	}

	message := gitOutput(t, dir, "log", "-1", "--format=%s%n%b")
	if !strings.Contains(message, "amended subject\namended body") {
		t.Errorf("unexpected commit message %q", message)
	}
	count := gitOutput(t, dir, "rev-list", "--count", "HEAD")
	if strings.TrimSpace(count) != "1" {
		t.Errorf("commit count %q, want 1", count)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ChangeCount() != 0 {
		t.Errorf("working tree still has changes: %#v", snapshot.Files)
	}
	if len(snapshot.Commits) != 1 || snapshot.Commits[0].Subject != "amended subject" {
		t.Errorf("unexpected commits %#v", snapshot.Commits)
	}
	if len(snapshot.Reflog) == 0 {
		t.Fatal("expected reflog entries")
	}
	if len(snapshot.Branches) != 1 || snapshot.Branches[0].Name != "main" || !snapshot.Branches[0].Head {
		t.Errorf("unexpected branches %#v", snapshot.Branches)
	}
	files, err := session.CommitFiles(context.Background(), snapshot.Commits[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "file.txt" {
		t.Fatalf("unexpected commit files %#v", files)
	}
	// Amending the root commit still diffs against the empty tree, so the
	// surviving line is wholly added rather than a replacement of the old one.
	if files[0].LinesAdded != 1 || files[0].LinesDeleted != 0 {
		t.Fatalf("commit line stats = +%d -%d, want +1 -0", files[0].LinesAdded, files[0].LinesDeleted)
	}
	diff, err := session.CommitFileDiff(context.Background(), snapshot.Commits[0], files[0], DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff.Patch, "+second") {
		t.Errorf("unexpected commit diff %q", diff.Patch)
	}
	blame, err := session.BlameFile(context.Background(), File{Path: "file.txt", Tracked: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(blame) != 1 || blame[0].Author != "Desktop Test" || blame[0].Text != "second" ||
		blame[0].Hash != snapshot.Commits[0].Hash || blame[0].Date == "" {
		t.Fatalf("unexpected blame output %#v", blame)
	}
}

func TestBranchCommitsReadWithoutCheckout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")

	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "feature work")
	runGit(t, dir, "checkout", "main")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	commits, err := session.BranchCommits(context.Background(), "feature", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Subject != "feature work" {
		t.Fatalf("unexpected feature commits %#v", commits)
	}
	// The Worktrees page names a worktree's commits by its HEAD.
	byHead, err := session.BranchCommits(context.Background(), commits[0].Hash, 20)
	if err != nil || len(byHead) != 2 || byHead[0].Hash != commits[0].Hash {
		t.Fatalf("commits of a hash: %#v, %v", byHead, err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "main" {
		t.Errorf("browsing feature checked it out: branch %q", snapshot.Branch)
	}
}

// A branch filter names a branch, not an equally named tag. Both the normal
// log path and hash-specific filtering must retain commits that advance the
// local branch after the tag was created.
func TestSearchCommitsPrefersLocalBranchOverSameNamedTag(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "commit", "--allow-empty", "-m", "tagged base")
	runGit(t, dir, "tag", "main")
	runGit(t, dir, "commit", "--allow-empty", "-m", "new branch tip")
	branchTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	matches, err := session.SearchCommits(context.Background(), CommitFilter{Branch: "main", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 || matches[0].Hash != branchTip {
		t.Fatalf("branch filter resolved the same-named tag instead: %#v", matches)
	}
	branchCommits, err := session.BranchCommits(context.Background(), "main", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(branchCommits) != 2 || branchCommits[0].Hash != branchTip {
		t.Fatalf("branch page resolved the same-named tag instead: %#v", branchCommits)
	}
	hashMatches, err := session.SearchCommits(context.Background(), CommitFilter{Branch: "main", Query: branchTip, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(hashMatches) != 1 || hashMatches[0].Hash != branchTip {
		t.Fatalf("hash query resolved the same-named tag instead: %#v", hashMatches)
	}
}

// The branches overlap in time, and the base's clock is ahead of its
// children. Both graph orders must still put the base last.
func TestSearchCommitsGraphOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Graph Test")
	runGit(t, dir, "config", "user.email", "graph@example.com")
	commitAt := func(subject, at string) {
		t.Helper()
		cmd := exec.Command("git", "-C", dir, "commit", "--allow-empty", "-m", subject)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("commit %q: %v: %s", subject, err, output)
		}
	}
	commitAt("base", "2000-01-06T00:00:00Z")
	runGit(t, dir, "branch", "side")
	commitAt("main-1", "2000-01-02T00:00:00Z")
	commitAt("main-2", "2000-01-05T00:00:00Z")
	runGit(t, dir, "checkout", "side")
	commitAt("side-1", "2000-01-03T00:00:00Z")
	commitAt("side-2", "2000-01-04T00:00:00Z")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		order CommitOrder
		want  []string
	}{
		{CommitOrderDate, []string{"main-2", "side-2", "side-1", "main-1", "base"}},
		{CommitOrderTopological, []string{"main-2", "main-1", "side-2", "side-1", "base"}},
	} {
		for _, limit := range []int{2, len(test.want)} {
			commits, err := session.SearchCommits(context.Background(), CommitFilter{Limit: limit, Order: test.order})
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, len(commits))
			for i := range commits {
				got[i] = commits[i].Subject
			}
			if !slices.Equal(got, test.want[:limit]) {
				t.Fatalf("order %d, limit %d = %v, want %v", test.order, limit, got, test.want[:limit])
			}
		}
	}
}

func TestSearchCommitsCombinesTimeWithMessageAndHashFilters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Time Test")
	runGit(t, dir, "config", "user.email", "time@example.com")
	cmd := exec.Command("git", "-C", dir, "commit", "--allow-empty", "-m", "old shared message")
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2001-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2001-01-01T00:00:00Z")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create old commit: %v: %s", err, output)
	}
	oldHash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "commit", "--allow-empty", "-m", "new shared message")
	newHash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	all, err := session.SearchCommits(context.Background(), CommitFilter{Query: "shared message", Limit: 20})
	if err != nil || len(all) != 2 {
		t.Fatalf("the default all-time message search = %+v, %v", all, err)
	}
	recent, err := session.SearchCommits(context.Background(), CommitFilter{
		Query: "shared message", Since: time.Now().Add(-24 * time.Hour), Limit: 20,
	})
	if err != nil || len(recent) != 1 || recent[0].Hash != newHash {
		t.Fatalf("time and message search = %+v, %v; want only the new commit", recent, err)
	}
	byHash, err := session.SearchCommits(context.Background(), CommitFilter{
		Query: newHash, Since: time.Now().Add(-24 * time.Hour), Limit: 20,
	})
	if err != nil || len(byHash) != 1 || byHash[0].Hash != newHash {
		t.Fatalf("time and hash search = %+v, %v; want only the new commit", byHash, err)
	}
	oldByHash, err := session.SearchCommits(context.Background(), CommitFilter{
		Query: oldHash, Since: time.Now().Add(-24 * time.Hour), Limit: 20,
	})
	if err != nil || len(oldByHash) != 0 {
		t.Fatalf("hash query bypassed the time filter: %+v, %v", oldByHash, err)
	}
	if _, err := session.SearchCommits(context.Background(), CommitFilter{
		Since: time.Now(), Until: time.Now().Add(-time.Hour), Limit: 1,
	}); err == nil {
		t.Fatal("an end time before the start time was accepted")
	}
}

func TestCommitHistoryPagesFollowCapturedCheckout(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	opened, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(*gitSession)
	branch, revision, err := session.CommitHistoryHead(ctx)
	if err != nil || branch != "main" || revision != "" {
		t.Fatalf("unborn checkout = %q, %q, %v", branch, revision, err)
	}
	runGit(t, dir, "commit", "--allow-empty", "-m", "base")
	runGit(t, dir, "commit", "--allow-empty", "-m", "main tip")
	branch, revision, err = session.CommitHistoryHead(ctx)
	if err != nil || branch != "main" || revision == "" {
		t.Fatalf("main checkout = %q, %q, %v", branch, revision, err)
	}
	order, err := session.CommitHistoryOrder(ctx, revision, time.Time{}, time.Time{}, CommitHistorySearch{})
	if err != nil || len(order) != 2 {
		t.Fatalf("captured checkout order = %v, %v", order, err)
	}
	first, err := session.CommitHistoryPage(ctx, order[:1])
	if err != nil || len(first) != 1 || first[0].Subject != "main tip" {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	runGit(t, dir, "checkout", "-b", "feature", "HEAD~1")
	runGit(t, dir, "commit", "--allow-empty", "-m", "feature tip")
	second, err := session.CommitHistoryPage(ctx, order[1:])
	if err != nil || len(second) != 1 || second[0].Subject != "base" {
		t.Fatalf("old checkout second page = %+v, %v", second, err)
	}
	branch, revision, err = session.CommitHistoryHead(ctx)
	if err != nil || branch != "feature" || revision == "" {
		t.Fatalf("refreshed checkout = %q, %q, %v", branch, revision, err)
	}
	order, err = session.CommitHistoryOrder(ctx, revision, time.Time{}, time.Time{}, CommitHistorySearch{})
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := session.CommitHistoryPage(ctx, order)
	if err != nil || len(refreshed) != 2 || refreshed[0].Subject != "feature tip" {
		t.Fatalf("refreshed history = %+v, %v", refreshed, err)
	}
	runGit(t, dir, "checkout", "--detach", "HEAD")
	if branch, detached, err := session.CommitHistoryHead(ctx); err != nil || branch != "" || detached != revision {
		t.Fatalf("detached checkout = %q, %q, %v", branch, detached, err)
	}
}

func TestCommitHistoryOrderPagesMatchTheCompleteOrder(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	for i := 0; i < 7; i++ {
		writeHistoryCommit(t, dir, fmt.Sprintf("file-%d.txt", i), fmt.Sprintf("contents %d\n", i), fmt.Sprintf("commit %d", i))
	}
	ctx := context.Background()
	reader := session.(*gitSession)
	_, revision, err := reader.CommitHistoryHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	complete, err := reader.CommitHistoryOrder(ctx, revision, time.Time{}, time.Time{}, CommitHistorySearch{})
	if err != nil || len(complete) != 7 {
		t.Fatalf("complete order = %v, %v", complete, err)
	}
	for _, offset := range []int{0, 1, 3, 6, 7, 9} {
		for _, limit := range []int{1, 3, 51} {
			got, err := reader.CommitHistoryOrderPage(ctx, revision, time.Time{}, time.Time{}, CommitHistorySearch{}, offset, limit)
			if err != nil {
				t.Fatalf("offset %d limit %d: %v", offset, limit, err)
			}
			want := []string(nil)
			if offset < len(complete) {
				want = complete[offset:min(offset+limit, len(complete))]
			}
			if !slices.Equal(got, want) {
				t.Errorf("offset %d limit %d = %v, want %v", offset, limit, got, want)
			}
		}
	}
}

func TestCommitHistoryOrderPageReportsRevisionErrors(t *testing.T) {
	t.Parallel()
	_, session := newHistoryEditingSession(t)
	_, err := session.(*gitSession).CommitHistoryOrderPage(context.Background(), "0000000000000000000000000000000000000000",
		time.Time{}, time.Time{}, CommitHistorySearch{}, 0, 51)
	if err == nil {
		t.Fatal("a missing revision was returned as an empty history")
	}
}

func TestCommitHistoryOrderUsesInclusiveCommitterTimes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	commit := func(subject, timestamp string) {
		cmd := exec.Command("git", "-C", dir, "commit", "--allow-empty", "-m", subject)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z", "GIT_COMMITTER_DATE="+timestamp)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("create commit: %v: %s", err, out)
		}
	}
	commit("end", "2026-10-01T12:30:59Z")
	commit("too old", "2026-10-01T12:29:59Z")
	commit("start", "2026-10-01T12:30:00Z")
	commit("too new", "2026-10-01T12:31:00Z")
	opened, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(*gitSession)
	_, revision, err := session.CommitHistoryHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 10, 1, 12, 30, 0, 0, time.UTC)
	to := from.Add(59 * time.Second)
	order, err := session.CommitHistoryOrder(ctx, revision, from, to, CommitHistorySearch{})
	if err != nil {
		t.Fatal(err)
	}
	commits, err := session.CommitHistoryPage(ctx, order)
	if err != nil || len(commits) != 2 ||
		commits[0].Subject != "end" || commits[0].UnixTimestamp != to.Unix() ||
		commits[1].Subject != "start" || commits[1].UnixTimestamp != from.Unix() {
		t.Fatalf("committer-time order = %+v, %v", commits, err)
	}
	paged, err := session.CommitHistoryOrderPage(ctx, revision, from, to, CommitHistorySearch{}, 1, 1)
	if err != nil || !slices.Equal(paged, order[1:]) {
		t.Fatalf("bounded committer-time page = %v, %v, want %v", paged, err, order[1:])
	}
}

func TestCommitHistorySearchMatchesOldMessagesAuthorsAndHashes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Build Bot+One")
	runGit(t, dir, "config", "user.email", "bot@example.com")
	cmd := exec.Command("git", "-C", dir, "commit", "--allow-empty", "-m", "Old record", "-m", "Needs retry [urgent]")
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2010-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2010-01-01T00:00:00Z")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create old commit: %v: %s", err, output)
	}
	old := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "commit", "--allow-empty", "-m", "Retry another record")
	opened, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(*gitSession)
	_, revision, err := session.CommitHistoryHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, search := range []CommitHistorySearch{
		{Terms: []string{"retry", "[urgent]"}, Author: "bot+one"},
		{Terms: []string{old[:9]}, Author: "bot+one"},
	} {
		order, err := session.CommitHistoryOrder(ctx, revision, time.Time{}, time.Time{}, search)
		if err != nil || !slices.Equal(order, []string{old}) {
			t.Fatalf("matches for %+v = %v, %v", search, order, err)
		}
		paged, err := session.CommitHistoryOrderPage(ctx, revision, time.Time{}, time.Time{}, search, 0, 1)
		if err != nil || !slices.Equal(paged, order) {
			t.Fatalf("bounded matches for %+v = %v, %v, want %v", search, paged, err, old)
		}
	}
}

// SearchCommits narrows Git's history by message, hash, author and branch,
// and treats the message as literal text rather than a regular expression.
func TestSearchCommitsFilters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Ada Lovelace")
	runGit(t, dir, "config", "user.email", "ada@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial setup")

	runGit(t, dir, "checkout", "-b", "feature")
	runGit(t, dir, "config", "user.name", "Grace Hopper")
	runGit(t, dir, "config", "user.email", "grace@example.com")
	runGit(t, dir, "commit", "--allow-empty", "-m", "Feature work")

	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "config", "user.name", "Ada Lovelace")
	runGit(t, dir, "config", "user.email", "ada@example.com")
	runGit(t, dir, "commit", "--allow-empty", "-m", "FIX the README")
	runGit(t, dir, "commit", "--allow-empty", "-m", "deadbeef notes")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	matches, err := session.SearchCommits(context.Background(), CommitFilter{Query: "fix", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Subject != "FIX the README" {
		t.Fatalf("case-insensitive message search = %#v, want the fix commit", matches)
	}

	// The query is literal: "." would match everything as a regular
	// expression, and must match nothing here.
	dots, err := session.SearchCommits(context.Background(), CommitFilter{Query: ".", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(dots) != 0 {
		t.Fatalf("a literal dot matched %d commits, want none", len(dots))
	}

	hexMessage, err := session.SearchCommits(context.Background(), CommitFilter{Query: "deadbeef", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(hexMessage) != 1 || hexMessage[0].Subject != "deadbeef notes" {
		t.Fatalf("hexadecimal message search = %#v, want the deadbeef notes commit", hexMessage)
	}

	byAuthor, err := session.SearchCommits(context.Background(), CommitFilter{Author: "grace", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(byAuthor) != 1 || byAuthor[0].Subject != "Feature work" {
		t.Fatalf("author search = %#v, want the feature commit", byAuthor)
	}

	featureHash := byAuthor[0].Hash
	for _, query := range []string{featureHash, featureHash[:7]} {
		byHash, err := session.SearchCommits(context.Background(), CommitFilter{Query: query, Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		if len(byHash) != 1 || byHash[0].Hash != featureHash {
			t.Fatalf("hash search for %q = %#v, want only the feature commit", query, byHash)
		}
	}
	outsideBranch, err := session.SearchCommits(context.Background(), CommitFilter{Query: featureHash, Branch: "main", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(outsideBranch) != 0 {
		t.Fatalf("hash search escaped its branch filter: %#v", outsideBranch)
	}
	withAuthor, err := session.SearchCommits(context.Background(), CommitFilter{Query: featureHash, Author: "grace", Branch: "feature", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(withAuthor) != 1 || withAuthor[0].Hash != featureHash {
		t.Fatalf("hash and author search = %#v, want only the feature commit", withAuthor)
	}
	wrongAuthor, err := session.SearchCommits(context.Background(), CommitFilter{Query: featureHash, Author: "ada", Branch: "feature", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(wrongAuthor) != 0 {
		t.Fatalf("hash search ignored its author filter: %#v", wrongAuthor)
	}

	onFeature, err := session.SearchCommits(context.Background(), CommitFilter{Branch: "feature", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(onFeature) != 2 || onFeature[0].Subject != "Feature work" {
		t.Fatalf("branch search = %#v, want feature's two commits", onFeature)
	}
	page, err := session.SearchCommits(context.Background(), CommitFilter{Branch: "feature", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Subject != "Feature work" {
		t.Fatalf("a one-commit page = %#v, want the newest commit", page)
	}

	authors, err := session.Authors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantAuthors := []string{"Ada Lovelace", "Grace Hopper"}
	if len(authors) != len(wantAuthors) || authors[0] != wantAuthors[0] || authors[1] != wantAuthors[1] {
		t.Fatalf("authors = %#v, want %#v", authors, wantAuthors)
	}
}

// FileCommits reads a file's own history a page at a time: the skip walks down
// the commits that changed it, newest first, past the commits that did not.
func TestFileCommitsPages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for i := range 5 {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), fmt.Appendf(nil, "line %d\n", i), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "file.txt")
		runGit(t, dir, "commit", "-m", fmt.Sprintf("change %d", i))
	}
	runGit(t, dir, "commit", "--allow-empty", "-m", "unrelated")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	first, err := session.FileCommits(context.Background(), "file.txt", 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].Subject != "change 4" || first[1].Subject != "change 3" {
		t.Fatalf("first page = %#v, want changes 4 and 3", first)
	}
	second, err := session.FileCommits(context.Background(), "file.txt", 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 2 || second[0].Subject != "change 2" || second[1].Subject != "change 1" {
		t.Fatalf("second page = %#v, want changes 2 and 1", second)
	}
	last, err := session.FileCommits(context.Background(), "file.txt", 2, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(last) != 1 || last[0].Subject != "change 0" {
		t.Fatalf("last page = %#v, want change 0 alone", last)
	}
	beyond, err := session.FileCommits(context.Background(), "file.txt", 2, 9)
	if err != nil {
		t.Fatal(err)
	}
	if len(beyond) != 0 {
		t.Fatalf("a page past the history = %#v, want none", beyond)
	}
	paged := slices.Concat(first, second, last)
	got := make([]string, 0, len(paged))
	for _, commit := range paged {
		got = append(got, commit.Hash)
	}
	want := strings.Fields(gitOutput(t, dir, "log", "--topo-order", "--follow", "--format=%H", "HEAD", "--", "file.txt"))
	if !slices.Equal(got, want) {
		t.Fatalf("paged file history = %v, want exact Git log %v", got, want)
	}
}

func TestFileCommitsIncludingMatchesGitLogAcrossPages(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "root")
	runGit(t, dir, "checkout", "-b", "feature")
	writeHistoryCommit(t, dir, "feature.txt", "one\n", "add feature")
	writeHistoryCommit(t, dir, "feature.txt", "two\n", "edit feature")
	origin := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "checkout", "main")
	writeHistoryCommit(t, dir, "feature.txt", "main\n", "newer main edit")

	ctx := context.Background()
	current, err := session.FileCommits(ctx, "feature.txt", 10, 0)
	if err != nil || len(current) != 1 || current[0].Subject != "newer main edit" {
		t.Fatalf("file history from the checkout = %+v, %v", current, err)
	}
	want := strings.Fields(gitOutput(t, dir,
		"log", "--topo-order", "--follow", "--show-pulls", "--format=%H", "HEAD", origin, "--", "feature.txt"))
	var got []string
	for skip := 0; ; skip++ {
		page, err := session.FileCommitsIncluding(ctx, "feature.txt", origin, 1, skip)
		if err != nil {
			t.Fatalf("combined file history page %d: %v", skip, err)
		}
		if len(page) > 1 {
			t.Fatalf("one-commit page %d returned %d commits", skip, len(page))
		}
		for _, commit := range page {
			got = append(got, commit.Hash)
		}
		if len(page) == 0 {
			break
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("combined file history = %v, want exact Git log %v", got, want)
	}
	if len(got) != 3 || got[1] != origin {
		t.Fatalf("combined history = %v, want a newer edit followed by the selected commit", got)
	}
}

func TestHistoriesMatchGitOnNonLinearClockSkew(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	commitAt := func(message, date string) {
		t.Helper()
		cmd := exec.Command("git", "-C", dir, "commit", "-m", message)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("commit %s: %v: %s", message, err, output)
		}
	}
	writeStage := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "--", "file.txt")
	}
	writeStage("base\n")
	commitAt("root", "2024-01-01T00:00:00Z")
	runGit(t, dir, "checkout", "-b", "feature")
	writeStage("feature\n")
	commitAt("feature", "2024-01-03T00:00:00Z")
	origin := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "checkout", "main")
	writeStage("main\n")
	commitAt("main", "2024-01-04T00:00:00Z")
	runGitExpectFailure(t, dir, "merge", "feature")
	writeStage("merged\n")
	// The merge is deliberately older than both of its parents. Git's own
	// default traversal, not a timestamp sort in the app, defines the order.
	commitAt("merge", "2024-01-02T00:00:00Z")

	readPages := func(read func(skip int) ([]Commit, error)) []string {
		t.Helper()
		var hashes []string
		for skip := 0; ; skip += 2 {
			if skip > 20 {
				t.Fatal("history paging did not reach an empty page")
			}
			page, err := read(skip)
			if err != nil {
				t.Fatal(err)
			}
			if len(page) > 2 {
				t.Fatalf("two-commit page returned %d commits", len(page))
			}
			for _, commit := range page {
				hashes = append(hashes, commit.Hash)
			}
			if len(page) == 0 {
				return hashes
			}
		}
	}
	ctx := context.Background()
	gotHistory := readPages(func(skip int) ([]Commit, error) {
		return session.RecentCommits(ctx, 2, skip)
	})
	wantHistory := strings.Fields(gitOutput(t, dir, "log", "--exclude=refs/lazygitgo/*", "--all", "--format=%H"))
	if !slices.Equal(gotHistory, wantHistory) || len(gotHistory) != 4 {
		t.Fatalf("non-linear commit history = %v, want exact Git log %v", gotHistory, wantHistory)
	}

	gotFile := readPages(func(skip int) ([]Commit, error) {
		return session.FileCommitsIncluding(ctx, "file.txt", origin, 2, skip)
	})
	wantFile := strings.Fields(gitOutput(t, dir,
		"log", "--show-pulls", "--format=%H", "HEAD", origin, "--", "file.txt"))
	// Commits and merges are two logs interleaved by date, so with skewed
	// clocks a merge need not sit where one log would put it.
	slices.Sort(gotFile)
	slices.Sort(wantFile)
	if !slices.Equal(gotFile, wantFile) || len(gotFile) < 3 || !slices.Contains(gotFile, origin) {
		t.Fatalf("non-linear file history = %v, want exact Git log %v with origin %s", gotFile, wantFile, origin)
	}
}

func TestDiscardTrackedAndUntrackedChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	trackedPath := filepath.Join(dir, "tracked.txt")
	if err := os.WriteFile(trackedPath, []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(trackedPath, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	untrackedPath := filepath.Join(dir, "untracked.txt")
	if err := os.WriteFile(untrackedPath, []byte("remove me\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range snapshot.Files {
		if err := session.Discard(context.Background(), file); err != nil {
			t.Fatal(err)
		}
	}

	content, err := os.ReadFile(trackedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "original\n" {
		t.Errorf("tracked content %q, want original", content)
	}
	if _, err := os.Stat(untrackedPath); !os.IsNotExist(err) {
		t.Errorf("untracked file still exists: %v", err)
	}
}

func TestLocalBranchLifecycle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.CreateBranch(context.Background(), "feature", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "feature work", "", false); err != nil {
		t.Fatal(err)
	}
	if err := session.RenameBranch(context.Background(), "feature", "topic"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "topic" {
		t.Errorf("current branch %q, want topic", snapshot.Branch)
	}
	if err := session.CheckoutBranch(context.Background(), "main"); err != nil {
		t.Fatal(err)
	}
	if err := session.MergeBranch(context.Background(), "topic"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "feature.txt")); err != nil {
		t.Fatalf("merged file missing: %v", err)
	}
	if err := session.DeleteBranch(context.Background(), "topic", false); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Branches) != 1 || snapshot.Branches[0].Name != "main" {
		t.Errorf("unexpected branches %#v", snapshot.Branches)
	}
}

func TestSessionRecordsCommandsInTheLog(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("content\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Snapshot(context.Background()); err != nil {
		t.Fatal(err)
	}

	entries := session.CommandLog().Entries()
	if len(entries) == 0 {
		t.Fatal("the session ran Git without recording it")
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Command, "git ") {
			t.Errorf("logged command %q is not a Git command", entry.Command)
		}
	}
}

func TestPullBranchFastForwardsAnUncheckedOutBranch(t *testing.T) {
	t.Parallel()
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, t.TempDir(), "init", "--bare", remote)

	seed := t.TempDir()
	runGit(t, seed, "init", "--initial-branch=main")
	runGit(t, seed, "config", "user.name", "Remote Test")
	runGit(t, seed, "config", "user.email", "remote@example.com")
	runGit(t, seed, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(seed, "shared.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "shared.txt")
	runGit(t, seed, "commit", "-m", "initial")
	runGit(t, seed, "push", "origin", "main")
	runGit(t, remote, "symbolic-ref", "HEAD", "refs/heads/main")

	runGit(t, seed, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(seed, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "feature.txt")
	runGit(t, seed, "commit", "-m", "feature work")
	runGit(t, seed, "push", "-u", "origin", "feature")
	runGit(t, seed, "checkout", "main")

	dir := filepath.Join(t.TempDir(), "clone")
	runGit(t, t.TempDir(), "clone", remote, dir)
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "branch", "--track", "feature", "origin/feature")

	// The remote feature gains a commit the clone has not seen; pulling the
	// branch while main is checked out moves only its ref.
	runGit(t, seed, "checkout", "feature")
	if err := os.WriteFile(filepath.Join(seed, "feature.txt"), []byte("feature again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "feature.txt")
	runGit(t, seed, "commit", "-m", "more feature work")
	runGit(t, seed, "push", "origin", "feature")
	remoteFeature := strings.TrimSpace(gitOutput(t, seed, "rev-parse", "HEAD"))

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.PullBranch(context.Background(), "feature"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/feature")); got != remoteFeature {
		t.Fatalf("feature at %q, want %q", got, remoteFeature)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "symbolic-ref", "--short", "HEAD")); got != "main" {
		t.Fatalf("pull switched to %q, want main", got)
	}

	// Fast-forwarding the checked-out branch takes the working tree along.
	runGit(t, seed, "checkout", "main")
	if err := os.WriteFile(filepath.Join(seed, "shared.txt"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, seed, "add", "shared.txt")
	runGit(t, seed, "commit", "-m", "remote main change")
	runGit(t, seed, "push", "origin", "main")
	remoteMain := strings.TrimSpace(gitOutput(t, seed, "rev-parse", "HEAD"))

	if err := session.FastForwardBranch(context.Background(), "main"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != remoteMain {
		t.Fatalf("main at %q, want %q", got, remoteMain)
	}
	content, err := os.ReadFile(filepath.Join(dir, "shared.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "second\n" {
		t.Fatalf("fast-forward left %q on disk, want second", content)
	}
}

func TestRebaseOntoBranch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "base.txt")
	runGit(t, dir, "commit", "-m", "initial")

	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "feature.txt")
	runGit(t, dir, "commit", "-m", "feature work")

	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "main.txt")
	runGit(t, dir, "commit", "-m", "main work")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.RebaseOntoBranch(context.Background(), "feature"); err != nil {
		t.Fatal(err)
	}
	// feature is now an ancestor of main, which is what a rebase onto it
	// means, and main keeps its own commit.
	runGit(t, dir, "merge-base", "--is-ancestor", "feature", "main")
	if got := strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%s")); got != "main work" {
		t.Fatalf("tip %q, want main work", got)
	}
}

func TestForceCheckoutBranchDiscardsConflictingWork(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")
	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "feature work")
	runGit(t, dir, "checkout", "main")
	// Uncommitted work in the way of the checkout.
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("dirty\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.CheckoutBranch(context.Background(), "feature"); err == nil {
		t.Fatal("a plain checkout over dirty work succeeded")
	}
	if err := session.ForceCheckoutBranch(context.Background(), "feature"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "symbolic-ref", "--short", "HEAD")); got != "feature" {
		t.Fatalf("checked out %q, want feature", got)
	}
}

func TestFetchPullAndPush(t *testing.T) {
	t.Parallel()
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, t.TempDir(), "init", "--bare", remote)

	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(dir, "shared.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "shared.txt")
	runGit(t, dir, "commit", "-m", "initial")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Push(context.Background()); err != nil {
		t.Fatal(err)
	}
	if upstream := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "--abbrev-ref", "@{upstream}")); upstream != "origin/main" {
		t.Fatalf("upstream %q, want origin/main", upstream)
	}

	other := t.TempDir()
	runGit(t, other, "init", "--initial-branch=main")
	runGit(t, other, "config", "user.name", "Remote Test")
	runGit(t, other, "config", "user.email", "remote@example.com")
	runGit(t, other, "remote", "add", "origin", remote)
	runGit(t, other, "fetch", "origin", "main")
	runGit(t, other, "reset", "--hard", "origin/main")
	if err := os.WriteFile(filepath.Join(other, "shared.txt"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, other, "add", "shared.txt")
	runGit(t, other, "commit", "-m", "remote change")
	runGit(t, other, "push", "origin", "main")

	if err := session.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/main")), strings.TrimSpace(gitOutput(t, other, "rev-parse", "HEAD")); got != want {
		t.Fatalf("fetched revision %q, want %q", got, want)
	}
	if err := session.Pull(context.Background()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "shared.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "second\n" {
		t.Fatalf("pulled content %q, want second", content)
	}

	if err := os.WriteFile(filepath.Join(dir, "local.txt"), []byte("local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "local change", "", false); err != nil {
		t.Fatal(err)
	}
	if err := session.Push(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(gitOutput(t, remote, "rev-parse", "refs/heads/main")), strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != want {
		t.Fatalf("pushed revision %q, want %q", got, want)
	}
}

func newDivergedPullSession(t *testing.T) (string, FullSession, string, string) {
	t.Helper()
	// A user's global pull policy must not hide the unset-configuration case.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, dir, "init", "--bare", remote)
	runGit(t, dir, "remote", "add", "origin", remote)
	if err := session.Push(context.Background()); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, dir, "clone", "--branch", "main", remote, other)
	runGit(t, other, "config", "user.name", "Remote Test")
	runGit(t, other, "config", "user.email", "remote@example.com")
	writeHistoryCommit(t, dir, "local.txt", "local\n", "local")
	localTip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	writeHistoryCommit(t, other, "remote.txt", "remote\n", "remote")
	remoteTip := strings.TrimSpace(gitOutput(t, other, "rev-parse", "HEAD"))
	runGit(t, other, "push", "origin", "main")
	return dir, session, localTip, remoteTip
}

func TestPullDivergenceHasTypedRecovery(t *testing.T) {
	dir, session, localTip, _ := newDivergedPullSession(t)
	err := session.Pull(context.Background())
	if !errors.Is(err, ErrPullDiverged) {
		t.Fatalf("divergent pull error = %v, want ErrPullDiverged", err)
	}
	if !strings.Contains(err.Error(), "Need to specify how to reconcile divergent branches") {
		t.Fatalf("divergent pull lost Git's diagnostic: %v", err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != localTip {
		t.Fatalf("rejected pull moved HEAD to %s, want %s", got, localTip)
	}
}

func TestPullWithStrategyReconcilesDivergentBranches(t *testing.T) {
	for _, test := range []struct {
		name     string
		strategy PullStrategy
	}{
		{name: "merge", strategy: PullMerge},
		{name: "rebase", strategy: PullRebase},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, session, localTip, remoteTip := newDivergedPullSession(t)
			if err := session.Pull(context.Background()); !errors.Is(err, ErrPullDiverged) {
				t.Fatalf("initial pull error = %v, want ErrPullDiverged", err)
			}
			if err := session.PullWithStrategy(context.Background(), test.strategy); err != nil {
				t.Fatalf("PullWithStrategy(%v): %v", test.strategy, err)
			}
			runGit(t, dir, "merge-base", "--is-ancestor", remoteTip, "HEAD")
			switch test.strategy {
			case PullMerge:
				parents := strings.Fields(gitOutput(t, dir, "rev-list", "--parents", "-n", "1", "HEAD"))
				if len(parents) != 3 || parents[1] != localTip || parents[2] != remoteTip {
					t.Fatalf("merge HEAD and parents = %v, want local %s then remote %s", parents, localTip, remoteTip)
				}
			case PullRebase:
				if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD^")); got != remoteTip {
					t.Fatalf("rebased local commit parent = %s, want remote tip %s", got, remoteTip)
				}
				if got := gitOutput(t, dir, "log", "-1", "--format=%s"); got != "local\n" {
					t.Fatalf("rebased tip subject = %q, want local commit", got)
				}
			}
			// Recovery applies to this pull only; it never edits pull.rebase.
			runGitExpectFailure(t, dir, "config", "--local", "--get", "pull.rebase")
		})
	}
}

func TestFetchRemoteLeavesOtherRemoteTrackingRefsUntouched(t *testing.T) {
	t.Parallel()
	origin := filepath.Join(t.TempDir(), "origin.git")
	mirror := filepath.Join(t.TempDir(), "mirror.git")
	for _, remote := range []string{origin, mirror} {
		runGit(t, t.TempDir(), "init", "--bare", remote)
	}
	source := t.TempDir()
	runGit(t, source, "init", "--initial-branch=main")
	runGit(t, source, "config", "user.name", "Remote Test")
	runGit(t, source, "config", "user.email", "remote@example.com")
	runGit(t, source, "remote", "add", "origin", origin)
	runGit(t, source, "remote", "add", "mirror", mirror)
	if err := os.WriteFile(filepath.Join(source, "shared.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, source, "add", "shared.txt")
	runGit(t, source, "commit", "-m", "initial")
	runGit(t, source, "push", "origin", "main")
	runGit(t, source, "push", "mirror", "main")
	initial := strings.TrimSpace(gitOutput(t, source, "rev-parse", "HEAD"))

	dir := t.TempDir()
	runGit(t, dir, "clone", "--branch", "main", origin, filepath.Join(dir, "clone"))
	dir = filepath.Join(dir, "clone")
	runGit(t, dir, "remote", "add", "mirror", mirror)
	runGit(t, dir, "fetch", "mirror")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "shared.txt"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, source, "add", "shared.txt")
	runGit(t, source, "commit", "-m", "remote change")
	runGit(t, source, "push", "origin", "main")
	runGit(t, source, "push", "mirror", "main")
	updated := strings.TrimSpace(gitOutput(t, source, "rev-parse", "HEAD"))

	if err := session.FetchRemote(context.Background(), "origin"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/main")); got != updated {
		t.Fatalf("selected remote ref = %q, want %q", got, updated)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "mirror/main")); got != initial {
		t.Fatalf("unselected remote ref = %q, want original %q", got, initial)
	}
}

func TestRemoteLifecycle(t *testing.T) {
	t.Parallel()
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, t.TempDir(), "init", "--bare", remote)
	source := t.TempDir()
	runGit(t, source, "init", "--initial-branch=main")
	runGit(t, source, "config", "user.name", "Remote Test")
	runGit(t, source, "config", "user.email", "remote@example.com")
	runGit(t, source, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(source, "main.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, source, "add", "main.txt")
	runGit(t, source, "commit", "-m", "initial")
	runGit(t, source, "push", "origin", "main")
	runGit(t, source, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(source, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, source, "add", "feature.txt")
	runGit(t, source, "commit", "-m", "feature")
	runGit(t, source, "push", "origin", "feature")

	parent := t.TempDir()
	dir := filepath.Join(parent, "clone")
	runGit(t, parent, "clone", "--branch", "main", remote, dir)
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Remotes) != 1 || snapshot.Remotes[0].Name != "origin" {
		t.Fatalf("unexpected remotes %#v", snapshot.Remotes)
	}
	if !hasRemoteBranch(snapshot.Remotes[0].Branches, "feature") {
		t.Fatalf("feature missing from remote branches %#v", snapshot.Remotes[0].Branches)
	}
	if err := session.CheckoutCommit(context.Background(), Commit{
		Hash: "origin/feature", ShortHash: "origin/feature",
	}); err != nil {
		t.Fatal(err)
	}
	runGitExpectFailure(t, dir, "symbolic-ref", "-q", "HEAD")
	if got, want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")), strings.TrimSpace(gitOutput(t, dir, "rev-parse", "origin/feature")); got != want {
		t.Fatalf("detached HEAD = %q, want remote branch revision %q", got, want)
	}
	if err := session.CheckoutRemoteBranch(context.Background(), "origin", "feature", "topic"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "topic" {
		t.Fatalf("branch %q, want topic", snapshot.Branch)
	}
	if err := session.UnsetUpstream(context.Background(), "topic"); err != nil {
		t.Fatal(err)
	}
	runGitExpectFailure(t, dir, "rev-parse", "--abbrev-ref", "topic@{upstream}")
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range snapshot.Branches {
		if branch.Name == "topic" && (branch.UpstreamRemote != "" || branch.UpstreamBranch != "") {
			t.Fatalf("unset upstream = %s/%s", branch.UpstreamRemote, branch.UpstreamBranch)
		}
	}
	if err := session.SetUpstream(context.Background(), "origin", "feature", "topic"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "--abbrev-ref", "topic@{upstream}")); got != "origin/feature" {
		t.Fatalf("upstream = %q, want origin/feature", got)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range snapshot.Branches {
		if branch.Name == "topic" && (branch.UpstreamRemote != "origin" || branch.UpstreamBranch != "feature") {
			t.Fatalf("snapshot upstream = %s/%s", branch.UpstreamRemote, branch.UpstreamBranch)
		}
	}
	if err := session.AddRemote(context.Background(), "mirror", remote); err != nil {
		t.Fatal(err)
	}
	updatedRemote := filepath.Join(t.TempDir(), "updated.git")
	runGit(t, t.TempDir(), "init", "--bare", updatedRemote)
	if err := session.UpdateRemote(context.Background(), "mirror", "backup", updatedRemote); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "remote", "get-url", "backup")); got != updatedRemote {
		t.Fatalf("updated remote URL = %q, want %q", got, updatedRemote)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range snapshot.Remotes {
		if item.Name == "mirror" {
			t.Fatal("the old remote name survived the update")
		}
		if item.Name == "backup" && (len(item.URLs) != 1 || item.URLs[0] != updatedRemote) {
			t.Fatalf("updated snapshot remote = %#v", item)
		}
	}
	if err := session.RemoveRemote(context.Background(), "backup"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "remote")); got != "origin" {
		t.Fatalf("remotes %q, want origin", got)
	}
	if err := session.DeleteRemoteBranch(context.Background(), "origin", "feature"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "ls-remote", "--heads", "origin", "feature")); got != "" {
		t.Fatalf("deleted remote branch remains: %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "--verify", "topic")); got == "" {
		t.Fatal("deleting the remote branch deleted the local topic branch")
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hasRemoteBranch(snapshot.Remotes[0].Branches, "feature") {
		t.Fatal("the deleted remote branch survived the snapshot refresh")
	}
}

// Stashing the index alone puts the staged files away while the unstaged
// work stays in the tree, as git stash push --staged does.
func TestStashStagedChangesKeepsTheWorkTree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	staged := filepath.Join(dir, "staged.txt")
	working := filepath.Join(dir, "working.txt")
	for _, path := range []string{staged, working} {
		if err := os.WriteFile(path, []byte("initial\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "staged.txt", "working.txt")
	runGit(t, dir, "commit", "-m", "initial")

	if err := os.WriteFile(staged, []byte("staged line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "staged.txt")
	if err := os.WriteFile(working, []byte("working line\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StashStagedChanges(context.Background(), "index only"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 1 || !strings.Contains(snapshot.Stashes[0].Name, "index only") {
		t.Fatalf("unexpected stashes %#v", snapshot.Stashes)
	}
	if content, err := os.ReadFile(working); err != nil || string(content) != "working line\n" {
		t.Fatalf("the unstaged work left the tree: %q, err %v", content, err)
	}
	if content, err := os.ReadFile(staged); err != nil || string(content) != "initial\n" {
		t.Fatalf("the staged file stayed in the tree: %q, err %v", content, err)
	}
	if cached := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); cached != "" {
		t.Fatalf("the index still holds %q", cached)
	}
	stagedDiff, err := session.StashFileDiff(context.Background(), 0,
		CommitFile{Path: "staged.txt", Status: "M"}, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stagedDiff.Patch, "+staged line") {
		t.Fatalf("the stash misses the index: %q", stagedDiff.Patch)
	}
	if strings.Contains(stagedDiff.Patch, "+working line") {
		t.Fatalf("the stash took the unstaged work too: %q", stagedDiff.Patch)
	}
}

func TestStashLifecycle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	tracked := filepath.Join(dir, "tracked.txt")
	untracked := filepath.Join(dir, "untracked.txt")
	if err := os.WriteFile(tracked, []byte("initial\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(tracked, []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(untracked, []byte("untracked\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StashChanges(context.Background(), "work in progress", true); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 1 || !strings.Contains(snapshot.Stashes[0].Name, "work in progress") {
		t.Fatalf("unexpected stashes %#v", snapshot.Stashes)
	}
	if snapshot.ChangeCount() != 0 {
		t.Fatalf("working tree not clean after stash: %#v", snapshot.Files)
	}
	files, err := session.StashFiles(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	statusByPath := map[string]string{}
	for _, file := range files {
		statusByPath[file.Path] = file.Status
	}
	if statusByPath["tracked.txt"] != "M" || statusByPath["untracked.txt"] != "A" {
		t.Fatalf("unexpected stash files %#v", files)
	}
	trackedDiff, err := session.StashFileDiff(context.Background(), 0,
		CommitFile{Path: "tracked.txt", Status: "M"}, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(trackedDiff.Patch, "+changed") || strings.Contains(trackedDiff.Patch, "+untracked") {
		t.Fatalf("unexpected tracked stash diff %q", trackedDiff.Patch)
	}
	untrackedDiff, err := session.StashFileDiff(context.Background(), 0,
		CommitFile{Path: "untracked.txt", Status: "A"}, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(untrackedDiff.Patch, "+untracked") || strings.Contains(untrackedDiff.Patch, "+changed") {
		t.Fatalf("unexpected untracked stash diff %q", untrackedDiff.Patch)
	}
	if err := session.RenameStash(context.Background(), 0, "renamed work"); err != nil {
		t.Fatal(err)
	}
	if err := session.ApplyStash(context.Background(), 0, false); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(tracked); err != nil || string(content) != "changed\n" {
		t.Fatalf("applied tracked content %q, err %v", content, err)
	}
	runGit(t, dir, "reset", "--hard", "HEAD")
	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}
	if err := session.ApplyStash(context.Background(), 0, true); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 0 {
		t.Fatalf("stash still present after pop: %#v", snapshot.Stashes)
	}
	runGit(t, dir, "reset", "--hard", "HEAD")
	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tracked, []byte("drop me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StashChanges(context.Background(), "drop me", false); err != nil {
		t.Fatal(err)
	}
	if err := session.DropStash(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 0 {
		t.Fatalf("stash still present after drop: %#v", snapshot.Stashes)
	}
}

// stashFileFixture makes a repository whose stash saves changes to both
// committed files and takes one untracked file along: one.txt and two.txt
// hold "initial" in the committed tree and "saved one"/"saved two" in the
// saved work, and the untracked new.txt holds "saved new" there.
func stashFileFixture(t *testing.T) (FullSession, string) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("initial\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "one.txt", "two.txt")
	runGit(t, dir, "commit", "-m", "initial")
	for _, name := range []string{"one.txt", "two.txt", "new.txt"} {
		content := "saved " + strings.TrimSuffix(name, ".txt") + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StashChanges(context.Background(), "delicate work", true); err != nil {
		t.Fatal(err)
	}
	return session, dir
}

// stashFilesByPath indexes one stash's saved files by their paths.
func stashFilesByPath(t *testing.T, session StashSession, index int) map[string]CommitFile {
	t.Helper()
	files, err := session.StashFiles(context.Background(), index)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]CommitFile{}
	for _, file := range files {
		byPath[file.Path] = file
	}
	return byPath
}

// ApplyStashFile writes one saved file's version into the working tree and
// leaves the saved work saved: the file it applied is still listed and the
// other saved files land nowhere.
func TestApplyStashFileLeavesTheSavedWorkSaved(t *testing.T) {
	t.Parallel()
	session, dir := stashFileFixture(t)

	files := stashFilesByPath(t, session, 0)
	one, untracked := files["one.txt"], files["new.txt"]
	if one.Path == "" || untracked.Path == "" {
		t.Fatalf("the stash misses the files to apply: %#v", files)
	}

	// A tracked file's saved version lands in the tree, and only it.
	if err := session.ApplyStashFile(context.Background(), 0, one); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "one.txt")); err != nil || string(content) != "saved one\n" {
		t.Fatalf("applied one.txt holds %q, err %v", content, err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "two.txt")); err != nil || string(content) != "initial\n" {
		t.Fatalf("apply touched two.txt: %q, err %v", content, err)
	}

	// An untracked file rode in its own commit beside the stash: applying
	// it brings the file back rather than taking anything out of the tree.
	if err := session.ApplyStashFile(context.Background(), 0, untracked); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "new.txt")); err != nil || string(content) != "saved new\n" {
		t.Fatalf("applied new.txt holds %q, err %v", content, err)
	}

	// Applying is no discard: the saved work still holds every file.
	after := stashFilesByPath(t, session, 0)
	if len(after) != len(files) {
		t.Fatalf("applying thinned the saved work: %#v", after)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 1 {
		t.Fatalf("the saved work is gone: %#v", snapshot.Stashes)
	}
}

// DiscardStashFile rewrites the saved work without one file's change: the
// rest stays saved — tracked and untracked alike — and the entry keeps its
// name.
func TestDiscardStashFileRewritesTheSavedWork(t *testing.T) {
	t.Parallel()
	session, dir := stashFileFixture(t)

	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	name := snapshot.Stashes[0].Name
	if err := session.DiscardStashFile(context.Background(), 0,
		CommitFile{Path: "one.txt", Status: "M"}, name); err != nil {
		t.Fatal(err)
	}

	// The entry keeps its name: the rewrite changed the saved work, not
	// what the user called it.
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 1 || snapshot.Stashes[0].Name != name {
		t.Fatalf("the rewrite renamed or lost the entry: %#v", snapshot.Stashes)
	}

	// Only the discarded file leaves the saved work.
	files := stashFilesByPath(t, session, 0)
	if _, dropped := files["one.txt"]; dropped {
		t.Fatalf("the discarded file is still saved: %#v", files)
	}
	if files["two.txt"].Status != "M" || files["new.txt"].Status != "A" {
		t.Fatalf("the rewrite lost more than one file: %#v", files)
	}

	// Applying what is left brings back the kept changes and nothing else.
	if err := session.ApplyStash(context.Background(), 0, false); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "one.txt")); err != nil || string(content) != "initial\n" {
		t.Fatalf("the discarded change came back: %q, err %v", content, err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "two.txt")); err != nil || string(content) != "saved two\n" {
		t.Fatalf("the kept change is missing: %q, err %v", content, err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "new.txt")); err != nil || string(content) != "saved new\n" {
		t.Fatalf("the kept untracked file is missing: %q, err %v", content, err)
	}
}

// Discarding the untracked file out of the saved work takes just that file:
// the changed files stay saved and the rest still applies.
func TestDiscardStashFileDropsAnUntrackedFile(t *testing.T) {
	t.Parallel()
	session, dir := stashFileFixture(t)

	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	name := snapshot.Stashes[0].Name
	if err := session.DiscardStashFile(context.Background(), 0,
		CommitFile{Path: "new.txt", Status: "A"}, name); err != nil {
		t.Fatal(err)
	}

	files := stashFilesByPath(t, session, 0)
	if _, dropped := files["new.txt"]; dropped {
		t.Fatalf("the discarded untracked file is still saved: %#v", files)
	}
	if files["one.txt"].Status != "M" || files["two.txt"].Status != "M" {
		t.Fatalf("the rewrite lost more than one file: %#v", files)
	}

	if err := session.ApplyStash(context.Background(), 0, false); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "one.txt")); err != nil || string(content) != "saved one\n" {
		t.Fatalf("the kept change is missing: %q, err %v", content, err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "two.txt")); err != nil || string(content) != "saved two\n" {
		t.Fatalf("the kept change is missing: %q, err %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the discarded untracked file came back: err %v", err)
	}
}

// DiscardStashFile rewrites the one stash it is given: the other saved work
// keeps its files, and the rewrite rises to the top of the list as any
// written entry does.
func TestDiscardStashFileLeavesOtherStashesAlone(t *testing.T) {
	t.Parallel()
	session, dir := stashFileFixture(t)

	// A second, newer stash on top of the fixture's.
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StashChanges(context.Background(), "second work", false); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second := snapshot.Stashes[0].Name
	older := snapshot.Stashes[1].Name
	if !strings.Contains(older, "delicate work") || !strings.Contains(second, "second work") {
		t.Fatalf("unexpected stashes %#v", snapshot.Stashes)
	}

	if err := session.DiscardStashFile(context.Background(), 1,
		CommitFile{Path: "one.txt", Status: "M"}, older); err != nil {
		t.Fatal(err)
	}

	// The rewritten entry rises to the top keeping its name, and the newer
	// stash sits below it untouched.
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Stashes) != 2 || snapshot.Stashes[0].Name != older || snapshot.Stashes[1].Name != second {
		t.Fatalf("the rewrite moved through the list: %#v", snapshot.Stashes)
	}
	rewritten := stashFilesByPath(t, session, 0)
	if _, dropped := rewritten["one.txt"]; dropped {
		t.Fatalf("the discarded file is still saved: %#v", rewritten)
	}
	if rewritten["two.txt"].Status != "M" || rewritten["new.txt"].Status != "A" {
		t.Fatalf("the rewrite lost more than one file: %#v", rewritten)
	}
	untouched := stashFilesByPath(t, session, 1)
	if untouched["one.txt"].Status != "M" {
		t.Fatalf("the other stash was rewritten too: %#v", untouched)
	}
}

func TestTagLifecycle(t *testing.T) {
	t.Parallel()
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, t.TempDir(), "init", "--bare", remote)
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("release\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "release")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.CreateTag(context.Background(), "v1.0.0", "HEAD", "", false); err != nil {
		t.Fatal(err)
	}
	if err := session.CreateTag(context.Background(), "v1.1.0", "HEAD", "Version 1.1", true); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Tags) != 2 {
		t.Fatalf("unexpected tags %#v", snapshot.Tags)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "cat-file", "-t", "refs/tags/v1.0.0")); got != "commit" {
		t.Fatalf("lightweight tag points to a %q object, want commit", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "for-each-ref", "--format=%(objecttype) %(contents:subject)", "refs/tags/v1.1.0")); got != "tag Version 1.1" {
		t.Fatalf("annotated tag type and message = %q, want tag Version 1.1", got)
	}
	if err := session.PushTag(context.Background(), "origin", "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, remote, "rev-parse", "refs/tags/v1.0.0")); got == "" {
		t.Fatal("pushed tag missing")
	}
	if err := session.DeleteRemoteTag(context.Background(), "origin", "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	tagNames := func(repo string) string {
		return strings.TrimSpace(gitOutput(t, repo, "tag", "--list", "--sort=refname"))
	}
	if names := tagNames(remote); names != "" {
		t.Fatalf("remote tags after deletion = %q, want none", names)
	}
	const bothTags = "v1.0.0\nv1.1.0"
	if names := tagNames(dir); names != bothTags {
		t.Fatalf("local tags after remote deletion = %q, want %q", names, bothTags)
	}
	if err := session.PushAllTags(context.Background()); err != nil {
		t.Fatal(err)
	}
	if names := tagNames(remote); names != bothTags {
		t.Fatalf("remote tags after bulk push = %q, want %q", names, bothTags)
	}
	if err := session.DeleteTag(context.Background(), "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := session.DeleteTag(context.Background(), "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Tags) != 0 {
		t.Fatalf("tags still present after delete: %#v", snapshot.Tags)
	}
	if names := tagNames(remote); names != bothTags {
		t.Fatalf("remote tags after local deletion = %q, want %q", names, bothTags)
	}
}

func TestCherryPickAndRevert(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "base.txt")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "feature.txt")
	runGit(t, dir, "commit", "-m", "feature commit")
	featureHash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "checkout", "main")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var feature Commit
	for _, commit := range snapshot.Commits {
		if commit.Hash == featureHash {
			feature = commit
			break
		}
	}
	if feature.Hash == "" {
		t.Fatalf("feature commit missing from history %#v", snapshot.Commits)
	}
	if err := session.CherryPickCommit(context.Background(), feature); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "feature.txt")); err != nil {
		t.Fatalf("cherry-picked file missing: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := session.RevertCommit(context.Background(), snapshot.Commits[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "feature.txt")); !os.IsNotExist(err) {
		t.Fatalf("reverted file still present: %v", err)
	}
	if count := strings.TrimSpace(gitOutput(t, dir, "rev-list", "--count", "main")); count != "3" {
		t.Fatalf("commit count %q, want 3", count)
	}
}

// A commit deeper than the page a snapshot carries can still be
// cherry-picked: the action builds what it needs from the commit itself, not
// from the bounded list the views loaded.
func TestCherryPickOlderThanTheSnapshotPage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "base.txt")
	runGit(t, dir, "commit", "-m", "base")

	// Build a chain deeper than one page on a feature branch, without one Git
	// process per checkout: commit-tree extends the parent chain directly.
	tree := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD^{tree}"))
	parent := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	deepest := ""
	for i := 0; i <= SnapshotCommitLimit; i++ {
		hash := strings.TrimSpace(gitOutput(t, dir, "commit-tree", tree, "-p", parent, "-m", fmt.Sprintf("deep %d", i)))
		if i == 0 {
			deepest = hash
		}
		parent = hash
	}
	runGit(t, dir, "update-ref", "refs/heads/feature", parent)

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range snapshot.Commits {
		if commit.Hash == deepest {
			t.Fatalf("the deepest commit is inside the snapshot page, so the test cannot prove the fix")
		}
	}
	if err := session.CherryPickCommit(context.Background(), Commit{Hash: deepest, ShortHash: deepest[:7]}); err != nil {
		t.Fatalf("cherry-pick a commit below the snapshot page: %v", err)
	}
	if subject := strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%s")); subject != "deep 0" {
		t.Fatalf("cherry-pick created %q, want deep 0", subject)
	}
}

// RecentCommits pages across every ref with a skip, and refuses a read with
// no page size.
func TestRecentCommitsPages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("file%d.txt", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", name)
		runGit(t, dir, "commit", "-m", fmt.Sprintf("commit %d", i))
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	all, err := session.RecentCommits(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("read %d commits, want 3", len(all))
	}
	got := make([]string, 0, len(all))
	for _, commit := range all {
		got = append(got, commit.Hash)
	}
	want := strings.Fields(gitOutput(t, dir, "log", "--exclude=refs/lazygitgo/*", "--all", "--format=%H"))
	if !slices.Equal(got, want) {
		t.Fatalf("commit history = %v, want exact Git log %v", got, want)
	}
	page, err := session.RecentCommits(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Hash != all[1].Hash {
		t.Fatalf("page 1 is %#v, want commit %s", page, all[1].ShortHash)
	}
	past, err := session.RecentCommits(context.Background(), 5, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(past) != 0 {
		t.Fatalf("a skip past the history read %d commits, want none", len(past))
	}
	if _, err := session.RecentCommits(context.Background(), 0, 0); err == nil {
		t.Fatal("a read with no page size succeeded")
	}
}

func TestResolveContinueAndAbortMerge(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "conflict.txt")
	if err := os.WriteFile(path, []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "conflict.txt")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(path, []byte("incoming\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "incoming")
	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(path, []byte("current\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "current")
	runGitExpectFailure(t, dir, "merge", "feature")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Operation != "merge" || len(snapshot.Files) != 1 || !snapshot.Files[0].HasMergeConflicts {
		t.Fatalf("unexpected merge snapshot %#v", snapshot)
	}
	if err := session.ResolveConflict(context.Background(), snapshot.Files[0], true); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "current\n" {
		t.Fatalf("resolved content %q, err %v", content, err)
	}
	if err := session.ContinueOperation(context.Background()); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Operation != "" {
		t.Fatalf("merge still active after continue: %q", snapshot.Operation)
	}

	runGit(t, dir, "checkout", "-b", "another")
	if err := os.WriteFile(path, []byte("another\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "another")
	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(path, []byte("main again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "main again")
	runGitExpectFailure(t, dir, "merge", "another")
	if err := session.AbortOperation(context.Background()); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "main again\n" {
		t.Fatalf("content after abort %q, err %v", content, err)
	}
}

func TestLinkedWorktreeSnapshotUsesItsOwnBranch(t *testing.T) {
	t.Parallel()
	mainDir, _ := newHistoryEditingSession(t)
	writeHistoryCommit(t, mainDir, "base.txt", "base", "base")
	linkedDir := filepath.Join(t.TempDir(), "feature-worktree")
	runGit(t, mainDir, "worktree", "add", "-b", "feature", linkedDir, "main")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), linkedDir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Branch != "feature" {
		t.Fatalf("linked-worktree branch = %q, want feature", snapshot.Branch)
	}
	foundCurrent := false
	for _, worktree := range snapshot.Worktrees {
		if !worktree.Current {
			continue
		}
		foundCurrent = true
		if filepath.Clean(worktree.Path) != filepath.Clean(linkedDir) || worktree.Main || worktree.Branch != "feature" {
			t.Fatalf("current linked-worktree identity = %+v", worktree)
		}
	}
	if !foundCurrent {
		t.Fatalf("linked worktree is not current in %#v", snapshot.Worktrees)
	}
}

func TestWorktreeLifecycle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "feature-worktree")
	resolvedBase, err := session.ResolveCommit(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "main")); resolvedBase != want {
		t.Fatalf("resolved base = %q, want %q", resolvedBase, want)
	}
	if err := session.CreateWorktree(context.Background(), WorktreeCreateOptions{Path: linked, Base: "main", Branch: "feature"}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Worktrees) != 2 {
		t.Fatalf("unexpected worktrees %#v", snapshot.Worktrees)
	}
	found := false
	for _, worktree := range snapshot.Worktrees {
		if filepath.Clean(filepath.FromSlash(worktree.Path)) == filepath.Clean(linked) && worktree.Branch == "feature" && !worktree.Current {
			found = true
		}
	}
	if !found {
		t.Fatalf("linked worktree missing from %#v", snapshot.Worktrees)
	}
	if err := session.LockWorktree(context.Background(), linked, "integration test"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	locked := false
	for _, worktree := range snapshot.Worktrees {
		if filepath.Clean(filepath.FromSlash(worktree.Path)) == filepath.Clean(linked) && worktree.Locked && worktree.LockReason == "integration test" {
			locked = true
		}
	}
	if !locked {
		t.Fatalf("locked worktree metadata missing from %#v", snapshot.Worktrees)
	}
	if err := session.UnlockWorktree(context.Background(), linked); err != nil {
		t.Fatal(err)
	}
	if err := session.RepairWorktrees(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := session.DeleteWorktree(context.Background(), linked, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(linked); !os.IsNotExist(err) {
		t.Fatalf("worktree path still exists: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Worktrees) != 1 || !snapshot.Worktrees[0].Current {
		t.Fatalf("unexpected worktrees after delete %#v", snapshot.Worktrees)
	}
}

func TestForceRemoveLockedDirtyWorktree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "locked-dirty")
	if err := session.CreateWorktree(context.Background(), WorktreeCreateOptions{Path: linked, Base: "main", Branch: "feature"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "file.txt"), []byte("dirty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.LockWorktree(context.Background(), linked, "keep"); err != nil {
		t.Fatal(err)
	}
	if err := session.DeleteWorktree(context.Background(), linked, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(linked); !os.IsNotExist(err) {
		t.Fatalf("forced locked worktree path still exists: %v", err)
	}
}

func TestPruneMissingWorktreeRecord(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "missing")
	if err := session.CreateWorktree(context.Background(), WorktreeCreateOptions{Path: linked, Base: "main", Branch: "feature"}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(linked); err != nil {
		t.Fatal(err)
	}
	if err := session.PruneWorktrees(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Worktrees) != 1 || !snapshot.Worktrees[0].Current {
		t.Fatalf("stale worktree survived prune: %#v", snapshot.Worktrees)
	}
}

func TestSubmoduleLifecycle(t *testing.T) {
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	submoduleRepo := t.TempDir()
	runGit(t, submoduleRepo, "init", "--initial-branch=main")
	runGit(t, submoduleRepo, "config", "user.name", "Submodule Test")
	runGit(t, submoduleRepo, "config", "user.email", "submodule@example.com")
	if err := os.WriteFile(filepath.Join(submoduleRepo, "library.txt"), []byte("library\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, submoduleRepo, "add", "library.txt")
	runGit(t, submoduleRepo, "commit", "-m", "library")

	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "protocol.file.allow", "always")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("root\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "README.md")
	runGit(t, dir, "commit", "-m", "root")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.AddSubmodule(context.Background(), "library", "vendor/library", submoduleRepo); err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Submodules) != 1 || snapshot.Submodules[0].Path != "vendor/library" || snapshot.Submodules[0].URL != submoduleRepo {
		t.Fatalf("unexpected submodules %#v", snapshot.Submodules)
	}
	if err := os.RemoveAll(filepath.Join(dir, "vendor", "library")); err != nil {
		t.Fatal(err)
	}
	if err := session.UpdateSubmodule(context.Background(), "vendor/library"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vendor", "library", "library.txt")); err != nil {
		t.Fatalf("updated submodule content missing: %v", err)
	}
	if err := session.DeleteSubmodule(context.Background(), "vendor/library"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Submodules) != 0 {
		t.Fatalf("submodule still configured after delete %#v", snapshot.Submodules)
	}
}

func hasRemoteBranch(branches []RemoteBranch, name string) bool {
	for _, branch := range branches {
		if branch.Name == name {
			return true
		}
	}
	return false
}

func TestOpenRejectsNonRepository(t *testing.T) {
	t.Parallel()
	_, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), t.TempDir()))
	if !errors.Is(err, ErrNotRepository) {
		t.Fatalf("error %v, want ErrNotRepository", err)
	}
}

// A folder the picker offers to adopt becomes a repository the opener takes.
func TestInitRepositoryAdoptsAFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir)); !errors.Is(err, ErrNotRepository) {
		t.Fatalf("a plain folder opened as %v, want ErrNotRepository", err)
	}
	if err := (Opener{}).Init(context.Background(), dir); err != nil {
		t.Fatalf("init: %v", err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatalf("open after init: %v", err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("snapshot after init: %v", err)
	}
	if len(snapshot.Files) != 1 || snapshot.Files[0].Path != "notes.txt" {
		t.Fatalf("the initialized repository does not show the folder's file: %+v", snapshot.Files)
	}
}

// conflictedRepository leaves a merge of feature into main stopped on a
// conflict in file.txt.
func conflictedRepository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "base")

	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "feature work")

	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "main work")

	runGitExpectFailure(t, dir, "merge", "feature", "-m", "merge feature")
	return dir
}

func fileNamed(t *testing.T, snapshot Snapshot) File {
	t.Helper()
	for _, file := range snapshot.Files {
		if file.Path == "file.txt" {
			return file
		}
	}
	t.Fatalf("file.txt is not among the changes: %#v", snapshot.Files)
	return File{}
}

// A conflicted merge shows its operation and conflicted file, yields a diff
// with the markers, and continues once the user picks a side.
func TestMergeConflictResolveAndContinue(t *testing.T) {
	t.Parallel()
	dir := conflictedRepository(t)
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Operation != "merge" {
		t.Fatalf("operation %q, want merge", snapshot.Operation)
	}
	file := fileNamed(t, snapshot)
	if !file.HasMergeConflicts || !file.Unstaged {
		t.Fatalf("file.txt = %#v, want an unstaged conflict", file)
	}

	diff, err := session.Diff(context.Background(), file, DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatalf("read the conflicted diff: %v", err)
	}
	if !strings.Contains(diff.Patch, "<<<<<<<") {
		t.Fatalf("the conflicted diff has no markers:\n%s", diff.Patch)
	}

	// The incoming side is feature's version, which continues the merge.
	if err := session.ResolveConflict(context.Background(), file, false); err != nil {
		t.Fatalf("resolve with the incoming side: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file = fileNamed(t, snapshot)
	if file.HasMergeConflicts || !file.Staged {
		t.Fatalf("resolved file.txt = %#v, want it staged and clean", file)
	}
	if err := session.ContinueOperation(context.Background()); err != nil {
		t.Fatalf("continue the merge: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Operation != "" {
		t.Fatalf("operation %q is still in progress", snapshot.Operation)
	}
	if len(snapshot.Files) != 0 {
		t.Fatalf("a finished merge left changes: %#v", snapshot.Files)
	}
	if !strings.Contains(gitOutput(t, dir, "log", "--oneline", "-1"), "merge feature") {
		t.Fatalf("the merge did not commit: %s", gitOutput(t, dir, "log", "--oneline", "-3"))
	}
	if got := gitOutput(t, dir, "show", "HEAD:file.txt"); got != "feature\n" {
		t.Fatalf("the merge kept %q, want the incoming side", got)
	}
}

// Aborting a conflicted merge restores the branch and the working tree.
func TestMergeConflictAbortRestores(t *testing.T) {
	t.Parallel()
	dir := conflictedRepository(t)
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if snapshot, _ := session.Snapshot(context.Background()); snapshot.Operation != "merge" {
		t.Fatalf("the merge is not in progress: %+v", snapshot)
	}
	if err := session.AbortOperation(context.Background()); err != nil {
		t.Fatalf("abort the merge: %v", err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Operation != "" {
		t.Fatalf("operation %q is still in progress", snapshot.Operation)
	}
	if len(snapshot.Files) != 0 {
		t.Fatalf("aborting left changes: %#v", snapshot.Files)
	}
	if got := gitOutput(t, dir, "show", "HEAD:file.txt"); got != "main\n" {
		t.Fatalf("aborting kept %q, want main's version", got)
	}
}

// ResetToCommit keeps the dropped commits' changes staged on a soft reset,
// unstaged on a mixed reset, and throws them away on a hard one.
func TestResetToCommitModes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for i := range 3 {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), fmt.Appendf(nil, "line %d\n", i), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "file.txt")
		runGit(t, dir, "commit", "-m", fmt.Sprintf("change %d", i))
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Commits) != 3 {
		t.Fatalf("commits = %d, want 3", len(snapshot.Commits))
	}
	// The oldest commit is last.
	oldest := snapshot.Commits[2]

	if err := session.ResetToCommit(context.Background(), oldest, ResetSoft); err != nil {
		t.Fatalf("soft reset: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Commits) != 1 {
		t.Fatalf("after a soft reset commits = %d, want 1", len(snapshot.Commits))
	}
	if file := fileNamed(t, snapshot); !file.Staged {
		t.Fatalf("a soft reset did not leave the changes staged: %#v", snapshot.Files)
	}

	if err := session.ResetToCommit(context.Background(), oldest, ResetMixed); err != nil {
		t.Fatalf("mixed reset: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if file := fileNamed(t, snapshot); file.Staged || !file.Unstaged {
		t.Fatalf("a mixed reset did not leave the changes unstaged: %#v", snapshot.Files)
	}

	if err := session.ResetToCommit(context.Background(), oldest, ResetHard); err != nil {
		t.Fatalf("hard reset: %v", err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Commits) != 1 {
		t.Fatalf("after a hard reset commits = %d, want 1", len(snapshot.Commits))
	}
	if len(snapshot.Files) != 0 {
		t.Fatalf("a hard reset left changes: %#v", snapshot.Files)
	}
}

func TestSnapshotResolvesHeadAcrossAllRefs(t *testing.T) {
	t.Parallel()
	dir, session := newThreeCommitHistory(t)
	runGit(t, dir, "checkout", "-b", "feature")
	runGit(t, dir, "commit", "--allow-empty", "-m", "newer other branch")
	runGit(t, dir, "checkout", "main")
	actual := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	snapshot := historySnapshot(t, session)
	if snapshot.HeadHash != actual {
		t.Fatalf("resolved HEAD = %q, want %q", snapshot.HeadHash, actual)
	}
	if snapshot.Head != "" {
		t.Fatalf("attached HEAD unexpectedly marked detached as %q", snapshot.Head)
	}
}

func TestUndoLatestCommitLeavesOnlyItsChanges(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		mode     ResetMode
		staged   bool
		unstaged bool
	}{
		{name: "staged", mode: ResetSoft, staged: true},
		{name: "unstaged", mode: ResetMixed, unstaged: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, session := newThreeCommitHistory(t)
			snapshot := historySnapshot(t, session)
			latest := snapshot.Commits[0]
			parent := snapshot.Commits[1]
			if latest.Parents[0] != parent.Hash {
				t.Fatalf("HEAD parent = %q, want %q", latest.Parents[0], parent.Hash)
			}
			if err := session.UndoLatestCommit(context.Background(), "main", latest, test.mode); err != nil {
				t.Fatal(err)
			}
			snapshot = historySnapshot(t, session)
			if len(snapshot.Commits) != 2 || snapshot.Commits[0].Hash != parent.Hash ||
				len(snapshot.Files) != 1 || snapshot.Files[0].Path != "three.txt" {
				t.Fatalf("the reset did not isolate the latest commit: %+v", snapshot)
			}
			file := snapshot.Files[0]
			if file.Staged != test.staged || file.Unstaged != test.unstaged {
				t.Fatalf("latest commit changes have the wrong placement: %+v", file)
			}
		})
	}
}

func TestUndoLatestCommitRejectsChangedHead(t *testing.T) {
	t.Parallel()
	dir, session := newThreeCommitHistory(t)
	snapshot := historySnapshot(t, session)
	approved := snapshot.Commits[0]
	runGit(t, dir, "commit", "--allow-empty", "-m", "newer commit")
	before := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if before == approved.Hash {
		t.Fatal("test did not advance HEAD")
	}
	err := session.UndoLatestCommit(context.Background(), "main", approved, ResetSoft)
	if err == nil || !strings.Contains(err.Error(), "HEAD changed") {
		t.Fatalf("undo after HEAD changed = %v, want a stale-confirmation rejection", err)
	}
	if after := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); after != before {
		t.Fatalf("stale undo moved HEAD from %s to %s", before, after)
	}
}

func TestUndoLatestCommitRejectsChangedBranchAtSameCommit(t *testing.T) {
	t.Parallel()
	dir, session := newThreeCommitHistory(t)
	approved := historySnapshot(t, session).Commits[0]
	runGit(t, dir, "checkout", "-b", "feature")
	before := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if before != approved.Hash {
		t.Fatal("test branch did not start at the approved commit")
	}
	err := session.UndoLatestCommit(context.Background(), "main", approved, ResetSoft)
	if err == nil || !strings.Contains(err.Error(), "branch changed") {
		t.Fatalf("undo after branch change = %v, want a stale-confirmation rejection", err)
	}
	if after := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); after != before {
		t.Fatalf("branch-stale undo moved HEAD from %s to %s", before, after)
	}
}

func TestUndoLatestCommitRejectsOperationAfterConflictsAreResolved(t *testing.T) {
	t.Parallel()
	dir := conflictRepository(t, "UU")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := session.ResolveConflict(context.Background(), conflictFile(t, snapshot), true); err != nil {
		t.Fatal(err)
	}
	snapshot = historySnapshot(t, session)
	if snapshot.Operation == "" {
		t.Fatal("resolved merge no longer has operation state")
	}
	for _, file := range snapshot.Files {
		if file.HasMergeConflicts {
			t.Fatalf("test still has an unresolved file: %+v", file)
		}
	}
	before := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	err = session.UndoLatestCommit(context.Background(), snapshot.Branch, snapshot.Commits[0], ResetMixed)
	if err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("undo with resolved merge state = %v, want an in-progress rejection", err)
	}
	if after := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); after != before {
		t.Fatalf("in-progress undo moved HEAD from %s to %s", before, after)
	}
}

func TestCheckoutCommitDetachesHead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for i := range 2 {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), fmt.Appendf(nil, "line %d\n", i), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "file.txt")
		runGit(t, dir, "commit", "-m", fmt.Sprintf("change %d", i))
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	oldest := snapshot.Commits[len(snapshot.Commits)-1]
	if err := session.CheckoutCommit(context.Background(), oldest); err != nil {
		t.Fatal(err)
	}
	if branch := strings.TrimSpace(gitOutput(t, dir, "branch", "--show-current")); branch != "" {
		t.Fatalf("checkout remained on branch %q", branch)
	}
	if head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); head != oldest.Hash {
		t.Fatalf("HEAD = %q, want %q", head, oldest.Hash)
	}
}

// conflictRepository leaves a repository in a merge conflict of the given
// kind: "DU" deletes f.txt on main and changes it on the feature branch, "UD"
// changes it on main and deletes it on feature, and "UU" changes it on both.
func conflictRepository(t *testing.T, kind string) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "f.txt")
	runGit(t, dir, "commit", "-m", "base")

	runGit(t, dir, "checkout", "-b", "feature")
	if kind == "UD" {
		runGit(t, dir, "rm", "-q", "f.txt")
		runGit(t, dir, "commit", "-m", "delete")
	} else {
		if err := os.WriteFile(path, []byte("one\nTWO\nthree\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "commit", "-am", "feature")
	}

	runGit(t, dir, "checkout", "main")
	switch kind {
	case "DU":
		runGit(t, dir, "rm", "-q", "f.txt")
		runGit(t, dir, "commit", "-m", "delete")
	case "UD":
		if err := os.WriteFile(path, []byte("one\nMAIN\nthree\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "commit", "-am", "main")
	case "UU":
		if err := os.WriteFile(path, []byte("one\nMAIN\nthree\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "commit", "-am", "main")
	}
	runGitExpectFailure(t, dir, "merge", "feature", "-m", "merge")
	return dir
}

// conflictFile is the one unmerged file of the conflict repository.
func conflictFile(t *testing.T, snapshot Snapshot) File {
	t.Helper()
	for _, file := range snapshot.Files {
		if file.HasMergeConflicts {
			return file
		}
	}
	t.Fatalf("the snapshot has no conflicted file: %#v", snapshot.Files)
	return File{}
}

// Git marks a delete/modify conflict in the status only: it keeps the surviving
// side in the tree without markers, so the snapshot must say which kind of
// conflict this is and not claim a merged text.
func TestSnapshotReportsAConflictWithoutMarkers(t *testing.T) {
	t.Parallel()
	dir := conflictRepository(t, "DU")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file := conflictFile(t, snapshot)
	if file.Status != "DU" || !file.HasMergeConflicts {
		t.Fatalf("conflict file = %#v, want a DU conflict", file)
	}
	if file.HasInlineMergeConflicts {
		t.Fatalf("a delete/modify conflict claims inline markers: %#v", file)
	}
	content, err := os.ReadFile(filepath.Join(dir, "f.txt"))
	if err != nil || string(content) != "one\nTWO\nthree\n" {
		t.Fatalf("Git did not keep the incoming version: %q, %v", content, err)
	}
}

// The conflict-marker-size attribute changes how many characters Git writes,
// and the pane can only find the markers when the snapshot carries that size.
func TestSnapshotReadsTheConflictMarkerSize(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f.txt conflict-marker-size=12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".gitattributes", "f.txt")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "checkout", "-b", "feature")
	if err := os.WriteFile(path, []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "feature")
	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(path, []byte("main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "main")
	runGitExpectFailure(t, dir, "merge", "feature", "-m", "merge")

	if content, err := os.ReadFile(path); err != nil || !strings.Contains(string(content), strings.Repeat("<", 12)) {
		t.Fatalf("Git did not write 12-character markers: %q, %v", content, err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file := conflictFile(t, snapshot)
	if !file.HasInlineMergeConflicts || file.ConflictMarkerSize != 12 {
		t.Fatalf("conflict file = %#v, want inline markers of 12", file)
	}
}

// Resolving a delete/modify conflict to the side that deleted the file takes
// the path out of the tree and the index; git checkout --ours cannot do it,
// because that side has no version to check out.
func TestResolveDeleteModifyConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	path := "f.txt"

	t.Run("keep the incoming change", func(t *testing.T) {
		dir := conflictRepository(t, "DU")
		session, err := openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := session.ResolveConflict(ctx, conflictFile(t, snapshot), false); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || string(content) != "one\nTWO\nthree\n" {
			t.Fatalf("resolved content = %q, %v", content, err)
		}
		if unmerged := gitOutput(t, dir, "ls-files", "-u"); unmerged != "" {
			t.Fatalf("the file is still unmerged: %q", unmerged)
		}
	})

	t.Run("keep the deletion", func(t *testing.T) {
		dir := conflictRepository(t, "DU")
		session, err := openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := session.ResolveConflict(ctx, conflictFile(t, snapshot), true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the deleted side kept the file: %v", err)
		}
		if unmerged := gitOutput(t, dir, "ls-files", "-u"); unmerged != "" {
			t.Fatalf("the file is still unmerged: %q", unmerged)
		}
		if status := gitOutput(t, dir, "status", "--porcelain"); strings.TrimSpace(status) != "" {
			t.Fatalf("the resolution left changes: %q", status)
		}
	})

	t.Run("keep the incoming deletion", func(t *testing.T) {
		dir := conflictRepository(t, "UD")
		session, err := openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := session.ResolveConflict(ctx, conflictFile(t, snapshot), false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the deleted side kept the file: %v", err)
		}
		if unmerged := gitOutput(t, dir, "ls-files", "-u"); unmerged != "" {
			t.Fatalf("the file is still unmerged: %q", unmerged)
		}
		if got := gitOutput(t, dir, "status", "--porcelain"); !strings.HasPrefix(got, "D  f.txt") {
			t.Fatalf("the deletion was not staged: %q", got)
		}
	})
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
}

func runGitExpectFailure(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if output, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("git %s unexpectedly succeeded: %s", strings.Join(args, " "), output)
	}
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

func TestSnapshotQuietReusesUnchangedDetails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "initial", "body", false); err != nil {
		t.Fatal(err)
	}

	quiet, ok := session.(interface {
		SnapshotQuiet(context.Context) (Snapshot, error)
	})
	if !ok {
		t.Fatal("session does not implement SnapshotQuiet")
	}

	first, err := quiet.SnapshotQuiet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Commits) == 0 {
		t.Fatal("no commits in the first quiet snapshot")
	}

	second, err := quiet.SnapshotQuiet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Commits) != len(first.Commits) {
		t.Fatalf("commit count changed: %d vs %d", len(second.Commits), len(first.Commits))
	}
	// An unchanged repository reuses the details verbatim: the Commits slice
	// is the very slice the first snapshot published.
	if &second.Commits[0] != &first.Commits[0] {
		t.Fatal("quiet snapshot re-read the unchanged history instead of reusing it")
	}

	// A ref change makes the new state visible without a full Snapshot.
	runGit(t, dir, "branch", "quiet-probe-branch")
	third, err := quiet.SnapshotQuiet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, branch := range third.Branches {
		if branch.Name == "quiet-probe-branch" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the new branch is missing from the quiet snapshot: %#v", third.Branches)
	}
	if len(third.Commits) != len(first.Commits) {
		t.Fatalf("commit list changed in content: %d vs %d", len(third.Commits), len(first.Commits))
	}

	// A working-tree-only change still re-reads the fresh files.
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fourth, err := quiet.SnapshotQuiet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(fourth.Files) == 0 {
		t.Fatal("a working-tree change is missing from the quiet snapshot")
	}
	if len(third.Worktrees) != 1 || third.Worktrees[0].Modified != 0 ||
		len(fourth.Worktrees) != 1 || !fourth.Worktrees[0].Current || fourth.Worktrees[0].Modified != 1 {
		t.Fatalf("quiet refresh did not update just the new worktree row: before=%+v after=%+v", third.Worktrees, fourth.Worktrees)
	}
}

func TestUntrackedLineStatisticsCacheTracksChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	path := filepath.Join(dir, "count.txt")
	if err := os.WriteFile(path, []byte("a\nb\nc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	linesAdded := func() int {
		snapshot, err := session.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range snapshot.Files {
			if file.Path == "count.txt" {
				return file.LinesAdded
			}
		}
		return -1
	}
	if got := linesAdded(); got != 3 {
		t.Fatalf("lines = %d, want 3", got)
	}
	// Same path, different size and content: the cached count must refresh.
	if err := os.WriteFile(path, []byte("x\ny\nz\nw\nv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := linesAdded(); got != 5 {
		t.Fatalf("lines after rewrite = %d, want 5", got)
	}
	// Same path, same content: the count still matches after a re-read.
	if err := os.WriteFile(path, []byte("x\ny\nz\nw\nv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := linesAdded(); got != 5 {
		t.Fatalf("lines after unchanged rewrite = %d, want 5", got)
	}
}

func TestCoreSnapshotDegradesUnreadableJournalToAWarning(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can read any directory")
	}
	if !posixModes {
		t.Skip("Windows cannot make a directory unreadable with chmod")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@t", "commit", "-m", "init")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(dir, ".git", "lazygitgo", "journal")
	if err := os.MkdirAll(journal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(journal, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(journal, 0o755) })

	progressive, ok := session.(ProgressiveSession)
	if !ok {
		t.Fatal("session is not progressive")
	}
	snapshot, err := progressive.CoreSnapshot(context.Background())
	if err != nil {
		t.Fatalf("an unreadable safety journal must not abort the snapshot: %v", err)
	}
	if len(snapshot.Warnings) == 0 {
		t.Fatal("an unreadable safety journal produced no warning")
	}
	found := false
	for _, warning := range snapshot.Warnings {
		if strings.Contains(strings.ToLower(warning), "operation") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no operation warning was reported: %v", snapshot.Warnings)
	}
}

// A read that skips --follow lists only the commits under the file's present
// name; the ordinary read goes on through the rename to the older ones.
func TestFileCommitsWithoutRenameFollowStopsAtTheRename(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	body := strings.Repeat("a line that stays the same through the rename\n", 20)
	write("old.txt", body)
	runGit(t, dir, "add", "old.txt")
	runGit(t, dir, "commit", "-m", "create old")
	write("old.txt", body+"more\n")
	runGit(t, dir, "commit", "-am", "edit old")
	runGit(t, dir, "mv", "old.txt", "new.txt")
	runGit(t, dir, "commit", "-m", "rename")
	write("new.txt", body+"more\nand more\n")
	runGit(t, dir, "commit", "-am", "edit new")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	quick, err := session.FileCommits(WithoutRenameFollow(context.Background()), "new.txt", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	full, err := session.FileCommits(context.Background(), "new.txt", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(quick) != 2 || len(full) != 4 {
		t.Fatalf("quick read has %d commits and the followed one %d, want 2 and 4", len(quick), len(full))
	}
	for i, commit := range quick {
		if commit.Hash != full[i].Hash {
			t.Fatalf("quick commit %d is %s, the followed read has %s", i, commit.Hash, full[i].Hash)
		}
	}
}

// The quick read and the followed read list the same commits, rename aside: a
// merge that brings in the file's change is in neither, so the list does not
// change under the user when the followed read replaces the quick one.
func TestFileCommitsQuickAndFollowedReadsAgreeAboutMerges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("f.txt", "one\n")
	write("other.txt", "x\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "create")
	runGit(t, dir, "checkout", "-b", "side")
	write("f.txt", "one\ntwo\n")
	runGit(t, dir, "commit", "-am", "side edit")
	runGit(t, dir, "checkout", "main")
	write("other.txt", "y\n")
	runGit(t, dir, "commit", "-am", "main edit")
	runGit(t, dir, "merge", "--no-ff", "side", "-m", "merge side")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	quick, err := session.FileCommits(WithoutRenameFollow(context.Background()), "f.txt", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	full, err := session.FileCommits(context.Background(), "f.txt", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(quick) != len(full) {
		t.Fatalf("quick read lists %d commits, the followed read %d", len(quick), len(full))
	}
	for i := range quick {
		if quick[i].Hash != full[i].Hash {
			t.Fatalf("commit %d: quick %s %q, followed %s %q", i, quick[i].Hash, quick[i].Subject, full[i].Hash, full[i].Subject)
		}
	}
}

// A file's history carries each commit's real parents, not the ones a log
// limited to a path prunes them to, so the files and diffs of the commit are
// read against the right base.
func TestFileCommitsKeepTheRealParents(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "base\n")
	write("other.txt", "o1\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "create")
	runGit(t, dir, "checkout", "-b", "side")
	write("a.txt", "side\n")
	runGit(t, dir, "commit", "-am", "side a")
	runGit(t, dir, "checkout", "main")
	write("other.txt", "o2\n")
	runGit(t, dir, "commit", "-am", "main other")
	runGit(t, dir, "merge", "--no-ff", "-m", "merge side", "side")
	merge := gitHead(t, dir)

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(gitOutput(t, dir, "log", "-1", "--format=%P", merge))
	// Reading from a chosen commit shows the merges that bring the file's
	// change in, and a log limited to a path prunes their parents.
	commits, err := session.FileCommitsIncluding(WithoutRenameFollow(context.Background()), "a.txt", merge, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) == 0 || commits[0].Hash != merge {
		t.Fatalf("a.txt history = %+v", commits)
	}
	if !slices.Equal(commits[0].Parents, want) {
		t.Fatalf("parents of the merge are %v, want its real parents %v", commits[0].Parents, want)
	}
}

func gitHead(t *testing.T, dir string) string {
	t.Helper()
	output, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(output))
}

// A hash query lists the commit and the commits whose messages mention it (a
// "Fixes:" line does); OnlyCommit, used when a commit is opened from a blame,
// lists the commit alone.
func TestHashQueryOnlyCommitSkipsMessagesMentioningIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "the change")
	target := gitHead(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "commit", "-am", "a fix\n\nFixes: "+target)

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	all, err := session.SearchCommits(context.Background(), CommitFilter{Query: target, Limit: 50})
	if err != nil || len(all) != 2 {
		t.Fatalf("plain hash query = %d commits, err %v; want the commit and the fix", len(all), err)
	}
	only, err := session.SearchCommits(context.Background(), CommitFilter{Query: target, Limit: 50, OnlyCommit: true})
	if err != nil || len(only) != 1 || only[0].Hash != target {
		t.Fatalf("OnlyCommit query = %+v, err %v; want just %s", only, err, target)
	}
}

// A file's history lists commits newest first by date, as `git log -- path`
// does. The topological order groups a merged branch's commits apart from the
// merge that brought them, so the list was no longer in date order.
func TestFileCommitsAreInGitsDefaultOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	// The first and the last line change on different branches, so the merge
	// needs no conflict resolution.
	text := func(first, last string) string {
		return first + "\n" + strings.Repeat("filler\n", 20) + last + "\n"
	}
	commit := func(body, message string, unix int) {
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", ".")
		date := strconv.Itoa(unix) + " +0000"
		cmd := exec.Command("git", "commit", "-m", message)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("commit: %v\n%s", err, out)
		}
	}
	commit(text("a", "z"), "base", 1_700_000_000)
	runGit(t, dir, "checkout", "-b", "side")
	commit(text("a", "s1"), "side 1", 1_700_000_150)
	commit(text("a", "s2"), "side 2", 1_700_000_160)
	runGit(t, dir, "checkout", "main")
	commit(text("m1", "z"), "main 1", 1_700_000_100)
	commit(text("m2", "z"), "main 2", 1_700_000_200)
	date := "1700000300 +0000"
	cmd := exec.Command("git", "merge", "--no-ff", "-m", "merge side", "side")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("merge: %v\n%s", err, out)
	}

	want := strings.Fields(gitOutput(t, dir, "log", "--no-follow", "--format=%H", "HEAD", "--", "f.txt"))
	topo := strings.Fields(gitOutput(t, dir, "log", "--no-follow", "--topo-order", "--format=%H", "HEAD", "--", "f.txt"))
	if slices.Equal(want, topo) {
		t.Fatalf("the fixture does not tell the two orders apart: %v", want)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{WithoutRenameFollow(context.Background()), context.Background()} {
		commits, err := session.FileCommits(ctx, "f.txt", 100, 0)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range commits {
			got = append(got, c.Hash)
		}
		// Both reads list the merge that changed the file, in the same place.
		if !slices.Equal(got, want) {
			t.Fatalf("file history (quick=%v) = %v, git lists %v", RenameFollowSkipped(ctx), got, want)
		}
	}
}
