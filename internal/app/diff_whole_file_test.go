package app

import (
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestShowWholeFileOnTheChangesPage(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	write := func() {
		if err := os.WriteFile(filepath.Join(dir, "long.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write()
	git("add", ".")
	git("commit", "-qm", "initial")
	lines[2], lines[54] = "changed near the top", "changed near the end"
	write()

	shell, tt, updated := newLiveShell(t, repository.Opener{})
	var a *app
	settle := func(what string, done func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			updated.flushPending()
			redraw()
			tt.Frame()
			finishFrames(tt)
			if done() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s: %q", what, tt.Texts())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	loaded := func() bool { return a.diffState != nil && !a.diffLoading }
	shell.openTab(dir)
	a = shell.activeApp()
	settle("the repository", func() bool { return a.state == stateReady })
	a.setWorkspaceTab(sectionChanges)
	settle("the diff", loaded)
	middle := "line 30"
	if strings.Contains(a.diffPatch, middle) || !a.diffState.LineSelection {
		t.Fatalf("the usual diff: selectable=%v\n%s", a.diffState.LineSelection, a.diffPatch)
	}

	// Read the second change, then ask for the whole file.
	a.diffState.GoToHunk(1)
	if err := tt.Click("Show whole file"); err != nil {
		t.Fatal(err)
	}
	settle("the whole file", func() bool { return loaded() && strings.Contains(a.diffPatch, middle) })
	if hunks := len(a.diffState.Hunks()); hunks != 2 {
		t.Fatalf("the changes to move between = %d, want 2", hunks)
	}
	if current, _ := a.diffState.CurrentHunk(); current != 1 {
		t.Errorf("the whole file opened at change %d, want the one being read", current)
	}
	if a.diffState.LineSelection || a.currentHunkActionStatus().reason == "" {
		t.Errorf("the whole file can still be staged by line or hunk")
	}
	if a.diffOptions.ContextLines != 3 {
		t.Errorf("the saved context lines changed to %d", a.diffOptions.ContextLines)
	}
	// Select changes says why it cannot act, rather than offering lines.
	a.toggleSelectionMode()
	settle("the reason", func() bool {
		return tt.HasText("Turn off Show whole file to stage or discard by hunk.")
	})
	if a.lineSelectionAvailable() {
		t.Error("the whole file offers lines to stage")
	}
	if out := os.Getenv("WHOLE_FILE_SHOT"); out != "" {
		f, _ := os.Create(out)
		png.Encode(f, tt.Image())
		f.Close()
	}

	if err := tt.Click("Show whole file"); err != nil {
		t.Fatal(err)
	}
	settle("the usual diff", func() bool { return loaded() && !strings.Contains(a.diffPatch, middle) })
	if !a.diffState.LineSelection || a.currentHunkActionStatus().reason != "" {
		t.Errorf("staging by line or hunk did not come back: %q", a.currentHunkActionStatus().reason)
	}

	// Choosing a number of context lines leaves the whole file too.
	a.toggleWholeFile()
	settle("the whole file again", loaded)
	a.cycleDiffContext()
	if a.diffWholeFile {
		t.Error("the context button left the whole file on")
	}

}

// Every page with a diff of its own offers the whole file.
func TestShowWholeFileOnEveryDiffPage(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	write := func() {
		if err := os.WriteFile(filepath.Join(dir, "long.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write()
	git("add", ".")
	git("commit", "-qm", "initial")
	lines[2] = "changed in a commit"
	write()
	git("commit", "-qam", "second")
	lines[55] = "changed for the stash"
	write()
	git("stash", "-q")
	lines[55] = "left uncommitted"
	write()

	shell, tt, updated := newLiveShell(t, repository.Opener{})
	var a *app
	settle := func(what string, done func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			updated.flushPending()
			redraw()
			tt.Frame()
			finishFrames(tt)
			if done() {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s: %q", what, tt.Texts())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	shell.openTab(dir)
	a = shell.activeApp()
	settle("the repository", func() bool { return a.state == stateReady })

	for _, page := range []struct {
		name  string
		tab   int
		open  func()
		patch func() string
	}{
		{"History", sectionHistory, nil, func() string { return a.commitDiffPatch }},
		{"Graph", sectionGraph, nil, func() string { return a.commitDiffPatch }},
		{"Branches", sectionBranches, nil, func() string { return a.branchCommitDiffPatch }},
		{"Stash", sectionStash, nil, func() string { return a.stashDiffPatch }},
		{"Worktrees", sectionWorktrees, nil, func() string { return a.worktreeChanges.diffPatch }},
		{"Compare commits", sectionCompare, func() {
			a.compare.from, a.compare.to = "HEAD~1", "HEAD"
			a.beginCompare()
		}, func() string { return a.compare.commits.diffPatch }},
		{"Compare files", sectionCompare, func() { a.compare.tab = compareTabFiles },
			func() string { return a.compare.diffPatch }},
		{"Changes", sectionChanges, nil, func() string { return a.diffPatch }},
	} {
		a.setWorkspaceTab(page.tab)
		if page.open != nil {
			page.open()
		}
		// line 30 is far from every change: only the whole file has it.
		middle := " line 30\n"
		settle(page.name+"'s diff", func() bool { return page.patch() != "" })
		if strings.Contains(page.patch(), middle) {
			t.Fatalf("%s: the usual diff already has the whole file", page.name)
		}
		if err := tt.Click("Show whole file"); err != nil {
			t.Fatalf("%s: %v: %q", page.name, err, tt.Texts())
		}
		settle(page.name+"'s whole file", func() bool { return strings.Contains(page.patch(), middle) })
		if err := tt.Click("Show whole file"); err != nil {
			t.Fatalf("%s: %v", page.name, err)
		}
		settle(page.name+"'s usual diff", func() bool {
			return page.patch() != "" && !strings.Contains(page.patch(), middle)
		})
		// The file's own menu offers it too.
		row, found := tt.Find("long.txt")
		if !found {
			t.Fatalf("%s lists no file: %q", page.name, tt.Texts())
		}
		tt.RightClickAt(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
		redraw()
		tt.Frame()
		item, found := tt.AccessByRole(ui.RoleMenuItem, "Show whole file")
		if !found {
			item, found = tt.AccessByRole(ui.RoleMenuItemCheckBox, "Show whole file")
		}
		if found {
			tt.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
		} else if err := tt.ChooseMenuItem("Show whole file"); err != nil {
			t.Fatalf("%s: the file's menu has no Show whole file: %v %q", page.name, err, tt.Texts())
		}
		settle(page.name+"'s whole file from the menu", func() bool { return strings.Contains(page.patch(), middle) })
		a.toggleWholeFile()
		settle(page.name+" off again", func() bool { return page.patch() != "" && !strings.Contains(page.patch(), middle) })
	}
}
