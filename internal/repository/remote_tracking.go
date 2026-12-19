package repository

import (
	"context"
	"fmt"
)

// RemoteTrackingSession forgets this repository's copy of a remote branch.
type RemoteTrackingSession interface {
	// ForgetRemoteBranch deletes refs/remotes/<remote>/<branch>. The branch on
	// the server is not touched, so a later fetch brings the ref back.
	ForgetRemoteBranch(ctx context.Context, remote, branch string) error
}

func (s *gitSession) ForgetRemoteBranch(ctx context.Context, remote, branch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote, branch, err := cleanRemoteBranchNames(remote, branch)
	if err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	// -r names a remote-tracking ref, which Git deletes without contacting
	// anything.
	if _, err := s.gitText("branch", "--delete", "--remotes", "--", remote+"/"+branch); err != nil {
		return fmt.Errorf("remove %s/%s from the list: %w", remote, branch, err)
	}
	return nil
}
