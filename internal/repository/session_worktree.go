package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/utils"
)

func (s *gitSession) ConflictStages(ctx context.Context, file File) (ConflictStages, error) {
	if err := ctx.Err(); err != nil {
		return ConflictStages{}, err
	}
	if !file.HasMergeConflicts {
		return ConflictStages{}, fmt.Errorf("read conflict: %s is not conflicted", file.Path)
	}
	var stages ConflictStages
	for stage, destination := range map[int]*ConflictStage{1: &stages.Base, 2: &stages.Current, 3: &stages.Incoming} {
		present, err := s.indexHasStage(file.Path, stage)
		if err != nil {
			return ConflictStages{}, fmt.Errorf("read conflict stage %d: %w", stage, err)
		}
		destination.Present = present
		if !present {
			continue
		}
		output, err := s.cmd.New([]string{"git", "show", fmt.Sprintf(":%d:%s", stage, file.Path)}).RunWithOutput()
		if err != nil {
			return ConflictStages{}, fmt.Errorf("read conflict stage %d: %w: %s", stage, err, strings.TrimSpace(output))
		}
		destination.Content = output
	}
	return stages, nil
}

func (s *gitSession) ResolveConflict(ctx context.Context, file File, current bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !file.HasMergeConflicts {
		return fmt.Errorf("resolve conflict: %s is not conflicted", file.Path)
	}
	if err := s.resolveFileConflict(file.Path, current); err != nil {
		return fmt.Errorf("resolve conflict: %w", err)
	}
	return nil
}

func (s *gitSession) ContinueOperation(ctx context.Context) error {
	return s.DriveOperation(ctx, OperationDriveOptions{Action: OperationActionContinue})
}

func (s *gitSession) AbortOperation(ctx context.Context) error {
	return s.DriveOperation(ctx, OperationDriveOptions{Action: OperationActionAbort})
}

// ResolveCommit freezes a user-selected base ref to the commit an agent task
// must review against, even when that branch later moves.
func (s *gitSession) ResolveCommit(ctx context.Context, ref string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("base ref is required")
	}
	if err := s.rejectAmbiguousRef(ref); err != nil {
		return "", err
	}
	hash, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--end-of-options", ref + "^{commit}"}).DontLog().RunWithOutput()
	if err != nil {
		return "", fmt.Errorf("resolve base ref %s: %w", ref, err)
	}
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return "", fmt.Errorf("base ref %s does not resolve to a commit", ref)
	}
	return hash, nil
}

func (s *gitSession) CreateWorktree(ctx context.Context, options WorktreeCreateOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	options.Path = strings.TrimSpace(options.Path)
	options.Base = strings.TrimSpace(options.Base)
	options.Branch = strings.TrimSpace(options.Branch)
	options.LockReason = strings.TrimSpace(options.LockReason)
	if options.Path == "" {
		return fmt.Errorf("worktree path is required")
	}
	if !options.Orphan && options.Base == "" && !options.GuessRemote {
		return fmt.Errorf("worktree base ref is required")
	}
	if options.Detach && (options.Branch != "" || options.Orphan) {
		return fmt.Errorf("detached worktree cannot create a branch")
	}
	args := []string{"git", "worktree", "add"}
	if options.Force {
		args = append(args, "--force")
	}
	if options.Detach {
		args = append(args, "--detach")
	}
	if options.NoCheckout {
		args = append(args, "--no-checkout")
	}
	if options.GuessRemote {
		args = append(args, "--guess-remote")
	}
	if options.Track {
		args = append(args, "--track")
	}
	if options.Lock {
		args = append(args, "--lock")
		if options.LockReason != "" {
			args = append(args, "--reason", options.LockReason)
		}
	}
	if options.Orphan {
		args = append(args, "--orphan")
	}
	if options.Branch != "" {
		args = append(args, "-b", options.Branch)
	}
	args = append(args, options.Path)
	if options.Base != "" && !options.Orphan {
		args = append(args, options.Base)
	}
	if err := s.cmd.New(args).Run(); err != nil {
		return fmt.Errorf("create worktree: %w", err)
	}
	if len(options.SparsePaths) > 0 {
		args = []string{"git", "-C", options.Path, "sparse-checkout", "set", "--"}
		for _, sparsePath := range options.SparsePaths {
			if sparsePath = strings.TrimSpace(sparsePath); sparsePath != "" {
				args = append(args, sparsePath)
			}
		}
		if len(args) > 6 {
			if err := s.cmd.New(args).Run(); err != nil {
				return fmt.Errorf("worktree created but sparse checkout setup failed: %w", err)
			}
		}
	}
	return nil
}

