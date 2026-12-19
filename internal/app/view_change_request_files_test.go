package app

import (
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// A change request of hundreds of files builds only the rows of its file list
// that are in view, as every other file list does.
func TestChangeRequestFilesBuildsOnlyVisibleRows(t *testing.T) {
	a := newApp(fakeOpener{})
	const n = 900
	detail := forge.Detail{}
	for i := range n {
		detail.Files = append(detail.Files, forge.ChangedFile{Path: fmt.Sprintf("pkg/file%05d.go", i), Status: "modified"})
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.changeRequestFiles(detail, false) })
	}, 1200, 700)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if _, ok := tt.Find(detail.Files[0].Path); !ok {
		t.Fatalf("the first file %q is not listed", detail.Files[0].Path)
	}
	if _, ok := tt.Find(detail.Files[n-1].Path); ok {
		t.Errorf("the last of %d files is built though far out of view", n)
	}
}
