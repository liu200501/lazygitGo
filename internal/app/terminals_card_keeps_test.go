package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// What is written and not sent in a repository read for the card alone, or being
// done there, is not lost as the terminals go on to others, nor as it gets a tab.
func TestTerminalsCardKeepsWhatIsNotSent(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the default shell may not report its folder")
	}
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	s.opener = folderOpener{s.opener.(pathOpener)}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	var dirs []string
	for i := range cardFoldersKept + 3 {
		dir := filepath.Join(filepath.Dir(a.snapshot.Root), fmt.Sprintf("repo%d", i))
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
	}
	cd := func(dir string) *app {
		t.Helper()
		a.term.sessions[0].pane.Send([]byte("cd \"" + dir + "\"\r"))
		wait(dir, func() bool { return c.app != nil && samePath(c.app.snapshot.Root, dir) })
		return c.app
	}
	c.setOpen(true)
	written, idle := cd(dirs[0]), cd(dirs[1])
	if written.holdsWork() || idle.holdsWork() {
		t.Fatal("a repository just read has something to lose")
	}
	written.commitSummary, written.changeRequests.commentDraft = "half written", "a review"
	for _, dir := range dirs[2:] {
		cd(dir)
	}
	if c.tabOf(written) == nil || c.tabOf(idle) != nil {
		t.Fatalf("kept the written one %v, the idle one %v", c.tabOf(written) != nil, c.tabOf(idle) != nil)
	}
	s.openTab(dirs[0])
	wait("its tab", func() bool { return s.activeApp() == written && !written.cardOnly })
	if written.commitSummary != "half written" || written.changeRequests.commentDraft != "a review" {
		t.Errorf("the tab has %q and %q", written.commitSummary, written.changeRequests.commentDraft)
	}
}

func TestHoldsWork(t *testing.T) {
	for name, set := range map[string]func(a *app){
		"a commit message":           func(a *app) { a.commitBody = "why" },
		"a comment on another":       func(a *app) { a.changeRequests.drafts = map[string]requestDrafts{"7": {comment: "x"}} },
		"a review":                   func(a *app) { a.changeRequests.review.notes = []reviewNote{{id: 1}} },
		"a closed reply":             func(a *app) { a.changeRequests.putAway = map[string]string{"7": "x"} },
		"a request":                  func(a *app) { a.newRequest.text.title = "New" },
		"an answer to an issue":      func(a *app) { a.issues.comment = "x" },
		"an answer to another issue": func(a *app) { a.issues.drafts = map[int]string{7: "x"} },
		"an issue":                   func(a *app) { a.issues.newBody = "x" },
		"an action":                  func(a *app) { a.actionBusy = true },
		"a request being changed":    func(a *app) { a.changeRequests.mutationBusy = true },
		"a request's edited heading": func(a *app) { a.changeRequests.editor = requestEditor{open: true, edit: forge.RequestEdit{Title: "x"}} },
	} {
		a := &app{}
		if a.holdsWork() {
			t.Fatal("an app with nothing holds work")
		}
		if set(a); !a.holdsWork() {
			t.Errorf("%s would be lost", name)
		}
	}
	// Blank text, and a merge's message as Git wrote it, are nothing to keep.
	a := &app{}
	a.commitSummary, a.commitBody, a.mergeSeededText = "Merge branch 'x'", "", "Merge branch 'x'\n"
	a.issues.drafts = map[int]string{0: " "}
	if a.holdsWork() {
		t.Error("kept for nothing")
	}
}