func (s *gitSession) DeleteWorktree(ctx context.Context, path string, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if force {
		// Git deliberately requires --force twice for a locked worktree. The UI
		// puts this path behind a destructive confirmation, so its force action
		// must cover both dirty and explicitly locked linked worktrees.
		if err := s.cmd.New([]string{"git", "worktree", "remove", "--force", "--force", path}).Run(); err != nil {
			return fmt.Errorf("force remove worktree: %w", err)
		}
		return nil
	}
	if err := s.git.Worktree.Delete(path, force); err != nil {
		return fmt.Errorf("remove worktree: %w", err)
	}
	return nil
}

func (s *gitSession) MoveWorktree(ctx context.Context, oldPath string, newPath string, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	oldPath, newPath = strings.TrimSpace(oldPath), strings.TrimSpace(newPath)
	if oldPath == "" || newPath == "" {
		return fmt.Errorf("old and new worktree paths are required")
	}
	args := []string{"git", "worktree", "move"}
	if force {
		args = append(args, "--force", "--force")
	}
	args = append(args, oldPath, newPath)
	if err := s.cmd.New(args).Run(); err != nil {
		return fmt.Errorf("move worktree: %w", err)
	}
	return nil
}

func (s *gitSession) FetchWorktree(ctx context.Context, worktreePath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return fmt.Errorf("worktree path is required")
	}
	if err := s.cmd.New([]string{"git", "-C", worktreePath, "fetch", "--all"}).PromptOnCredentialRequest(nil).Run(); err != nil {
		return fmt.Errorf("fetch worktree: %w", safeNetworkError(err, false))
	}
	return nil
}

func (s *gitSession) PullWorktree(ctx context.Context, worktreePath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return fmt.Errorf("worktree path is required")
	}
	if err := s.cmd.New([]string{"git", "-C", worktreePath, "pull", "--ff-only"}).PromptOnCredentialRequest(nil).Run(); err != nil {
		return fmt.Errorf("pull worktree: %w", safeNetworkError(err, false))
	}
	return nil
}

func (s *gitSession) LockWorktree(ctx context.Context, path string, reason string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path = strings.TrimSpace(path)
	reason = strings.TrimSpace(reason)
	if path == "" {
		return fmt.Errorf("worktree path is required")
	}
	args := []string{"git", "worktree", "lock"}
	if reason != "" {
		args = append(args, "--reason", reason)
	}
	args = append(args, path)
	if err := s.cmd.New(args).Run(); err != nil {
		return fmt.Errorf("lock worktree: %w", err)
	}
	return nil
}

func (s *gitSession) UnlockWorktree(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("worktree path is required")
	}
	if err := s.cmd.New([]string{"git", "worktree", "unlock", path}).Run(); err != nil {
		return fmt.Errorf("unlock worktree: %w", err)
	}
	return nil
}

func (s *gitSession) PreviewPruneWorktrees(ctx context.Context, expire string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := []string{"git", "worktree", "prune", "--dry-run", "--verbose"}
	if expire = strings.TrimSpace(expire); expire != "" {
		args = append(args, "--expire", expire)
	}
	stdout, stderr, err := s.cmd.New(args).RunWithOutputs()
	if err != nil {
		return nil, fmt.Errorf("preview worktree prune: %w: %s", err, strings.TrimSpace(stdout+stderr))
	}
	return nonemptyLines(stdout + "\n" + stderr), nil
}

func nonemptyLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(utils.NormalizeLinefeeds(text), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func (s *gitSession) PruneWorktrees(ctx context.Context, expire string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args := []string{"git", "worktree", "prune", "--verbose"}
	if expire = strings.TrimSpace(expire); expire != "" {
		args = append(args, "--expire", expire)
	}
	if err := s.cmd.New(args).Run(); err != nil {
		return fmt.Errorf("prune worktrees: %w", err)
	}
	return nil
}

func (s *gitSession) RepairWorktrees(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args := []string{"git", "worktree", "repair"}
	for _, path := range paths {
		if path = strings.TrimSpace(path); path != "" {
			args = append(args, path)
		}
	}
	if err := s.cmd.New(args).Run(); err != nil {
		return fmt.Errorf("repair worktrees: %w", err)
	}
	return nil
}
