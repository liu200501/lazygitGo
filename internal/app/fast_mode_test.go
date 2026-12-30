package app

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// streamedSession hands over its pages one by one, and must not be asked for one.
type streamedSession struct {
	*partOpenSession
	next chan repository.SnapshotPart
}

func (*streamedSession) StreamsDetails() bool { return true }

func (s *streamedSession) DetailsByPart(_ context.Context, _ repository.Snapshot, _ func([]repository.Commit), part func(repository.SnapshotPart, repository.Snapshot)) (repository.Snapshot, error) {
	for next := range s.next {
		part(next, repository.Snapshot{}.WithPart(next, s.details))
	}
	return s.details, nil
}

// In fast mode each page has its list as soon as that is read, whichever page is
// on screen, and no page is read twice.
func TestFastModeShowsEachPageAsItIsRead(t *testing.T) {
	blocked := &blockedProgressiveSession{
		core: repository.Snapshot{Root: "/work/parts", Branch: "main"},
		details: repository.Snapshot{
			Stashes: []repository.Stash{{Name: "early stash", Hash: "5t45h"}},
			Tags:    []repository.Tag{{Name: "early-tag"}},
		},
		detailsStart: make(chan struct{}), detailsRelease: make(chan struct{}),
	}
	blocked.fakeSession.snapshot = blocked.core
	blocked.fakeSession.calls = &callRecorder{}
	session := &streamedSession{
		partOpenSession: &partOpenSession{blockedProgressiveSession: blocked, release: make(chan struct{}), asked: make(chan repository.SnapshotPart, 8)},
		next:            make(chan repository.SnapshotPart),
	}
	a := newApp(fixtureOpener{session: session})
	a.path = blocked.core.Root
	updated := newUpdates()
	a.update = updated.update
	a.beginOpen()
	tester := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tester.Close)
	h := &harness{app: a, tester: tester, updates: updated}
	h.waitFor(t, "the core", func() bool { return a.state == stateReady })
	a.setWorkspaceTab(sectionStash)
	session.next <- repository.PartTags
	h.waitFor(t, "the tags behind the page", func() bool { return !a.sectionReading(sectionTags) })
	if !a.sectionReading(sectionStash) || len(a.snapshot.Tags) != 1 {
		t.Fatal("the stashes are called read before they are")
	}
	session.next <- repository.PartStashes
	h.waitFor(t, "the stashes", func() bool { return !a.sectionReading(sectionStash) })
	redraw()
	tester.Frame()
	if !tester.HasText("early stash") || !a.repositoryDetailsLoading {
		t.Fatalf("the page waits for the others: %q", tester.Texts())
	}
	if n := len(session.asked); n != 0 {
		t.Fatalf("%d pages were read by themselves too", n)
	}
	close(session.next)
	h.waitFor(t, "the rest", func() bool { return !a.repositoryDetailsLoading })
}

// Fast mode is on for everyone, also with settings from before it, until it is
// turned off, which then holds.
func TestFastModeIsOnUntilTurnedOff(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	session, err := (repository.Opener{}).Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	fast := session.(repository.PartDetailsSession).StreamsDetails
	t.Cleanup(func() { repository.SetFastReads(false) })
	for content, off := range map[string]bool{`{}`: false, `{"theme":"Nord"}`: false, `{"fastModeOff":true}`: true} {
		dir := t.TempDir()
		if err := os.WriteFile(settingsStorePath(dir), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := loadAppSettings(dir).FastModeOff; got != off {
			t.Errorf("%s: off is %v", content, got)
		}
	}

	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Behavior settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for _, on := range []bool{false, true} {
		scrollSettingIntoView(t, h.tester, h.refresh, "Fast mode")
		if err := h.tester.Click("Fast mode"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if h.app.settings.FastModeOff == on || fast() != on {
			t.Fatalf("after the click for %v: off is %v, reads are fast: %v", on, h.app.settings.FastModeOff, fast())
		}
	}
}

// The branches are listed and one is chosen as soon as they are read, also when
// the page was drawn without them before.
func TestFastModeListsBranchesBeforeTheRest(t *testing.T) {
	branches := []repository.Branch{{Name: "work", Head: true}, {Name: "main"}}
	blocked := &blockedProgressiveSession{
		core:         repository.Snapshot{Root: "/work/parts", Branch: "work"},
		details:      repository.Snapshot{Branches: branches},
		detailsStart: make(chan struct{}), detailsRelease: make(chan struct{}),
	}
	blocked.fakeSession.snapshot = blocked.core
	blocked.fakeSession.calls = &callRecorder{}
	session := &streamedSession{
		partOpenSession: &partOpenSession{blockedProgressiveSession: blocked, release: make(chan struct{}), asked: make(chan repository.SnapshotPart, 8)},
		next:            make(chan repository.SnapshotPart),
	}
	a := newApp(fixtureOpener{session: session})
	a.path = blocked.core.Root
	updated := newUpdates()
	a.update = updated.update
	a.beginOpen()
	tester := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tester.Close)
	h := &harness{app: a, tester: tester, updates: updated}
	h.waitFor(t, "the core", func() bool { return a.state == stateReady })
	a.setWorkspaceTab(sectionBranches)
	h.refresh()
	if len(a.branchLists().locals) != 0 {
		t.Fatal("there are branches before they are read")
	}
	session.next <- repository.PartBranches
	h.waitFor(t, "the branches", func() bool { return !a.sectionReading(sectionBranches) })
	if !a.repositoryDetailsLoading || len(a.branchLists().locals) != len(branches) || a.selectedBranch != 0 {
		t.Fatalf("%d branches are listed, and %d is chosen", len(a.branchLists().locals), a.selectedBranch)
	}
	close(session.next)
	h.waitFor(t, "the rest", func() bool { return !a.repositoryDetailsLoading })
}
