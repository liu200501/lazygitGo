package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"sync"
)

type controlledRemoteDiffSession struct {
	repository.Session
	mu       sync.Mutex
	response repository.Diff
	started  chan struct{}
	release  chan struct{}
}

func (s *controlledRemoteDiffSession) respond(response repository.Diff) (<-chan struct{}, chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.response = response
	s.started = make(chan struct{})
	s.release = make(chan struct{})
	return s.started, s.release
}

func (s *controlledRemoteDiffSession) Diff(context.Context, repository.File, repository.DiffOptions) (repository.Diff, error) {
	s.mu.Lock()
	response, started, release := s.response, s.started, s.release
	// Only the first read waits: a diff is read again for the whole file.
	s.started = nil
	s.mu.Unlock()
	if started != nil {
		close(started)
		<-release
	}
	return response, nil
}
