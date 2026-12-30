package repository

import (
	"context"
	"strings"
	"testing"
)

// The commits of a rewritten branch are paired with their old versions.
func TestRangeDiffPairsRewrittenCommits(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	write("a.txt", "a")
	git("add", ".")
	git("commit", "-m", "kept")
	write("b.txt", "one", "two", "three", "four", "five", "six")
	git("add", ".")
	git("commit", "-m", "edited")
	write("c.txt", "only on the old version", "and nothing like the new one", "at all")
	git("add", ".")
	git("commit", "-m", "dropped")
	old := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	git("reset", "--hard", "HEAD~2")
	write("b.txt", "one", "two", "three", "FOUR", "five", "six")
	git("add", ".")
	git("commit", "-m", "edited")
	write("d.txt", "something else entirely", "with other words in it", "x", "y", "z")
	git("add", ".")
	git("commit", "-m", "added")
	tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	pairs, err := absorbSession(t, dir).(RangeDiffSession).RangeDiff(ctx, old, tip)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RangeDiffKind{}
	for _, pair := range pairs {
		got[pair.Subject] = pair.Kind
		if pair.Kind == RangeDiffChanged && pair.Patch == "" {
			t.Errorf("%s has no patch", pair.Subject)
		}
	}
	want := map[string]RangeDiffKind{"edited": RangeDiffChanged, "dropped": RangeDiffDropped, "added": RangeDiffAdded}
	for subject, kind := range want {
		if got[subject] != kind {
			t.Errorf("%s: %q, want %q in %+v", subject, got[subject], kind, pairs)
		}
	}
	if len(pairs) != len(want) {
		t.Errorf("pairs: %+v", pairs)
	}
}
