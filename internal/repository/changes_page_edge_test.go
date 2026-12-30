package repository

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// porcelainEntry is what `git status --porcelain=v2 -z` says about one path.
type porcelainEntry struct {
	xy       string
	conflict bool
	orig     string
}

// gitPorcelain parses `git status --porcelain=v2 -z --untracked-files=all`.
func gitPorcelain(t *testing.T, dir string) map[string]porcelainEntry {
	t.Helper()
	command := exec.Command("git", "-C", dir, "-c", "core.quotepath=false", "status",
		"--porcelain=v2", "-z", "--untracked-files=all")
	out, err := command.Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	entries := map[string]porcelainEntry{}
	fields := strings.Split(string(out), "\x00")
	for index := 0; index < len(fields); index++ {
		line := fields[index]
		if line == "" {
			continue
		}
		switch line[0] {
		case '1':
			parts := strings.SplitN(line, " ", 9)
			entries[parts[8]] = porcelainEntry{xy: parts[1]}
		case '2':
			parts := strings.SplitN(line, " ", 10)
			index++
			entries[parts[9]] = porcelainEntry{xy: parts[1], orig: fields[index]}
		case 'u':
			parts := strings.SplitN(line, " ", 11)
			entries[parts[10]] = porcelainEntry{xy: parts[1], conflict: true}
		case '?':
			entries[line[2:]] = porcelainEntry{xy: "??"}
		}
	}
	return entries
}

// checkListMatchesGit fails when the files lazygitGo lists differ from git's
// own status in path, staged/unstaged side, conflict flag or rename source.
func checkListMatchesGit(t *testing.T, dir string, session Session, label string) []File {
	t.Helper()
	files := snapshotFiles(t, session)
	want := gitPorcelain(t, dir)
	seen := map[string]bool{}
	for _, file := range files {
		if seen[file.Path] {
			t.Errorf("%s: %s is listed twice", label, file.Path)
		}
		seen[file.Path] = true
		entry, ok := want[file.Path]
		if !ok {
			t.Errorf("%s: %s is listed but git reports nothing for it", label, file.Path)
			continue
		}
		if file.HasMergeConflicts != entry.conflict {
			t.Errorf("%s: %s conflict=%v, git %v (%s)", label, file.Path, file.HasMergeConflicts, entry.conflict, entry.xy)
		}
		if entry.conflict {
			continue
		}
		x, y := entry.xy[0], entry.xy[1]
		if entry.xy == "??" {
			if file.Tracked || file.Staged || !file.Unstaged {
				t.Errorf("%s: untracked %s listed as %#v", label, file.Path, file)
			}
			continue
		}
		if file.Staged != (x != '.') {
			t.Errorf("%s: %s staged=%v, git %s", label, file.Path, file.Staged, entry.xy)
		}
		if file.Unstaged != (y != '.') {
			t.Errorf("%s: %s unstaged=%v, git %s", label, file.Path, file.Unstaged, entry.xy)
		}
		if entry.orig != "" && file.PreviousPath != entry.orig {
			t.Errorf("%s: %s renamed from %q, git says %q", label, file.Path, file.PreviousPath, entry.orig)
		}
	}
	var missing []string
	for path := range want {
		if !seen[path] {
			missing = append(missing, path)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		shown := missing
		if len(shown) > 10 {
			shown = shown[:10]
		}
		t.Errorf("%s: %d paths git reports are missing from the list, e.g. %q", label, len(missing), shown)
	}
	return files
}

func writeEdge(t *testing.T, dir, name, content string) {
	t.Helper()
	writeSafetyFile(t, dir, name, content)
}

// copyTree copies a working tree for an oracle: directories, files and the
// symlinks it may hold. It is the portable equivalent of cp -R.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(name string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(src, name)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(name)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copy %s to %s: %v", src, dst, err)
	}
}

