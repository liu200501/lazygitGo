package repository

import (
	"context"
	"fmt"
	"strings"
)

func (s *gitSession) CreateTag(ctx context.Context, name string, ref string, message string, annotated bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	ref = strings.TrimSpace(ref)
	if name == "" {
		return fmt.Errorf("tag name is required")
	}
	if annotated {
		message = strings.TrimSpace(message)
		if message == "" {
			return fmt.Errorf("annotated tag message is required")
		}
	}
	return s.mutateRef(ctx, OperationTagCreate, "Create tag "+name, "refs/tags/"+name, func() error {
		var err error
		if annotated {
			err = s.git.Tag.CreateAnnotatedObj(name, ref, message, false).Run()
		} else {
			err = s.git.Tag.CreateLightweightObj(name, ref, false).Run()
		}
		if err != nil {
			return fmt.Errorf("create tag: %w", err)
		}
		return nil
	})
}

func (s *gitSession) DeleteTag(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.mutateRef(ctx, OperationTagDelete, "Delete tag "+name, "refs/tags/"+name, func() error {
		if err := s.git.Tag.LocalDelete([]string{name}); err != nil {
			return fmt.Errorf("delete tag: %w", err)
		}
		return nil
	})
}

func (s *gitSession) PushTag(ctx context.Context, remote string, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return fmt.Errorf("remote name is required")
	}
	if err := s.git.Tag.Push(nil, remote, []string{name}); err != nil {
		return fmt.Errorf("push tag: %w", err)
	}
	return nil
}

func (s *gitSession) CherryPickCommit(ctx context.Context, commit Commit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Keep the exact model/hash from the visible commit. Bounded recent-history
	// lists must not be needed to undo or cherry-pick an older visible entry.
	if err := s.CherryPickCommits(ctx, []Commit{commit}); err != nil {
		return fmt.Errorf("cherry-pick commit: %w", err)
	}
	return nil
}

func (s *gitSession) RevertCommit(ctx context.Context, commit Commit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.withWorkspaceMutation(ctx, OperationRevert, "Revert "+commit.ShortHash, true, func() error {
		if err := s.git.Commit.Revert([]string{commit.Hash}, len(commit.Parents) > 1); err != nil {
			return fmt.Errorf("revert commit: %w", err)
		}
		return nil
	})
}

// RevertCommits reverts several commits in the order given (newest first
// reads best), leaving Git to stop on a conflict as a single revert does. A
// merge commit needs a chosen parent, so it is refused here.
func (s *gitSession) RevertCommits(ctx context.Context, commits []Commit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(commits) == 0 {
		return fmt.Errorf("select commits first")
	}
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		if len(commit.Parents) > 1 {
			return fmt.Errorf("revert commits: %s is a merge commit; revert it on its own", commit.ShortHash)
		}
		hashes = append(hashes, commit.Hash)
	}
	return s.withWorkspaceMutation(ctx, OperationRevert, fmt.Sprintf("Revert %d commits", len(commits)), true, func() error {
		if err := s.git.Commit.Revert(hashes, false); err != nil {
			return fmt.Errorf("revert commits: %w", err)
		}
		return nil
	})
}

// ResetToCommit moves HEAD to commit. Soft keeps the difference staged, mixed
// keeps it only in the working tree, and hard discards it.
func (s *gitSession) ResetToCommit(ctx context.Context, commit Commit, mode ResetMode) error {
	return s.resetToCommit(ctx, commit, mode, "", "")
}

// UndoLatestCommit binds a destructive confirmation to the exact approved
// branch and HEAD, re-deriving the first parent instead of trusting stale UI.
func (s *gitSession) UndoLatestCommit(ctx context.Context, branch string, commit Commit, mode ResetMode) error {
	return s.resetToCommit(ctx, commit, mode, branch, commit.Hash)
}

