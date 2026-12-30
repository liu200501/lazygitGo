package repository

import (
	"fmt"
	"strings"
)

// StagedEditedAgainError says the staged changes cannot be stashed on their
// own: these files were edited again after staging, on or beside the staged
// lines, so Git cannot take only the staged part out of them.
type StagedEditedAgainError struct{ Paths []string }

func (e *StagedEditedAgainError) Error() string {
	return fmt.Sprintf("stash staged changes: %s changed again after staging, so only the staged part cannot be taken out; nothing was changed", strings.Join(e.Paths, ", "))
}

// requireStagedSeparable finds such files before anything is saved. Git only
// finds out after it has written the stash, and in a large repository the
// recovery point before that and the checks after it take most of a minute.
func (s *gitSession) requireStagedSeparable() error {
	names := func(args ...string) ([]string, error) {
		output, _, err := s.readGit(append([]string{"git", "diff", "--name-only", "--no-renames", "-z"}, args...))
		if err != nil {
			return nil, err
		}
		if output = strings.TrimSuffix(output, "\x00"); output == "" {
			return nil, nil
		}
		return strings.Split(output, "\x00"), nil
	}
	staged, err := names("--cached")
	if err != nil {
		return nil // the stash itself reports what is wrong
	}
	edited, err := names()
	if err != nil {
		return nil
	}
	again := make(map[string]bool, len(edited))
	for _, path := range edited {
		again[path] = true
	}
	var blocked []string
	for _, path := range staged {
		if again[path] && !s.stagedPartLeaves(path) {
			blocked = append(blocked, path)
		}
	}
	if len(blocked) == 0 {
		return nil
	}
	return &StagedEditedAgainError{Paths: blocked}
}

// stagedPartLeaves asks Git whether the staged change of path can be taken out
// of the file as it is now, the way git stash --staged does it.
func (s *gitSession) stagedPartLeaves(path string) bool {
	patch, _, err := s.readGit([]string{"git", "--literal-pathspecs", "diff", "--cached", "--binary", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--", path})
	if err != nil || patch == "" {
		return true // unknown: let Git decide
	}
	_, err = s.cmd.New([]string{"git", "-c", "apply.whitespace=nowarn", "apply", "--check", "-R"}).SetStdin(patch).DontLog().RunWithOutput()
	return err == nil
}
