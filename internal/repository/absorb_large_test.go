package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Absorb on a large repository. LAZYGITGO_ABSORB_REPO names a throwaway clone:
// the test commits to it.
func TestAbsorbOnALargeRepository(t *testing.T) {
	dir := os.Getenv("LAZYGITGO_ABSORB_REPO")
	if dir == "" {
		t.Skip("set LAZYGITGO_ABSORB_REPO to a throwaway clone")
	}
	ctx := context.Background()
	git := func(args ...string) string { t.Helper(); return absorbRawGit(t, dir, "", args...) }
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("checkout", "-q", "-B", "absorb-test")
	start := strings.TrimSpace(git("rev-parse", "HEAD"))
	git("config", "branch.absorb-test.remote", ".")

	files := strings.Fields(git("ls-files", "block/*.c"))
	if len(files) < 40 {
		t.Fatalf("only %d files", len(files))
	}
	files = files[:40]
	insert := func(name string, at int, text string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		lines := strings.SplitAfter(readLines(t, path), "\n")
		lines = slices.Insert(lines, min(at, len(lines)-1), text+"\n")
		if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for c := range 20 {
		for _, name := range []string{files[c*2], files[c*2+1]} {
			insert(name, 20, "/* written by a commit */")
		}
		git("commit", "-q", "-am", "test commit "+files[c*2])
	}
	// One fix beside each commit's line, and one far from any.
	for _, name := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		text := strings.Replace(readLines(t, path), "/* written by a commit */", "/* fixed later */", 1)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		insert(name, 1000000, "/* at the end */")
	}
	git("add", "-u")
	tree, head := git("write-tree"), git("rev-parse", "HEAD")

	session := absorbSession(t, dir)
	began := time.Now()
	plan, err := session.(AbsorbSession).PlanAbsorb(ctx, true)
	planned := time.Since(began)
	if err != nil {
		t.Fatal(err)
	}
	var targets []int
	taken := 0
	for _, hunk := range plan.Hunks {
		targets = append(targets, hunk.Target)
		if hunk.Target >= 0 {
			taken++
		}
	}
	began = time.Now()
	if err := session.(AbsorbSession).Absorb(ctx, plan, targets); err != nil {
		t.Fatal(err)
	}
	rewritten := time.Since(began)
	t.Logf("%d hunks, %d absorbed, %d commits offered: plan %v, absorb %v", len(targets), taken, len(plan.Commits), planned, rewritten)
	if len(targets) != 80 || taken != 40 {
		t.Errorf("want 40 of 80 hunks absorbed")
	}
	if git("write-tree") != tree {
		t.Error("the index changed")
	}
	if got := git("diff", "--cached", "--numstat"); strings.Count(got, "1\t0\t") != 40 {
		t.Errorf("left staged:\n%s", got)
	}
	if got := strings.TrimSpace(git("rev-list", "--count", start+"..HEAD")); got != "20" {
		t.Errorf("%s commits", got)
	}
	if err := session.(HistorySession).Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if git("rev-parse", "HEAD") != head || git("write-tree") != tree {
		t.Error("undo did not give everything back")
	}
}
