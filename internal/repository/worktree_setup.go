package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
)

// Limits on what a new worktree copies. The files are meant to be local
// settings such as .env; a pattern that sweeps in a dependency folder is
// refused rather than copied for minutes.
const (
	maxSetupFiles     = 2000
	maxSetupFileBytes = 32 << 20
)

// WorktreeCopyResult says what CopyIgnoredFiles did.
type WorktreeCopyResult struct {
	Copied []string
	// Skipped are matches left alone: already there, too big, not a plain file
	// or link, or reached through a linked folder.
	Skipped []string
}

// ignoredPathspec turns one gitignore-like line into a pathspec.
func ignoredPathspec(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || strings.HasPrefix(pattern, "#") || strings.HasPrefix(pattern, "!") {
		return ""
	}
	folder := strings.HasSuffix(pattern, "/")
	pattern = strings.TrimSuffix(pattern, "/")
	rooted := strings.HasPrefix(pattern, "/")
	pattern = strings.TrimPrefix(pattern, "/")
	if pattern == "" {
		return ""
	}
	if !rooted && !strings.Contains(pattern, "/") {
		pattern = "**/" + pattern
	}
	if folder {
		pattern += "/**"
	}
	return ":(glob)" + pattern
}

// CopyIgnoredFiles copies the files Git ignores that match the patterns from
// this worktree into another of the same repository. Nothing already in the
// destination is replaced.
func (s *gitSession) CopyIgnoredFiles(ctx context.Context, destination string, patterns []string) (WorktreeCopyResult, error) {
	var result WorktreeCopyResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	var specs []string
	for _, pattern := range patterns {
		if spec := ignoredPathspec(pattern); spec != "" {
			specs = append(specs, spec)
		}
	}
	if len(specs) == 0 {
		return result, nil
	}
	root := s.git.RepoPaths.WorktreePath()
	args := append([]string{"git", "-C", root, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--"}, specs...)
	output, _, err := s.cmd.New(args).DontLog().RunWithOutputs()
	if err != nil {
		return result, fmt.Errorf("list the ignored files to copy: %w", err)
	}
	var names []string
	for _, name := range strings.Split(output, "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) > maxSetupFiles {
		return result, fmt.Errorf("the patterns match %d files, more than the %d a new worktree copies", len(names), maxSetupFiles)
	}
	files := s.fileService()
	// realFolders reports whether every folder on the way to name exists as a
	// folder or is still to be made: a link there could send the copy outside
	// the worktree.
	realFolders := func(name string) bool {
		current := destination
		for folder := range strings.SplitSeq(path.Dir(name), "/") {
			if folder == "." {
				break
			}
			current = s.joinPath(current, folder)
			info, err := files.Lstat(current)
			if errors.Is(err, os.ErrNotExist) {
				return true
			}
			if err != nil || !info.IsDir() {
				return false
			}
		}
		return true
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		from, to := s.joinPath(root, name), s.joinPath(destination, name)
		info, err := files.Lstat(from)
		if err != nil {
			return result, fmt.Errorf("read %s: %w", name, err)
		}
		if _, err := files.Lstat(to); !errors.Is(err, os.ErrNotExist) || !realFolders(name) {
			result.Skipped = append(result.Skipped, name)
			continue
		}
		link := info.Mode()&os.ModeSymlink != 0
		if !link && (!info.Mode().IsRegular() || info.Size() > maxSetupFileBytes) {
			result.Skipped = append(result.Skipped, name)
			continue
		}
		if folder := path.Dir(name); folder != "." {
			if err := files.MkdirAll(s.joinPath(destination, folder), 0o755); err != nil {
				return result, fmt.Errorf("make the folder for %s: %w", name, err)
			}
		}
		if link {
			target, err := files.Readlink(from)
			if err == nil {
				err = files.Symlink(target, to)
			}
			if err != nil {
				return result, fmt.Errorf("copy the link %s: %w", name, err)
			}
		} else {
			data, err := files.ReadFile(from)
			if err == nil {
				err = files.WriteFileAtomic(to, data, info.Mode().Perm())
			}
			if err != nil {
				return result, fmt.Errorf("copy %s: %w", name, err)
			}
		}
		result.Copied = append(result.Copied, name)
	}
	return result, nil
}

// TransferChanges takes this worktree's uncommitted changes, untracked files
// included, into another worktree that has none. With keep they stay here too;
// without it they move. When they do not apply there, both worktrees are left
// as they were.
func (s *gitSession) TransferChanges(ctx context.Context, destination string, keep bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	there := func(args ...string) error {
		return s.cmd.New(append([]string{"git", "-C", destination}, args...)).Run()
	}
	if status, err := s.gitText("-C", destination, "status", "--porcelain"); err != nil {
		return fmt.Errorf("read the new worktree: %w", err)
	} else if status != "" {
		return fmt.Errorf("the destination worktree already has changes")
	}
	// The destination had nothing of its own, so undoing a failed apply there
	// loses nothing. Ignored files are not touched.
	clearThere := func() error {
		return errors.Join(there("reset", "--hard", "-q"), there("clean", "-fdq"))
	}
	if keep {
		return s.copyChanges(ctx, destination, there, clearThere)
	}
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Move changes to another worktree", false, func() (failed error) {
		remark, err := s.unmarkIntentToAdd()
		if err != nil {
			return err
		}
		defer func() { failed = errors.Join(failed, remark()) }()
		before := s.topStash()
		if err := s.git.Stash.StashIncludeUntrackedChanges("Changes moving to " + destination); err != nil {
			return fmt.Errorf("set the changes aside: %w", err)
		}
		if err := s.requireNewStash(before); err != nil {
			return err
		}
		entry := s.topStash()
		drop := func() error {
			// Only the entry made above is ever dropped.
			if s.topStash() != entry {
				return nil
			}
			return s.cmd.New([]string{"git", "stash", "drop", "-q"}).Run()
		}
		applyErr := there("stash", "apply", "--index", "-q", entry)
		if applyErr == nil {
			return drop()
		}
		cleared := clearThere()
		if err := s.cmd.New([]string{"git", "stash", "apply", "--index", "-q", entry}).Run(); err != nil {
			return errors.Join(fmt.Errorf("the changes do not apply there and could not be put back; they are in the newest stash: %w", err), cleared)
		}
		return errors.Join(fmt.Errorf("the changes do not apply there, so they were left here: %w", applyErr), cleared, drop())
	}, s.changesCapture("Move changes to another worktree", true))
}

