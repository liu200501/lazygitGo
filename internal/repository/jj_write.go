package repository

import (
	"context"
	"errors"
	"strings"
)

// JJWriteSession changes a jj repository with jj itself. The Git actions that
// would do the same are refused in a jj repository, because Git's commit and
// index are not what jj's working-copy commit is made of.
// Both methods require the ReadContext of the snapshot being edited.
type JJWriteSession interface {
	// JJDescribe sets the description of the working-copy commit.
	JJDescribe(ctx context.Context, message string) error
	// JJCommit gives the working-copy commit this description and starts a
	// new, empty one on top of it.
	JJCommit(ctx context.Context, message string) error
}

var ErrJJWorkingCopyChanged = errors.New("the jj working copy changed; review the current change before writing")

var errJJOnly = errors.New("this action needs a jj repository read with jj")

func (s *gitSession) JJDescribe(ctx context.Context, message string) error {
	return s.jjWrite(ctx, message, "describe", "-r", "@")
}

func (s *gitSession) JJCommit(ctx context.Context, message string) error {
	return s.jjWrite(ctx, message, "commit")
}

// jjWrite runs one jj command that takes the message as its last argument.
// jj records the working tree in the working-copy commit before it acts, so
// the edits the user made are part of what is described or finished.
func (s *gitSession) jjWrite(ctx context.Context, message string, args ...string) error {
	if !s.jj.enabled() {
		return errJJOnly
	}
	message = strings.TrimSpace(message)
	if message == "" || strings.ContainsRune(message, 0) {
		return errors.New("enter a description")
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	// Inspect the live workspace, without --at-operation. A different operation
	// alone need not invalidate a draft (for example, fetching a remote).
	view, ok := ctx.Value(repositoryViewKey{}).(jjView)
	if !ok || view.head == "" {
		return ErrJJWorkingCopyChanged
	}
	if err := s.checkJJHead(ctx, view); err != nil {
		return err
	}
	_, err := s.jjOutput(ctx, append(args, "--message="+message)...)
	return err
}

// jjFetch updates remote bookmarks without snapshotting the working copy on a
// timer. The next core refresh records pending edits and reports warnings.
func (s *gitSession) jjFetch(ctx context.Context, remote string) error {
	unlock := s.lockWorktreeMutation()
	defer unlock()
	_, err := s.jjOutput(ctx, "--ignore-working-copy", "git", "fetch", remote)
	if err != nil {
		return safeNetworkError(err, false)
	}
	return nil
}

func (s *gitSession) checkJJHead(ctx context.Context, view jjView) error {
	head, err := s.jjOutput(ctx, "log", "--no-graph", "-r", "@", "-T", "commit_id")
	if err != nil {
		return err
	}
	if view.head == "" || strings.TrimSpace(head) != view.head {
		return ErrJJWorkingCopyChanged
	}
	return nil
}
