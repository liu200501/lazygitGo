package repository

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// stagingKeeper stands around every rebase the session runs. Git carries
// uncommitted work across a rebase in an autostash and puts it back without its
// staging, so a file staged and then edited again would lose the staged version.
type stagingKeeper struct{ session *gitSession }

func (k *stagingKeeper) around(command *oscommands.CmdObj, run func() error) error {
	if k == nil || k.session == nil || !rebases(command.Args()) {
		return run()
	}
	s := k.session
	var saved string
	if s.rebaseStopped() {
		// Continue, skip and abort put back the autostash Git made at the start.
		saved, _ = s.optionalOperationMetadataFile("rebase-merge", "autostash")
		if saved == "" {
			saved, _ = s.optionalOperationMetadataFile("rebase-apply", "autostash")
		}
	} else if s.nothingStaged() {
		// There is no staging to lose, and git stash create reads every file:
		// in a large repository it took longer than the pull itself.
		return run()
	} else if output, err := s.cmd.New([]string{"git", "stash", "create"}).DontLog().RunWithOutput(); err == nil {
		saved = strings.TrimSpace(output)
	}
	err := run()
	if saved == "" || s.rebaseStopped() {
		return err
	}
	if restoreErr := s.stageAgain(saved); restoreErr != nil {
		return errors.Join(err, fmt.Errorf("the changes are in the files, but what was staged could not be staged again (git stash show -p %s^2 shows it): %w", saved, restoreErr))
	}
	return err
}

// rebases reports whether a Git command may autostash: a rebase, or a pull,
// which rebases when the repository is set up that way.
func rebases(args []string) bool {
	if len(args) == 0 || args[0] != "git" {
		return false
	}
	for i := 1; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-C": // another worktree
			return false
		case arg == "-c":
			i++
		case !strings.HasPrefix(arg, "-"):
			return arg == "rebase" || arg == "pull"
		}
	}
	return false
}

// nothingStaged compares the index with HEAD and reads no file. A check that
// fails counts as something staged.
func (s *gitSession) nothingStaged() bool {
	return s.cmd.New([]string{"git", "diff", "--cached", "--quiet", "--no-ext-diff", "--ignore-submodules=none"}).DontLog().Run() == nil
}

func (s *gitSession) rebaseStopped() bool {
	return s.workingTreeState().Effective().CommandName() == "rebase"
}

// stageAgain stages what the stash commit saved held staged. It leaves the
// index alone after a conflict, or when Git kept the autostash in the stash
// list because it could not apply it.
func (s *gitSession) stageAgain(saved string) error {
	unmerged, err := s.cmd.New([]string{"git", "ls-files", "-u", "-z"}).DontLog().RunWithOutput()
	if err != nil || unmerged != "" {
		return err
	}
	if top, err := s.gitText("rev-parse", "--quiet", "--verify", "refs/stash"); err == nil && strings.TrimSpace(top) == saved {
		return nil
	}
	staged, err := s.stashedStaging(saved)
	if err != nil {
		return err
	}
	return s.updateIndex(staged)
}

func (s *gitSession) updateIndex(entries string) error {
	if entries == "" {
		return nil
	}
	if output, err := s.cmd.New([]string{"git", "update-index", "-z", "--index-info"}).SetStdin(entries).RunWithOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(output))
	}
	return nil
}

