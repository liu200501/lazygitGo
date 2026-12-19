package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func largeChangeFiles(n int) []repository.File {
	files := make([]repository.File, n)
	for i := range files {
		files[i] = repository.File{
			Path:     fmt.Sprintf("pkg%02d/sub%03d/file%05d.go", i%23, i%211, i),
			Status:   "M",
			Unstaged: true,
			Tracked:  true,
			Staged:   i%7 == 0,
			// Both sides on some files so one path lands in two sections.
			LinesAdded: i % 31, LinesDeleted: i % 13,
		}
	}
	return files
}

// BenchmarkChangesFrame measures a repaint of the Changes page with thousands
// of changed files, flat and as a tree, with the review controls off and on.
func BenchmarkChangesFrame(b *testing.B) {
	const filesN = 5000
	for _, tree := range []bool{false, true} {
		for _, review := range []bool{false, true} {
			b.Run(fmt.Sprintf("tree=%v/review=%v", tree, review), func(b *testing.B) {
				a := newApp(fakeOpener{})
				a.path = "/work/large-repository"
				a.state = stateReady
				a.workspaceTab = sectionChanges
				a.snapshot = repository.Snapshot{Root: a.path, Branch: "main", Files: largeChangeFiles(filesN)}
				a.session = fakeSession{snapshot: a.snapshot}
				a.fileTreeMode = tree
				a.review.mode = review
				tester := ui.NewTester(a.view, 1280, 1000)
				b.Cleanup(tester.Close)
				for range 3 {
					tester.Frame()
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					tester.Frame()
				}
			})
		}
	}
}

func BenchmarkChangeRowsBuild(b *testing.B) {
	a := newApp(fakeOpener{})
	a.snapshot = repository.Snapshot{Files: largeChangeFiles(5000)}
	for _, tree := range []bool{false, true} {
		b.Run(fmt.Sprintf("tree=%v", tree), func(b *testing.B) {
			a.fileTreeMode = tree
			b.ReportAllocs()
			for b.Loop() {
				rows := a.changeRowsFrom(a.snapshot.Files)
				_ = splitChangeRows(rows)
			}
		})
	}
}
