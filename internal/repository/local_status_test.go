package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
)

func TestLocalStatusReadsLiteralPathsAndBothSidesOfRenames(t *testing.T) {
	const path = " dir/file with\tspaces\nand\nnewlines, a backslash\\ and byte \xff "
	records := "# branch.oid 0000000\x00# branch.head feature/main\x00# branch.upstream team/origin/main\x00# branch.ab +12 -3\x00" +
		"1 .M N... 100644 100644 100644 a b " + path + "\x00" +
		"2 R. N... 100644 100644 100644 a b R100 new name\x00# previous filename\x00" +
		"u UU N... 100644 100644 100644 100644 a b c merge.txt\x00? nested repo/\x00"
	status, err := parseStatusV2(records)
	if err != nil {
		t.Fatal(err)
	}
	if status.branch != "feature/main" || status.oid != "0000000" || status.ahead != "12" || status.behind != "3" || len(status.files) != 4 {
		t.Fatalf("status = %#v", status)
	}
	files := status.files
	if files[0].Path != path || files[0].ShortStatus != " M" || files[1].Path != "new name" || files[1].PreviousPath != "# previous filename" ||
		!files[2].HasInlineMergeConflicts || files[3].Path != "nested repo" || files[3].Tracked {
		t.Fatalf("unexpected status records: %+v %+v %+v %+v", files[0], files[1], files[2], files[3])
	}
	for _, truncated := range []string{"1 .M", "2 R. N... 100644 100644 100644 a b R100 new name\x00"} {
		if _, err := parseStatusV2(truncated); err == nil {
			t.Errorf("accepted a truncated status record %q", truncated)
		}
	}
}

func TestOpeningStatusPreservesUpstreamMappingAndGone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := recoveryRepository(t)
	reader := session.(*gitSession)
	runGit(t, dir, "remote", "add", "team/origin", ".")
	runGit(t, dir, "config", "--replace-all", "remote.team/origin.fetch", "+refs/heads/*:refs/remotes/mirror/*")
	runGit(t, dir, "config", "branch.main.remote", "team/origin")
	runGit(t, dir, "config", "branch.main.merge", "refs/heads/release/one")
	runGit(t, dir, "update-ref", "refs/remotes/mirror/release/one", "HEAD")
	check := func(remote, upstream, ahead, behind string, gone bool) {
		t.Helper()
		snapshot, err := reader.OpeningSnapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		b := snapshot.HeadBranch
		if b == nil || b.UpstreamRemote != remote || b.UpstreamBranch != upstream || b.UpstreamGone != gone || b.Ahead != ahead || b.Behind != behind {
			t.Fatalf("upstream = %#v, want %s %s %s %s gone=%t", b, remote, upstream, ahead, behind, gone)
		}
	}
	check("team/origin", "release/one", "0", "0", false)
	runGit(t, dir, "update-ref", "-d", "refs/remotes/mirror/release/one")
	check("team/origin", "release/one", "?", "?", true)
	runGit(t, dir, "branch", "team/alpha")
	runGit(t, dir, "config", "branch.main.remote", ".")
	runGit(t, dir, "config", "branch.main.merge", "refs/heads/team/alpha")
	check(".", "team/alpha", "0", "0", false)
}

func TestOpeningStatusHonorsUntrackedSettingOnUnbornBranch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "status.showUntrackedFiles", "no")
	if err := os.WriteFile(filepath.Join(dir, "untracked"), []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot := coreSnapshotForTest(t, dir)
	if snapshot.Branch != "main" || snapshot.HeadHash != "" || snapshot.HeadBranch != nil || len(snapshot.Files) != 0 || !snapshot.partialUntracked {
		t.Fatalf("unexpected unborn branch: branch %q, hash %q, branch details %#v, files %v", snapshot.Branch, snapshot.HeadHash, snapshot.HeadBranch, snapshot.Files)
	}
}

func TestLocalStatusFlagsCollapsedUntrackedDirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "status.showUntrackedFiles", "normal")
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "folder", "untracked"), []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, all := range []bool{false, true} {
		status, _, err := session.(*gitSession).readStatus(context.Background(), git_commands.GetStatusFileOptions{ForceShowUntracked: all}, true)
		wantPath := "folder"
		if all {
			wantPath = "folder/untracked"
		}
		if err != nil || status.partialUntracked == all || len(status.files) != 1 || status.files[0].Path != wantPath {
			t.Fatalf("force all=%t, status=%#v, err=%v", all, status, err)
		}
	}
}

func TestLocalStatusListsEveryUntrackedFileWithoutTheFullWalk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("tracked/keep")
	runGit(t, dir, "add", "tracked/keep")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "base")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	paths := func() map[string]bool {
		t.Helper()
		status, _, err := session.(*gitSession).readStatus(context.Background(), git_commands.GetStatusFileOptions{}, true)
		if err != nil || status.partialUntracked {
			t.Fatalf("status=%#v, err=%v", status, err)
		}
		found := map[string]bool{}
		for _, file := range status.files {
			found[file.Path] = true
		}
		return found
	}
	write("tracked/new")
	if found := paths(); len(found) != 1 || !found["tracked/new"] {
		t.Fatalf("untracked file in a tracked directory: %v", found)
	}
	write("fresh/a")
	write("fresh/deep/b")
	found := paths()
	if len(found) != 3 || !found["tracked/new"] || !found["fresh/a"] || !found["fresh/deep/b"] {
		t.Fatalf("untracked directory was not expanded: %v", found)
	}
}

func TestExpandUntrackedMatchesNativeStatus(t *testing.T) {
	dir, _ := recoveryRepository(t)
	for _, name := range []string{"a[1]/one", "a[1]/inside/two", "a1/three", "loose", "z folder/four", "z folder/ignored.tmp"} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*.tmp\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "--initial-branch=main", "nested")
	runGit(t, filepath.Join(dir, "nested"), "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "initial")
	for _, branch := range []bool{false, true} {
		args := []string{"status", "--porcelain=v2", "-z"}
		if branch {
			args = append(args, "--branch")
		}
		short := gitOutput(t, dir, append(args, "-unormal")...)
		want := gitOutput(t, dir, append(args, "-uall")...)
		calls := 0
		got, ok := expandUntracked(short, func(argv []string) (string, string, error) {
			calls++
			return gitOutput(t, dir, argv[1:]...), "", nil
		})
		if !ok || calls != 1 || got != want {
			t.Fatalf("branch=%t, calls=%d, got %q want %q", branch, calls, got, want)
		}
	}
}

func TestExpandUntrackedRejectsChangedPaths(t *testing.T) {
	for _, output := range []string{"", "? other/file\x00", "? new/file", "1 .M tracked\x00"} {
		if _, ok := expandUntracked("? new/\x00", func([]string) (string, string, error) { return output, "", nil }); ok {
			t.Fatalf("accepted %q", output)
		}
	}
}
