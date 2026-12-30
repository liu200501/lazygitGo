package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// PushUpTo is a push of the checked-out branch that stops at one of its
// commits: the later ones stay local.
type PushUpTo struct {
	Branch, Remote, Target string
	// Hash is the last commit sent; Head is where the branch was when read.
	Hash, Head string
	// Total is how many commits are sent and Subjects names the newest of them.
	Total    int
	Subjects []string
	// Kept is how many later commits stay local.
	Kept int
}

// PushUpToSession pushes a branch only as far as a commit.
type PushUpToSession interface {
	PreviewPushUpTo(ctx context.Context, hash string) (PushUpTo, error)
	PushUpTo(ctx context.Context, push PushUpTo) error
}

const pushUpToSubjects = 50

func (s *gitSession) PreviewPushUpTo(ctx context.Context, hash string) (PushUpTo, error) {
	var p PushUpTo
	if err := ctx.Err(); err != nil {
		return p, err
	}
	branch, err := s.currentBranch()
	if err != nil {
		return p, err
	}
	if branch.DetachedHead {
		return p, errors.New("push: no branch is checked out")
	}
	to, err := s.pushDestinationOf(branch.Name, branch.PushRemote, branch.PushBranch, branch.UpstreamRemote)
	if err != nil {
		return p, err
	}
	p.Branch, p.Remote, p.Target = branch.Name, to.remote, to.target
	if p.Hash, err = s.gitText("rev-parse", "--verify", hash+"^{commit}"); err != nil {
		return p, fmt.Errorf("push: %w", err)
	}
	if p.Head, err = s.gitText("rev-parse", "--verify", "HEAD"); err != nil {
		return p, errors.New("push: the branch has no commits yet")
	}
	if _, err := s.gitText("merge-base", "--is-ancestor", p.Hash, p.Head); err != nil {
		return p, fmt.Errorf("push: the commit is not on %s", branch.Name)
	}
	outgoing := []string{p.Hash, "--not", "--remotes=" + p.Remote}
	if known, _ := s.gitText("rev-parse", "--verify", "--quiet", "refs/remotes/"+p.Remote+"/"+p.Target); known != "" {
		outgoing = []string{p.Hash, "^" + known}
		if _, err := s.gitText("merge-base", "--is-ancestor", p.Hash, known); err == nil {
			return p, fmt.Errorf("push: %s/%s already has this commit", p.Remote, p.Target)
		}
	}
	count := func(revisions ...string) (int, error) {
		text, err := s.gitText(append(append([]string{"rev-list", "--count"}, revisions...), "--")...)
		if err != nil {
			return 0, fmt.Errorf("push: count the commits: %w", err)
		}
		return strconv.Atoi(text)
	}
	if p.Total, err = count(outgoing...); err != nil {
		return p, err
	}
	if p.Kept, err = count(p.Head, "^"+p.Hash); err != nil {
		return p, err
	}
	if p.Total > 0 {
		subjects, err := s.gitText(append(append([]string{"log", "--no-show-signature", "--format=%h %s",
			"--max-count=" + strconv.Itoa(pushUpToSubjects)}, outgoing...), "--")...)
		if err != nil {
			return p, fmt.Errorf("push: read the commits: %w", err)
		}
		p.Subjects = strings.Split(subjects, "\n")
	}
	return p, nil
}

// PushUpTo sends what was previewed, never by force: Git refuses when the remote
// branch has commits this one lacks.
func (s *gitSession) PushUpTo(ctx context.Context, p PushUpTo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	branch, err := s.currentBranch()
	if err != nil {
		return err
	}
	head, err := s.gitText("rev-parse", "--verify", "HEAD")
	if err != nil || branch.Name != p.Branch || head != p.Head {
		return ErrPushReviewStale
	}
	err = s.cmd.New([]string{"git", "push", p.Remote, p.Hash + ":refs/heads/" + p.Target}).
		AddEnvVars(GitHookJudgedEnv + "=1").StreamOutput().PromptOnCredentialRequest(nil).Run()
	if err != nil {
		return fmt.Errorf("push: %w", s.pushError(err, false))
	}
	if branch.UpstreamRemote != "" {
		return nil
	}
	// Git sets no upstream for a push that names a commit rather than a branch.
	if err := s.SetUpstream(ctx, p.Remote, p.Target, p.Branch); err != nil {
		return fmt.Errorf("the commits were pushed, but %w", err)
	}
	return nil
}
