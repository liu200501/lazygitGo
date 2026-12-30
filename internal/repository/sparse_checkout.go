package repository

import (
	"context"
	"fmt"
	"strings"
)

// SparseCheckoutPaths lists the folders a worktree's sparse checkout keeps. It
// is empty for a worktree that has every file.
func (s *gitSession) SparseCheckoutPaths(ctx context.Context, worktreePath string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return nil, fmt.Errorf("worktree path is required")
	}
	enabled, _, err := s.cmd.New([]string{"git", "-C", worktreePath, "config", "--bool", "--default", "false", "core.sparseCheckout"}).RunWithOutputs()
	if err != nil {
		return nil, fmt.Errorf("read sparse checkout: %w", err)
	}
	if strings.TrimSpace(enabled) != "true" {
		return nil, nil
	}
	// Unquoted, so that a folder with a non-ASCII name can be saved again.
	output, _, err := s.cmd.New([]string{"git", "-C", worktreePath, "-c", "core.quotePath=false", "sparse-checkout", "list"}).RunWithOutputs()
	if err != nil {
		return nil, fmt.Errorf("read sparse checkout: %w", err)
	}
	var paths []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

// SetSparseCheckout replaces the folders a worktree's sparse checkout keeps.
// With none, the worktree gets every file again. Git keeps a file with
// uncommitted changes rather than removing it.
func (s *gitSession) SetSparseCheckout(ctx context.Context, worktreePath string, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return fmt.Errorf("worktree path is required")
	}
	args := []string{"git", "-C", worktreePath, "sparse-checkout", "set", "--"}
	for _, path := range paths {
		if path = strings.TrimSpace(path); path != "" {
			args = append(args, path)
		}
	}
	if len(args) == 6 {
		args = []string{"git", "-C", worktreePath, "sparse-checkout", "disable"}
	}
	if err := s.cmd.New(args).Run(); err != nil {
		return fmt.Errorf("set sparse checkout: %w", err)
	}
	return nil
}
