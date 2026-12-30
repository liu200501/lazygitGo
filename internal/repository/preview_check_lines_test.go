package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPreviewMerge(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := mergeMethodFixture(t)

	preview, err := session.PreviewMerge(ctx, "topic")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Incoming != 1 || !preview.FastForward || len(preview.Conflicts) != 0 {
		t.Fatalf("an ahead branch previewed as %+v", preview)
	}

	commitFileForTest(t, dir, "topic.txt", "main's own\n", "conflicting work")
	before := gitOutput(t, dir, "status", "--porcelain")
	preview, err = session.PreviewMerge(ctx, "topic")
	if err != nil {
		t.Fatal(err)
	}
	if preview.FastForward || !slices.Equal(preview.Conflicts, []string{"topic.txt"}) {
		t.Fatalf("a conflicting branch previewed as %+v", preview)
	}
	if after := gitOutput(t, dir, "status", "--porcelain"); after != before {
		t.Fatalf("the preview changed the working tree: %q", after)
	}

	preview, err = session.PreviewMerge(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Incoming != 0 {
		t.Fatalf("a merged branch previewed as %+v", preview)
	}
}

func TestStagedRisks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := mergeMethodFixture(t)
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "--", name)
	}

	write("plain.go", "package main\n// password = hunter2\n")
	write(".env.example", "TOKEN=\n")
	risks, err := session.StagedRisks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(risks) != 0 {
		t.Fatalf("ordinary files were reported: %+v", risks)
	}

	// Built from pieces so this source file holds nothing that looks real.
	token := "ghp_" + strings.Repeat("a", 36)
	write("my config.txt", "one\n++ two\ntoken: "+token+"\n")
	write(".env", "A=1\n")
	write("big.bin", strings.Repeat("\x00", commitRiskLargeBytes))
	risks, err = session.StagedRisks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []CommitRisk{
		{Kind: RiskSecretFile, Path: ".env"},
		{Kind: RiskLargeFile, Path: "big.bin", Bytes: commitRiskLargeBytes},
		{Kind: RiskSecretContent, Path: "my config.txt", Line: 3, What: "GitHub token"},
	}
	if !slices.Equal(risks, want) {
		t.Fatalf("risks = %+v, want %+v", risks, want)
	}
}

func TestLineHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := mergeMethodFixture(t)
	commitFileForTest(t, dir, "code.txt", "one\ntwo\nthree\n", "write code")
	commitFileForTest(t, dir, "code.txt", "one\nTWO\nthree\n", "shout two")
	commitFileForTest(t, dir, "code.txt", "one\nTWO\nthree\nfour\n", "add four")

	subjects := func(first, last int) []string {
		t.Helper()
		changes, err := session.LineHistory(ctx, "code.txt", first, last, nil)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, change := range changes {
			if !strings.Contains(change.Patch, "@@") || change.Commit.Hash == "" {
				t.Fatalf("a change without its patch or commit: %+v", change)
			}
			found = append(found, change.Commit.Subject)
		}
		return found
	}
	if got, want := subjects(2, 2), []string{"shout two", "write code"}; !slices.Equal(got, want) {
		t.Fatalf("line 2 = %q, want %q", got, want)
	}

	// Two uncommitted lines above move line 2 of HEAD to line 4.
	if err := os.WriteFile(filepath.Join(dir, "code.txt"), []byte("new\nnew\none\nTWO\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := subjects(4, 4), []string{"shout two", "write code"}; !slices.Equal(got, want) {
		t.Fatalf("moved line = %q, want %q", got, want)
	}
	if _, err := session.LineHistory(ctx, "code.txt", 1, 2, nil); !errors.Is(err, ErrLinesNotCommitted) {
		t.Fatalf("uncommitted lines gave %v", err)
	}
}

func TestCommittedLines(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, diff        string
		first, last       int
		wantFrom, wantTo  int
		wantCommittedSome bool
	}{
		{"unchanged file", "", 3, 5, 3, 5, true},
		{"after an addition", "@@ -0,0 +1,2 @@", 5, 5, 3, 3, true},
		{"after a deletion", "@@ -2,3 +1,0 @@", 2, 2, 5, 5, true},
		{"before a change", "@@ -8 +8 @@", 2, 3, 2, 3, true},
		{"changed line", "@@ -4,2 +4 @@", 4, 4, 4, 5, true},
		{"only added lines", "@@ -3,0 +4,2 @@", 4, 5, 4, 3, false},
		{"added and old lines", "@@ -3,0 +4,2 @@", 3, 5, 3, 3, true},
	} {
		from, to, ok := committedLines(test.diff, test.first, test.last)
		if ok != test.wantCommittedSome || ok && (from != test.wantFrom || to != test.wantTo) {
			t.Errorf("%s: got %d-%d %v, want %d-%d %v", test.name, from, to, ok, test.wantFrom, test.wantTo, test.wantCommittedSome)
		}
	}
}

// A commit is published only once the next has started: until then its patch
// may still be arriving.
func TestLineHistoryStreamPublishesWholeCommits(t *testing.T) {
	t.Parallel()
	record := func(subject, patch string) string {
		return "\x01\x01h\x02h\x02a\x02e\x021\x02" + subject + "\x02body\n\x02\n" + patch
	}
	var published [][]LineChange
	stream := &lineHistoryStream{publish: func(changes []LineChange) { published = append(published, changes) }}
	stream.Write([]byte(record("newest", "@@ -1 +1 @@\n+a")))
	if len(published) != 0 {
		t.Fatalf("published a commit still arriving: %+v", published)
	}
	stream.Write([]byte("\n" + record("older", "@@ -1 +1")))
	if len(published) != 1 || len(published[0]) != 1 || published[0][0].Commit.Subject != "newest" || published[0][0].Patch != "@@ -1 +1 @@\n+a" {
		t.Fatalf("published %+v", published)
	}
}

// A merge into a branch that is not checked out is foretold as one into HEAD is.
func TestPreviewMergeInto(t *testing.T) {
	t.Parallel()
	dir, repo := recoveryRepository(t)
	session := repo.(MergePreviewIntoSession)
	ctx := context.Background()
	for _, name := range []string{"one", "two", "clash"} {
		runGit(t, dir, "checkout", "-b", name, "main")
		file := name + ".txt"
		if name == "clash" {
			file = "one.txt"
		}
		writeHistoryCommit(t, dir, file, name+"\n", "add "+name)
	}
	runGit(t, dir, "checkout", "main")
	preview, err := session.PreviewMergeInto(ctx, "one", "two")
	if err != nil || preview.Incoming != 1 || preview.FastForward || len(preview.Conflicts)+len(preview.LocalChanges)+len(preview.Untracked) != 0 {
		t.Fatalf("two into one: %+v, %v", preview, err)
	}
	preview, err = session.PreviewMergeInto(ctx, "one", "clash")
	if err != nil || len(preview.Conflicts) != 1 {
		t.Fatalf("clash into one: %+v, %v", preview, err)
	}
	// Merged into one, two.txt is written, so an untracked one is in the way.
	if err := os.WriteFile(filepath.Join(dir, "two.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, err = session.PreviewMergeInto(ctx, "one", "two")
	if err != nil || len(preview.Untracked) != 1 {
		t.Fatalf("over an untracked file: %+v, %v", preview, err)
	}
}