// copyChanges applies a snapshot of this worktree's state in the destination,
// reading this worktree without changing it.
func (s *gitSession) copyChanges(ctx context.Context, destination string, there func(...string) error, clearThere func() error) error {
	state, err := s.WorktreeStateCommit(ctx, s.git.RepoPaths.WorktreePath())
	if err != nil {
		return err
	}
	head, err := s.gitText("rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	if state == head {
		return ErrNothingStashed
	}
	if err := there("cherry-pick", "--no-commit", state); err != nil {
		return errors.Join(fmt.Errorf("the changes do not apply in %s: %w", destination, err), clearThere())
	}
	return there("reset", "-q")
}

// BranchUnmergedCommits counts the commits deleting a branch would leave on no
// branch here: none when HEAD or its upstream already has its tip.
func (s *gitSession) BranchUnmergedCommits(ctx context.Context, name string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	ref := "refs/heads/" + name
	tip, err := s.gitText("rev-parse", "--verify", ref)
	if err != nil {
		return 0, err
	}
	if s.branchTipMerged(tip, "HEAD") {
		return 0, nil
	}
	if upstream, err := s.gitText("rev-parse", "--verify", "--quiet", ref+"@{upstream}"); err == nil && s.branchTipMerged(tip, upstream) {
		return 0, nil
	}
	count, err := s.gitText("rev-list", "--count", "HEAD.."+tip)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(count)
}
