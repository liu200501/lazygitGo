package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func useFastReads(t *testing.T) {
	t.Helper()
	SetFastReads(true)
	t.Cleanup(func() { SetFastReads(false) })
}

func fastReadsRepository(t *testing.T) (string, *gitSession) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "user.name", "t")
	runGit(t, dir, "config", "user.email", "t@example.com")
	runGit(t, dir, "config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "first")
	opened, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, opened.(*gitSession)
}

// The first quiet refresh takes the lists that opening read, unless something
// changed since opening began to read them. Without the choice it reads anew.
func TestFastReadsKeepTheOpeningLists(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		name          string
		fast          bool
		before, after bool
	}{{name: "off"}, {name: "unchanged", fast: true}, {name: "before the lists", fast: true, before: true}, {name: "after the lists", fast: true, after: true}} {
		t.Run(test.name, func(t *testing.T) {
			if test.fast {
				useFastReads(t)
			}
			dir, session := fastReadsRepository(t)
			session.PrefetchCommits(ctx)
			<-session.prefetched.Load().done
			core, err := session.OpeningSnapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if test.before {
				runGit(t, dir, "commit", "-q", "--allow-empty", "-m", "second")
			}
			var mu sync.Mutex
			var parts []SnapshotPart
			details, err := session.DetailsByPart(ctx, core, func([]Commit) {}, func(part SnapshotPart, read Snapshot) {
				mu.Lock()
				defer mu.Unlock()
				parts = append(parts, part)
				if part == PartBranches && (len(read.Branches) != 1 || len(read.Worktrees) != 1) {
					t.Errorf("the branches page has %d branches and %d worktrees", len(read.Branches), len(read.Worktrees))
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(parts)
			if want := []SnapshotPart{PartBranches, PartStashes, PartTags, PartWorktrees, PartSubmodules, PartReflog, PartJournal}; !slices.Equal(parts, want) {
				t.Fatalf("handed over %v, want each of %v once", parts, want)
			}
			if test.after {
				runGit(t, dir, "commit", "-q", "--allow-empty", "-m", "second")
			}
			quiet, err := session.SnapshotQuiet(ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if test.before || test.after {
				want = 2
			}
			if len(quiet.Commits) != want || len(quiet.Branches) != 1 {
				t.Fatalf("%d commits and %d branches after the refresh", len(quiet.Commits), len(quiet.Branches))
			}
			if reused := &quiet.Commits[0] == &details.Commits[0]; reused != (test.name == "unchanged") {
				t.Fatalf("the lists were reused: %t", reused)
			}
		})
	}
}

// Whatever Git's own answers would tell apart, its files tell apart too.
func TestFastReadsSeeEveryChange(t *testing.T) {
	dir, session := fastReadsRepository(t)
	linked := filepath.Join(t.TempDir(), "linked")
	stash := func(content string) func() {
		return func() {
			if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			runGit(t, dir, "stash", "push", "-q", "-m", "kept")
		}
	}
	fingerprint := func() string {
		t.Helper()
		read, err := session.detailsFiles()
		if err != nil {
			t.Fatal(err)
		}
		return session.detailsDigest(read)
	}
	last := fingerprint()
	for _, step := range []struct {
		name   string
		change func()
	}{
		{"a branch", func() { runGit(t, dir, "branch", "side") }},
		{"another branch at the same commit", func() { runGit(t, dir, "switch", "-q", "side") }},
		{"a detached head", func() { runGit(t, dir, "checkout", "-q", "--detach") }},
		{"a commit", func() { runGit(t, dir, "commit", "-q", "--allow-empty", "-m", "second") }},
		{"a tag", func() { runGit(t, dir, "tag", "v1") }},
		{"packed refs", func() { runGit(t, dir, "pack-refs", "--all") }},
		{"a packed branch gone", func() { runGit(t, dir, "branch", "-q", "-D", "side") }},
		{"a remote", func() { runGit(t, dir, "remote", "add", "origin", "https://example.com/x.git") }},
		{"an upstream", func() {
			runGit(t, dir, "config", "branch.main.remote", "origin")
			runGit(t, dir, "config", "branch.main.merge", "refs/heads/main")
		}},
		{"a stash", stash("two\n")},
		{"a second stash", stash("three\n")},
		{"a dropped stash", func() { runGit(t, dir, "stash", "drop", "-q", "stash@{1}") }},
		{"a worktree", func() { runGit(t, dir, "worktree", "add", "-q", "-b", "other", linked) }},
		{"a commit in the worktree", func() { runGit(t, linked, "commit", "-q", "--allow-empty", "-m", "there") }},
		{"a detached worktree", func() { runGit(t, linked, "checkout", "-q", "--detach") }},
		{"a locked worktree", func() { runGit(t, dir, "worktree", "lock", linked) }},
		{"an unlocked worktree", func() { runGit(t, dir, "worktree", "unlock", linked) }},
		{"a worktree without its folder", func() {
			if err := os.RemoveAll(linked); err != nil {
				t.Fatal(err)
			}
		}},
		{"a bisect", func() { runGit(t, dir, "bisect", "start", "-q") }},
	} {
		if again := fingerprint(); again != last {
			t.Fatalf("before %s: it changed by itself", step.name)
		}
		step.change()
		now := fingerprint()
		if now == last {
			t.Errorf("%s was missed", step.name)
		}
		last = now
	}
}

// The settings read ahead are Git's, and serve one question each.
func TestSettingsReadAhead(t *testing.T) {
	dir, _ := fastReadsRepository(t)
	ask := func(c *configAhead, key string) string {
		cmd := exec.Command("git", "config", "--get", "--null", key)
		cmd.Dir = dir
		value, _ := c.run(cmd)
		return value
	}
	runGit(t, dir, "config", "status.showUntrackedFiles", "no")
	runGit(t, dir, "config", "--add", "status.showUntrackedFiles", "normal")
	var c configAhead
	c.read(dir)
	runGit(t, dir, "config", "--replace-all", "status.showUntrackedFiles", "all")
	for _, want := range []string{"normal", "all"} {
		if got := ask(&c, "status.showUntrackedFiles"); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if _, set, known := c.take("core.commentChar"); set || !known {
		t.Fatal("a setting without a value was not known to have none")
	}
	if got := ask(&c, "user.name"); got != "t" {
		t.Fatalf("another setting is %q", got)
	}
}
