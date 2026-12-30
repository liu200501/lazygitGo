package app

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Showing the whole file, and going back, keeps the line being read where it was.
func TestReadingPlaceSurvivesTheWholeFile(t *testing.T) {
	hunk := func(at int) string {
		return fmt.Sprintf("@@ -%d,7 +%d,7 @@\n line %d\n line %d\n line %d\n-old\n+new %d\n line %d\n line %d\n line %d\n",
			at-3, at-3, at-3, at-2, at-1, at, at+1, at+2, at+3)
	}
	var whole strings.Builder
	whole.WriteString("--- a/f\n+++ b/f\n@@ -1,300 +1,300 @@\n")
	for i := 1; i <= 300; i++ {
		if i == 100 || i == 200 {
			fmt.Fprintf(&whole, "-old\n+new %d\n", i)
		} else {
			fmt.Fprintf(&whole, " line %d\n", i)
		}
	}
	build := func(patch, full string) *editor.DiffState {
		state, err := buildDiffState(editor.DiffUnified, false, repository.File{Path: "f"},
			repository.Diff{Patch: patch, Whole: full}, repository.DiffOptions{ContextLines: 3})
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	usual := "--- a/f\n+++ b/f\n" + hunk(100) + hunk(200)
	// A pull request's usual diff lists the patch's lines alone; the others
	// hold the file and fold what did not change.
	for name, full := range map[string]string{"patch alone": "", "with the file": whole.String()} {
		a := newApp(fakeOpener{})
		shown := build(usual, full)
		swapped := ui.NewSignal(0)
		tester := ui.NewTester(func() {
			ui.DynamicOn(swapped.Get, func(int) {
				current := shown
				view := editor.DiffView(current).Style(s.Width(s.Fill), s.Height(120))
				ui.AfterFrame(func() { a.restoreReadingPlace(current, view) })
			})
		}, 700, 120)
		t.Cleanup(tester.Close)
		frames := func() {
			for range 3 {
				redraw()
				tester.Frame()
			}
		}
		// Where the second change's new line shows below the top of the view.
		second := func() float64 {
			for i := range shown.New.LineCount() {
				if shown.New.Line(i) == "new 200" {
					return shown.LineTop(editor.DiffNew, i) - shown.ScrollY()
				}
			}
			return math.NaN()
		}
		frames()
		shown.GoToHunk(1)
		frames()
		before := second()
		for _, next := range []*editor.DiffState{build(whole.String(), ""), build(usual, full)} {
			a.diffPlace = readingPlace(shown)
			shown = next
			swapped.Set(swapped.Get() + 1)
			frames()
			if after := second(); math.Abs(after-before) > 1 {
				t.Errorf("%s: the change read moved from %v to %v", name, before, after)
			}
		}
	}
}

// The diff is read again as the whole file, and also after the page or the tab
// was left, which lets go of it.
func TestADiffReadAgainKeepsThePlaceInChanges(t *testing.T) {
	a, tester, updated := realCommandHarness(t)
	var before, after strings.Builder
	for i := 1; i <= 400; i++ {
		fmt.Fprintf(&before, "line %d\n", i)
		if i == 100 || i == 250 {
			fmt.Fprintf(&after, "new %d\n", i)
		} else {
			fmt.Fprintf(&after, "line %d\n", i)
		}
	}
	path := filepath.Join(a.snapshot.Root, "file.txt")
	if err := os.WriteFile(path, []byte(before.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", a.snapshot.Root, "commit", "-qam", "lines").CombinedOutput(); err != nil {
		t.Fatalf("commit: %v %s", err, out)
	}
	if err := os.WriteFile(path, []byte(after.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	frames := func() {
		for range 3 {
			redraw()
			tester.Frame()
		}
	}
	loaded := func() {
		t.Helper()
		for i := 0; a.diffLoading || a.diffState == nil; i++ {
			if i > 200 {
				t.Fatal("the diff did not load")
			}
			updated.waitForUpdate(t)
			frames()
		}
		frames()
	}
	a.setWorkspaceTab(sectionChanges)
	a.beginRefresh()
	updated.waitForUpdate(t)
	frames()
	loaded()
	second := func() float64 { return a.diffState.LineTop(editor.DiffNew, 249) - a.diffState.ScrollY() }
	a.diffState.GoToHunk(1)
	frames()
	// Read a little further down than where the jump left the view.
	a.diffState.SetScrollY(a.diffState.ScrollY() + 40)
	frames()
	want := second()
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"whole file", a.toggleWholeFile},
		{"changes alone", a.toggleWholeFile},
		{"another page and back", func() {
			a.setWorkspaceTab(sectionBranches)
			if a.diffState != nil {
				t.Error("the page that was left still holds its diff")
			}
			frames()
			a.setWorkspaceTab(sectionChanges)
		}},
		{"another tab and back", func() {
			a.releaseHidden()
			if a.diffState != nil {
				t.Error("the hidden tab still holds its diff")
			}
		}},
	} {
		name := step.name
		step.do()
		frames()
		loaded()
		if change, ok := a.selectedChange(); a.workspaceTab != sectionChanges || !ok || change.file.Path != "file.txt" {
			t.Errorf("%s: it came back to page %d, file %q", name, a.workspaceTab, change.file.Path)
		}
		if got := second(); math.Abs(got-want) > 1 {
			t.Errorf("%s: the change read moved from %v to %v", name, want, got)
		}
	}
}
