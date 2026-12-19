package app

import (
	"context"
	"errors"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type delayedStageSnapshotSession struct {
	fakeSession
	core                 repository.Snapshot
	details              repository.Snapshot
	coreRelease          chan struct{}
	openDetailsStart     chan struct{}
	openDetailsRelease   chan struct{}
	actionDetailsStart   chan struct{}
	actionDetailsRelease chan struct{}
	detailCalls          int
	fullReads            int
}

func (s *delayedStageSnapshotSession) Stage(context.Context, repository.File) error { return nil }

func (s *delayedStageSnapshotSession) CoreSnapshot(context.Context) (repository.Snapshot, error) {
	if s.coreRelease != nil {
		<-s.coreRelease
	}
	return s.core, nil
}

func (s *delayedStageSnapshotSession) DetailsSnapshot(context.Context) (repository.Snapshot, error) {
	s.detailCalls++
	if s.detailCalls == 1 {
		close(s.openDetailsStart)
		<-s.openDetailsRelease
	} else {
		select {
		case <-s.actionDetailsStart:
		default:
			close(s.actionDetailsStart)
		}
		<-s.actionDetailsRelease
	}
	return s.details, nil
}

// Snapshot models the old serial full-read. Progressive updates must not use
// it, while non-progressive sessions keep this exact fallback.
func (s *delayedStageSnapshotSession) Snapshot(ctx context.Context) (repository.Snapshot, error) {
	s.fullReads++
	core, err := s.CoreSnapshot(ctx)
	if err != nil {
		return repository.Snapshot{}, err
	}
	details, err := s.DetailsSnapshot(ctx)
	if err != nil {
		return repository.Snapshot{}, err
	}
	return core.WithDetails(details), nil
}

type stageFailureSession struct{ *delayedStageSnapshotSession }

func (s *stageFailureSession) Stage(context.Context, repository.File) error {
	return errors.New("stage failed for this test")
}

func closedStageGate() chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}

func TestFileMutationFeedbackStopsOnFailureAndClose(t *testing.T) {
	for _, closeRepository := range []bool{false, true} {
		t.Run(map[bool]string{false: "failure", true: "repository close"}[closeRepository], func(t *testing.T) {
			conflicted := repository.File{Path: "conflict.txt", Status: "UU", HasMergeConflicts: true, Tracked: true, Unstaged: true}
			base := repository.Snapshot{Root: "/work/project", Branch: "main", Files: []repository.File{conflicted}}
			details := repository.Snapshot{Branches: []repository.Branch{{Name: "main", Head: true}}}
			session := &delayedStageSnapshotSession{
				fakeSession:          fakeSession{snapshot: base.WithDetails(details)},
				core:                 base,
				details:              details,
				openDetailsStart:     make(chan struct{}),
				openDetailsRelease:   closedStageGate(),
				actionDetailsStart:   make(chan struct{}),
				actionDetailsRelease: make(chan struct{}),
			}
			var subject repository.Session = session
			if !closeRepository {
				subject = &stageFailureSession{session}
			}
			a, _, h := openStageMutationHarness(t, subject)
			if closeRepository {
				session.actionDetailsRelease = make(chan struct{})
				t.Cleanup(func() {
					select {
					case <-session.actionDetailsRelease:
					default:
						close(session.actionDetailsRelease)
					}
				})
			}
			session.coreRelease = make(chan struct{})

			a.beginStageFile(conflicted, true)
			h.waitFor(t, "the accepted mutation to become work", func() bool {
				return a.fileMutation.phase == fileMutationUpdating
			})
			if closeRepository {
				a.shutdown()
				if a.fileMutation.phase != fileMutationIdle {
					t.Fatalf("closing a repository left mutation feedback active")
				}
				close(session.actionDetailsRelease)
			}
			close(session.coreRelease)
			h.waitFor(t, "the mutation to settle or be canceled", func() bool {
				return a.fileMutation.phase == fileMutationIdle && !a.actionBusy
			})
			if a.fileMutation.phase != fileMutationIdle {
				t.Fatalf("finished mutation did not settle: phase=%v err=%q", a.fileMutation.phase, a.actionError)
			}
			if !closeRepository && a.actionError == "" {
				t.Fatal("the failed stage did not report its error")
			}
		})
	}
}
