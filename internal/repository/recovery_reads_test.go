package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// takenBackFile makes a journal entry that took one file back, ready to be
// undone, and returns the text its undo must bring back.
func takenBackFile(t *testing.T) (*gitSession, string, OperationRecord, string) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	w := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := func(args ...string) string { return strings.TrimSpace(gitOutput(t, dir, args...)) }
	g("init", "--initial-branch=main")
	g("config", "user.name", "Ada")
	g("config", "user.email", "ada@example.com")
	g("config", "core.autocrlf", "false")
	w("internal/index/search.go", "before\n")
	w("README.md", "# Index\n")
	g("add", ".")
	g("commit", "-m", "Start")
	base := g("rev-parse", "HEAD")
	w("config.yaml", "size: 1\n")
	g("add", ".")
	g("commit", "-m", "two")
	w("internal/index/search.go", "work\n")
	w("internal/index/search_test.go", "package index\n")
	g("add", ".")
	w("README.md", "# Index\n\nx\n")
	w("config.yaml", "size: 2\n")
	w("notes.txt", "try it\n")
	opened, err := (Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	s := opened.(*gitSession)
	if err := s.ResetToCommit(ctx, Commit{Hash: base, ShortHash: base[:7]}, ResetHard); err != nil {
		t.Fatal(err)
	}
	w("internal/index/search.go", "before\n// newer\n")
	w("other.txt", "x\n")
	g("add", "other.txt")
	g("commit", "-m", "Later work")
	ops, err := s.Operations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TakeBackOperationFiles(ctx, ops[0].ID, OperationBefore, []string{"internal/index/search.go"}); err != nil {
		t.Fatal(err)
	}
	ops, err = s.Operations(ctx)
	if err != nil || len(ops) != 2 {
		t.Fatalf("%d operations: %v", len(ops), err)
	}
	return s, dir, ops[0], "before\n// newer\n"
}

// Starting a process is slow on Windows. An undo reads each recovery point once,
// and still looks at the index, the refs and HEAD anew for every check.
func TestUndoReadsEachRecoveryPointOnce(t *testing.T) {
	s, dir, record, want := takenBackFile(t)
	mark := s.commandLog.Marker()
	if err := s.UndoOperation(context.Background(), record.ID); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	total := 0
	for _, entry := range s.commandLog.Entries() {
		if entry.ID() > mark {
			total++
			counts[entry.Command]++
		}
	}
	for command, count := range counts {
		if count > 1 && (strings.HasPrefix(command, "git cat-file commit ") || strings.HasPrefix(command, "git ls-tree ")) {
			t.Errorf("%d times %s", count, command)
		}
	}
	// Before the undo, right before its first write and after its last one, each
	// time on both sides of reading the files, and once more to put back only
	// the entries that differ.
	if got := counts["git --literal-pathspecs ls-files --stage -z --"]; got != 7 {
		t.Errorf("the index was read %d times, want 7", got)
	}
	if total > 65 {
		t.Errorf("the undo ran %d commands", total)
	}
	if s.recoveryReads.Load() != nil {
		t.Error("the reads outlived the undo")
	}
	data, err := os.ReadFile(filepath.Join(dir, "internal", "index", "search.go"))
	if err != nil || string(data) != want {
		t.Fatalf("restored %q: %v", data, err)
	}
}

// An object that goes missing after the point was read still stops the restore
// before it writes a file.
func TestRestoreLooksForSavedObjectsBeforeWriting(t *testing.T) {
	s, dir, record, _ := takenBackFile(t)
	defer s.keepRecoveryReads()()
	archive, present, err := readWorkspaceRepositoryArchive(s, record.Snapshot.Hash)
	if err != nil || !present {
		t.Fatalf("present %v: %v", present, err)
	}
	// Named by the saved index alone, as far as this check can tell.
	archive.Index = append(slices.Clone(archive.Index), workspaceIndexEntry{Mode: "100644", OID: strings.Repeat("1", 40), Path: "gone.txt"})
	name := filepath.Join(dir, "internal", "index", "search.go")
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.restoreWorkspaceRawDelta(context.Background(), *record.Snapshot, record.AfterSnapshot); err == nil || !strings.Contains(err.Error(), "gone.txt") {
		t.Fatalf("restoring without a saved object: %v", err)
	}
	after, err := os.ReadFile(name)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the file was written: %q, %v", after, err)
	}
}

func TestReadFileRecoveryBlobs(t *testing.T) {
	s, dir, _, _ := takenBackFile(t)
	contents := []string{"", "\n", "a\nb", "bin\x00\xff\r\n", strings.Repeat("x", 100_000)}
	var oids []string
	for _, content := range contents {
		oids = append(oids, strings.TrimSpace(gitStdin(t, dir, content, "hash-object", "-w", "--stdin")))
	}
	blobs, err := s.readFileRecoveryBlobs(append(oids, oids[0]))
	if err != nil {
		t.Fatal(err)
	}
	for i, content := range contents {
		if string(blobs[oids[i]]) != content {
			t.Errorf("blob %d differs", i)
		}
	}
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	for _, oid := range []string{strings.Repeat("1", 40), head, "HEAD"} {
		if _, err := s.readFileRecoveryBlobs([]string{oids[2], oid}); err == nil {
			t.Errorf("%s was read as a blob", oid)
		}
	}
}

func TestValidFullRefNameAgreesWithGit(t *testing.T) {
	for _, name := range []string{
		"refs/heads/main", "refs/heads/feature/a-b", "refs/heads/@", "refs/heads/\u4e2d\u6587", "refs/heads/a@b", "refs/heads/-x",
		"refs/heads/", "refs/heads//a", "refs/heads/.a", "refs/heads/a.", "refs/heads/a..b", "refs/heads/a.lock", "refs/heads/a.lock/b",
		"refs/heads/a@{b", "refs/heads/a b", "refs/heads/a~b", "refs/heads/a^b", "refs/heads/a:b", "refs/heads/a?b", "refs/heads/a*b",
		"refs/heads/a[b", "refs/heads/a\\b", "refs/heads/a\x7fb", "refs/heads/a\tb", "refs/heads/a./b", "refs", "@",
	} {
		want := exec.Command("git", "check-ref-format", name).Run() == nil
		if got := validFullRefName(name); got != want {
			t.Errorf("%q is valid = %v, Git says %v", name, got, want)
		}
	}
}
