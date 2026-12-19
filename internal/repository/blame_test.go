package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func TestBlameReadsAllHEADLinesDespiteWorkingTreeChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "First Author")
	runGit(t, dir, "config", "user.email", "first@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\n\tindented\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")
	first := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	runGit(t, dir, "config", "user.name", "Second Author")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\nchanged\nthird\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "more")
	second := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("first\nchanged\nthird\nuncommitted fourth\nuncommitted fifth\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := session.BlameFile(context.Background(), File{Path: "file.txt", Tracked: true, Unstaged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 {
		t.Fatalf("blame has %d lines, want the three lines at HEAD: %#v", len(lines), lines)
	}
	if lines[0].Hash != first || lines[0].Author != "First Author" || lines[0].Text != "first" ||
		lines[0].CommitPath != "file.txt" || lines[0].CommitLine != 1 {
		t.Fatalf("unexpected unchanged-line attribution: %#v", lines[0])
	}
	if lines[1].Hash != second || lines[1].Author != "Second Author" || lines[1].Text != "changed" ||
		lines[1].CommitPath != "file.txt" || lines[1].CommitLine != 2 ||
		lines[2].Hash != second || lines[2].Text != "third" || lines[2].CommitLine != 3 {
		t.Fatalf("unexpected latest attribution: %#v", lines)
	}

	workingTree, err := session.BlameWorkingTreeFile(context.Background(), "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(workingTree) != 5 || workingTree[0].Hash != first || workingTree[1].Hash != second ||
		workingTree[2].Hash != second || workingTree[3].Text != "uncommitted fourth" ||
		workingTree[4].Text != "uncommitted fifth" {
		t.Fatalf("working-tree attribution = %#v", workingTree)
	}
	if workingTree[0].Subject != "initial" || workingTree[1].Subject != "more" ||
		workingTree[0].AuthorEmail != "first@example.com" || workingTree[0].UnixTimestamp <= 0 ||
		!workingTree[0].Current || !workingTree[1].Current {
		t.Fatalf("working-tree commit metadata = %#v", workingTree[:2])
	}
	if workingTree[0].PreviousHash != "" || workingTree[1].PreviousHash != first ||
		workingTree[2].PreviousHash != first || workingTree[1].PreviousPath != "file.txt" {
		t.Fatalf("working-tree previous coordinates = %#v", workingTree[:3])
	}

	revision, err := session.BlameFileRevision(context.Background(), second, "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if revision.Content != "first\nchanged\nthird\n" || len(revision.Lines) != 3 ||
		revision.Lines[1].PreviousHash != first || revision.Lines[1].PreviousPath != "file.txt" {
		t.Fatalf("historical blame = %#v", revision)
	}
	initial, err := session.BlameFileRevision(context.Background(), first, "file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if initial.Content != "first\n\tindented\n" || len(initial.Lines) != 2 {
		t.Fatalf("initial historical blame = %#v", initial)
	}
	for _, line := range initial.Lines {
		if line.PreviousHash != "" || line.PreviousPath != "" {
			t.Fatalf("initial file addition retained previous coordinates: %#v", line)
		}
	}
	for _, line := range workingTree[3:] {
		if strings.Trim(line.Hash, "0") != "" || line.Author != "Not Committed Yet" {
			t.Fatalf("uncommitted line has committed identity: %#v", line)
		}
	}
}

func TestBlamePreservesCommitCoordinatesAcrossRenameAndLineShift(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Author")
	runGit(t, dir, "config", "user.email", "author@example.com")
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("first\nsecond\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "old.txt")
	runGit(t, dir, "commit", "-m", "initial")
	first := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "mv", "old.txt", "new.txt")
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("inserted\nfirst\nsecond\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "new.txt")
	runGit(t, dir, "commit", "-m", "rename and insert")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := session.BlameWorkingTreeFile(context.Background(), "new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || lines[0].CommitPath != "new.txt" || lines[0].CommitLine != 1 {
		t.Fatalf("inserted-line coordinates = %#v", lines)
	}
	if lines[0].Hash == first || lines[0].PreviousHash != first || lines[0].PreviousPath != "old.txt" {
		t.Fatalf("rename commit lost its previous coordinates: %#v", lines[0])
	}
	for index, line := range lines[1:] {
		if line.Hash != first || line.CommitPath != "old.txt" || line.CommitLine != index+1 {
			t.Fatalf("line %d lost its pre-rename coordinates: %#v", index+2, line)
		}
	}
}

func TestBlameWorkingTreeFileAttributesUntrackedAndUnbornFiles(t *testing.T) {
	t.Parallel()
	for _, committedHead := range []bool{false, true} {
		t.Run(map[bool]string{false: "unborn", true: "untracked"}[committedHead], func(t *testing.T) {
			dir := t.TempDir()
			runGit(t, dir, "init", "--initial-branch=main")
			runGit(t, dir, "config", "user.name", "Author")
			runGit(t, dir, "config", "user.email", "author@example.com")
			if committedHead {
				if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("committed\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				runGit(t, dir, "add", "tracked.txt")
				runGit(t, dir, "commit", "-m", "initial")
			}
			if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("first\r\nsecond\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
			if err != nil {
				t.Fatal(err)
			}
			lines, err := session.BlameWorkingTreeFile(context.Background(), "new.txt")
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) < 2 || lines[0].Text != "first" || lines[1].Text != "second" {
				t.Fatalf("uncommitted lines = %#v", lines)
			}
			for _, line := range lines[:2] {
				if strings.Trim(line.Hash, "0") != "" || line.Author != "Not Committed Yet" {
					t.Fatalf("new line has committed identity: %#v", line)
				}
			}
		})
	}
}

func TestParseBlamePorcelainPreservesContentAndAuthorDay(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a", 40)
	input := hash + " 8 1 2\n" +
		"author 李 小明\n" +
		"author-mail <li@example.com>\n" +
		"author-time 0\n" +
		"author-tz -0100\n" +
		"summary Preserve source\n" +
		"filename file.txt\n" +
		"\t  leading spaces\tand a tab\n" +
		hash + " 9 2\n" +
		"\tsecond\n"
	lines, err := parseBlamePorcelain(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("parsed lines = %#v", lines)
	}
	line := lines[0]
	if line.Author != "李 小明" || line.Date != "1969-12-31" || line.Text != "  leading spaces\tand a tab" || line.Hash != hash {
		t.Fatalf("parsed blame = %#v", line)
	}
	if line.CommitPath != "file.txt" || line.CommitLine != 8 || lines[1].CommitPath != "file.txt" || lines[1].CommitLine != 9 {
		t.Fatalf("blamed commit coordinates were not retained: %#v", lines)
	}
}

// Blaming a huge file (an archive or an image that is tracked) used to hold
// gigabytes: one record per "line" of the binary. It is refused up front,
// whether committed or only on disk.
func TestBlameRefusesFilesTooLargeToBlame(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Author")
	runGit(t, dir, "config", "user.email", "author@example.com")
	big := make([]byte, blameMaxFileBytes+1)
	for i := range big {
		big[i] = byte('a' + i%7)
		if i%11 == 0 {
			big[i] = '\n'
		}
	}
	for _, name := range []string{"committed.bin", "untracked.bin"} {
		if err := os.WriteFile(filepath.Join(dir, name), big, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "committed.bin")
	runGit(t, dir, "commit", "-m", "initial")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"committed.bin", "untracked.bin"} {
		lines, err := session.BlameWorkingTreeFile(context.Background(), name)
		if !errors.Is(err, ErrBlameTooLarge) || lines != nil {
			t.Fatalf("%s: %d lines, %v; want ErrBlameTooLarge", name, len(lines), err)
		}
	}
}

// A field cut from Git's output holds all of the output in memory.
func TestParseBlamePorcelainKeepsNoneOfTheOutput(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a", 40)
	input := hash + " 1 1 1\nauthor A\nauthor-mail <a@example.com>\nauthor-time 0\nauthor-tz +0000\n" +
		"summary S\nprevious " + strings.Repeat("b", 40) + " old.txt\nfilename file.txt\n\tcontent\n"
	lines, err := parseBlamePorcelain(input)
	if err != nil {
		t.Fatal(err)
	}
	start := uintptr(unsafe.Pointer(unsafe.StringData(input)))
	line := lines[0]
	for _, field := range []string{line.Hash, line.CommitPath, line.PreviousHash, line.PreviousPath,
		line.Author, line.AuthorEmail, line.Subject, line.Text} {
		if at := uintptr(unsafe.Pointer(unsafe.StringData(field))); field == "" || at >= start && at < start+uintptr(len(input)) {
			t.Errorf("%q is cut from the output", field)
		}
	}
}
