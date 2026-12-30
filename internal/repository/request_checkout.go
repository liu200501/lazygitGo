package repository

import (
	"context"
	"fmt"
	"strings"
)

// RequestCheckoutSession brings the code of a pull or merge request into the
// repository without checking it out.
type RequestCheckoutSession interface {
	// FetchRemoteTracking updates the remote-tracking ref of one branch.
	FetchRemoteTracking(ctx context.Context, remote, branch string) error
	// FetchRequestHead fetches ref, which the server keeps for a request, into a
	// local branch and returns its name. A branch of that name with commits the
	// request lacks is left alone, and a numbered name is used.
	FetchRequestHead(ctx context.Context, remote, ref, branch string) (string, error)
	// FetchCommit brings the commit ref is at here, without giving it a name,
	// and returns its hash. from is a remote or an address, and ref a full ref
	// or a hash.
	FetchCommit(ctx context.Context, from, ref string) (string, error)
	// HasCommit says the commit is here.
	HasCommit(ctx context.Context, hash string) bool
	// CommitShown says a branch, a tag or HEAD leads to the commit, so that the
	// history lists it. One brought by FetchCommit is here without that.
	CommitShown(ctx context.Context, hash string) bool
}

func (s *gitSession) FetchRemoteTracking(ctx context.Context, remote, branch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote, branch, err := cleanRemoteBranchNames(remote, branch)
	if err != nil {
		return err
	}
	return s.fetchRefspec(remote, "+refs/heads/"+branch+":refs/remotes/"+remote+"/"+branch)
}

func (s *gitSession) FetchRequestHead(ctx context.Context, remote, ref, branch string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	remote, branch, err := cleanRemoteBranchNames(remote, branch)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(ref, "refs/") {
		return "", fmt.Errorf("fetch request: %q is not a full ref", ref)
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if s.localBranchExists(branch) {
		// Not forced: only a fast-forward passes. A request that was rebased, or
		// a branch checked out elsewhere, gets a new branch below.
		if s.fetchRefspec(remote, ref+":refs/heads/"+branch) == nil {
			return branch, nil
		}
		for n := 2; ; n++ {
			if name := fmt.Sprintf("%s-%d", branch, n); !s.localBranchExists(name) {
				branch = name
				break
			}
		}
	}
	return branch, s.fetchRefspec(remote, ref+":refs/heads/"+branch)
}

func (s *gitSession) FetchCommit(ctx context.Context, from, ref string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if from == "" || ref == "" || strings.HasPrefix(from, "-") || strings.HasPrefix(ref, "-") || strings.ContainsAny(from+ref, "\x00\n") {
		return "", fmt.Errorf("fetch commit: invalid source")
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	if err := s.fetchRefspec(from, ref); err != nil {
		return "", err
	}
	return s.gitText("rev-parse", "--verify", "FETCH_HEAD^{commit}")
}

func (s *gitSession) CommitShown(ctx context.Context, hash string) bool {
	shown, err := s.commitInHistory(ctx, hash, "", false)
	return err == nil && shown
}

func (s *gitSession) HasCommit(ctx context.Context, hash string) bool {
	if hash == "" || strings.HasPrefix(hash, "-") {
		return false
	}
	_, err := s.historyChangeGit(ctx, "", "cat-file", "-e", hash+"^{commit}")
	return err == nil
}
