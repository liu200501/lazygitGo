package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrNothingStashed is returned when a stash was asked for and Git had nothing
// to save, which it reports as success.
var ErrNothingStashed = errors.New("there was nothing to stash: untracked files are saved only with \"Include untracked\"")

// LocateStash returns the number a stash has now. stash@{n} moves whenever a
// stash is added or dropped, also from outside the app, so a number read
// earlier may name other saved work; the stash's commit does not change.
func (s *gitSession) LocateStash(ctx context.Context, hash string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if s.topStash() == "" {
		return 0, fmt.Errorf("this stash no longer exists; nothing was changed")
	}
	output, err := s.gitText("log", "-g", "--format=%H", "refs/stash")
	if err != nil {
		return 0, fmt.Errorf("find the stash: %w", err)
	}
	for index, entry := range strings.Fields(output) {
		if entry == hash {
			return index, nil
		}
	}
	return 0, fmt.Errorf("this stash no longer exists; nothing was changed")
}

// requireNewStash reports a stash command that saved nothing. before is the
// top of the stash list ahead of the command.
func (s *gitSession) requireNewStash(before string) error {
	if s.topStash() == before {
		return ErrNothingStashed
	}
	return nil
}
