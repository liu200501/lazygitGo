package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MergeOptions are the ways a merge can get past what would otherwise stop it
// before it starts, without losing the user's files.
type MergeOptions struct {
	// AutoStash stashes uncommitted changes, merges, and puts them back. If
	// putting them back conflicts, Git leaves the markers in the files and
	// keeps the stash, so nothing is lost.
	AutoStash bool
	// MoveAside lists untracked files, relative to the repository root, that sit
	// where the merge must write a file. They are moved into MergeBackupDir.
	MoveAside []string
}

// MergeOptionsSession merges with MergeOptions.
type MergeOptionsSession interface {
	MergeBranchWithOptions(ctx context.Context, name string, method MergeMethod, options MergeOptions) (backupDir string, err error)
}

// MergeBackupDirName is the folder inside the repository's Git directory that
// holds files moved aside for a merge. It is not part of the working tree, so
// it never shows up as new untracked files.
const MergeBackupDirName = "lazygitgo-merge-backup"

// MergeBranchWithOptions is MergeBranchWith with MergeOptions. It returns the
// folder the untracked files were moved to, "" when none were.
func (s *gitSession) MergeBranchWithOptions(ctx context.Context, name string, method MergeMethod, options MergeOptions) (string, error) {
	if !options.AutoStash && len(options.MoveAside) == 0 {
		return "", s.MergeBranchWith(ctx, name, method)
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, "-") {
		return "", fmt.Errorf("merge branch: invalid revision %q", name)
	}
	var methodArgs []string
	switch method {
	case MergeDefault:
	case MergeFastForwardOnly:
		methodArgs = []string{"--ff-only"}
	case MergeCommit:
		methodArgs = []string{"--no-ff"}
	case MergeSquash:
		methodArgs = []string{"--squash", "--ff"}
	case MergeNoCommit:
		methodArgs = []string{"--no-commit", "--no-ff"}
	default:
		return "", fmt.Errorf("merge branch: unknown method %d", method)
	}
	summary := "Merge " + name
	var backup string
	err := s.withWorkspaceMutation(ctx, OperationMerge, summary, true, func() error {
		var err error
		if backup, err = s.moveUntrackedAside(ctx, options.MoveAside); err != nil {
			return fmt.Errorf("merge branch: %w", err)
		}
		args := []string{"git"}
		if options.AutoStash {
			args = append(args, "-c", "merge.autoStash=true")
		}
		args = append(args, "merge", "--no-edit")
		args = append(args, methodArgs...)
		args = append(args, "--end-of-options", name)
		if err := s.cmd.New(args).Run(); err != nil {
			return fmt.Errorf("merge branch: %w", err)
		}
		return nil
	}, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureRefMutationSnapshot(ctx, summary, name)
	})
	return backup, err
}

// moveUntrackedAside moves untracked files out of the way into a new folder in
// the Git directory, keeping their relative paths. A path that is tracked, is
// not inside the repository, or is not a regular file is refused rather than
// touched.
func (s *gitSession) moveUntrackedAside(ctx context.Context, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	if s.remote != nil {
		return "", fmt.Errorf("moving files aside is not available over SSH")
	}
	root := s.git.RepoPaths.WorktreePath()
	backup := filepath.Join(s.git.RepoPaths.RepoGitDirPath(), MergeBackupDirName, time.Now().Format("20060102-150405"))
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return backup, err
		}
		clean := filepath.Clean(filepath.FromSlash(path))
		if clean == "." || filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" ||
			strings.HasPrefix(clean, string(filepath.Separator)) ||
			clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return backup, fmt.Errorf("refusing to move %q: not inside the repository", path)
		}
		// Tracked files are the user's committed work; never move those.
		if _, err := s.cmd.New([]string{"git", "ls-files", "--error-unmatch", "--", path}).DontLog().RunWithOutput(); err == nil {
			return backup, fmt.Errorf("refusing to move %q: it is tracked", path)
		}
		source := filepath.Join(root, clean)
		info, err := os.Lstat(source)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return backup, err
		}
		if info.IsDir() {
			return backup, fmt.Errorf("refusing to move %q: it is a folder", path)
		}
		target := filepath.Join(backup, clean)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return backup, err
		}
		if err := os.Rename(source, target); err != nil {
			return backup, err
		}
	}
	return backup, nil
}
