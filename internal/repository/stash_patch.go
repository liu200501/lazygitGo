package repository

import (
	"context"
	"fmt"
)

// StashDiffPatch returns everything one stash saved as a single patch that
// `git apply` accepts: tracked changes and untracked files, binary content in
// full, with stable settings rather than the display preferences.
func (s *gitSession) StashDiffPatch(ctx context.Context, index int) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	patch, err := s.cmd.New([]string{
		"git", "stash", "show", "-p", "-u", "--binary", "--full-index", "--no-color", "--no-ext-diff",
		fmt.Sprintf("refs/stash@{%d}", index),
	}).RunWithOutput()
	if err != nil {
		return "", fmt.Errorf("load stash patch: %w", err)
	}
	return patch, nil
}
