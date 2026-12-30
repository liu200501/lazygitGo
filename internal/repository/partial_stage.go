package repository

import (
	"errors"
	"fmt"
	"strings"
)

// PartialStageError is a stage that took every file Git could read and left
// Files, those it could not: owned by another user, say, as a build run in a
// container leaves them.
type PartialStageError struct{ Files []string }

func (e *PartialStageError) Error() string {
	return fmt.Sprintf("%d files could not be read and were not staged: %s", len(e.Files), strings.Join(e.Files, ", "))
}

// AsPartialStage finds the PartialStageError in err's chain.
func AsPartialStage(err error) (*PartialStageError, bool) {
	var partial *PartialStageError
	if errors.As(err, &partial) {
		return partial, true
	}
	return nil, false
}

// addKeepingGoing runs git add over many files. One that cannot be read stops
// a plain add before it stages anything.
func (s *gitSession) addKeepingGoing(args ...string) error {
	command := append([]string{"git", "add", "--ignore-errors"}, args...)
	return partialStage(s.cmd.New(command).RunWithOutput())
}

func partialStage(output string, err error) error {
	if err == nil {
		return nil
	}
	if files := unreadFiles(output + "\n" + err.Error()); len(files) > 0 {
		return &PartialStageError{Files: files}
	}
	return err
}

// unreadFiles are the files git add says it left out.
func unreadFiles(output string) []string {
	var files []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(output, "\n") {
		path, found := strings.CutPrefix(strings.TrimSpace(line), "error: unable to index file '")
		if path = strings.TrimSuffix(path, "'"); found && !seen[path] {
			seen[path] = true
			files = append(files, path)
		}
	}
	return files
}
