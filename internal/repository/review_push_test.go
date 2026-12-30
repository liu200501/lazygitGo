package repository

import (
	"context"
	"errors"
	"testing"
)

func TestPushForReviewSendsHeadToTheReviewRef(t *testing.T) {
	session, _, remote, git, write := pushFixture(t)
	ctx := context.Background()
	if got := session.ReviewTarget(ctx, "origin"); got != "main" {
		t.Fatalf("target = %q", got)
	}
	empty, err := session.ReviewPush(ctx, "origin", "main")
	if err != nil || empty.Total != 0 || len(empty.Commits) != 0 {
		t.Fatalf("nothing to push = %+v, %v", empty, err)
	}

	write("one.txt", "1\n")
	git("add", "-A")
	git("commit", "-qm", "with id\n\nWhy.\n\nChange-Id: I0123456789abcdef0123456789abcdef01234567")
	write("two.txt", "2\n")
	git("add", "-A")
	// Gerrit reads the footer only, so an id elsewhere in the message is none.
	git("commit", "-qm", "no id\n\nChange-Id: I0123456789abcdef0123456789abcdef01234567 is in the text.\n\nMore words.")

	r, err := session.ReviewPush(ctx, "origin", "main")
	if err != nil || r.Total != 2 || len(r.Commits) != 2 {
		t.Fatalf("review = %+v, %v", r, err)
	}
	if r.Commits[0].Subject != "no id" || r.Commits[0].ChangeID || !r.Commits[1].ChangeID {
		t.Fatalf("commits = %+v", r.Commits)
	}
	before := git("--git-dir="+remote, "rev-parse", "refs/heads/main")
	if err := session.PushForReview(ctx, r); err != nil {
		t.Fatal(err)
	}
	if got := git("--git-dir="+remote, "rev-parse", "refs/for/main"); got != r.Head {
		t.Fatalf("refs/for/main = %s, want %s", got, r.Head)
	}
	if got := git("--git-dir="+remote, "rev-parse", "refs/heads/main"); got != before {
		t.Fatal("the target branch itself moved")
	}

	git("commit", "-q", "--allow-empty", "-m", "later")
	if err := session.PushForReview(ctx, r); !errors.Is(err, ErrPushReviewStale) {
		t.Fatalf("a commit made after the review: %v", err)
	}
	if _, err := session.ReviewPush(ctx, "origin", "gone"); err == nil {
		t.Fatal("an unknown target branch was accepted")
	}
}
