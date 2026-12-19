package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"sync"
)

// summarySession adds the contributor statistics to a fake session.
type summarySession struct {
	fakeSession
	summary repository.ContributorSummary
	// byBranch answers a branch's read with its own summary; reads records the
	// branches that were read.
	byBranch map[string]repository.ContributorSummary
	reads    *[]string
	mu       *sync.Mutex
}

func (s summarySession) ContributorSummary(_ context.Context, branch string) (repository.ContributorSummary, error) {
	if s.reads != nil {
		s.mu.Lock()
		*s.reads = append(*s.reads, branch)
		s.mu.Unlock()
	}
	if summary, ok := s.byBranch[branch]; ok {
		return summary, nil
	}
	return s.summary, nil
}

// insightsSession answers the branch-health read, with the contributor
// summary the heat map is counted from.
type insightsSession struct {
	summarySession
	health repository.BranchHealth
}

func (s insightsSession) BranchHealth(context.Context) (repository.BranchHealth, error) {
	return s.health, nil
}
