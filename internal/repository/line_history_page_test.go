package repository

import (
	"context"
	"fmt"
	"testing"
)

// A line history longer than one read goes on from where the last one ended.
func TestLineHistoryReadsPastTheFirstPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := mergeMethodFixture(t)
	total := LineHistoryLimit + 5
	for i := 0; i < total; i++ {
		commitFileForTest(t, dir, "a.txt", fmt.Sprintf("line %d\n", i), fmt.Sprintf("change %d", i))
	}
	first, err := session.LineHistoryFrom(ctx, "a.txt", 1, 1, "", 0, true, nil)
	if err != nil || len(first) != LineHistoryLimit {
		t.Fatalf("first page: %d, %v", len(first), err)
	}
	rest, err := session.LineHistoryFrom(ctx, "a.txt", 1, 1, "", len(first), true, nil)
	if err != nil || len(rest) != 5 {
		t.Fatalf("second page: %d, %v", len(rest), err)
	}
	if rest[0].Commit.Subject != "change 4" {
		t.Fatalf("the second page does not follow the first: %q", rest[0].Commit.Subject)
	}
}

// Another branch's history of the lines is whole by default, and only what it
// did after it split from HEAD when asked.
func TestLineHistoryOfAnotherBranchIsWholeOrSinceTheSplit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := mergeMethodFixture(t)
	commitFileForTest(t, dir, "code.txt", "one\ntwo\n", "before the split")
	runGit(t, dir, "checkout", "-b", "feature")
	commitFileForTest(t, dir, "code.txt", "one\nTWO\n", "feature change")
	runGit(t, dir, "checkout", "main")
	commitFileForTest(t, dir, "other.txt", "x\n", "main moves on")

	whole, err := session.LineHistoryFrom(ctx, "code.txt", 2, 2, "feature", 0, false, nil)
	if err != nil || len(whole) != 2 || whole[0].Commit.Subject != "feature change" || whole[1].Commit.Subject != "before the split" {
		t.Fatalf("the whole history: %d, %v", len(whole), err)
	}
	since, err := session.LineHistoryFrom(ctx, "code.txt", 2, 2, "feature", 0, true, nil)
	if err != nil || len(since) != 1 || since[0].Commit.Subject != "feature change" {
		t.Fatalf("since the split: %d, %v", len(since), err)
	}
}