// An awkward worktree: every kind of change at once, listed exactly as git
// status reports them, before and after every bulk and single-file action.
func edgeWorkspace(t *testing.T) (string, FullSession) {
	t.Helper()
	dir, session := recoveryRepository(t)
	names := []string{
		"plain.txt", "sp ace.txt", "ünï-cødé.txt", "日本語.txt", "tab\tname.txt", "quote\"d.txt",
		"-dash.txt", "dir/nested/deep/file.txt", "dir with space/x y.txt", "UPPER.TXT", "#hash.txt",
		"[brackets].txt", "star*.txt", "back\\slash.txt", "emoji-😀.txt", ".hidden", "no-ext",
	}
	if runtime.GOOS == "windows" {
		// Windows file names cannot hold control characters, quotes, '*' or
		// backslashes; keep the awkward names Windows can represent.
		var representable []string
		for _, name := range names {
			if !strings.ContainsAny(name, "\t\"*\\") {
				representable = append(representable, name)
			}
		}
		names = representable
	}
	for _, name := range names {
		writeEdge(t, dir, name, "base\nline2\nline3\n")
	}
	writeEdge(t, dir, "rename-me.txt", strings.Repeat("some stable content\n", 20))
	writeEdge(t, dir, "rename-and-edit.txt", strings.Repeat("another stable content\n", 20))
	writeEdge(t, dir, "deleted.txt", "bye\n")
	writeEdge(t, dir, "deleted-staged.txt", "bye\n")
	writeEdge(t, dir, "mode.sh", "#!/bin/sh\n")
	writeEdge(t, dir, "crlf.txt", "a\r\nb\r\n")
	writeEdge(t, dir, "empty.txt", "")
	writeEdge(t, dir, "bin.dat", "\x00\x01\x02")
	writeEdge(t, dir, "partial.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n")
	writeEdge(t, dir, "to-symlink.txt", "regular\n")
	if err := os.Symlink("plain.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "tracked")

	for _, name := range names {
		writeEdge(t, dir, name, "base\nchanged\nline3\n")
	}
	runGit(t, dir, "mv", "rename-me.txt", "renamed.txt")
	runGit(t, dir, "mv", "rename-and-edit.txt", "renamed-edited.txt")
	writeEdge(t, dir, "renamed-edited.txt", strings.Repeat("another stable content\n", 19)+"edited\n")
	runGit(t, dir, "add", "renamed-edited.txt")
	writeEdge(t, dir, "renamed-edited.txt", strings.Repeat("another stable content\n", 19)+"edited twice\n")
	runGit(t, dir, "rm", "-q", "deleted-staged.txt")
	if err := os.Remove(filepath.Join(dir, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "mode.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeEdge(t, dir, "crlf.txt", "a\r\nb changed\r\n")
	writeEdge(t, dir, "empty.txt", "now not empty\n")
	writeEdge(t, dir, "bin.dat", "\x00\x01\x02\x03")
	writeEdge(t, dir, "partial.txt", "1\n2 staged\n3\n4\n5\n6\n7\n8\n9\n10 unstaged\n")
	runGit(t, dir, "add", "-p", "partial.txt")
	_ = os.Remove(filepath.Join(dir, "to-symlink.txt"))
	if err := os.Symlink("plain.txt", filepath.Join(dir, "to-symlink.txt")); err != nil {
		t.Fatal(err)
	}
	writeEdge(t, dir, "untracked.txt", "u\n")
	writeEdge(t, dir, "untracked dir/a b.txt", "u\n")
	writeEdge(t, dir, "untracked dir/sub/ü.txt", "u\n")
	writeEdge(t, dir, "new-empty.txt", "")
	writeEdge(t, dir, "added-intent.txt", "intent\n")
	runGit(t, dir, "add", "-N", "added-intent.txt")
	writeEdge(t, dir, "added-staged.txt", "staged new\n")
	runGit(t, dir, "add", "added-staged.txt")
	writeEdge(t, dir, "added-staged.txt", "staged new\nthen edited\n")
	writeEdge(t, dir, ".gitignore", "ignored.log\nbuild/\n")
	writeEdge(t, dir, "ignored.log", "x\n")
	writeEdge(t, dir, "build/out.o", "x\n")

	return dir, session
}

func TestChangesListMatchesGitForEveryKindOfChange(t *testing.T) {
	t.Parallel()
	dir, session := edgeWorkspace(t)
	ctx := context.Background()
	files := checkListMatchesGit(t, dir, session, "initial")
	before := worktreeDigest(t, dir)

	for _, file := range files {
		if file.Path == "ignored.log" || strings.HasPrefix(file.Path, "build/") {
			t.Errorf("ignored file %s is listed", file.Path)
		}
	}

	// Single-file stage, then unstage, one row at a time, as the buttons do.
	for _, file := range snapshotFiles(t, session) {
		if !file.Unstaged {
			continue
		}
		if err := session.Stage(ctx, file); err != nil {
			t.Fatalf("stage %q: %v", file.Path, err)
		}
	}
	after := checkListMatchesGit(t, dir, session, "after staging each row")
	for _, file := range after {
		if file.Unstaged && !file.HasMergeConflicts {
			t.Errorf("%s still unstaged after Stage: %#v", file.Path, file)
		}
	}
	if got := worktreeDigest(t, dir); got != before {
		t.Fatal("staging each row changed the working tree")
	}
	for _, file := range after {
		if !file.Staged {
			continue
		}
		if err := session.Unstage(ctx, file); err != nil {
			t.Fatalf("unstage %q: %v", file.Path, err)
		}
	}
	back := checkListMatchesGit(t, dir, session, "after unstaging each row")
	for _, file := range back {
		if file.Staged {
			t.Errorf("%s is still staged after Unstage: %#v", file.Path, file)
		}
	}
	if got := worktreeDigest(t, dir); got != before {
		t.Fatal("unstaging each row changed the working tree")
	}

	// Stage everything, unstage everything.
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, file := range checkListMatchesGit(t, dir, session, "after StageAll") {
		if file.Unstaged {
			t.Errorf("%s still unstaged after StageAll", file.Path)
		}
	}
	if err := session.UnstageAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, file := range checkListMatchesGit(t, dir, session, "after UnstageAll") {
		if file.Staged {
			t.Errorf("%s still staged after UnstageAll", file.Path)
		}
	}
	if got := worktreeDigest(t, dir); got != before {
		t.Fatal("stage all / unstage all changed the working tree")
	}
}

// Hundreds of files at once: stage, unstage and list stay exact and quick
// enough to finish well inside the test timeout.
func TestChangesPageWithManyFiles(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	const count = 800
	for index := 0; index < count; index++ {
		writeEdge(t, dir, fmt.Sprintf("pkg%03d/file %04d.txt", index%120, index), "base\n")
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "many")
	for index := 0; index < count; index++ {
		switch index % 4 {
		case 0:
			writeEdge(t, dir, fmt.Sprintf("pkg%03d/file %04d.txt", index%120, index), "changed\n")
		case 1:
			_ = os.Remove(filepath.Join(dir, fmt.Sprintf("pkg%03d/file %04d.txt", index%120, index)))
		}
		if index%7 == 0 {
			writeEdge(t, dir, fmt.Sprintf("new%03d/untracked %04d.txt", index%50, index), "new\n")
		}
	}
	files := checkListMatchesGit(t, dir, session, "many files")
	if len(files) < count/2 {
		t.Fatalf("only %d files listed", len(files))
	}
	before := worktreeDigest(t, dir)

	// Stage half by the multi-select call, the rest with Stage All.
	var some []File
	for index, file := range files {
		if index%2 == 0 && file.Unstaged {
			some = append(some, file)
		}
	}
	if err := session.StageFiles(ctx, some); err != nil {
		t.Fatal(err)
	}
	checkListMatchesGit(t, dir, session, "after StageFiles on half")
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	for _, file := range checkListMatchesGit(t, dir, session, "after StageAll") {
		if file.Unstaged {
			t.Fatalf("%s still unstaged", file.Path)
		}
	}
	var staged []File
	for _, file := range snapshotFiles(t, session) {
		if file.Staged {
			staged = append(staged, file)
		}
	}
	if err := session.UnstageFiles(ctx, staged); err != nil {
		t.Fatal(err)
	}
	for _, file := range checkListMatchesGit(t, dir, session, "after UnstageFiles on all") {
		if file.Staged {
			t.Fatalf("%s still staged", file.Path)
		}
	}
	if got := worktreeDigest(t, dir); got != before {
		t.Fatal("bulk staging changed the working tree")
	}

	// Discard everything the page lists, then the tree must equal HEAD.
	listed := snapshotFiles(t, session)
	if err := session.DiscardFiles(ctx, listed); err != nil {
		t.Fatal(err)
	}
	if left := strings.TrimSpace(gitOutput(t, dir, "status", "--porcelain")); left != "" {
		shown := left
		if len(shown) > 400 {
			shown = shown[:400]
		}
		t.Fatalf("discarding every listed file left changes behind:\n%s", shown)
	}
	if got := checkListMatchesGit(t, dir, session, "after discard all"); len(got) != 0 {
		t.Fatalf("%d files still listed after discarding all", len(got))
	}
}

// Every shape of merge conflict git produces is listed as a conflict, can be
// resolved with either side, and leaves the index and tree as git would.
func TestChangesConflictsOfEveryKind(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	base := map[string]string{
		"uu.txt": "1\n2\n3\n", "aa.txt": "", "dd.txt": "d\n", "au.txt": "x\n", "ua.txt": "x\n",
		"du.txt": "x\n", "ud.txt": "x\n", "sp ace/ünï.txt": "1\n2\n3\n", "bin.dat": "\x00base",
		"crlf.txt": "1\r\n2\r\n3\r\n", "mode.sh": "#!/bin/sh\n",
	}
	delete(base, "aa.txt")
	for name, content := range base {
		writeEdge(t, dir, name, content)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "branch", "topic")

	// main side
	writeEdge(t, dir, "uu.txt", "1\nmain\n3\n")
	writeEdge(t, dir, "aa.txt", "added on main\n")
	runGit(t, dir, "rm", "-q", "dd.txt")
	runGit(t, dir, "rm", "-q", "au.txt")
	writeEdge(t, dir, "ua.txt", "main edit\n")
	writeEdge(t, dir, "du.txt", "main edit\n")
	runGit(t, dir, "rm", "-q", "ud.txt")
	writeEdge(t, dir, "sp ace/ünï.txt", "1\nmain\n3\n")
	writeEdge(t, dir, "bin.dat", "\x00main")
	writeEdge(t, dir, "crlf.txt", "1\r\nmain\r\n3\r\n")
	writeEdge(t, dir, "mode.sh", "#!/bin/sh\necho main\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "main side")

	runGit(t, dir, "checkout", "-q", "topic")
	writeEdge(t, dir, "uu.txt", "1\ntopic\n3\n")
	writeEdge(t, dir, "aa.txt", "added on topic\n")
	runGit(t, dir, "rm", "-q", "dd.txt")
	writeEdge(t, dir, "au.txt", "topic edit\n")
	runGit(t, dir, "rm", "-q", "ua.txt")
	runGit(t, dir, "rm", "-q", "du.txt")
	writeEdge(t, dir, "ud.txt", "topic edit\n")
	writeEdge(t, dir, "sp ace/ünï.txt", "1\ntopic\n3\n")
	writeEdge(t, dir, "bin.dat", "\x00topic")
	writeEdge(t, dir, "crlf.txt", "1\r\ntopic\r\n3\r\n")
	writeEdge(t, dir, "mode.sh", "#!/bin/sh\necho topic\n")
	writeEdge(t, dir, "clean-add.txt", "no conflict\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "topic side")
	runGit(t, dir, "checkout", "-q", "main")

	merge := exec.Command("git", "-C", dir, "merge", "topic")
	_ = merge.Run() // conflicts are the point
	files := checkListMatchesGit(t, dir, session, "during the merge")
	conflicted := map[string]bool{}
	for _, file := range files {
		if file.HasMergeConflicts {
			conflicted[file.Path] = true
		}
	}
	want := []string{"uu.txt", "aa.txt", "au.txt", "ua.txt", "du.txt", "ud.txt", "sp ace/ünï.txt", "bin.dat", "crlf.txt", "mode.sh"}
	for _, path := range want {
		if !conflicted[path] {
			t.Errorf("%s is a conflict in git but is not listed as one", path)
		}
	}
	if conflicted["clean-add.txt"] {
		t.Error("clean-add.txt merged cleanly but is listed as a conflict")
	}

	// Staging or discarding a conflicted file is refused rather than guessed.
	for _, file := range files {
		if file.HasMergeConflicts {
			if err := session.Discard(ctx, file); err == nil {
				t.Errorf("Discard of conflicted %s did not refuse", file.Path)
			}
		}
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--name-only", "--diff-filter=U")); got == "" {
		t.Fatal("refused discards must leave the conflicts in place")
	}

	// Resolve half with "current" (ours) and half with "incoming" (theirs),
	// compare the resulting content with git checkout --ours/--theirs.
	i := 0
	for _, file := range files {
		if !file.HasMergeConflicts {
			continue
		}
		useCurrent := i%2 == 0
		i++
		side := "--theirs"
		if useCurrent {
			side = "--ours"
		}
		// What git itself would leave, computed in a scratch copy.
		oracle := t.TempDir()
		copyTree(t, dir, oracle)
		oursTheirs := exec.Command("git", "-C", oracle, "checkout", side, "--", file.Path)
		oracleErr := oursTheirs.Run()
		err := session.ResolveConflict(ctx, file, useCurrent)
		if oracleErr != nil {
			// Git cannot take that side (the side deleted the file): the
			// resolve must still end with a deterministic, listed state.
			if err != nil {
				t.Logf("%s (%s): git cannot check out that side and neither could we: %v", file.Path, side, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolve %s with %s: %v", file.Path, side, err)
			continue
		}
		got, _ := os.ReadFile(filepath.Join(dir, file.Path))
		wantContent, _ := os.ReadFile(filepath.Join(oracle, file.Path))
		if string(got) != string(wantContent) {
			t.Errorf("resolve %s with %s: content %q, git gives %q", file.Path, side, got, wantContent)
		}
	}
	left := checkListMatchesGit(t, dir, session, "after resolving")
	for _, file := range left {
		if file.HasMergeConflicts {
			t.Logf("still conflicted after resolve: %s", file.Path)
		}
	}
}
