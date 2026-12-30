package app

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type healthTestSession struct {
	repository.Session
	report repository.RepositoryHealth
	files  []repository.LargeFile
	// wait holds the search for large files back until it is closed.
	wait chan struct{}
}

func (s *healthTestSession) Health(context.Context) (repository.RepositoryHealth, error) {
	return s.report, nil
}

func (s *healthTestSession) LargeFiles(ctx context.Context) ([]repository.LargeFile, error) {
	select {
	case <-s.wait:
		return s.files, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestHealthDialogReportsAndLeadsOn(t *testing.T) {
	h := menuTestApp(t)
	session := &healthTestSession{Session: h.app.session, wait: make(chan struct{}), report: repository.RepositoryHealth{
		Space:            repository.RepositorySpace{LooseObjects: 9000, PackedObjects: 120000, Packs: 3, Loose: 40_000_000, Packed: 310_000_000},
		MissingWorktrees: []string{"/work/old-feature"},
		GoneBranches:     []string{"a", "b", "c", "d", "e", "f", "g"},
		Remotes:          true, UnpushedCommits: 12, UnpushedBranches: []string{"feature/login"},
		OldStashes: 2, OldestStash: time.Date(2024, 5, 6, 12, 0, 0, 0, time.Local),
		Performance: repository.RepositoryPerformance{TrackedFiles: 100},
		Failed:      []repository.HealthCheck{repository.HealthPerformance},
	}, files: []repository.LargeFile{
		{Hash: "1111111111111111", Path: "assets/intro.mp4", Size: 84_000_000, Current: true},
		{Hash: "2222222222222222", Path: "old/dump.sql", Size: 31_000_000},
		{Hash: "3333333333333333", Size: 6_000_000},
	}}
	h.app.session = session
	h.app.openHealth()
	h.waitFor(t, "the quick checks", func() bool { return h.app.health.report != nil })
	h.refresh()
	for _, text := range []string{"The history takes 350.0 MB", "Commits only on this computer: 12", "Worktrees whose folder is gone: 1",
		"a, b, c, d, e and 2 more", "The oldest is from 2024-05-06.", "This could not be checked.", "Looking for large files in the history…"} {
		if !h.tester.HasText(text) {
			t.Errorf("the report is missing %q in %q", text, h.tester.Texts())
		}
	}
	if h.tester.HasText("No setting is missing for speed") {
		t.Error("a check without an answer looks passed")
	}
	close(session.wait)
	h.waitFor(t, "the large files", func() bool { return !h.app.health.filesLoading })
	h.refresh()
	for _, text := range []string{"assets/intro.mp4", "In the current commit", "Only in older commits", "3333333333", "On no branch or tag"} {
		if !h.tester.HasText(text) {
			t.Errorf("the large files are missing %q", text)
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "health", h.tester)
	}
	if err := h.tester.Click("Show Worktrees"); err != nil {
		t.Fatal(err)
	}
	if h.app.health.open || h.app.workspaceTab != sectionWorktrees {
		t.Fatalf("open = %v, page %d", h.app.health.open, h.app.workspaceTab)
	}
}

func TestHealthOpensFromTheOverview(t *testing.T) {
	h := menuTestApp(t)
	h.app.session = &healthTestSession{Session: h.app.session, wait: make(chan struct{})}
	h.app.setWorkspaceTab(sectionOverview)
	h.refresh()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "health-overview", h.tester)
	}
	if err := h.tester.Click(healthLabel); err != nil {
		t.Fatal(err)
	}
	if !h.app.health.open {
		t.Fatal("the button did not open the check")
	}
	h.app.closeHealth()
}

// Closing the dialog, or leaving the repository, stops the search.
func TestHealthDialogCloseStopsTheSearch(t *testing.T) {
	h := menuTestApp(t)
	h.app.session = &healthTestSession{Session: h.app.session, wait: make(chan struct{})}
	h.app.openHealth()
	h.waitFor(t, "the quick checks", func() bool { return h.app.health.report != nil })
	h.app.closeHealth()
	if h.app.health.open || h.app.health.filesLoading || h.app.health.report != nil {
		t.Fatalf("state = %+v", h.app.health)
	}
}
