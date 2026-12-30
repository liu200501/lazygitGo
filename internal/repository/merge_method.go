package repository

import (
	"context"
	"fmt"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
)

// MergeMethod chooses how MergeBranchWith brings a branch in.
type MergeMethod uint8

const (
	// MergeDefault is plain "git merge", which follows the user's configuration:
	// a fast-forward when one is possible, a merge commit otherwise.
	MergeDefault MergeMethod = iota
	// MergeFastForwardOnly moves the current branch forward, and refuses when
	// that would need a merge commit.
	MergeFastForwardOnly
	// MergeCommit records a merge commit even when a fast-forward is possible.
	MergeCommit
	// MergeSquash stages the branch's changes as one set without committing.
	MergeSquash
	// MergeSquashUnrelated is MergeSquash for a fork with no shared history:
	// Git is told to allow unrelated histories, and the incoming commits stay
	// out of the current branch's ancestry.
	MergeSquashUnrelated
	// MergeNoCommit merges and stops before the merge commit: the result is
	// staged, the merge stays pending, and committing finishes it.
	MergeNoCommit
)

// MergeMethodSession merges a branch by a chosen method.
type MergeMethodSession interface {
	MergeBranchWith(context.Context, string, MergeMethod) error
}

func (s *gitSession) MergeBranchWith(ctx context.Context, name string, method MergeMethod) error {
	var summary string
	var merge func() error
	switch method {
	case MergeDefault:
		return s.MergeBranch(ctx, name)
	case MergeFastForwardOnly:
		summary = "Fast-forward to " + name
		merge = func() error { return s.git.Branch.FastForwardMerge(name, "", "") }
	case MergeCommit:
		summary = "Merge " + name + " with a merge commit"
		merge = func() error { return s.git.Branch.Merge(name, git_commands.MERGE_VARIANT_NON_FAST_FORWARD) }
	case MergeSquash:
		summary = "Squash merge " + name
		merge = func() error {
			// What is already staged would end up in the squashed commit.
			if err := s.ensureNothingStaged(); err != nil {
				return err
			}
			return s.git.Branch.Merge(name, git_commands.MERGE_VARIANT_SQUASH)
		}
	case MergeSquashUnrelated:
		summary = "Squash merge (unrelated histories) " + name
		merge = func() error {
			if err := s.ensureNothingStaged(); err != nil {
				return err
			}
			// lazygit's BranchCommands.Merge has no allow-unrelated flag;
			// run the merge directly so a fork without the upstream history
			// can still stage the incoming changes as one set.
			return s.cmd.New([]string{
				"git", "merge", "--no-edit", "--squash", "--ff",
				"--allow-unrelated-histories", "--", name,
			}).Run()
		}
	case MergeNoCommit:
		summary = "Merge " + name + " without committing"
		merge = func() error {
			return s.cmd.New([]string{"git", "merge", "--no-commit", "--no-ff", "--no-edit", "--end-of-options", name}).Run()
		}
	default:
		return fmt.Errorf("merge branch: unknown method %d", method)
	}
	return s.withWorkspaceMutation(ctx, OperationMerge, summary, true, func() error {
		if err := merge(); err != nil {
			return fmt.Errorf("merge branch: %w", err)
		}
		return nil
	}, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureRefMutationSnapshot(ctx, summary, name)
	})
}

func (s *gitSession) ensureNothingStaged() error {
	staged, err := s.cmd.New([]string{"git", "diff", "--cached", "--name-only"}).DontLog().RunWithOutput()
	if err != nil {
		return err
	}
	if staged != "" {
		return fmt.Errorf("commit or unstage the staged changes first")
	}
	return nil
}
