package repository

import (
	"context"
	"strings"
	"testing"
)

func TestBranchSquashMerged(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	branch := func(name string, files ...string) {
		t.Helper()
		runGit(t, dir, "checkout", "-b", name, "main")
		for _, file := range files {
			writeHistoryCommit(t, dir, file, file+" of "+name+"\n", "add "+file)
		}
		runGit(t, dir, "checkout", "main")
	}
	branch("squashed", "one.txt", "two.txt")
	branch("overwritten", "three.txt", "four.txt")
	branch("open", "five.txt")
	branch("partly", "six.txt", "seven.txt")
	branch("merged", "eight.txt")
	branch("nothing")
	runGit(t, dir, "checkout", "-b", "reverted", "main")
	writeHistoryCommit(t, dir, "nine.txt", "nine\n", "add nine")
	runGit(t, dir, "revert", "--no-edit", "HEAD")
	runGit(t, dir, "checkout", "main")

	for _, name := range []string{"squashed", "overwritten"} {
		runGit(t, dir, "merge", "--squash", name)
		runGit(t, dir, "commit", "-m", "squash "+name)
	}
	runGit(t, dir, "merge", "--no-ff", "--no-edit", "merged")
	runGit(t, dir, "cherry-pick", "partly~1")
	// The lines of one are changed again after its merge.
	writeHistoryCommit(t, dir, "three.txt", "changed since\n", "change three")

	before := gitOutput(t, dir, "for-each-ref")
	for name, want := range map[string]bool{"squashed": true, "overwritten": true, "open": false, "partly": false,
		"merged": false, "nothing": false, "reverted": false, "main": false} {
		base, merged, err := session.(SquashMergedSession).BranchSquashMerged(ctx, "", name)
		if err != nil || base != "main" || merged != want {
			t.Errorf("%s: base %q, merged %v, %v; want %v", name, base, merged, err, want)
		}
	}
	// New work on a squash-merged branch is not in main.
	runGit(t, dir, "checkout", "squashed")
	writeHistoryCommit(t, dir, "ten.txt", "ten\n", "more work")
	runGit(t, dir, "checkout", "main")
	if _, merged, err := session.(SquashMergedSession).BranchSquashMerged(ctx, "main", "squashed"); err != nil || merged {
		t.Errorf("a branch with new work: merged %v, %v", merged, err)
	}
	runGit(t, dir, "branch", "-f", "squashed", "squashed~1")
	if after := gitOutput(t, dir, "for-each-ref"); after != before {
		t.Errorf("the check changed refs:\n%s\n%s", before, after)
	}
	if status := strings.TrimSpace(gitOutput(t, dir, "status", "--porcelain")); status != "" {
		t.Errorf("the check left changes: %s", status)
	}
}
