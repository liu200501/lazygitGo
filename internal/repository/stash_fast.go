package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// errFastStashUnavailable says nothing was changed and git's own stash should
// be used instead.
var errFastStashUnavailable = errors.New("the stash could not be written directly")

// fastStashEligible is true when the files can be stashed without git stash
// push: git's own reads every modified file of the tree to refresh the index,
// which takes seconds with thousands of changes. A file in conflict is left to
// git, which knows its stages.
func (s *gitSession) fastStashEligible(files []File) bool {
	if s.remote != nil {
		return false
	}
	for _, file := range files {
		// A rename or a staged deletion is taken out of the index first by git's
		// own path, which leaves it unstaged when the stash is popped.
		if file.HasMergeConflicts || file.PreviousPath != "" ||
			(file.Staged && strings.HasPrefix(file.Status, "D")) {
			return false
		}
	}
	// A "git add -N" file is an index entry with no content.
	if intent, err := s.intentToAddPaths(); err != nil || len(intent) > 0 {
		chosen := map[string]bool{}
		for _, file := range files {
			chosen[file.Path] = true
		}
		for _, path := range intent {
			if chosen[path] {
				return false
			}
		}
	}
	return true
}

// stashSelectedFast stashes the chosen files by writing the entry directly and
// then putting just those files back to HEAD, with commands limited to them.
func (s *gitSession) stashSelectedFast(ctx context.Context, message string, files []File) error {
	message = stashMessageOrDefault(message)
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() error {
		hadMerge := s.mergeHasStagedContent()
		if err := s.saveFilesToStash(message, files); err != nil {
			return fmt.Errorf("%w: %v", errFastStashUnavailable, err)
		}
		if err := s.removeStashedFiles(files); err != nil {
			return fmt.Errorf("the files are saved in the stash, but taking them out of the tree failed: %w", err)
		}
		s.endEmptiedMerge(hadMerge)
		return nil
	}, s.changesCapture("Stash "+message, true))
}

// removeStashedFiles takes the files out of the index and the tree: a file
// HEAD has goes back to HEAD's version, one staged as new is removed, and an
// untracked one is deleted.
func (s *gitSession) removeStashedFiles(files []File) error {
	inHead := map[string]bool{}
	names, _, err := s.readGit([]string{"git", "ls-tree", "-r", "-z", "--name-only", "HEAD"})
	if err != nil {
		return fmt.Errorf("read HEAD: %w", err)
	}
	for _, name := range strings.Split(names, "\x00") {
		if name != "" {
			inHead[name] = true
		}
	}
	known := s.indexedPaths(files)
	var restore, remove, untracked []string
	seen := map[string]bool{}
	for _, file := range files {
		for _, path := range []string{file.Path, file.PreviousPath} {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			switch {
			case inHead[path]:
				restore = append(restore, path)
			case known[path]:
				remove = append(remove, path)
			default:
				untracked = append(untracked, path)
			}
		}
	}
	run := func(args []string, paths []string) error {
		name, cleanup, err := s.temporaryFile("lazygitgo-stash-paths-*", []byte(strings.Join(paths, "\x00")+"\x00"), 0o600)
		if err != nil {
			return err
		}
		defer cleanup()
		command := append([]string{"git", "--literal-pathspecs"}, args...)
		command = append(command, "--pathspec-from-file="+name, "--pathspec-file-nul")
		if output, err := s.cmd.New(command).RunWithOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	if len(restore) > 0 {
		if err := run([]string{"restore", "--source=HEAD", "--staged", "--worktree"}, restore); err != nil {
			return err
		}
	}
	if len(remove) > 0 {
		if err := run([]string{"rm", "-f", "-q"}, remove); err != nil {
			return err
		}
	}
	// Git reports Windows paths with forward slashes; clean to native form so
	// the folder walk below compares like with like.
	root := filepath.Clean(s.git.RepoPaths.WorktreePath())
	for _, path := range untracked {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
			return err
		}
		// An emptied folder goes too, as git stash --include-untracked leaves none.
		for dir := filepath.Dir(full); dir != root && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
			if os.Remove(dir) != nil {
				break
			}
		}
	}
	return nil
}

// mergeHasStagedContent reports whether a merge is waiting to be committed and
// has something staged: the state a stash can empty.
func (s *gitSession) mergeHasStagedContent() bool {
	if _, err := s.gitText("rev-parse", "--verify", "--quiet", "MERGE_HEAD"); err != nil {
		return false
	}
	// Exits non-zero when the index differs from HEAD.
	_, err := s.cmd.New([]string{"git", "diff", "--cached", "--quiet"}).DontLog().RunWithOutput()
	return err != nil
}

// endEmptiedMerge forgets a merge that had staged content before a stash and
// has none after it: with nothing left of it there is no merge to finish, as
// when git stash itself clears the whole tree. A merge resolved to equal HEAD
// before the stash, or one still holding staged changes, stays.
func (s *gitSession) endEmptiedMerge(hadContent bool) {
	if !hadContent {
		return
	}
	if _, err := s.gitText("rev-parse", "--verify", "--quiet", "MERGE_HEAD"); err != nil {
		return
	}
	if _, err := s.cmd.New([]string{"git", "diff", "--cached", "--quiet"}).DontLog().RunWithOutput(); err != nil {
		return
	}
	_, _ = s.cmd.New([]string{"git", "merge", "--quit"}).RunWithOutput()
}
