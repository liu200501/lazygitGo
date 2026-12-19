package repository

import (
	"fmt"
	"strings"
)

// pushSelectedStash runs the "git stash push -- <paths>" in args. Git records
// the whole index in a stash whatever paths are named, so changes staged in
// other files would be saved too, and come back when it is applied. When there
// are any, the push runs on a copy of the index that does not hold them.
func (s *gitSession) pushSelectedStash(args []string, selected map[string]bool) error {
	push := func(env ...string) error {
		output, err := s.cmd.New(args).AddEnvVars(env...).RunWithOutput()
		if err != nil {
			return fmt.Errorf("stash selected files: %w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	staged, _, err := s.readGit([]string{"git", "diff", "--cached", "--name-only", "--no-renames", "-z"})
	if err != nil {
		return fmt.Errorf("stash selected files: read staged files: %w", err)
	}
	var others []string
	for _, path := range strings.Split(staged, "\x00") {
		if path != "" && !selected[path] {
			others = append(others, path)
		}
	}
	// With a conflict git refuses the push; a copy of the index must not
	// resolve it out of the way.
	unmerged, _, err := s.readGit([]string{"git", "ls-files", "--unmerged", "-z"})
	if err != nil {
		return fmt.Errorf("stash selected files: read conflicts: %w", err)
	}
	if len(others) == 0 || unmerged != "" {
		return push()
	}

	indexPath, err := s.gitText("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return fmt.Errorf("stash selected files: find the index: %w", err)
	}
	index, err := s.fileService().ReadFile(indexPath)
	if err != nil {
		return fmt.Errorf("stash selected files: read the index: %w", err)
	}
	copyName, removeCopy, err := s.temporaryFile("lazygitgo-stash-index-", index, 0o600)
	if err != nil {
		return err
	}
	defer removeCopy()
	env := "GIT_INDEX_FILE=" + copyName
	reset := func(paths []string, env ...string) error {
		command := append([]string{"git", "--literal-pathspecs", "reset", "-q", "HEAD", "--"}, paths...)
		if output, err := s.cmd.New(command).AddEnvVars(env...).RunWithOutput(); err != nil {
			return fmt.Errorf("stash selected files: %w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	if err := reset(others, env); err != nil {
		return err
	}
	if err := push(env); err != nil {
		return err
	}
	// The push cleared the chosen files from the tree and from the copy; the
	// real index still holds what was staged in them.
	paths := make([]string, 0, len(selected))
	for path := range selected {
		paths = append(paths, path)
	}
	if err := reset(paths); err != nil {
		return fmt.Errorf("the files were saved, but are still staged: %w", err)
	}
	return nil
}