// The buttons of the card's bar stay in a narrow window, and so does the tab
// that is chosen, between the pin and Fetch: the others scroll.
func TestTerminalsCardBarFitsANarrowWindow(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	c.setOpen(true)
	terminalsWait(t, tt, updated, "the card", a.cardFocused)
	for _, width := range []float32{900, 1100, 1280, 1900} {
		tt.Resize(width, 800)
		for _, section := range []int{sectionIssues, sectionChanges, sectionPullRequests} {
			c.show(section)
			for range 5 {
				redraw()
				updated.flushPending()
				tt.Frame()
				tt.Advance(300 * time.Millisecond)
			}
			hide, _ := tt.Find("Hide the folder panel")
			pin, _ := tt.Find("Keep this folder here")
			fetch, _ := tt.Find("Fetch")
			tab, ok := tt.Find("Show " + workspaceSections[section])
			if !ok || hide.W < 10 || hide.X+hide.W > width || pin.X < width-c.view.Bounds().W || tab.X < pin.X+pin.W || fetch.W < 10 || tab.X+tab.W > fetch.X {
				t.Errorf("at %v on %s: pin %+v, tab %+v, fetch %+v, close %+v", width, workspaceSections[section], pin, tab, fetch, hide)
			}
			cardShot(t, tt, fmt.Sprintf("card-bar-%v-%d", width, section))
		}
	}
}

// A shell opened from the card is on screen, also when the card is pinned to
// another repository than the terminals are of, or has their room.
func TestTerminalsCardShowsTheShellItOpens(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	s.opener = folderOpener{s.opener.(pathOpener)}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	base := filepath.Dir(a.snapshot.Root)
	dir, worktree := filepath.Join(base, "other"), filepath.Join(base, "worktree")
	for _, folder := range []string{filepath.Join(dir, ".git"), worktree} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.openTab(dir)
	wait("the other repository", func() bool { return s.activeApp().state == stateReady && samePath(s.activeApp().snapshot.Root, dir) })
	other := s.activeTab()
	s.showTerminals()
	c.pinned = other
	c.setOpen(true)
	wait("the pinned repository", func() bool { return c.app == other.app && s.terminals.target.app == a })
	c.setZoom(true)
	for shells := 1; shells <= 2; shells++ {
		other.app.openWorktreeTerminal(repository.Worktree{Path: worktree})
		wait("its shell", func() bool {
			return s.activeTab().isTerminals() && s.terminals.target == other && len(other.app.term.sessions) == shells && other.app.terminalFocused()
		})
		if c.zoom || c.app != other.app || other.app.term.panelOpen || len(a.term.sessions) != 1 {
			t.Fatalf("zoom %v, card moved %v, dock open %v", c.zoom, c.app != other.app, other.app.term.panelOpen)
		}
		// One ended as it starts may hold its folder for a while.
		wait("the shell to start", func() bool { pane := other.app.activeTerminal().pane; return pane != nil && pane.Text() != "" })
		if got := other.app.activeTerminal().startDir; !samePath(got, worktree) {
			t.Errorf("the shell started in %q", got)
		}
	}
}

// With no room for the tab a shell would belong to, none is started unseen.
func TestTerminalsCardStartsNoShellWithoutATab(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the default shell may not report its folder")
	}
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	s.opener = folderOpener{s.opener.(pathOpener)}
	dir := filepath.Join(filepath.Dir(a.snapshot.Root), "other")
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	c.setOpen(true)
	a.term.sessions[0].pane.Send([]byte("cd \"" + dir + "\"\r"))
	terminalsWait(t, tt, updated, "the folder", func() bool { return c.app != nil && c.app.cardOnly })
	folder := c.app
	for s.repositoryCount() < defaultRepositoryTabs {
		full := s.newTab(filepath.Join(dir, fmt.Sprint(len(s.tabs))))
		full.app.state, full.app.session = stateReady, a.session
		s.tabs = append(s.tabs, full)
	}
	folder.openWorktreeTerminal(repository.Worktree{Path: dir})
	terminalsWait(t, tt, updated, "the reason", func() bool { return tt.HasText("Tab limit reached") })
	if len(folder.term.sessions) != 0 || !folder.cardOnly || !s.activeTab().isTerminals() {
		t.Errorf("%d shells were started, in a tab %v", len(folder.term.sessions), !folder.cardOnly)
	}
}
