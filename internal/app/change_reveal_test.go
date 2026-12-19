package app

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// unstagingSession lists staged files, and unstaged ones once asked.
type unstagingSession struct {
	fakeSession
	after []repository.File
}

func (s *unstagingSession) UnstageAll(context.Context) error {
	s.snapshot.Files = s.after
	return nil
}

func (s *unstagingSession) Snapshot(context.Context) (repository.Snapshot, error) {
	snapshot := s.snapshot
	snapshot.Files = slices.Clone(s.snapshot.Files)
	return snapshot, nil
}

func TestUnstagingScrollsToTheChosenFile(t *testing.T) {
	// The list it moves to may be empty, or hold other files already.
	for _, others := range []int{0, 40} {
		unstagingScrolls(t, others)
	}
}

func unstagingScrolls(t *testing.T, others int) {
	t.Helper()
	h := menuTestApp(t)
	staged := make([]repository.File, 200)
	after := make([]repository.File, len(staged))
	for i := range staged {
		name := fmt.Sprintf("dir/sub%d/file%03d.txt", i/20, i)
		staged[i] = repository.File{Path: name, Status: "A ", Staged: true, Added: true}
		after[i] = repository.File{Path: name, Status: "??", Unstaged: true, Added: true}
	}
	for i := range others {
		changed := repository.File{Path: fmt.Sprintf("aaa/%02d.txt", i), Status: "??", Unstaged: true, Added: true}
		staged, after = append(staged, changed), append(after, changed)
	}
	session := &unstagingSession{fakeSession: h.app.session.(fakeSession), after: after}
	session.snapshot.Files = staged
	h.app.session = session
	h.app.snapshot.Files = staged
	h.app.snapshotSeq++
	h.app.setWorkspaceTab(sectionChanges)
	h.app.fileTreeMode = true
	h.app.changeRows = h.app.changeRowsFrom(staged)
	h.app.selectedFile = changeRowIndex(h.app.changeRows, staged[170].Path, true)
	// Its folder under Changes was left closed.
	h.app.fileTreeCollapsed = map[string]bool{fileTreeCollapseKey(fileTreeChangesScope, "dir/sub8"): true}
	h.refresh()

	h.app.unstageAllShown()
	h.waitFor(t, "the unstage", func() bool { return !h.app.actionBusy })
	for range 3 {
		h.refresh()
	}
	row, ok := h.app.selectedChange()
	if !ok || row.staged || row.file.Path != after[170].Path {
		t.Fatalf("%d others: chosen after unstaging: %v %+v", others, ok, row.file.Path)
	}
	if !testControlFullyVisible(h.tester, after[170].Path) {
		t.Fatalf("%d others: the file is not in view: %q", others, h.texts())
	}
}