// resetKeepingWork moves HEAD to ref and leaves uncommitted changes, staged or
// not, as they are. Git refuses when they stand in the way.
func (s *gitSession) resetKeepingWork(ref string) error {
	saved, err := s.cmd.New([]string{"git", "stash", "create"}).DontLog().RunWithOutput()
	if err != nil {
		return fmt.Errorf("record what is staged: %w", err)
	}
	if output, err := s.cmd.New([]string{"git", "reset", "--keep", ref}).RunWithOutput(); err != nil {
		moved, moveErr := s.moveOntoMatchingFiles(ref)
		if moveErr != nil {
			return moveErr
		}
		if !moved {
			return fmt.Errorf("uncommitted changes are in the way; commit or stash them first: %w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	if saved = strings.TrimSpace(saved); saved != "" {
		return s.stageAgain(saved)
	}
	return nil
}

// moveOntoMatchingFiles moves HEAD to ref without writing any file, for the
// case "git reset --keep" refuses although nothing is at stake: the files
// already hold what ref holds, as after a mixed reset. It reports false, and
// changes nothing, when a file or a staged version differs.
func (s *gitSession) moveOntoMatchingFiles(ref string) (bool, error) {
	paths, err := s.changedPaths(ref, "ACDMT")
	if err != nil || len(paths) == 0 {
		return false, err
	}
	gone, err := s.changedPaths(ref, "D")
	if err != nil {
		return false, err
	}
	run := func(args ...string) error {
		args = append(append([]string{"git", "--literal-pathspecs"}, args...), "--")
		output, err := s.cmd.New(append(args, paths...)).RunWithOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	if run("diff", "--cached", "--quiet", "HEAD") != nil {
		return false, nil
	}
	if err := run("reset", "-q", ref); err != nil {
		return false, fmt.Errorf("stage the previous commit's files: %w", err)
	}
	match := run("diff", "--quiet") == nil
	for _, name := range gone {
		if _, err := s.fileService().Lstat(s.joinPath(s.git.RepoPaths.WorktreePath(), name)); !os.IsNotExist(err) {
			match = false
		}
	}
	if !match {
		return false, run("reset", "-q", "HEAD")
	}
	if output, err := s.cmd.New([]string{"git", "reset", "--soft", ref}).RunWithOutput(); err != nil {
		return false, errors.Join(fmt.Errorf("%w: %s", err, strings.TrimSpace(output)), run("reset", "-q", "HEAD"))
	}
	return true, nil
}

func (s *gitSession) untrackedFiles() ([]string, error) {
	output, err := s.cmd.New([]string{"git", "ls-files", "--others", "--exclude-standard", "-z"}).DontLog().RunWithOutput()
	if err != nil {
		return nil, fmt.Errorf("list untracked files: %w: %s", err, strings.TrimSpace(output))
	}
	if output = strings.TrimSuffix(output, "\x00"); output == "" {
		return nil, nil
	}
	return strings.Split(output, "\x00"), nil
}

// holdNewUntracked keeps a copy of the untracked files that are not in before
// and returns what writes back the ones that have gone meanwhile.
func (s *gitSession) holdNewUntracked(before []string) (func() error, error) {
	now, err := s.untrackedFiles()
	if err != nil {
		return nil, err
	}
	old := make(map[string]bool, len(before))
	for _, name := range before {
		old[name] = true
	}
	files := s.fileService()
	var held []func() error
	for _, name := range now {
		if old[name] || strings.HasSuffix(name, "/") { // a nested repository
			continue
		}
		path := s.joinPath(s.git.RepoPaths.WorktreePath(), name)
		info, err := files.Lstat(path)
		if err != nil {
			return nil, err
		}
		var write func() error
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := files.Readlink(path)
			if err != nil {
				return nil, err
			}
			write = func() error { return files.Symlink(target, path) }
		} else {
			content, err := files.ReadFile(path)
			if err != nil {
				return nil, err
			}
			write = func() error { return files.WriteFileAtomic(path, content, info.Mode().Perm()) }
		}
		held = append(held, func() error {
			if _, err := files.Lstat(path); !os.IsNotExist(err) {
				return err
			}
			if err := files.MkdirAll(s.joinPath(path, ".."), 0o755); err != nil {
				return err
			}
			if err := write(); err != nil {
				return fmt.Errorf("put back %s: %w", name, err)
			}
			return nil
		})
	}
	return func() error {
		var failed error
		for _, put := range held {
			failed = errors.Join(failed, put())
		}
		return failed
	}, nil
}