func (s *gitSession) resetToCommit(ctx context.Context, commit Commit, mode ResetMode, expectedBranch, expectedHEAD string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	switch mode {
	case ResetSoft, ResetMixed, ResetHard:
	default:
		return fmt.Errorf("reset to %s: invalid mode %q", commit.ShortHash, mode)
	}
	if expectedHEAD != "" {
		if mode != ResetSoft && mode != ResetMixed {
			return fmt.Errorf("undo latest commit: invalid mode %q", mode)
		}
		if state := s.workingTreeState(); state.Any() {
			return fmt.Errorf("cannot undo latest commit while a %s is in progress", state.Effective().CommandName())
		}
		branch, head, err := s.currentOperationIdentity()
		if err != nil {
			return err
		}
		if branch == "" {
			return fmt.Errorf("cannot undo latest commit on a detached HEAD")
		}
		if branch != expectedBranch {
			return fmt.Errorf("cannot undo latest commit: branch changed; review the new branch and try again")
		}
		if head != expectedHEAD {
			return fmt.Errorf("cannot undo latest commit: HEAD changed; review the new HEAD and try again")
		}
		parent, err := s.gitText("rev-parse", "--verify", expectedHEAD+"^")
		if err != nil {
			return fmt.Errorf("undo latest commit: HEAD has no parent: %w", err)
		}
		parent = strings.TrimSpace(parent)
		commit = Commit{Hash: parent, ShortHash: parent[:min(7, len(parent))]}
	}
	// Soft and mixed reset leave every file as it is, and the reflog keeps the
	// commits they step back from. A hard reset overwrites uncommitted work.
	if !safetyRecords() || mode != ResetHard && !SafetyJournalEnabled() {
		if err := s.git.Commit.ResetToCommit(commit.Hash, string(mode), nil); err != nil {
			return fmt.Errorf("%s reset to %s: %w", mode, commit.ShortHash, err)
		}
		return nil
	}
	var ignored []string
	if mode == ResetHard {
		_, before, err := s.currentOperationIdentity()
		if err != nil {
			return err
		}
		ignored, err = s.resetIgnoredPaths(before, commit.Hash)
		if err != nil {
			return err
		}
	}
	var snapshot *WorkSnapshot
	hasWork, err := s.repositoryHasWork()
	if err != nil {
		return err
	}
	if hasWork || len(ignored) > 0 {
		captured, err := s.captureWorkSnapshotWithIgnored(ctx, RecoverySnapshotKind, "Before "+string(mode)+" reset", ignored)
		if err != nil {
			return err
		}
		snapshot = &captured
	}
	record, err := s.beginOperation(OperationReset, fmt.Sprintf("%s reset to %s", mode, commit.ShortHash), UndoResetHead, snapshot)
	if err != nil {
		return err
	}
	if record, err = s.pinOperationBefore(record); err != nil {
		return err
	}
	if err := s.git.Commit.ResetToCommit(commit.Hash, string(mode), nil); err != nil {
		return s.failJournalOperation(record, fmt.Errorf("%s reset to %s: %w", mode, commit.ShortHash, err))
	}
	return s.completeJournalOperation(record, nil)
}

// ForceCheckoutCommit checks out commit detached and overwrites the changes to
// tracked files, which `git checkout --detach` would refuse to do.
func (s *gitSession) ForceCheckoutCommit(ctx context.Context, commit Commit) error {
	targets := func() ([]string, error) { return s.lostToCheckout(commit.Hash) }
	return s.overwriteInWorkspace(ctx, OperationCheckout, "Force checkout "+commit.ShortHash, true, targets, func() error {
		if err := s.cmd.New([]string{"git", "checkout", "--force", "--detach", commit.Hash}).Run(); err != nil {
			return fmt.Errorf("force checkout commit %s: %w", commit.ShortHash, err)
		}
		return nil
	})
}

// CheckoutCommit checks out commit without moving or creating a branch.
func (s *gitSession) CheckoutCommit(ctx context.Context, commit Commit) error {
	return s.withWorkspaceMutation(ctx, OperationCheckout, "Checkout "+commit.ShortHash, true, func() error {
		if err := s.cmd.New([]string{"git", "checkout", "--detach", commit.Hash}).Run(); err != nil {
			return fmt.Errorf("checkout commit %s: %w", commit.ShortHash, err)
		}
		return nil
	})
}
