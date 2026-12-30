package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// PickOptions changes how commits are cherry-picked or reverted. The zero value
// is what CherryPickCommits and RevertCommits do.
type PickOptions struct {
	// NoCommit leaves the result staged instead of committing it.
	NoCommit bool
	// RecordOrigin names the original commit in the new message (cherry-pick -x).
	RecordOrigin bool
	// Mainline is the parent, counted from 1, a merge commit is compared with.
	// 0 is the first.
	Mainline int
}

// PickOptionsSession cherry-picks and reverts with options.
type PickOptionsSession interface {
	// CherryPickWith takes the commits newest first, as the history lists them,
	// and applies them oldest first.
	CherryPickWith(context.Context, []Commit, PickOptions) error
	// RevertWith reverts the commits in the order given.
	RevertWith(context.Context, []Commit, PickOptions) error
}

func (s *gitSession) CherryPickWith(ctx context.Context, commits []Commit, options PickOptions) error {
	if options == (PickOptions{}) {
		return s.CherryPickCommits(ctx, commits)
	}
	ordered := slices.Clone(commits)
	slices.Reverse(ordered)
	args := []string{"git", "cherry-pick"}
	if options.NoCommit {
		args = append(args, "--no-commit")
	} else {
		// As a plain pick does here: a commit that changes nothing is kept.
		args = append(args, "--allow-empty", "--keep-redundant-commits")
		if options.RecordOrigin {
			args = append(args, "-x")
		}
	}
	return s.pickWith(ctx, OperationCherryPick, "Cherry-pick", args, ordered, options)
}

func (s *gitSession) RevertWith(ctx context.Context, commits []Commit, options PickOptions) error {
	if options == (PickOptions{}) && len(commits) == 1 {
		return s.RevertCommit(ctx, commits[0])
	}
	if options == (PickOptions{}) {
		return s.RevertCommits(ctx, commits)
	}
	args := []string{"git", "revert"}
	if options.NoCommit {
		args = append(args, "--no-commit")
	} else {
		args = append(args, "--no-edit")
	}
	return s.pickWith(ctx, OperationRevert, "Revert", args, commits, options)
}

func (s *gitSession) pickWith(ctx context.Context, operation, name string, args []string, commits []Commit, options PickOptions) error {
	if len(commits) == 0 {
		return fmt.Errorf("select commits first")
	}
	lower := strings.ToLower(name)
	merges := 0
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		if commit.Hash == "" || slices.Contains(hashes, commit.Hash) {
			return fmt.Errorf("invalid or duplicate commit")
		}
		hashes = append(hashes, commit.Hash)
		if len(commit.Parents) > 1 {
			merges++
			if options.Mainline > len(commit.Parents) {
				return fmt.Errorf("%s: %s has no parent %d", lower, commit.ShortHash, options.Mainline)
			}
		}
	}
	if merges > 0 {
		// Git takes one parent number for the whole run.
		if operation == OperationRevert && len(commits) > 1 {
			return fmt.Errorf("revert commits: a merge commit is among them; revert it on its own")
		}
		args = append(args, "-m", strconv.Itoa(max(1, options.Mainline)))
	}
	summary := fmt.Sprintf("%s %d commits", name, len(commits))
	if len(commits) == 1 {
		summary = name + " " + commits[0].ShortHash
	}
	// Without a commit HEAD stays where it is: undoing restores the work alone.
	return s.withWorkspaceMutation(ctx, operation, summary, !options.NoCommit, func() error {
		if state := s.workingTreeState(); state.Any() {
			return fmt.Errorf("finish or abort the %s in progress first", state.Effective().CommandName())
		}
		if err := s.cmd.New(append(args, hashes...)).Run(); err != nil {
			return fmt.Errorf("%s: %w", lower, err)
		}
		if operation == OperationRevert && options.NoCommit {
			// Git goes on recording a revert here, which would hold back the
			// commit of what it staged. A cherry-pick records none.
			if err := s.cmd.New([]string{"git", "revert", "--quit"}).Run(); err != nil {
				return fmt.Errorf("finish the revert: %w", err)
			}
		}
		return nil
	})
}
