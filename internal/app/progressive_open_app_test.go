package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestProgressiveOpenShowsCommitPagesBeforeDetailsFinish(t *testing.T) {
	a, updated, session := progressiveOpenFixtureWithHead(t, nil, "detail-commit")
	defer close(session.detailsRelease)
	a.setWorkspaceTab(sectionChanges)
	tester := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tester.Close)
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		updated.flushPending()
		if len(a.historyFilter.matches) > 0 {
			break
		}
		select {
		case <-updated.done:
		case <-timer.C:
			t.Fatalf("History waited for the repository details: %q", tester.Texts())
		}
	}
	a.setWorkspaceTab(sectionHistory)
	redraw()
	tester.Frame()
	if !a.repositoryDetailsLoading || !tester.HasText("Deferred history") {
		t.Fatalf("History waited for the repository details: %q", tester.Texts())
	}
	if a.selectedCommit != 0 || tester.HasText("Select a commit") {
		t.Fatalf("entering History did not select its first commit: index=%d", a.selectedCommit)
	}
	h := &harness{app: a, tester: tester, updates: updated}
	h.waitFor(t, "the first commit's diff", func() bool {
		return a.commitDiffHash == "detail-commit" && a.commitDiffState != nil
	})
	a.setWorkspaceTab(sectionGraph)
	redraw()
	tester.Frame()
	if !tester.HasText("Deferred history") {
		t.Fatalf("Graph did not reuse the loaded branch page: %q", tester.Texts())
	}
	searches := 0
	for _, call := range session.calls.all() {
		if call == "search-commits" {
			searches++
		}
	}
	if searches != 1 {
		t.Fatalf("initial History and Graph needed %d branch searches, want one", searches)
	}
}

func TestProgressiveOpenShowsHistoryLoadingInsteadOfEmpty(t *testing.T) {
	for _, target := range []int{sectionHistory, sectionGraph} {
		t.Run(workspaceSections[target], func(t *testing.T) {
			a, updated, session := progressiveOpenFixture(t, nil)
			a.workspaceTab = target
			tester := ui.NewTester(a.view, 1280, 800)
			t.Cleanup(tester.Close)
			redraw()
			tester.Frame()
			tester.Advance(spinnerDelay)
			tester.Frame()
			if !tester.HasText("Reading the branch's history…") || tester.HasText("No commits yet") {
				t.Fatalf("deferred history does not look like loading: %q", tester.Texts())
			}

			close(session.detailsRelease)
			for range 8 {
				redraw()
				tester.Frame()
				query := a.commitQueryFor(target)
				if !a.repositoryDetailsLoading && !query.loading && len(query.matches) > 0 {
					break
				}
				updated.waitForUpdate(t)
			}
			query := a.commitQueryFor(target)
			if a.repositoryDetailsLoading || query.loading || len(query.matches) == 0 {
				t.Fatal("deferred repository history did not finish")
			}
			if tester.HasText("Reading the branch's history…") || !tester.HasText("Deferred history") {
				t.Fatalf("loaded history did not replace loading state: %q", tester.Texts())
			}
		})
	}
}

// partOpenSession has the lists of its pages to read while the details are held
// back.
type partOpenSession struct {
	*blockedProgressiveSession
	release chan struct{}
	asked   chan repository.SnapshotPart
}

func (s *partOpenSession) SnapshotPart(_ context.Context, _ repository.Snapshot, part repository.SnapshotPart) (repository.Snapshot, error) {
	s.asked <- part
	<-s.release
	return repository.Snapshot{}.WithPart(part, s.details), nil
}

