package workbench

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func unsafeStringData(s string) *byte { return unsafe.StringData(s) }

// TestMain lets the timeout test use this test executable as a deliberately
// slow Git, without relying on a POSIX shell or an executable bit.
func TestMain(m *testing.M) {
	if os.Getenv("WORKBENCH_TEST_SLOW_GIT") == "1" {
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// run executes a command in dir with a Git that reads no user configuration.
func run(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "git", "init", "-q", "-b", "main")
	run(t, dir, "git", "commit", "-q", "--allow-empty", "-m", "first")
}

func gitAvailable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func TestParseWorktreesHandlesSpacesDetachedLockedAndBare(t *testing.T) {
	var in bytes.Buffer
	put := func(fields ...string) {
		for _, f := range fields {
			in.WriteString(f)
			in.WriteByte(0)
		}
		in.WriteByte(0)
	}
	put("worktree /work/main repo", "HEAD "+strings.Repeat("a", 40), "branch refs/heads/main")
	put("worktree /work/with space/wt", "HEAD "+strings.Repeat("b", 40), "branch refs/heads/feature/1234567", "locked because of reasons")
	put("worktree /work/detached", "HEAD "+strings.Repeat("c", 40), "detached", "prunable gitdir file points to non-existent location")
	got := ParseWorktrees(in.Bytes())
	if len(got) != 3 {
		t.Fatalf("got %d worktrees", len(got))
	}
	if !got[0].Main || got[0].Path != "/work/main repo" || got[0].Branch != "main" || len(got[0].Head) != headLength {
		t.Fatalf("main: %+v", got[0])
	}
	if got[1].Main || !got[1].Locked || got[1].Path != "/work/with space/wt" || got[1].Branch != "feature/1234567" {
		t.Fatalf("second: %+v", got[1])
	}
	if !got[2].Detached || got[2].Branch != "" || !got[2].Prunable {
		t.Fatalf("third: %+v", got[2])
	}

	var bare bytes.Buffer
	bare.WriteString("worktree /srv/project.git\x00bare\x00\x00")
	if w := ParseWorktrees(bare.Bytes()); len(w) != 1 || !w[0].Bare || !w[0].Main {
		t.Fatalf("bare: %+v", w)
	}
	if len(ParseWorktrees(nil)) != 0 {
		t.Fatal("empty output has no worktrees")
	}
	// A final block without its terminating empty field still counts.
	if w := ParseWorktrees([]byte("worktree /a\x00HEAD abc\x00")); len(w) != 1 {
		t.Fatalf("unterminated block: %+v", w)
	}
}

func TestParseBranches(t *testing.T) {
	in := "main\x001700000300\x00origin/main\x00\n" +
		"fix_1234567\x001700000200\x00origin/fix_1234567\x00[ahead 2]\n" +
		"stale\x001700000100\x00origin/stale\x00[gone]\n" +
		"local-only\x001700000050\x00\x00\n" +
		"\n"
	got := ParseBranches([]byte(in))
	if len(got) != 4 {
		t.Fatalf("got %d: %+v", len(got), got)
	}
	if got[0].Name != "main" || got[0].Commit != 1700000300 || got[0].Upstream != "origin/main" || got[0].Gone {
		t.Fatalf("main: %+v", got[0])
	}
	if got[1].Gone || !got[2].Gone || got[3].Upstream != "" {
		t.Fatalf("flags: %+v", got)
	}
}

func TestParseStatusCountsEveryKindWithoutKeepingPaths(t *testing.T) {
	var in bytes.Buffer
	for _, rec := range []string{
		"# branch.oid abc",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +3 -1",
		"1 .M N... 100644 100644 100644 a b src/changed file.go",
		"1 A. N... 000000 100644 100644 a b added.go",
		"2 R. N... 100644 100644 100644 a b R100 new name.go", "old name.go", // rename: the original path is its own record
		"u UU N... 100644 100644 100644 100644 a b c conflict.go",
		"? untracked.go",
		"? dir/",
		"! ignored.go",
	} {
		in.WriteString(rec)
		in.WriteByte(0)
	}
	got, err := ParseStatus(&in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed != 4 || got.Untracked != 2 || got.Conflicts != 1 || got.Ahead != 3 || got.Behind != 1 {
		t.Fatalf("counts: %+v", got)
	}
	if got.Dirty() != 6 {
		t.Fatalf("dirty %d", got.Dirty())
	}
}

func TestParseStatusRenamedOriginalIsNotCountedEvenWhenItLooksLikeARecord(t *testing.T) {
	// The original path "? looks untracked.go" must be skipped, not counted.
	in := "2 R. N... 100644 100644 100644 a b R100 new.go\x00? looks untracked.go\x00"
	got, err := ParseStatus(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed != 1 || got.Untracked != 0 {
		t.Fatalf("counts: %+v", got)
	}
}

func TestParseStatusSurvivesAPathLongerThanTheBuffer(t *testing.T) {
	long := "? " + strings.Repeat("x", 300<<10)
	in := long + "\x00" + "1 .M N... 100644 100644 100644 a b ok.go\x00"
	got, err := ParseStatus(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if got.Untracked != 1 || got.Changed != 1 {
		t.Fatalf("counts: %+v", got)
	}
}

func TestParseStatusWithoutTrailingNul(t *testing.T) {
	got, err := ParseStatus(strings.NewReader("? a.go\x00? b.go"))
	if err != nil || got.Untracked != 2 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestReadRepoSeesLinkedWorktreesBranchesAndSpacesInPaths(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	main := filepath.Join(root, "alpha repo")
	newRepo(t, main)
	run(t, main, "git", "branch", "feature_1234567")
	run(t, main, "git", "branch", "no_worktree_7654321")
	linked := filepath.Join(root, "linked tree")
	run(t, main, "git", "worktree", "add", "-q", linked, "feature_1234567")
	detached := filepath.Join(root, "detached")
	run(t, main, "git", "worktree", "add", "-q", "--detach", detached)
	locked := filepath.Join(root, "locked")
	run(t, main, "git", "worktree", "add", "-q", "-b", "locked_branch", locked)
	run(t, main, "git", "worktree", "lock", locked)
	gone := filepath.Join(root, "gone")
	run(t, main, "git", "worktree", "add", "-q", "-b", "gone_branch", gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	data, err := Git{}.ReadRepo(context.Background(), linked) // asked from a linked worktree
	if err != nil {
		t.Fatal(err)
	}
	wantID := cleanGitDir(filepath.Join(main, ".git"))
	if data.ID != wantID || data.Bare {
		t.Fatalf("id %q (want %q) bare=%v", data.ID, wantID, data.Bare)
	}
	if len(data.Worktrees) != 5 {
		t.Fatalf("worktrees: %+v", data.Worktrees)
	}
	byName := map[string]Worktree{}
	for _, w := range data.Worktrees {
		byName[filepath.Base(w.Path)] = w
	}
	if !byName["alpha repo"].Main || byName["alpha repo"].Branch != "main" {
		t.Fatalf("main: %+v", byName["alpha repo"])
	}
	if byName["linked tree"].Branch != "feature_1234567" || byName["linked tree"].Main {
		t.Fatalf("linked: %+v", byName["linked tree"])
	}
	if !byName["detached"].Detached || byName["detached"].Branch != "" {
		t.Fatalf("detached: %+v", byName["detached"])
	}
	if !byName["locked"].Locked {
		t.Fatalf("locked: %+v", byName["locked"])
	}
	if !byName["gone"].Missing {
		t.Fatalf("missing: %+v", byName["gone"])
	}

	names := map[string]bool{}
	for _, b := range data.Branches {
		names[b.Name] = true
	}
	for _, want := range []string{"main", "feature_1234567", "no_worktree_7654321", "locked_branch", "gone_branch"} {
		if !names[want] {
			t.Errorf("branch %q missing from %v", want, names)
		}
	}

	repo := Repo{ID: data.ID, Path: main, Worktrees: data.Worktrees, Branches: data.Branches}
	repo.Link()
	for i := range repo.Branches {
		b := repo.Branches[i]
		switch b.Name {
		case "no_worktree_7654321":
			if b.WT != -1 {
				t.Errorf("an unchecked-out branch must not point at a worktree: %+v", b)
			}
		case "feature_1234567":
			if b.WT < 0 || repo.Worktrees[b.WT].Name() != "linked tree" {
				t.Errorf("feature branch should point at its worktree: %+v", b)
			}
		}
	}
}

func TestIndependentClonesKeepSeparateIdentities(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	origin := filepath.Join(root, "origin")
	newRepo(t, origin)
	one, two := filepath.Join(root, "one", "same-name"), filepath.Join(root, "two", "same-name")
	for _, dst := range []string{one, two} {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, root, "git", "clone", "-q", origin, dst)
	}
	a, err := Git{}.ReadRepo(context.Background(), one)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Git{}.ReadRepo(context.Background(), two)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatalf("two clones with one name and one remote share an identity: %s", a.ID)
	}
	if len(a.Branches) == 0 || a.Branches[0].Upstream != "origin/main" {
		t.Fatalf("the upstream should be read: %+v", a.Branches)
	}
}

func TestReadRepoErrors(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	if _, err := (Git{}).ReadRepo(context.Background(), filepath.Join(root, "nope")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing folder: %v", err)
	}
	plain := filepath.Join(root, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	if _, err := (Git{}).ReadRepo(context.Background(), plain); !errors.Is(err, ErrNotRepository) {
		t.Fatalf("plain folder: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	main := filepath.Join(root, "r")
	newRepo(t, main)
	if _, err := (Git{}).ReadRepo(ctx, main); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}

func TestReadStatusCountsRealChanges(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	main := filepath.Join(root, "repo")
	newRepo(t, main)
	g := Git{Now: func() time.Time { return time.Unix(1234, 0) }}

	clean, err := g.ReadStatus(context.Background(), main)
	if err != nil {
		t.Fatal(err)
	}
	if clean.Dirty() != 0 || clean.At != 1234 || clean.State(1234, 60) != StateFresh {
		t.Fatalf("clean: %+v", clean)
	}

	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(main, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tracked.txt", "one")
	run(t, main, "git", "add", "tracked.txt")
	run(t, main, "git", "commit", "-q", "-m", "add")
	write("tracked.txt", "two")
	write("staged name.txt", "x")
	run(t, main, "git", "add", "staged name.txt")
	write("loose.txt", "x")
	if err := os.MkdirAll(filepath.Join(main, "newdir", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	write("newdir/deep/a.txt", "x")
	write("newdir/b.txt", "x")

	dirty, err := g.ReadStatus(context.Background(), main)
	if err != nil {
		t.Fatal(err)
	}
	if dirty.Changed != 2 || dirty.Untracked != 2 {
		t.Fatalf("an untracked folder counts once: %+v", dirty)
	}

	if err := os.RemoveAll(main); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ReadStatus(context.Background(), main); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing worktree: %v", err)
	}
}

func TestReadStatusReportsAheadBehindFromLastFetchedRefs(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	origin := filepath.Join(root, "origin")
	newRepo(t, origin)
	clone := filepath.Join(root, "clone")
	run(t, root, "git", "clone", "-q", origin, clone)
	run(t, clone, "git", "commit", "-q", "--allow-empty", "-m", "local one")
	run(t, clone, "git", "commit", "-q", "--allow-empty", "-m", "local two")
	got, err := Git{}.ReadStatus(context.Background(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ahead != 2 || got.Behind != 0 {
		t.Fatalf("ahead/behind: %+v", got)
	}
}

func TestReadStatusTimesOutAndSaysSo(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	// A Git that waits longer than the limit stands in for a huge working tree.
	// Re-running the test executable works on Windows too, where a shell script
	// without an executable extension cannot be started.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKBENCH_TEST_SLOW_GIT", "1")
	g := Git{Bin: exe, Timeout: 100 * time.Millisecond}
	started := time.Now()
	_, err = g.ReadStatus(context.Background(), repo)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", err)
	}
	if time.Since(started) > 3*time.Second {
		t.Fatal("the slow command was not stopped at the limit")
	}
}

func TestListingOutputIsBounded(t *testing.T) {
	gitAvailable(t)
	repo := filepath.Join(t.TempDir(), "repo")
	newRepo(t, repo)
	for i := 0; i < 50; i++ {
		run(t, repo, "git", "branch", "branch_"+strings.Repeat("x", 40)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	g := Git{MaxOutput: 256}
	if _, err := g.ReadRepo(context.Background(), repo); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("want ErrOutputTooLarge, got %v", err)
	}
}

func TestParseTrackAndShortstat(t *testing.T) {
	for in, want := range map[string][2]int32{
		"[ahead 2, behind 1]": {2, 1}, "[behind 3]": {0, 3}, "[ahead 4]": {4, 0}, "[gone]": {0, 0}, "": {0, 0},
	} {
		if a, b := parseTrack([]byte(in)); [2]int32{a, b} != want {
			t.Errorf("%q: %d %d", in, a, b)
		}
	}
	if d := parseShortstat(" 3 files changed, 10 insertions(+), 2 deletions(-)\n"); d != (DiffSize{3, 10, 2}) {
		t.Errorf("%+v", d)
	}
	if d := parseShortstat(" 1 file changed, 1 deletion(-)\n"); d != (DiffSize{1, 0, 1}) {
		t.Errorf("%+v", d)
	}
	if d := parseShortstat(""); d != (DiffSize{}) {
		t.Errorf("%+v", d)
	}
}

func TestReadBaseStatsAndDiffSizeAgainstARealRepository(t *testing.T) {
	gitAvailable(t)
	dir := filepath.Join(t.TempDir(), "alpha")
	newRepo(t, dir)
	run(t, dir, "git", "branch", "-M", "main")
	run(t, dir, "git", "checkout", "-q", "-b", "feature_1234567")
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\ny\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(t, dir, "git", "add", ".")
	run(t, dir, "git", "commit", "-q", "-m", "two files")
	run(t, dir, "git", "checkout", "-q", "main")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "git", "add", ".")
	run(t, dir, "git", "commit", "-q", "-m", "main moves on")

	stats, err := Git{}.ReadBaseStats(context.Background(), dir)
	if errors.Is(err, ErrNoBase) {
		t.Skip("this Git cannot count ahead/behind for many branches at once")
	}
	if err != nil {
		t.Fatal(err)
	}
	if stats.Base != "main" || stats.Counts["feature_1234567"] != [2]int32{1, 1} || stats.Counts["main"] != [2]int32{0, 0} {
		t.Fatalf("%+v", stats)
	}
	size, err := Git{}.ReadDiffSize(context.Background(), dir, "main", "feature_1234567")
	if err != nil || size != (DiffSize{2, 4, 0}) {
		t.Fatalf("%+v %v", size, err)
	}
}

func TestParseChangedFilesBoundsTheListButCountsEverything(t *testing.T) {
	data := "1 .M N... 100644 100644 100644 a b src/main.go\x00" +
		"1 A. N... 000000 100644 100644 a b new file.txt\x00" +
		"2 R. N... 100644 100644 100644 a b R100 moved.go\x00old.go\x00" +
		"u UU N... 100644 100644 100644 100644 a b c conflict.go\x00" +
		"? untracked.txt\x00"
	files := parseChangedFiles([]byte(data), 3)
	if files.Total != 5 || len(files.List) != 3 {
		t.Fatalf("%+v", files)
	}
	want := []FileChange{{Status: "M", Path: "src/main.go"}, {Status: "A", Path: "new file.txt"}, {Status: "R", Path: "moved.go"}}
	for i, w := range want {
		if files.List[i] != w {
			t.Errorf("%d: %+v, want %+v", i, files.List[i], w)
		}
	}
	all := parseChangedFiles([]byte(data), 10)
	if all.List[3] != (FileChange{Status: "U", Path: "conflict.go"}) || all.List[4] != (FileChange{Status: "?", Path: "untracked.txt"}) {
		t.Fatalf("%+v", all.List)
	}
}

func TestReadLogAndFilesAgainstARealRepository(t *testing.T) {
	gitAvailable(t)
	dir := filepath.Join(t.TempDir(), "alpha")
	newRepo(t, dir)
	run(t, dir, "git", "checkout", "-q", "-b", "feature_1234567")
	if err := os.WriteFile(filepath.Join(dir, "one.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "git", "add", ".")
	run(t, dir, "git", "commit", "-q", "-m", "add one: with | odd chars")
	if err := os.WriteFile(filepath.Join(dir, "two.txt"), []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	commits, err := Git{}.ReadLog(context.Background(), dir, "", 0, 10)
	if err != nil || len(commits) != 2 || commits[0].Subject != "add one: with | odd chars" || commits[0].Author != "t" || commits[0].At == 0 {
		t.Fatalf("%+v %v", commits, err)
	}
	one, _ := Git{}.ReadLog(context.Background(), dir, "refs/heads/feature_1234567", 0, 1)
	if len(one) != 1 {
		t.Fatalf("limit not applied: %+v", one)
	}
	stats, err := Git{}.ReadLogStats(context.Background(), dir, "", 0, 10)
	if err != nil || stats[commits[0].Hash] != (DiffSize{Files: 1, Added: 1}) || len(stats) != 2 {
		t.Fatalf("stats %+v %v", stats, err)
	}
	if len(commits[0].Parents) != 1 || commits[0].Parents[0] != commits[1].Hash || commits[0].Email != "t@example.invalid" || len(commits[1].Parents) != 0 {
		t.Fatalf("parents/email: %+v", commits)
	}
	if rest, _ := (Git{}).ReadLog(context.Background(), dir, "", 1, 10); len(rest) != 1 || rest[0].Subject != "first" {
		t.Fatalf("skip not applied: %+v", rest)
	}
	changed, err := Git{}.ReadChangedFiles(context.Background(), dir, 10)
	if err != nil || changed.Total != 1 || changed.List[0] != (FileChange{"?", "two.txt"}) {
		t.Fatalf("%+v %v", changed, err)
	}
	branch, err := Git{}.ReadBranchFiles(context.Background(), dir, "main", "feature_1234567", 10)
	if err != nil || branch.Total != 1 || branch.List[0] != (FileChange{"A", "one.txt"}) {
		t.Fatalf("%+v %v", branch, err)
	}
}

func TestReadCommitFilesAndPatchAgainstARealRepository(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "first")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "second")
	g := Git{}
	files, err := g.ReadCommitFiles(context.Background(), dir, "HEAD", 10)
	if err != nil || files.Total != 2 || files.List[0].Path != "a.txt" || files.List[0].Status != "M" || files.List[1].Status != "A" {
		t.Fatalf("files %+v err %v", files, err)
	}
	patch, err := g.ReadCommitPatch(context.Background(), dir, "HEAD", "a.txt")
	if err != nil || !strings.Contains(patch, "+two") || strings.Contains(patch, "b.txt") {
		t.Fatalf("patch %q err %v", patch, err)
	}
	// A folder inside the repository is the Workbench's repository too: the file
	// names are the repository's, so the patch is found from there as well.
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "c.txt"), []byte("c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "third")
	patch, err = g.ReadCommitPatch(context.Background(), filepath.Join(dir, "sub"), "HEAD", "sub/c.txt")
	if err != nil || !strings.Contains(patch, "+c") {
		t.Fatalf("patch from a subfolder %q err %v", patch, err)
	}
}

func TestDeleteBranchAndRemoveWorktree(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "one")
	run("branch", "merged")
	run("checkout", "-q", "-b", "ahead")
	run("commit", "-q", "--allow-empty", "-m", "two")
	run("checkout", "-q", "main")
	g := Git{}
	ctx := context.Background()

	if _, err := g.DeleteBranch(ctx, dir, "main", false); err == nil {
		t.Fatal("deleted the checked out branch")
	}
	tip, err := g.DeleteBranch(ctx, dir, "merged", false)
	if err != nil || tip != run("rev-parse", "main") {
		t.Fatalf("merged branch: tip %q err %v", tip, err)
	}
	if _, err := g.DeleteBranch(ctx, dir, "ahead", false); !errors.Is(err, ErrBranchNotMerged) {
		t.Fatalf("unmerged branch without force: %v", err)
	}
	if _, err := g.DeleteBranch(ctx, dir, "ahead", true); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DeleteBranch(ctx, dir, "gone", false); err == nil {
		t.Fatal("deleted a branch that does not exist")
	}

	wt := filepath.Join(t.TempDir(), "wt")
	run("worktree", "add", "-q", "-b", "side", wt)
	if err := os.WriteFile(filepath.Join(wt, "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("-C", wt, "add", "dirty.txt")
	if err := g.RemoveWorktree(ctx, dir, wt, false); err == nil {
		t.Fatal("removed a worktree with changes")
	}
	if err := g.RemoveWorktree(ctx, dir, wt, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatal("worktree folder is still there")
	}
}

func TestReadRemoteURLPrefersOrigin(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	g := Git{}
	run("init", "-q", "-b", "main")
	if got := g.ReadRemoteURL(context.Background(), dir); got != "" {
		t.Fatalf("a repository without remotes gave %q", got)
	}
	run("remote", "add", "fork", "https://github.com/someone/fork.git")
	run("remote", "add", "origin", "https://github.com/team/project.git")
	if got := g.ReadRemoteURL(context.Background(), dir); got != "https://github.com/team/project.git" {
		t.Fatalf("remote = %q, want origin's", got)
	}
}

// A merge is counted against its first parent, the diff it opens, and not as
// nothing.
func TestReadLogStatsCountsAMergeAgainstItsFirstParent(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("base.txt", "base\n")
	run("add", "-A")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "side")
	write("side.txt", "one\ntwo\nthree\n")
	run("add", "-A")
	run("commit", "-q", "-m", "side")
	run("checkout", "-q", "main")
	write("main.txt", "m\n")
	run("add", "-A")
	run("commit", "-q", "-m", "main")
	run("merge", "-q", "--no-ff", "-m", "merge side", "side")
	stats, err := Git{}.ReadLogStats(context.Background(), dir, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	merge := run("rev-parse", "HEAD")
	if got := stats[merge]; got.Added != 3 {
		t.Fatalf("merge counted %+v, want the 3 lines it brings in", got)
	}
}
