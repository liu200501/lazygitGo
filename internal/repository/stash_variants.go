package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// StashKeepingIndex saves every tracked change to a stash but leaves the staged
// changes in the index and the working tree, as git stash push --keep-index
// does. It is how a staged set is tested on its own.
func (s *gitSession) StashKeepingIndex(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = stashMessageOrDefault(message)
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() (failed error) {
		remark, err := s.unmarkIntentToAdd()
		if err != nil {
			return err
		}
		defer func() { failed = errors.Join(failed, remark()) }()
		staged, err := s.gitText("diff", "--cached", "--name-only")
		if err != nil {
			return fmt.Errorf("stash and keep staged changes: %w", err)
		}
		if staged == "" {
			return fmt.Errorf("stash and keep staged changes: nothing is staged")
		}
		if err := s.git.Stash.StashAndKeepIndex(message); err != nil {
			return fmt.Errorf("stash and keep staged changes: %w", err)
		}
		return nil
	}, s.changesCapture("Stash "+message, true))
}

// StashUnstagedChanges saves only the unstaged changes of tracked files and
// leaves the staged ones where they are. Git has no switch for it, so the
// staged changes are held in a commit for the moment the stash is taken and
// the commit is taken back with a soft reset. The commit is undone even when
// the stash fails, so a failure leaves HEAD where it was.
func (s *gitSession) StashUnstagedChanges(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = stashMessageOrDefault(message)
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash unstaged "+message, true, func() (failed error) {
		if state := s.workingTreeState(); state.Any() {
			return fmt.Errorf("finish or abort the %s in progress first", state.Effective().CommandName())
		}
		remark, err := s.unmarkIntentToAdd()
		if err != nil {
			return err
		}
		defer func() { failed = errors.Join(failed, remark()) }()
		staged, err := s.gitText("diff", "--cached", "--name-only")
		if err != nil {
			return fmt.Errorf("stash unstaged changes: %w", err)
		}
		unstaged, err := s.gitText("diff", "--name-only")
		if err != nil {
			return fmt.Errorf("stash unstaged changes: %w", err)
		}
		switch {
		case unstaged == "":
			return fmt.Errorf("stash unstaged changes: no tracked file has unstaged changes")
		case staged == "":
			return fmt.Errorf("stash unstaged changes: nothing is staged, so every change is unstaged; stash all changes instead")
		}
		if !s.headHasCommit() {
			return fmt.Errorf("stash unstaged changes: the repository has no commits yet")
		}
		if output, err := s.cmd.New([]string{"git", "commit", "--no-verify", "-m", "[lazygitGo] holding staged changes while stashing"}).RunWithOutput(); err != nil {
			return fmt.Errorf("stash unstaged changes: hold the staged changes: %w: %s", err, strings.TrimSpace(output))
		}
		stashErr := s.git.Stash.Push(message)
		if err := s.cmd.New([]string{"git", "reset", "--soft", "HEAD^"}).Run(); err != nil {
			return fmt.Errorf("stash unstaged changes: the staged changes are held in the latest commit; undo it with a soft reset: %w", err)
		}
		if stashErr != nil {
			return fmt.Errorf("stash unstaged changes: %w", stashErr)
		}
		return nil
	}, s.changesCapture("Stash unstaged "+message, true))
}

func stashMessageOrDefault(message string) string {
	if message = strings.TrimSpace(message); message != "" {
		return message
	}
	return "Desktop stash"
}

// intentToAddPaths lists the files added with "git add -N": the index names
// them without any content, so no tree and no stash can carry that mark.
func (s *gitSession) intentToAddPaths() ([]string, error) {
	output, err := s.cmd.New([]string{"git", "diff-files", "--raw", "-z", "--no-renames", "--diff-filter=A"}).RunWithOutput()
	if err != nil {
		return nil, fmt.Errorf("look for intent-to-add files: %w: %s", err, strings.TrimSpace(output))
	}
	fields := strings.Split(output, "\x00")
	var paths []string
	for index := 0; index+1 < len(fields); index += 2 {
		if strings.HasPrefix(fields[index], ":000000 ") {
			paths = append(paths, fields[index+1])
		}
	}
	return paths, nil
}

// markIntentToAdd marks the named files again, those that are now untracked. A
// file that is gone, or is in the index, is left as it is.
func (s *gitSession) markIntentToAdd(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	left, err := s.cmd.New(append([]string{"git", "--literal-pathspecs", "ls-files", "--others", "-z", "--"}, paths...)).RunWithOutput()
	if err != nil {
		return fmt.Errorf("look for the intent-to-add files: %w: %s", err, strings.TrimSpace(left))
	}
	if left = strings.TrimSuffix(left, "\x00"); left == "" {
		return nil
	}
	add := append([]string{"git", "--literal-pathspecs", "add", "--force", "--intent-to-add", "--"}, strings.Split(left, "\x00")...)
	if output, err := s.cmd.New(add).RunWithOutput(); err != nil {
		return fmt.Errorf("mark the intent-to-add files again: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// unmarkIntentToAdd turns the intent-to-add files back into plain untracked
// files, because git stash fails on an index that holds one ("Entry not
// uptodate"). The function it returns marks the ones still there again, once
// the stash is taken: a file the stash did not take keeps its mark.
func (s *gitSession) unmarkIntentToAdd() (func() error, error) {
	nothing := func() error { return nil }
	paths, err := s.intentToAddPaths()
	if err != nil || len(paths) == 0 {
		return nothing, err
	}
	args := append([]string{"git", "--literal-pathspecs", "reset", "-q", "--"}, paths...)
	if output, err := s.cmd.New(args).RunWithOutput(); err != nil {
		return nothing, fmt.Errorf("unmark intent-to-add files: %w: %s", err, strings.TrimSpace(output))
	}
	return func() error { return s.markIntentToAdd(paths) }, nil
}
