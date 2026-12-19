package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// commitOfFiles commits count new files in one commit and returns it.
func commitOfFiles(t *testing.T, count int) (*gitSession, Commit) {
	t.Helper()
	dir, session := recoveryRepository(t)
	for i := 0; i < count; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("bulk-%04d.txt", i)), []byte("line\nline\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "bulk")
	commits, err := session.(interface {
		SearchCommits(context.Context, CommitFilter) ([]Commit, error)
	}).SearchCommits(context.Background(), CommitFilter{Limit: 1})
	if err != nil || len(commits) != 1 {
		t.Fatalf("commits=%v err=%v", commits, err)
	}
	return session.(*gitSession), commits[0]
}

// A commit at the limit is read in full, with its renames resolved.
func TestACommitAtTheLimitKeepsItsWholeFileList(t *testing.T) {
	t.Parallel()
	s, commit := commitOfFiles(t, LargeCommitFileLimit)
	files, large, err := s.CommitFilesCapped(context.Background(), commit)
	if err != nil || large || len(files) != LargeCommitFileLimit {
		t.Fatalf("files=%d large=%v err=%v", len(files), large, err)
	}
	count, err := s.CommitFileCount(context.Background(), commit)
	if err != nil || count != LargeCommitFileLimit {
		t.Fatalf("count=%d err=%v", count, err)
	}
	counts, err := s.CommitFileStats(context.Background(), commit)
	if err != nil || len(counts) != LargeCommitFileLimit {
		t.Fatalf("a commit at the limit lost its line counts: %d err=%v", len(counts), err)
	}
	if files[0].LinesSkipped {
		t.Fatal("a commit at the limit has its lines marked as not counted")
	}
}

// A commit over the limit lists only its first paths and is never diffed: no
// line counts, from the file list, the per-file counts or the row totals.
func TestACommitOverTheLimitIsNeverDiffed(t *testing.T) {
	t.Parallel()
	s, commit := commitOfFiles(t, LargeCommitFileLimit+1)
	ctx := context.Background()
	count, err := s.CommitFileCount(ctx, commit)
	if err != nil || count != LargeCommitFileLimit+1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	files, large, err := s.CommitFilesCapped(ctx, commit)
	if err != nil || !large || len(files) != LargeCommitFileLimit {
		t.Fatalf("files=%d large=%v err=%v", len(files), large, err)
	}
	if files[0].LinesAdded != 0 || files[0].Status == "" || !files[0].LinesSkipped {
		t.Fatalf("a capped entry = %+v, want its lines marked as not counted", files[0])
	}
	// The ordinary readers share the cap.
	for name, read := range map[string]func() ([]CommitFile, error){
		"with stats":    func() ([]CommitFile, error) { return s.CommitFiles(ctx, commit) },
		"without stats": func() ([]CommitFile, error) { return s.CommitFilesWithoutStats(ctx, commit) },
	} {
		got, err := read()
		// The list is never cut off: every file is there, only its lines are not counted.
		if err != nil || len(got) != LargeCommitFileLimit+1 {
			t.Fatalf("%s: files=%d err=%v, want all %d", name, len(got), err, LargeCommitFileLimit+1)
		}
		if got[0].LinesAdded != 0 || !got[0].LinesSkipped || !got[len(got)-1].LinesSkipped {
			t.Fatalf("%s counted lines of a huge commit, or did not say so: %+v", name, got[0])
		}
	}
	counts, err := s.CommitFileStats(ctx, commit)
	if err != nil || len(counts) != 0 {
		t.Fatalf("the per-file counts of a huge commit = %d err=%v", len(counts), err)
	}
	rows, err := s.CommitLineStats(ctx, []Commit{commit})
	if err != nil || len(rows) != 1 || rows[0].LinesAdded != 0 || rows[0].LinesDeleted != 0 || rows[0].StatsPending || !rows[0].StatsSkipped {
		t.Fatalf("the row totals of a huge commit = %+v err=%v, want them marked as not counted", rows, err)
	}
}

func TestCappedNameStatusReleasesTheUncappedOutput(t *testing.T) {
	t.Parallel()
	output := "A\x00first.go\x00" + strings.Repeat("M\x00"+strings.Repeat("directory/", 1024)+"file.go\x00", 16)
	files, total := parseCommitNameStatus(output, 1)
	if total != 17 || len(files) != 1 || files[0].Path != "first.go" || files[0].Status != "A" {
		t.Fatalf("files=%+v total=%d", files, total)
	}
	requireDetachedGitString(t, files[0].Path, output)
	requireDetachedGitString(t, files[0].Status, output)
}

func TestLargeCommitKeysReleaseTheNameOnlyOutput(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("b", 40)
	output := "\x01" + hash + "\n" + strings.Repeat("file.go\x00", LargeCommitFileLimit+1)
	large := parseLargeCommits(output)
	if !large[hash] {
		t.Fatal("the large commit was not classified as large")
	}
	for hash := range large {
		requireDetachedGitString(t, hash, output)
	}
}

// A cancelled read of the count stops at once.
func TestCommitFileCountStopsWhenCancelled(t *testing.T) {
	t.Parallel()
	s, commit := commitOfFiles(t, 3)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.CommitFileCount(cancelled, commit); err == nil {
		t.Fatal("a cancelled count still ran")
	}
}

// Asked for, a commit of up to LoadAllCommitFilesLimit files is loaded whole with
// its lines counted; a bigger one is refused.
func TestLoadingAllTheFilesOfABigCommitCountsTheirLines(t *testing.T) {
	t.Parallel()
	s, commit := commitOfFiles(t, LargeCommitFileLimit+10)
	files, err := s.CommitFilesAll(context.Background(), commit)
	if err != nil || len(files) != LargeCommitFileLimit+10 {
		t.Fatalf("files=%d err=%v", len(files), err)
	}
	if files[0].LinesSkipped || files[0].LinesAdded != 2 {
		t.Fatalf("the lines were not counted: %+v", files[0])
	}
}

func TestLoadingAllTheFilesOfAHugeCommitIsRefused(t *testing.T) {
	t.Parallel()
	s, commit := commitOfFiles(t, LoadAllCommitFilesLimit+1)
	if _, err := s.CommitFilesAll(context.Background(), commit); err != ErrCommitTooLarge {
		t.Fatalf("err = %v, want ErrCommitTooLarge", err)
	}
	// Its list is still whole.
	files, err := s.CommitFilesWithoutStats(context.Background(), commit)
	if err != nil || len(files) != LoadAllCommitFilesLimit+1 {
		t.Fatalf("the list of a huge commit was cut: files=%d err=%v", len(files), err)
	}
}
