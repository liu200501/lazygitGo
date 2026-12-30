package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ReviewPush is what pushing HEAD for review on Gerrit would send, read before
// the push so it can be looked over.
type ReviewPush struct {
	Remote, Target string
	// Head is the commit that is pushed.
	Head string
	// Commits are the ones the target branch does not have, newest first. Each
	// becomes a change, or a patch set of the change it names. Total counts
	// those left out.
	Commits []ReviewCommit
	Total   int
}

// ReviewCommit is one commit of a push for review.
type ReviewCommit struct {
	Hash, Subject string
	// ChangeID says the message has the Change-Id line Gerrit knows it by.
	ChangeID bool
}

// ReviewPushSession pushes commits for review the way Gerrit takes them.
type ReviewPushSession interface {
	// ReviewTarget is the branch a push for review goes into unless another is
	// chosen, "" when the repository does not say.
	ReviewTarget(ctx context.Context, remote string) string
	ReviewPush(ctx context.Context, remote, target string) (ReviewPush, error)
	PushForReview(context.Context, ReviewPush) error
}

const reviewPushCommitLimit = 200

var gerritChangeID = regexp.MustCompile(`^I[0-9a-f]{40}$`)

// reviewRef is the ref Gerrit takes changes for a branch at.
func reviewRef(target string) string { return "refs/for/" + target }

func (s *gitSession) ReviewTarget(ctx context.Context, remote string) string {
	if ctx.Err() != nil {
		return ""
	}
	if branch, err := s.currentBranch(); err == nil && branch.UpstreamRemote == remote && branch.UpstreamBranch != "" {
		return branch.UpstreamBranch
	}
	head, err := s.gitText("symbolic-ref", "--quiet", "refs/remotes/"+remote+"/HEAD")
	if err != nil {
		return ""
	}
	target, _ := strings.CutPrefix(head, "refs/remotes/"+remote+"/")
	return target
}

func (s *gitSession) ReviewPush(ctx context.Context, remote, target string) (ReviewPush, error) {
	r := ReviewPush{Remote: remote, Target: target}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if remote == "" || target == "" {
		return r, errors.New("push for review: a remote and a target branch are required")
	}
	var err error
	if r.Head, err = s.gitText("rev-parse", "--verify", "HEAD"); err != nil {
		return r, errors.New("push for review: the branch has no commits yet")
	}
	outgoing := []string{r.Head, "^refs/remotes/" + remote + "/" + target, "--"}
	count, err := s.gitText(append([]string{"rev-list", "--count"}, outgoing...)...)
	if err != nil {
		return r, fmt.Errorf("push for review: count the commits: %w", err)
	}
	if r.Total, _ = strconv.Atoi(count); r.Total == 0 {
		return r, nil
	}
	command, err := s.commandContext(ctx, append([]string{"git", "log", "--max-count=" + strconv.Itoa(reviewPushCommitLimit),
		"--no-show-signature", "--topo-order", "--format=%H%x00%s%x00%(trailers:key=Change-Id,valueonly,separator=%x1f)"}, outgoing...))
	if err != nil {
		return r, err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		return r, fmt.Errorf("push for review: read the commits: %w", err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(output), "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 3 {
			continue
		}
		r.Commits = append(r.Commits, ReviewCommit{Hash: fields[0], Subject: fields[1],
			ChangeID: gerritChangeID.MatchString(strings.TrimSpace(fields[2]))})
	}
	return r, nil
}

// PushForReview pushes exactly the commit that was looked over. No branch is
// moved or tracked: Gerrit files the commits as changes.
func (s *gitSession) PushForReview(ctx context.Context, r ReviewPush) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.Remote == "" || r.Target == "" || r.Head == "" {
		return errors.New("push for review: nothing was reviewed")
	}
	if head, err := s.gitText("rev-parse", "--verify", "HEAD"); err != nil || head != r.Head {
		return ErrPushReviewStale
	}
	err := s.cmd.New([]string{"git", "push", r.Remote, r.Head + ":" + reviewRef(r.Target)}).
		AddEnvVars(GitHookJudgedEnv + "=1").StreamOutput().PromptOnCredentialRequest(nil).Run()
	if err != nil {
		return fmt.Errorf("push for review: %w", s.pushError(err, false))
	}
	return nil
}
