package repository

import (
	"context"
	"errors"
	"os"
	"strings"
)

// SquashMessageSession reads the message Git prepares for a squash merge.
type SquashMessageSession interface {
	SquashMessage(context.Context) (string, error)
}

// SquashMessage is what a squash merge left for its commit, "" when none waits.
func (s *gitSession) SquashMessage(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name, err := s.gitText("rev-parse", "--path-format=absolute", "--git-path", "SQUASH_MSG")
	if err != nil {
		return "", err
	}
	data, err := s.fileService().ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), err
}
