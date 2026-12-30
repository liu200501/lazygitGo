package repository

import (
	"context"
	"fmt"
	"strings"
)

// RemoteBranchFetchSession brings one remote branch into the local repository
// without fetching everything the remote has.
type RemoteBranchFetchSession interface {
	// FetchRemoteBranchToLocal updates (or creates) the local branch of the same
	// name from the remote branch, without checking it out. Git only allows it
	// as a fast-forward, so local commits are never overwritten.
	FetchRemoteBranchToLocal(ctx context.Context, remote, branch string) error
	// FetchAndCheckoutRemoteBranch fetches the remote branch, then checks out its
	// local branch (creating it, tracking the remote, when there is none yet).
	FetchAndCheckoutRemoteBranch(ctx context.Context, remote, branch string) error
}

func (s *gitSession) localBranchExists(name string) bool {
	return s.cmd.New([]string{"git", "show-ref", "--verify", "--quiet", "refs/heads/" + name}).Run() == nil
}

func (s *gitSession) fetchRefspec(remote string, refspec string) error {
	args := []string{"git", "fetch", "--no-tags", remote, refspec}
	if err := s.cmd.New(args).PromptOnCredentialRequest(nil).Run(); err != nil {
		return fmt.Errorf("fetch %s: %w", remote, safeNetworkError(err, false))
	}
	return nil
}

func cleanRemoteBranchNames(remote, branch string) (string, string, error) {
	remote, branch = strings.TrimSpace(remote), strings.TrimSpace(branch)
	if remote == "" || branch == "" {
		return "", "", fmt.Errorf("a remote and a branch are required")
	}
	return remote, branch, nil
}

func (s *gitSession) FetchRemoteBranchToLocal(ctx context.Context, remote, branch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote, branch, err := cleanRemoteBranchNames(remote, branch)
	if err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if current, err := s.gitText("symbolic-ref", "--quiet", "--short", "HEAD"); err == nil && current == branch {
		return fmt.Errorf("%s is the checked-out branch; pull it instead", branch)
	}
	existed := s.localBranchExists(branch)
	// No "+": a local branch that has commits of its own refuses the update
	// instead of losing them.
	if err := s.fetchRefspec(remote, "refs/heads/"+branch+":refs/heads/"+branch); err != nil {
		if existed && strings.Contains(err.Error(), "non-fast-forward") {
			return fmt.Errorf("fetch: local branch %s has commits that %s/%s does not, so it was left as it is", branch, remote, branch)
		}
		return err
	}
	if !existed {
		if output, err := s.cmd.New([]string{"git", "branch", "--set-upstream-to=" + remote + "/" + branch, branch}).RunWithOutput(); err != nil {
			// The branch exists with the right commit; only its tracking is missing.
			s.commandLog.Record("Set upstream of "+branch, strings.TrimSpace(output), true)
		}
	}
	return nil
}

func (s *gitSession) FetchAndCheckoutRemoteBranch(ctx context.Context, remote, branch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote, branch, err := cleanRemoteBranchNames(remote, branch)
	if err != nil {
		return err
	}
	// The remote-tracking ref is forced (+): it only mirrors the remote.
	if err := s.fetchRefspec(remote, "+refs/heads/"+branch+":refs/remotes/"+remote+"/"+branch); err != nil {
		return err
	}
	if !s.localBranchExists(branch) {
		return s.CheckoutRemoteBranch(ctx, remote, branch, branch)
	}
	if err := s.CheckoutBranch(ctx, branch); err != nil {
		return err
	}
	// Bring an existing local branch up to the fetched commit when that is a
	// plain fast-forward; a branch with its own commits stays as it is, and the
	// ahead/behind arrows show the difference.
	_ = s.cmd.New([]string{"git", "merge", "--ff-only", "refs/remotes/" + remote + "/" + branch}).Run()
	return nil
}
