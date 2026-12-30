package repository

import (
	"context"
	"strings"
	"testing"
	"time"
)

func datesOf(t *testing.T, dir, rev string) (author, committer time.Time) {
	t.Helper()
	fields := strings.Fields(gitOutput(t, dir, "log", "-1", "--format=%aI %cI", rev))
	var err error
	if author, err = time.Parse(time.RFC3339, fields[0]); err != nil {
		t.Fatal(err)
	}
	if committer, err = time.Parse(time.RFC3339, fields[1]); err != nil {
		t.Fatal(err)
	}
	return author, committer
}

func TestSetCommitDatesShiftsAnOlderCommitAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "middle")
	writeHistoryCommit(t, dir, "three.txt", "three\n", "tip")
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	middle := snapshot.Commits[1]
	authorBefore, committerBefore := datesOf(t, dir, middle.Hash)
	tipAuthor, _ := datesOf(t, dir, "HEAD")

	change := CommitDateChange{Mode: DatesShift, Fields: DatesBoth, Shift: 36 * time.Hour}
	preview, err := session.PreviewCommitDates(context.Background(), []Commit{middle}, change)
	if err != nil {
		t.Fatal(err)
	}
	if head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); head != snapshot.Commits[0].Hash {
		t.Fatal("the preview changed the repository")
	}
	if preview.Rewritten != 2 || len(preview.Lines) != 1 || !preview.Lines[0].Changed() {
		t.Fatalf("preview = %+v", preview)
	}
	if err := session.SetCommitDates(context.Background(), []Commit{middle}, change); err != nil {
		t.Fatal(err)
	}
	after, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	authorAfter, committerAfter := datesOf(t, dir, after.Commits[1].Hash)
	if got := authorAfter.Sub(authorBefore); got != 36*time.Hour {
		t.Fatalf("author date moved by %v", got)
	}
	if got := committerAfter.Sub(committerBefore); got != 36*time.Hour {
		t.Fatalf("committer date moved by %v", got)
	}
	if got, _ := datesOf(t, dir, "HEAD"); !got.Equal(tipAuthor) {
		t.Fatalf("the commit above lost its author date: %v, want %v", got, tipAuthor)
	}
	if got := gitOutput(t, dir, "show", "HEAD:two.txt"); got != "two\n" {
		t.Fatalf("files changed: %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "log", "--format=%s")); got != "tip\nmiddle\ninitial" {
		t.Fatalf("history = %q", got)
	}
}

func TestSetCommitDatesAuthorOnlyKeepsTheCommitterDate(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "tip")
	snapshot, _ := session.Snapshot(context.Background())
	_, committerBefore := datesOf(t, dir, "HEAD")
	at := time.Date(2021, 3, 4, 5, 6, 7, 0, time.FixedZone("", 8*3600))
	if err := session.SetCommitDates(context.Background(), snapshot.Commits[:1], CommitDateChange{Mode: DatesSet, Fields: DatesAuthor, At: at}); err != nil {
		t.Fatal(err)
	}
	author, committer := datesOf(t, dir, "HEAD")
	if !author.Equal(at) || author.Format(time.RFC3339) != at.Format(time.RFC3339) {
		t.Fatalf("author date = %v, want %v", author, at)
	}
	if !committer.Equal(committerBefore) {
		t.Fatalf("committer date = %v, want %v", committer, committerBefore)
	}
}

func TestSetCommitDatesSpreadsARunOldestFirst(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "middle")
	writeHistoryCommit(t, dir, "three.txt", "three\n", "tip")
	snapshot, _ := session.Snapshot(context.Background())
	at := time.Date(2022, 1, 10, 9, 0, 0, 0, time.UTC)
	change := CommitDateChange{Mode: DatesSpread, Fields: DatesBoth, At: at, Step: 2 * time.Hour}
	if err := session.SetCommitDates(context.Background(), snapshot.Commits[:3], change); err != nil {
		t.Fatal(err)
	}
	for i, rev := range []string{"HEAD~2", "HEAD~1", "HEAD"} {
		author, committer := datesOf(t, dir, rev)
		want := at.Add(time.Duration(i) * 2 * time.Hour)
		if !author.Equal(want) || !committer.Equal(want) {
			t.Fatalf("%s dates = %v / %v, want %v", rev, author, committer, want)
		}
	}
}