// The page on screen shows its list as soon as that is read, without waiting
// for the others, and does not call it empty before.
func TestProgressiveOpenReadsTheShownPageFirst(t *testing.T) {
	full := repository.Snapshot{
		Branches:   []repository.Branch{{Name: "early-branch", DisplayName: "early-branch", Head: true}},
		Stashes:    []repository.Stash{{Name: "early stash", Hash: "5t45h"}},
		Tags:       []repository.Tag{{Name: "early-tag"}},
		Worktrees:  []repository.Worktree{{Name: "early-tree", Path: "/work/early-tree", Branch: "side"}},
		Submodules: []repository.Submodule{{Name: "early-module", Path: "early-module"}},
		Reflog:     []repository.Commit{{Hash: "abc123", ShortHash: "abc123", Subject: "early reflog"}},
		Operations: []repository.OperationRecord{recoverableJournalRecord("early", "early operation")},
	}
	for _, page := range []struct {
		section     int
		part        repository.SnapshotPart
		shown, none string
	}{
		{sectionBranches, repository.PartBranches, "early-branch", "No branches"},
		{sectionStash, repository.PartStashes, "early stash", "No stashes"},
		{sectionTags, repository.PartTags, "early-tag", "No tags"},
		{sectionWorktrees, repository.PartWorktrees, "early-tree", "No linked worktrees"},
		{sectionSubmodules, repository.PartSubmodules, "early-module", "No submodules"},
		{sectionReflog, repository.PartReflog, "early reflog", "No reflog entries"},
		{sectionJournal, repository.PartJournal, "early operation", "Nothing recorded yet"},
	} {
		// With nothing in it, the page may say so once it is read.
		for _, details := range []repository.Snapshot{full, {}} {
			t.Run(workspaceSections[page.section], func(t *testing.T) {
				blocked := &blockedProgressiveSession{
					core:         repository.Snapshot{Root: "/work/parts", Branch: "main"},
					details:      details,
					detailsStart: make(chan struct{}), detailsRelease: make(chan struct{}),
				}
				blocked.fakeSession.snapshot = blocked.core
				blocked.fakeSession.calls = &callRecorder{}
				session := &partOpenSession{blockedProgressiveSession: blocked, release: make(chan struct{}), asked: make(chan repository.SnapshotPart, 8)}
				defer close(blocked.detailsRelease)
				a := newApp(fixtureOpener{session: session})
				a.path = blocked.core.Root
				updated := newUpdates()
				a.update = updated.update
				a.beginOpen()
				tester := ui.NewTester(a.view, 1280, 800)
				t.Cleanup(tester.Close)
				h := &harness{app: a, tester: tester, updates: updated}
				h.waitFor(t, "the core", func() bool { return a.state == stateReady })
				a.setWorkspaceTab(page.section)
				a.setWorkspaceTab(page.section) // asks once
				if part := <-session.asked; part != page.part || len(session.asked) != 0 {
					t.Fatalf("read part %d and %d more, want %d alone", part, len(session.asked), page.part)
				}
				redraw()
				tester.Frame()
				tester.Advance(spinnerDelay)
				tester.Frame()
				if tester.HasText(page.none) || !a.sectionReading(page.section) {
					t.Fatalf("a list not read yet is called empty: %q", tester.Texts())
				}
				close(session.release)
				h.waitFor(t, "the list", func() bool { return !a.sectionReading(page.section) })
				redraw()
				tester.Frame()
				want := page.shown
				if len(details.Tags) == 0 {
					want = page.none
				}
				if !a.repositoryDetailsLoading || !hasTextContaining(h.texts(), want) {
					t.Fatalf("the page waited for the details: no %q in %q", want, tester.Texts())
				}
			})
		}
	}
}

type previewCoreSession struct{ blockedCoreCloseSession }

func TestProgressiveOpenWorkspaceBeforeStatus(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		session := &previewCoreSession{blockedCoreCloseSession{
			closeTrackingSession: closeTrackingSession{fakeSession: fakeSession{calls: &callRecorder{}, snapshot: repository.Snapshot{Root: "/work/preview", Branch: "main"}}},
			started:              make(chan struct{}), release: make(chan struct{}),
		}}
		a := newApp(fixtureOpener{session})
		a.path = session.snapshot.Root
		a.pathUserData = t.TempDir()
		a.settings.AutoFetchInterval = 0
		h := &harness{app: a, updates: newUpdates(), tester: ui.NewTester(a.view, 1280, 800)}

		a.update = h.updates.update
		h.tester.Frame()
		a.beginOpen()
		a.changed()
		<-session.started
		h.refresh()
		if a.session != nil || a.state != stateLoading || a.openingPreview == nil || h.tester.HasText("Recent commits") || h.tester.HasText("Reading branches, changes and history…") {
			t.Fatalf("unexpected preview %v", h.texts())
		}
		a.settingsLoaded = true
		a.settings.StartSection = "changes"
		if a.openingSection(a.openingPreview) != sectionChanges {
			t.Fatal("ignored start section")
		}
		a.openingPreview.restore = "branches"
		if a.openingSection(a.openingPreview) != sectionBranches {
			t.Fatal("ignored restored section")
		}
		for section := range workspaceSectionIDs {
			a.openingPreview.choice = section + 1
			h.refresh()
			if a.openingSection(a.openingPreview) != section {
				t.Fatal(section)
			}
		}
		a.openingPreview.choice = 0
		h.refresh()
		before, ok := h.tester.Find("Changes")
		if !ok {
			t.Fatal("missing workspace sidebar")
		}
		label := "Changes"
		if cancel {
			label = "Cancel"
		}
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		close(session.release)
		if cancel {
			h.waitFor(t, "cancelled core", func() bool { return session.closeCalls > 0 })
			if a.state != stateEmpty || a.openingPreview != nil || a.session != nil {
				t.Fatal("cancelled open installed")
			}
		} else {
			h.waitFor(t, "workspace", func() bool { return a.state == stateReady && !a.repositoryDetailsLoading })
			after, ok := h.tester.Find("Changes")
			if !ok || before.X != after.X || before.Y != after.Y || before.W != after.W {
				t.Errorf("sidebar moved: %+v -> %+v", before, after)
			}
			if a.workspaceTab != sectionChanges || a.openingPreview != nil {
				t.Fatalf("lost choice %d", a.workspaceTab)
			}
		}
		a.shutdown()
		h.tester.Close()
	}
}
