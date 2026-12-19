package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type commitMessageDetailSession struct {
	fakeSession
	read func(context.Context, repository.Commit) (repository.CommitMessage, error)
}

func (s *commitMessageDetailSession) CommitMessage(ctx context.Context, commit repository.Commit) (repository.CommitMessage, error) {
	return s.read(ctx, commit)
}
