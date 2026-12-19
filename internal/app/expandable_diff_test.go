package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/editor"
)

// The viewer holds the whole file so its hidden lines can be expanded, and then
// counts lines as the file does rather than as the patch lists them. Staging by
// line and by hunk must still take exactly the change picked.
func TestStagingByLineAndHunkWithExpandableLines(t *testing.T) {
	numbered := func(changed ...int) string {
		var b strings.Builder
		for i := 1; i <= 60; i++ {
			text := fmt.Sprintf("line %d", i)
			for _, c := range changed {
				if c == i {
					text += " changed"
				}
			}
			b.WriteString(text + "\n")
		}
		return b.String()
	}
	for _, how := range []string{"line", "hunk"} {
		t.Run(how, func(t *testing.T) {
			a, tester, updated := realCommandHarness(t)
			git := func(args ...string) string {
				out, err := exec.Command("git", append([]string{"-C", a.snapshot.Root}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %v %s", args, err, out)
				}
				return string(out)
			}
			write := func(text string) {
				if err := os.WriteFile(filepath.Join(a.snapshot.Root, "file.txt"), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(numbered())
			git("commit", "-qam", "sixty lines")
			write(numbered(10, 30, 50))
			wait := func(what string, done func() bool) {
				t.Helper()
				for i := 0; !done(); i++ {
					if i > 200 {
						t.Fatalf("gave up waiting for %s", what)
					}
					updated.waitForUpdate(t)
					redraw()
					tester.Frame()
				}
			}
			a.setWorkspaceTab(sectionChanges)
			a.beginRefresh()
			wait("the expandable diff", func() bool { return a.diffState != nil && a.diffWhole != "" })
			if got := a.diffState.New.Line(29); got != "line 30 changed" {
				t.Fatalf("the viewer does not hold the whole file: line 30 is %q", got)
			}
			a.diffState.ExpandAll()
			tester.Frame()
			if how == "line" {
				a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 29, End: 29}, true)
				a.beginLineAction()
			} else {
				a.diffState.GoToHunk(1)
				tester.Frame()
				a.beginCurrentHunkAction()
			}
			wait("the staged change", func() bool { return !a.actionBusy })
			if got := git("show", ":file.txt"); got != numbered(30) {
				t.Fatalf("staged by %s:\n%s", how, git("diff", "--cached"))
			}
			if how != "line" {
				return
			}

			// Discard line 10 from what is left unstaged, after the diff was
			// read again for the new index.
			wait("the remaining changes", func() bool {
				return !a.diffLoading && a.diffState != nil && len(a.diffState.Hunks()) == 2
			})
			a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 9, End: 9}, true)
			change, ok := a.selectedChange()
			discard, _, built := a.selectedLinePatch(change.diffFile(), true)
			if !ok || !built {
				t.Fatal("no patch to discard the line")
			}
			apply := exec.Command("git", "-C", a.snapshot.Root, "apply", "--reverse")
			apply.Stdin = strings.NewReader(discard)
			if out, err := apply.CombinedOutput(); err != nil {
				t.Fatalf("discard: %v %s\n%s", err, out, discard)
			}
			if got, err := os.ReadFile(filepath.Join(a.snapshot.Root, "file.txt")); err != nil || string(got) != numbered(30, 50) {
				t.Fatalf("discarding line 10 left:\n%s", git("diff"))
			}

			// Unstage line 30 from the staged side.
			a.selectedFile = changeRowIndex(a.changeRows, "file.txt", true)
			a.requestFileDiff()
			wait("the staged diff", func() bool { return a.diffKind == "Staged" && !a.diffLoading && a.diffState != nil })
			a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 29, End: 29}, true)
			a.beginLineAction()
			wait("the unstaged change", func() bool { return !a.actionBusy })
			if got := git("show", ":file.txt"); got != numbered() {
				t.Fatalf("unstaged by line:\n%s", git("diff", "--cached"))
			}
		})
	}
}

func TestResetDiffViewAfterExpanding(t *testing.T) {
	var patch, whole strings.Builder
	patch.WriteString("--- a/f\n+++ b/f\n@@ -20 +20 @@\n-old\n+new\n")
	whole.WriteString("--- a/f\n+++ b/f\n@@ -1,40 +1,40 @@\n")
	for i := 1; i <= 40; i++ {
		if i == 20 {
			whole.WriteString("-old\n+new\n")
		} else {
			fmt.Fprintf(&whole, " line %d\n", i)
		}
	}
	// The usual patch carries its three lines around the change.
	usual := strings.Replace(patch.String(), "@@ -20 +20 @@\n-old\n+new\n",
		"@@ -17,7 +17,7 @@\n line 17\n line 18\n line 19\n-old\n+new\n line 21\n line 22\n line 23\n", 1)
	state, err := buildDiffState(editor.DiffUnified, false, repository.File{Path: "f"},
		repository.Diff{Patch: usual, Whole: whole.String()}, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(fakeOpener{})
	tester := ui.NewTester(func() { a.keyboardDiffViewer(state) }, 700, 500)
	t.Cleanup(tester.Close)
	shown := func() bool {
		a.changed()
		redraw()
		tester.Frame()
		finishFrames(tester)
		_, found := tester.Find("Reset diff view")
		return found
	}
	if shown() {
		t.Fatal("a diff nothing was expanded in offers a reset")
	}
	if err := tester.Click("Expand 16 unmodified lines"); err != nil {
		t.Fatalf("expand: %v (%q)", err, tester.Texts())
	}
	if !shown() {
		t.Fatal("expanding lines did not offer a reset")
	}
	state.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 19, End: 19}, true)
	if err := tester.Click("Reset diff view"); err != nil {
		t.Fatal(err)
	}
	if shown() || state.Expanded() {
		t.Fatal("the reset left lines expanded")
	}
	if _, selected := state.SelectedLines(); selected {
		t.Fatal("the reset left lines selected")
	}
}