func TestSetCommitDatesRefusesWhatWouldGoWrong(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "middle")
	writeHistoryCommit(t, dir, "three.txt", "three\n", "tip")
	snapshot, _ := session.Snapshot(context.Background())
	ctx := context.Background()
	cases := map[string]struct {
		commits []Commit
		change  CommitDateChange
	}{
		"nothing selected": {nil, CommitDateChange{Mode: DatesShift, Fields: DatesBoth, Shift: time.Hour}},
		"zero shift":       {snapshot.Commits[:1], CommitDateChange{Mode: DatesShift, Fields: DatesBoth}},
		"no fields":        {snapshot.Commits[:1], CommitDateChange{Mode: DatesShift, Shift: time.Hour}},
		"no mode":          {snapshot.Commits[:1], CommitDateChange{Fields: DatesBoth, Shift: time.Hour}},
		"before 1970":      {snapshot.Commits[:1], CommitDateChange{Mode: DatesSet, Fields: DatesBoth, At: time.Date(1969, 1, 1, 0, 0, 0, 0, time.UTC)}},
		"after 2099":       {snapshot.Commits[:1], CommitDateChange{Mode: DatesSet, Fields: DatesBoth, At: time.Date(2100, 6, 1, 0, 0, 0, 0, time.UTC)}},
		"a gap":            {[]Commit{snapshot.Commits[0], snapshot.Commits[2]}, CommitDateChange{Mode: DatesShift, Fields: DatesBoth, Shift: time.Hour}},
		"negative step":    {snapshot.Commits[:2], CommitDateChange{Mode: DatesSpread, Fields: DatesBoth, At: time.Now(), Step: -time.Hour}},
	}
	for name, tc := range cases {
		if err := session.SetCommitDates(ctx, tc.commits, tc.change); err == nil {
			t.Errorf("%s: SetCommitDates succeeded", name)
		}
	}
	if head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); head != snapshot.Commits[0].Hash {
		t.Fatal("a refused change rewrote the history")
	}
	// A change that leaves every date as it is has nothing to do.
	author, _ := datesOf(t, dir, "HEAD")
	same := CommitDateChange{Mode: DatesSet, Fields: DatesAuthor, At: author}
	if err := session.SetCommitDates(ctx, snapshot.Commits[:1], same); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("same date: %v", err)
	}
}

func TestPreviewCommitDatesWarnsAboutWhatItDisturbs(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare", "--initial-branch=main")
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "middle")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "push", "-u", "origin", "main")
	runGit(t, dir, "tag", "v1", "HEAD")
	runGit(t, dir, "branch", "keep", "HEAD")
	writeHistoryCommit(t, dir, "three.txt", "three\n", "tip")
	snapshot, _ := session.Snapshot(context.Background())
	middle := snapshot.Commits[1]

	// Moving the middle commit far into the past puts it before its parent.
	preview, err := session.PreviewCommitDates(context.Background(), []Commit{middle},
		CommitDateChange{Mode: DatesShift, Fields: DatesBoth, Shift: -100 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.RemoteBranches) != 1 || preview.RemoteBranches[0] != "origin/main" {
		t.Errorf("remote branches = %v", preview.RemoteBranches)
	}
	if len(preview.OtherBranches) != 1 || preview.OtherBranches[0] != "keep" {
		t.Errorf("other branches = %v", preview.OtherBranches)
	}
	if preview.Tags != 1 {
		t.Errorf("tags = %d", preview.Tags)
	}
	if !preview.OutOfOrder {
		t.Error("a commit dated before its parent was not reported")
	}
	if preview.Rewritten != 2 {
		t.Errorf("rewritten = %d", preview.Rewritten)
	}

	future, err := session.PreviewCommitDates(context.Background(), []Commit{snapshot.Commits[0]},
		CommitDateChange{Mode: DatesShift, Fields: DatesBoth, Shift: 24 * 365 * 5 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if !future.InFuture {
		t.Error("a date in the future was not reported")
	}
}
