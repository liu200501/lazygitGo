package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func commitsNamed(t *testing.T, s *gitSession, subjects ...string) []Commit {
	t.Helper()
	snap, err := s.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []Commit
	for _, subject := range subjects {
		found := false
		for _, commit := range snap.Commits {
			if commit.Subject == subject {
				out, found = append(out, commit), true
			}
		}
		if !found {
			t.Fatalf("no commit %q", subject)
		}
	}
	return out
}

func TestCherryPickWithOptions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, opened := newHistoryEditingSession(t)
	s := opened.(*gitSession)
	writeHistoryCommit(t, dir, "base", "base", "base")
	base := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	writeHistoryCommit(t, dir, "one", "one", "one")
	writeHistoryCommit(t, dir, "two", "two", "two")
	picked := commitsNamed(t, s, "two", "one")
	runGit(t, dir, "checkout", "-q", "-b", "other", base)

	if err := s.CherryPickWith(ctx, picked, PickOptions{NoCommit: true, RecordOrigin: true}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(gitOutput(t, dir, "diff", "--cached", "--name-only")); strings.Join(got, " ") != "one two" {
		t.Fatalf("staged %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != base {
		t.Fatal("HEAD moved without a commit")
	}
	runGit(t, dir, "reset", "-q", "--hard")

	if err := s.CherryPickWith(ctx, picked, PickOptions{RecordOrigin: true}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(gitOutput(t, dir, "log", "--format=%s")), " "); got != "two one base" {
		t.Fatalf("history %q", got)
	}
	if body := gitOutput(t, dir, "log", "-1", "--format=%B"); !strings.Contains(body, "cherry picked from commit "+picked[0].Hash) {
		t.Fatalf("message %q", body)
	}
}

func TestRevertWithOptions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, opened := newHistoryEditingSession(t)
	s := opened.(*gitSession)
	writeHistoryCommit(t, dir, "base", "base", "base")
	runGit(t, dir, "checkout", "-q", "-b", "side")
	writeHistoryCommit(t, dir, "side", "side", "side")
	runGit(t, dir, "checkout", "-q", "main")
	writeHistoryCommit(t, dir, "mine", "mine", "mine")
	runGit(t, dir, "merge", "-q", "--no-ff", "-m", "merged", "side")
	merge := commitsNamed(t, s, "merged")
	exists := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }

	if err := s.RevertWith(ctx, merge, PickOptions{Mainline: 3}); err == nil {
		t.Fatal("a parent that is not there was accepted")
	}
	// Against the second parent, what the first brought in is undone.
	if err := s.RevertWith(ctx, merge, PickOptions{Mainline: 2}); err != nil {
		t.Fatal(err)
	}
	if exists("mine") || !exists("side") {
		t.Fatal("the wrong side was reverted")
	}
	runGit(t, dir, "reset", "-q", "--hard", "HEAD~1")

	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := s.RevertWith(ctx, merge, PickOptions{NoCommit: true}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != head || exists("side") {
		t.Fatal("the revert was committed or did nothing")
	}
	// Nothing is left in progress to hold the commit back.
	if err := s.Commit(ctx, "Take it back", "", false); err != nil {
		t.Fatal(err)
	}
	if snap, err := s.Snapshot(ctx); err != nil || snap.Operation != "" {
		t.Fatalf("operation %q, error %v", snap.Operation, err)
	}
}

func TestPushUpToLeavesLaterCommitsLocal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, _, remote, git, write := pushFixture(t)
	commit := func(name string) string {
		write(name, name)
		git("add", "-A")
		git("commit", "-qm", name)
		return git("rev-parse", "HEAD")
	}
	commit("one")
	two := commit("two")
	commit("three")

	push, err := s.PreviewPushUpTo(ctx, two)
	if err != nil {
		t.Fatal(err)
	}
	if push.Total != 2 || push.Kept != 1 || len(push.Subjects) != 2 || push.Remote != "origin" || push.Target != "main" {
		t.Fatalf("preview %+v", push)
	}
	if err := s.PushUpTo(ctx, push); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, remote, "rev-parse", "main")); got != two {
		t.Fatalf("remote is at %s, want %s", got, two)
	}
	if _, err := s.PreviewPushUpTo(ctx, two); err == nil {
		t.Fatal("a commit the remote has was offered again")
	}
	stale, err := s.PreviewPushUpTo(ctx, git("rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	commit("four")
	if err := s.PushUpTo(ctx, stale); err == nil {
		t.Fatal("a branch that moved was pushed")
	}

	// A branch the remote lacks is created there and followed.
	git("checkout", "-qb", "topic")
	five := commit("five")
	commit("six")
	if push, err = s.PreviewPushUpTo(ctx, five); err != nil {
		t.Fatal(err)
	}
	if err := s.PushUpTo(ctx, push); err != nil {
		t.Fatal(err)
	}
	if got := git("rev-parse", "--abbrev-ref", "topic@{upstream}"); got != "origin/topic" {
		t.Fatalf("upstream %q", got)
	}
	if got := git("rev-parse", "origin/topic"); got != five {
		t.Fatal("more than the chosen commit was pushed")
	}
}

func TestRebasePlanFromACommitIncludesIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, opened := newHistoryEditingSession(t)
	s := opened.(*gitSession)
	for _, name := range []string{"one", "two", "three"} {
		writeHistoryCommit(t, dir, name, name, name)
	}
	two := commitsNamed(t, s, "two")[0]
	plan, err := s.PrepareRebasePlan(ctx, RebasePlanOptions{TargetRef: two.Parents[0]})
	if err != nil {
		t.Fatal(err)
	}
	var picks []string
	for _, step := range plan.Steps {
		if step.Hash != "" {
			picks = append(picks, step.Subject)
		}
	}
	if strings.Join(picks, " ") != "two three" {
		t.Fatalf("plan has %q", picks)
	}
	edited := strings.Replace(plan.Text, "pick", "drop", 1)
	if err := s.StartRebasePlan(ctx, plan, edited); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(gitOutput(t, dir, "log", "--format=%s")), " "); got != "three one" {
		t.Fatalf("history %q", got)
	}
}
