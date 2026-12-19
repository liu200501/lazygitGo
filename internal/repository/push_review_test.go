package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// pushFixture is a clone of a bare remote with one pushed commit on main.
func pushFixture(t *testing.T) (session *gitSession, dir, remote string, git func(args ...string) string, write func(name, content string)) {
	t.Helper()
	remote, dir = t.TempDir(), t.TempDir()
	runGit(t, remote, "init", "--bare", "--initial-branch=main")
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "remote", "add", "origin", remote)
	git = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write = func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("base.txt", "base\n")
	write("old name.txt", "kept the same across a rename\n")
	git("add", "-A")
	git("commit", "-qm", "base")
	git("push", "-q", "-u", "origin", "main")
	opened, err := Opener{}.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return opened.(*gitSession), dir, remote, git, write
}

func pushFileNames(r PushReview) string {
	var out []string
	for _, f := range r.Files {
		name := f.Status + " " + f.Path
		if f.AddedThenRemoved {
			name += " (added then removed)"
		}
		out = append(out, name)
	}
	return strings.Join(out, ", ")
}

func TestPushReviewListsWhatAPushSends(t *testing.T) {
	s, _, remote, git, write := pushFixture(t)
	ctx := context.Background()
	old := pushLargeFileBytes
	pushLargeFileBytes = 1000
	t.Cleanup(func() { pushLargeFileBytes = old })

	r, err := s.PushReview(ctx)
	if err != nil || r.Total != 0 || r.NewBranch || r.Remote != "origin" || r.Target != "main" || !r.CanPull {
		t.Fatalf("nothing to push: %+v %v", r, err)
	}

	write("secret.env", "password\n")
	write("dir/new file.txt", "one\n")
	write("big.bin", strings.Repeat("x", 2000))
	git("add", "-A")
	git("commit", "-qm", "add things")
	git("rm", "-q", "secret.env")
	git("mv", "old name.txt", "new name.txt")
	write("dir/new file.txt", "two\n")
	git("add", "-A")
	git("commit", "-qm", "tidy up")

	r, err = s.PushReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 2 || len(r.Commits) != 2 || r.Commits[0].Subject != "tidy up" || len(r.Commits[0].Files) != 3 {
		t.Fatalf("commits: %d %+v", r.Total, r.Commits)
	}
	want := "A big.bin, A dir/new file.txt, R new name.txt, D secret.env (added then removed)"
	if got := pushFileNames(r); got != want {
		t.Fatalf("files = %q, want %q", got, want)
	}
	if len(r.LargeFiles) != 1 || r.LargeFiles[0].Path != "big.bin" || r.DiffBase != r.RemoteHead {
		t.Fatalf("large %+v, base %q", r.LargeFiles, r.DiffBase)
	}

	// A commit made after the review is not pushed unseen.
	write("late.txt", "late\n")
	git("add", "-A")
	git("commit", "-qm", "late")
	if err := s.PushReviewed(ctx, r, PushOptions{}); !errors.Is(err, ErrPushReviewStale) {
		t.Fatalf("stale review pushed: %v", err)
	}
	r, err = s.PushReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PushReviewed(ctx, r, PushOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := bareGit(t, remote, "rev-parse", "main"); got != r.Head {
		t.Fatalf("remote at %s, want %s", got, r.Head)
	}
}

func TestPushReviewOfADivergedBranch(t *testing.T) {
	s, _, remote, git, write := pushFixture(t)
	ctx := context.Background()
	write("shared.txt", "shared\n")
	git("add", "-A")
	git("commit", "-qm", "shared change")
	write("theirs.txt", "theirs\n")
	git("add", "-A")
	git("commit", "-qm", "only on the remote")
	git("push", "-q")
	// The same change again under another hash, without the second commit.
	git("reset", "-q", "--hard", "HEAD~1")
	git("commit", "-q", "--amend", "-m", "shared change, reworded")
	write("ours.txt", "ours\n")
	git("add", "-A")
	git("commit", "-qm", "ours")

	r, err := s.PushReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 2 || r.BehindTotal != 2 || len(r.Behind) != 2 {
		t.Fatalf("ahead %d behind %d %+v", r.Total, r.BehindTotal, r.Behind)
	}
	if r.Behind[0].Rewritten || !r.Behind[1].Rewritten {
		t.Fatalf("rewritten marks: %+v", r.Behind)
	}
	if err := s.PushReviewed(ctx, r, PushOptions{}); err == nil {
		t.Fatal("a plain push of a diverged branch succeeded")
	}

	// The remote moves after the review, and a fetch follows it: the force
	// push must still refuse.
	moved := bareGit(t, remote, "commit-tree", "main^{tree}", "-p", "main", "-m", "someone else")
	bareGit(t, remote, "update-ref", "refs/heads/main", moved)
	if err := s.FetchForPush(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := s.PushReviewed(ctx, r, PushOptions{Force: true}); err == nil {
		t.Fatal("a force push overwrote commits that were not reviewed")
	}
	r, err = s.PushReview(ctx)
	if err != nil || r.BehindTotal != 3 {
		t.Fatalf("behind %d %v", r.BehindTotal, err)
	}
	if err := s.PushReviewed(ctx, r, PushOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	if got := bareGit(t, remote, "rev-parse", "main"); got != r.Head {
		t.Fatalf("remote at %s, want %s", got, r.Head)
	}
}

func TestPushReviewOfANewBranchWithAMerge(t *testing.T) {
	s, _, _, git, write := pushFixture(t)
	git("checkout", "-qb", "feature")
	write("base.txt", "feature\n")
	git("commit", "-qam", "on feature")
	git("checkout", "-q", "main")
	write("base.txt", "main\n")
	write("from-main.txt", "main\n")
	git("add", "-A")
	git("commit", "-qm", "on main")
	git("push", "-q")
	git("checkout", "-q", "feature")
	_ = exec.Command("git", "-C", s.git.RepoPaths.WorktreePath(), "merge", "-q", "main").Run()
	write("base.txt", "resolved\n")
	git("commit", "-qam", "merge main")

	r, err := s.PushReview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.NewBranch || r.Total != 2 || r.RemoteHead != "" || r.BehindTotal != 0 {
		t.Fatalf("%+v", r)
	}
	// The merge shows what it resolved, not what main already has.
	if got := pushFileNames(r); got != "M base.txt" || len(r.Commits[0].Files) != 1 {
		t.Fatalf("files = %q, merge %+v", got, r.Commits[0].Files)
	}
	if err := s.PushReviewed(context.Background(), r, PushOptions{}); err != nil {
		t.Fatal(err)
	}
}

func bareGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Other", "-c", "user.email=other@example.com"}, args...)...)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
