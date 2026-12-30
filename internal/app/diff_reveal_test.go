package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

// A diff opens with its change in view, in every layout, though wrapped lines
// are measured only after the first layout.
func TestOpeningACommitFileShowsItsChange(t *testing.T) {
	for _, whole := range []bool{false, true} {
		for _, split := range []bool{false, true} {
			a, tester, updated := realCommandHarness(t)
			git := func(args ...string) {
				if out, err := exec.Command("git", append([]string{"-C", a.snapshot.Root}, args...)...).CombinedOutput(); err != nil {
					t.Fatal(string(out))
				}
			}
			var b strings.Builder
			for i := 1; i <= 37; i++ {
				fmt.Fprintf(&b, "line %d long %s\n", i, strings.Repeat("word ", 40*(i%3)))
			}
			for _, n := range []string{"a.txt", "b.txt"} {
				os.WriteFile(filepath.Join(a.snapshot.Root, n), []byte(b.String()), 0o644)
			}
			git("add", ".")
			git("commit", "-qm", "files")
			for _, n := range []string{"a.txt", "b.txt"} {
				os.WriteFile(filepath.Join(a.snapshot.Root, n), []byte(strings.Replace(b.String(), fmt.Sprintf("line %d long", 30), "new 200", 1)), 0o644)
			}
			git("commit", "-qam", "change")
			frames := func() {
				for range 40 {
					redraw()
					tester.Frame()
				}
			}
			a.diffWholeFile, a.diffSplit, a.diffWrap = whole, split, true
			wait := func(what string, done func() bool) {
				for i := 0; !done(); i++ {
					if i > 100 {
						t.Fatal("gave up waiting for ", what)
					}
					if !updated.flushPending() {
						time.Sleep(20 * time.Millisecond)
					}
					frames()
				}
				frames()
			}
			a.beginRefresh()
			wait("commit", func() bool { return len(a.snapshot.Commits) > 0 && a.snapshot.Commits[0].Subject == "change" })
			a.setWorkspaceTab(sectionHistory)
			frames()
			// The page reads its own list after the refresh.
			wait("the commit in the list", func() bool { _, ok := tester.Find("change"); return ok })
			if err := tester.Click("change"); err != nil {
				t.Fatal(err)
			}
			frames()
			wait("diff", func() bool { return a.commitDiffState != nil && a.commitDiffPath == "a.txt" && !a.commitDiffLoading })
			show := func(what string) {
				s := a.commitDiffState
				at := -1.0
				for i := range s.New.LineCount() {
					if strings.HasPrefix(s.New.Line(i), "new 200") {
						at = s.LineTop(editor.DiffNew, i) - s.ScrollY()
					}
				}
				if at < 0 || at >= s.ViewportHeight() {
					t.Errorf("whole=%v split=%v %s file: the change is at %.0f of a view %.0f high",
						whole, split, what, at, s.ViewportHeight())
				}
			}
			show("first")
			a.selectCommitFileRow(1)
			frames()
			wait("diff b", func() bool { return a.commitDiffPath == "b.txt" && !a.commitDiffLoading })
			show("second")
		}
	}
}
