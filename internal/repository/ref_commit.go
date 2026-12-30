package repository

import (
	"context"
	"fmt"
)

// RefCommitSession reads the commit a full ref name points at.
type RefCommitSession interface {
	RefCommit(ctx context.Context, ref string) (Commit, error)
}

func (s *gitSession) RefCommit(ctx context.Context, ref string) (Commit, error) {
	hash, err := s.gitText("rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return Commit{}, fmt.Errorf("read %s: %w", ref, err)
	}
	return s.ReadCommit(ctx, hash)
}
