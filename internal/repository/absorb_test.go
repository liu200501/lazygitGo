package repository

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func absorbSession(t *testing.T, dir string) Session {
	t.Helper()
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// Each staged hunk goes into the commit that wrote its lines; a change no
// commit touched stays staged, and Undo gives everything back.
func TestAbsorbPutsHunksIntoTheirCommits(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	git("checkout", "-b", "work")
	write("f.txt", numberedLines("3", "three")...)
	git("commit", "-am", "change three", "--date=2030-01-01T00:00:00Z")
	write("f.txt", numberedLines("3", "three", "10", "ten")...)
	git("commit", "-am", "change ten", "-m", "with a body")
	write("g.txt", "one", "two")
	git("add", ".")
	git("commit", "-m", "add g")

	// An edit of each commit's lines, one far from all of them, and a new file.
	final := slices.Insert(numberedLines("3", "THREE", "10", "TEN", "17", "seventeen"), 0, "new first line")
	write("f.txt", final...)
	write("g.txt", "one", "TWO")
	write("h.txt", "new")
	git("add", ".")
	writeFile(t, filepath.Join(dir, "g.txt"), "one\nTWO\nnot staged\n")

	session := absorbSession(t, dir)
	plan, err := session.(AbsorbSession).PlanAbsorb(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	var into []string
	var targets []int
	for _, hunk := range plan.Hunks {
		name := "-"
		if hunk.Target >= 0 {
			name = plan.Commits[hunk.Target].Subject
		}
		into = append(into, hunk.Path+" "+name)
		targets = append(targets, hunk.Target)
	}
	// Line 17 and the new first line were written by the start commit.
	want := []string{"f.txt start", "f.txt change three", "f.txt change ten", "f.txt start", "g.txt add g"}
	if !slices.Equal(into, want) || !slices.Equal(plan.Skipped, []string{"h.txt"}) {
		t.Fatalf("plan: %q, skipped %q", into, plan.Skipped)
	}
	// Leave the first line staged.
	targets[0] = -1
	before := gitOutput(t, dir, "rev-parse", "HEAD")
	author := gitOutput(t, dir, "log", "--format=%an %ae %ad %B", "-3")
	if err := session.(AbsorbSession).Absorb(ctx, plan, targets); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "log", "--format=%an %ae %ad %B", "-3"); got != author {
		t.Errorf("authors or messages changed:\n%s\n%s", got, author)
	}
	show := func(rev string) string { return gitOutput(t, dir, "show", rev) }
	lines := func(values []string) string { return strings.TrimSpace(strings.Join(values, "\n")) }
	for rev, want := range map[string][]string{
		"HEAD~3:f.txt": numberedLines("17", "seventeen"),
		"HEAD~2:f.txt": numberedLines("3", "THREE", "17", "seventeen"),
		"HEAD~1:f.txt": numberedLines("3", "THREE", "10", "TEN", "17", "seventeen"),
		"HEAD:g.txt":   {"one", "TWO"},
	} {
		if got := strings.TrimSpace(show(rev)); got != lines(want) {
			t.Errorf("%s = %q", rev, got)
		}
	}
	if got := gitOutput(t, dir, "diff", "--cached", "--stat"); !strings.Contains(got, "2 files changed, 2 insertions") {
		t.Errorf("left staged: %s", got)
	}
	if got := gitOutput(t, dir, "diff"); !strings.Contains(got, "+not staged") {
		t.Errorf("the unstaged change: %s", got)
	}

	if err := session.(HistorySession).Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != before {
		t.Errorf("undo left HEAD at %s, not %s", got, before)
	}
	if got := gitOutput(t, dir, "diff", "--cached", "--stat"); !strings.Contains(got, "3 files changed") {
		t.Errorf("after undo, staged: %s", got)
	}
}

// A preview made before something moved is refused, and a hunk cannot be put
// into a commit older than the one that wrote its lines.
func TestAbsorbRefusesAStalePreviewAndAnOlderTarget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	write("f.txt", numberedLines("3", "three")...)
	git("commit", "-am", "change three")
	write("f.txt", numberedLines("3", "THREE")...)
	git("add", ".")
	session := absorbSession(t, dir).(AbsorbSession)
	plan, err := session.PlanAbsorb(ctx, false)
	if err != nil || len(plan.Hunks) != 1 || plan.Hunks[0].Target != 0 {
		t.Fatalf("plan: %+v, %v", plan.Hunks, err)
	}
	if err := session.Absorb(ctx, plan, []int{1}); err == nil {
		t.Error("an older target was accepted")
	}
	write("f.txt", numberedLines("3", "other")...)
	git("add", ".")
	if err := session.Absorb(ctx, plan, []int{0}); err == nil {
		t.Error("a stale preview was accepted")
	}
}
