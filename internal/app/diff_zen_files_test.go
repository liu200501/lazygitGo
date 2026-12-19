package app

import (
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The files beside a diff are a list, so a commit of hundreds of them builds
// only the rows in view: a scroll of the diff repaints this list every frame.
func TestDiffZenFileListBuildsOnlyVisibleRows(t *testing.T) {
	a := newApp(fakeOpener{})
	a.fileTreeMode = false
	const n = 950
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("pkg/file%05d.go", i)
	}
	showCommitFiles(a, paths, 0)
	tt := ui.NewTester(a.diffZenFileList, 1000, 600)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if _, ok := tt.Find(paths[0]); !ok {
		t.Fatalf("the first file %q is not listed", paths[0])
	}
	if _, ok := tt.Find(paths[n-1]); ok {
		t.Errorf("the last of %d files is built though far out of view", n)
	}
}

func BenchmarkDiffZenFileListFrame(b *testing.B) {
	a := newApp(fakeOpener{})
	a.fileTreeMode = true
	const n = 950
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("pkg%02d/sub%03d/file%05d.go", i%23, i%211, i)
	}
	showCommitFiles(a, paths, 3)
	tt := ui.NewTester(a.diffZenFileList, 1400, 900)
	b.Cleanup(tt.Close)
	for range 3 {
		redraw()
		tt.Frame()
	}
	b.ReportAllocs()
	for b.Loop() {
		redraw()
		tt.Frame()
	}
}

// showCommitFiles makes a commit's files, with one of them chosen, the page the
// whole-window diff lists.
func showCommitFiles(a *app, paths []string, current int) {
	a.workspaceTab = sectionHistory
	a.commitFiles = make([]repository.CommitFile, len(paths))
	for i, path := range paths {
		a.commitFiles[i] = repository.CommitFile{Path: path, Status: "M"}
	}
	a.selectedCommitFile = current
}
