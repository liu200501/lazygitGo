package repository

import (
	"context"
	"fmt"
)

// IndexTextSession is implemented by sessions that can read a file as the index
// holds it.
type IndexTextSession interface {
	// IndexText is the file at path in the index, converted as a checkout would
	// write it, so its line endings match the working tree's.
	IndexText(ctx context.Context, path string) (string, error)
}

func (s *gitSession) IndexText(ctx context.Context, path string) (string, error) {
	text, err := s.historyChangeGit(ctx, "", "cat-file", "--filters", ":"+path)
	if err != nil {
		return "", fmt.Errorf("read the staged file: %w", err)
	}
	return text, nil
}
