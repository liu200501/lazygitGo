package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// cardShell opens a repository with two changed files and a running shell, and
// goes to the Terminals page.
func cardShell(t *testing.T) (*shell, *ui.Tester, *updates, *tab) {
	t.Helper()
	data, root := keptTerminalFolders(t)
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("first\nsecond\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{Branch: "main", Files: []repository.File{
		{Path: "one.txt", Unstaged: true, Tracked: true, LinesAdded: 1},
		{Path: "two.txt", Unstaged: true, Tracked: true, LinesAdded: 2},
	}})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	openShellRepo(t, s, tt, updated, root)
	repo := s.activeTab()
	repo.app.openTerminal()
	terminalsWait(t, tt, updated, "the shell", func() bool {
		return len(repo.app.term.sessions) == 1 && repo.app.term.sessions[0].pane != nil
	})
	repo.app.setWorkspaceTab(sectionBranches)
	s.showTerminals()
	terminalsWait(t, tt, updated, "the shell to have the keyboard", repo.app.terminalFocused)
	return s, tt, updated, repo
}

func cardShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, name, tt)
	}
}

func TestTerminalsCardShowsChangesAndEditor(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if c.app != nil || a.onCard != nil {
		t.Fatal("the card is open before it was asked for")
	}
	if !tt.HasText("Files & Changes") {
		t.Fatal("the button does not say what it opens")
	}
	cardShot(t, tt, "card-closed")
	// What closes terminals asks first, also beside the card.
	closes := func(name string) {
		t.Helper()
		click(name)
		wait("the question of "+name, func() bool { return tt.HasText("Cancel") })
		if len(a.term.sessions) != 1 {
			t.Fatalf("%s did not wait for the answer", name)
		}
		cardShot(t, tt, "card-close-tab")
		click("Cancel")
		wait("the question to go", func() bool { return !tt.HasText("Cancel") })
	}
	closes("Kill all terminals")
	click("Show the folder panel")
	wait("Changes with the keyboard", func() bool { return a.cardFocused() && a.workspaceTab == sectionChanges })
	if !tt.HasText("two.txt") || !tt.HasText("New terminal tab") && a.term.sessions[0].pane == nil {
		t.Fatal("Changes are not beside the terminal")
	}
	if _, shown := tt.Find("Kill all terminals"); shown {
		t.Fatal("the button that kills all terminals is beside the open card")
	}
	closes("Close terminal tab 1")
	// The bar shows the CPU and memory, until they are hidden.
	resourceUsage.Set(&resourceSnapshot{HaveCPU: true, CPUPercent: 3, RSSBytes: 300 << 20})
	t.Cleanup(func() { resourceUsage.Set(nil) })
	wait("the CPU and memory", func() bool { return tt.HasText(resourceUsageText(*resourceUsage.Peek())) && !resourceReadoutOff() })
	cardShot(t, tt, "card-changes")
	if _, shown := tt.Find("Configure language servers"); shown {
		t.Fatal("Changes have language servers in the bar under them")
	}
	cardShot(t, tt, "card-status")
	a.settings.CardUsageHidden = true
	a.settingsChanged()
	wait("them to be hidden", func() bool {
		return !tt.HasText(resourceUsageText(*resourceUsage.Peek())) && resourceReadoutOff() && s.settings.CardUsageHidden
	})
	a.settings.CardUsageHidden = false
	a.settingsChanged()

	// The digits stay with the card, and Ctrl+` goes back to the shell.
	tt.Key(0, ui.Key3)
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	wait("the shell to have the keyboard back", a.terminalFocused)
	if a.workspaceTab != sectionChanges || !s.activeTab().isTerminals() {
		t.Fatal("a digit left the card")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyG)
	wait("the card by its key", a.cardFocused)

	// The other tab opens the file on show, and turns back to it.
	a.revealChangedFile("two.txt")
	click("Show Editor")
	wait("the file in the Editor", func() bool { return a.workspaceTab == sectionCode && a.code.active == "two.txt" })
	for _, name := range []string{"Copy repository path", "Documentation", "Command log"} {
		if _, shown := tt.Find(name); !shown {
			t.Fatalf("the bar under the card has no %q", name)
		}
	}
	for _, name := range []string{"Toggle terminal", "Activity & recovery", "Keyboard shortcuts"} {
		if _, shown := tt.Find(name); shown {
			t.Fatalf("the bar under the card has %q", name)
		}
	}
	click("Command log")
	wait("the command log", func() bool { return a.commandLogOpen && s.activeApp().modalOpen() })
	tt.Key(0, ui.KeyEscape)
	wait("the command log to close", func() bool { return !a.commandLogOpen })
	wait("its language servers", func() bool {
		_, set := tt.Find(tr("Language servers"))
		_, unset := tt.Find(tr("Configure language servers"))
		return set || unset
	})
	cardShot(t, tt, "card-editor")
	// A temporary file has its language to choose, in a dialog over the page.
	a.newUntitledCodeFile()
	wait("the temporary file", a.codeLanguageModeShown)
	cardShot(t, tt, "card-temporary")
	click("Select Language Mode")
	wait("the languages", func() bool {
		return a.code.languagePicker.open && tt.HasText("Plain Text")
	})
	cardShot(t, tt, "card-language")
	tt.Type("markdown")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	wait("the language", func() bool {
		return !a.code.languagePicker.open && codeLanguageModeName(a.activeCodeDocument()) == "Markdown" && tt.HasText("Markdown")
	})
	a.openGitFileInBuiltInEditor(a.snapshot.Root, "two.txt")
	wait("the file again", func() bool { return a.code.active == "two.txt" })
	// Its settings open over the page too.
	a.openSettingsSection(settingsPageLSP)
	redraw()
	wait("the settings", func() bool { _, shown := tt.Find("Close settings"); return shown && s.activeApp().modalOpen() })
	a.closeSettings()
	a.openGitFileInBuiltInEditor(a.snapshot.Root, "one.txt")
	wait("the other file", func() bool { return a.code.active == "one.txt" })
	click("Show Changes")
	wait("its changes", func() bool {
		change, ok := a.selectedChange()
		return a.workspaceTab == sectionChanges && ok && change.file.Path == "one.txt"
	})

	// Enlarged, the terminals fold to a strip; Escape brings them back.
	click("Enlarge for review")
	wait("the enlarged card", func() bool { return c.zoom && s.terminals.railCollapsed && a.cardFocused() })
	if !a.diffSplit {
		a.toggleDiffLayout()
	}
	wait("the diff side by side", func() bool { return a.diffState != nil && a.diffState.Layout == editor.DiffSplit })
	cardShot(t, tt, "card-review")
	tt.Key(0, ui.KeyEscape)
	wait("the terminals", func() bool { return !c.zoom && !s.terminals.railCollapsed })
	tt.Key(0, ui.KeyEscape)
	wait("the shell after Escape", a.terminalFocused)

	// Collapsed, the terminals alone fold, and their strip brings them back.
	click("Collapse the terminals")
	wait("the terminals folded", func() bool {
		_, strip := tt.Find("Back to the terminal")
		return a.cardFocused() && !s.terminals.railCollapsed && strip
	})
	cardShot(t, tt, "card-folded")
	// Folded too, the lists have the same button at the same height.
	click("Collapse the list")
	wait("both folded", func() bool {
		list, lists := tt.Find("Expand the list")
		back, strip := tt.Find("Back to the terminal")
		return lists && strip && list.Y == back.Y && list.H == back.H && list.W == back.W
	})
	cardShot(t, tt, "both-folded")
	click("Expand the list")
	wait("the lists again", func() bool { return !s.terminals.railCollapsed })
	entry := s.terminals.shellEntries()[0]
	if s.looksAt(entry) {
		t.Fatal("a folded terminal counts as looked at")
	}
	s.terminals.showAgent(entry.key)
	wait("the terminal chosen in the list", func() bool { return !c.folded && a.terminalFocused() })
	click("Collapse the terminals")
	wait("the terminals folded again", a.cardFocused)
	click("Back to the terminal")
	wait("the shell unfolded", a.terminalFocused)

	// Left for its own tab by hand, the repository is where it was.
	s.activateTab(repo)
	wait("the repository's tab", func() bool { return a.onCard == nil && a.workspaceTab == sectionBranches })
	s.showTerminals()
	wait("the card again", func() bool { return a.onCard != nil && a.workspaceTab == sectionChanges })

	// Opened there by the button, it stays on Changes, with a way back.
	click("Open in its own tab")
	wait("Changes in the tab", func() bool { return s.activeTab() == repo && a.onCard == nil && a.workspaceTab == sectionChanges })
	cardShot(t, tt, "card-tab")
	click("Back to the terminal")
	wait("the Terminals page", func() bool { return s.activeTab().isTerminals() && a.onCard != nil })
	click("Hide the folder panel")
	wait("the card to close", func() bool { return a.onCard == nil && a.workspaceTab == sectionChanges && a.terminalFocused() })
}

// A question asked in the card shows over the page, and its keys answer it.
func TestTerminalsCardAsksOverThePage(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	a := repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	s.terminals.card.setOpen(true)
	wait("the card", a.cardFocused)
	a.selectedFile = changeRowIndex(a.changeRows, "one.txt", false)
	a.confirmDiscardSelected()
	redraw()
	tt.Frame()
	if a.confirm == nil || !tt.HasText(tr(a.confirm.title)) || !s.activeApp().modalOpen() {
		t.Fatal("the question is not on the page")
	}
	tt.Key(0, ui.KeyEscape)
	wait("the question to go", func() bool { return a.confirm == nil })

	// Settings changed in the card hold on the page, and the other way round.
	page := s.activeApp()
	a.toggleDiffLayout()
	if page.settings.DiffSplit != a.settings.DiffSplit || s.settings.DiffSplit != a.settings.DiffSplit {
		t.Fatal("the page did not take the diff's layout")
	}
	page.settings.DiffWrap = !page.settings.DiffWrap
	page.saveSettings()
	if a.diffWrap != page.settings.DiffWrap {
		t.Fatal("the card did not take a setting of the page")
	}

	// Another section chosen in the card is on the repository's own tab.
	a.setWorkspaceTab(sectionSubmodules)
	wait("the repository's tab", func() bool { return s.activeTab() == repo && a.onCard == nil && a.workspaceTab == sectionSubmodules })
}

func TestTerminalsCardStaysOnAPinnedRepository(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	c.setOpen(true)
	terminalsWait(t, tt, updated, "the card", a.cardFocused)
	if err := tt.Click("Keep this folder here"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Show terminals of Workspace"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "General with the card kept", func() bool {
		return s.terminals.target != nil && s.terminals.target.app.term.free && a.onCard != nil && tt.HasText("two.txt")
	})
	cardShot(t, tt, "card-pinned")
	if err := tt.Click("Follow the terminals"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "the folder of General", func() bool {
		return a.onCard == nil && c.app != nil && c.app.cardOnly
	})
}

// A file named in a shell opens in the card, whose keys and reads are those of
// a page in front.
func TestTerminalsCardOpensAFileOfTheShell(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	a := repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	if a.repositoryWatchActive() {
		t.Fatal("a repository that is not on screen is watched")
	}
	a.openBuiltInEditor(filepath.Join(a.snapshot.Root, "one.txt"), 2)
	wait("the file in the card", func() bool {
		return a.onCard != nil && a.workspaceTab == sectionCode && a.code.active == "one.txt" && a.cardFocused()
	})
	if !s.activeTab().isTerminals() || !a.repositoryWatchActive() {
		t.Fatal("the page was left, or the card is not kept current")
	}
	tt.Key(ui.Cmd, ui.KeyW)
	wait("the file to close", func() bool { return a.code.active == "" })
	if !s.activeTab().isTerminals() {
		t.Fatal("closing a file closed the page")
	}

	// A middle click on a changed file leads to the repository's own tab.
	s.terminals.card.show(sectionChanges)
	wait("the changes", func() bool { return tt.HasText("two.txt") })
	at, ok := tt.Find("two.txt")
	if !ok {
		t.Fatal("two.txt is not listed")
	}
	middle := ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2}
	tt.PressButton(middle, middleButton, 1)
	tt.ReleaseButton(middle, middleButton)
	wait("the repository's tab", func() bool {
		change, ok := a.selectedChange()
		return s.activeTab() == repo && a.workspaceTab == sectionChanges && ok && change.file.Path == "two.txt"
	})
}

// folderOpener opens the folders that hold a .git.
type folderOpener struct{ pathOpener }

func (o folderOpener) Open(ctx context.Context, path string) (repository.Session, error) {
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		return nil, repository.ErrNotRepository
	}
	return o.pathOpener.Open(ctx, path)
}

// The card goes where the shell goes, to repositories and folders without a
// tab too, and leaves the strip and the recent list alone.
func TestTerminalsCardFollowsTheFolderOfTheShell(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the default shell may not report its folder")
	}
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	s.opener = folderOpener{s.opener.(pathOpener)}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	base := filepath.Dir(a.snapshot.Root)
	other, plain := filepath.Join(base, "other"), filepath.Join(base, "plain")
	for _, dir := range []string{filepath.Join(other, ".git"), filepath.Join(other, "sub"), filepath.Join(plain, "inner")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{filepath.Join(plain, "notes.md"), filepath.Join(plain, "inner", "deep.txt")} {
		if err := os.WriteFile(file, []byte("text\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cd := func(dir string) { a.term.sessions[0].pane.Send([]byte("cd \"" + dir + "\"\r")) }
	c.setOpen(true)
	wait("the shell's own repository", func() bool { return c.app == a })
	tabs := len(s.tabs)

	cd(filepath.Join(other, "sub"))
	wait("the other repository", func() bool {
		return c.app != nil && c.app != a && samePath(c.app.snapshot.Root, other) && tt.HasText("two.txt")
	})
	if a.onCard != nil || a.workspaceTab != sectionBranches || len(s.tabs) != tabs {
		t.Fatal("the repository was not given back, or a tab was opened")
	}
	if code := &c.app.code; code.filesLoaded || code.filesLoading || code.searchIndexWanted || c.app.worktreeStatuses != nil {
		t.Fatal("a tab that was not chosen was loaded")
	}
	cd(plain)
	wait("the files of a plain folder", func() bool {
		return c.app != nil && c.app.editorOnlyWorkspace() && tt.HasText("notes.md") && tt.HasText("inner")
	})
	cardShot(t, tt, "card-folder")
	for _, recent := range loadRecentRepositories(s.pathUserData) {
		if samePath(recent.Path, other) || samePath(recent.Path, plain) {
			t.Fatalf("%s is remembered as opened", recent.Path)
		}
	}
	// Its button makes a tab of it, with a way back.
	folder := c.app
	if err := tt.Click("Open in its own tab"); err != nil {
		t.Fatal(err)
	}
	wait("the folder's tab", func() bool { return s.activeApp() == folder && !folder.cardOnly && len(s.tabs) == tabs+1 })
	s.showTerminals()
	wait("the same folder in the card", func() bool { return c.app == folder && folder.onCard != nil })

	// Opened by itself, the other repository has one tab and is not kept twice.
	s.openTab(other)
	wait("its tab", func() bool { return s.activeApp().state == stateReady && samePath(s.activeApp().snapshot.Root, other) })
	if len(c.folders) != 0 {
		t.Fatalf("%d folders are still read behind the card", len(c.folders))
	}
	cd(a.snapshot.Root)
	s.showTerminals()
	wait("the first repository again", func() bool { return c.app == a })
}

func TestHomeFoldersAreListedAsTheyAreOpened(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	if !listsLazily(home) || !listsLazily(filepath.Dir(home)) || listsLazily(filepath.Join(home, "project")) {
		t.Fatal("the wrong folders are listed lazily")
	}
}

// General's shell starts in the home folder, which the card lists as folders
// are opened. A file it names opens there too.
func TestTerminalsCardListsTheHomeFolderOfGeneral(t *testing.T) {
	home, err := os.MkdirTemp("", "home")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Its shells may still write their history there as they end.
		for end := time.Now().Add(15 * time.Second); os.RemoveAll(home) != nil && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
	})
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "Documents", "letters"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"todo.txt", filepath.Join("Documents", "plan.md")} {
		if err := os.WriteFile(filepath.Join(home, file), []byte("one\ntwo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, tt, updated, _ := cardShell(t)
	c := &s.terminals.card
	s.opener = folderOpener{s.opener.(pathOpener)}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	if err := tt.Click("Show terminals of Workspace"); err != nil {
		t.Fatal(err)
	}
	c.setOpen(true)
	wait("the home folder", func() bool {
		return c.app != nil && c.app.code.lazy && tt.HasText("todo.txt") && tt.HasText("Documents")
	})
	if tt.HasText("plan.md") {
		t.Fatal("a folder that is closed was read")
	}
	if err := tt.Click("Documents"); err != nil {
		t.Fatal(err)
	}
	wait("what is in the folder", func() bool { return tt.HasText("plan.md") && tt.HasText("letters") })
	cardShot(t, tt, "card-home")
	c.setOpen(false)
	wait("a button that speaks of files alone", func() bool { return tt.HasText("Files") && !tt.HasText("Files & Changes") })
	cardShot(t, tt, "card-home-closed")
	c.setOpen(true)
	wait("the home folder again", func() bool { return c.app != nil && c.app.code.lazy })

	general := s.terminals.target.app
	general.openBuiltInEditor(filepath.Join(home, "Documents", "plan.md"), 2)
	wait("the file", func() bool { return c.app.code.active == "Documents/plan.md" && c.app.cardFocused() })
	if !s.activeTab().isTerminals() {
		t.Fatal("the page was left")
	}
	if c.app.codeSearchIndexDirectory() != "" {
		t.Fatal("the home folder is indexed")
	}
}

// Worktrees are read once their tab is chosen, and no longer once it is left.
func TestTerminalsCardReadsWorktreesWhenChosen(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	tree := []repository.Worktree{
		{Name: "main-tree", Path: a.snapshot.Root, Branch: "main", Head: "aaaa", Current: true},
		{Name: "feature-tree", Path: filepath.Join(filepath.Dir(a.snapshot.Root), "feature-tree"), Branch: "feature", Head: "bbbb"},
	}
	a.snapshot.Worktrees = tree
	c.setOpen(true)
	wait("Changes", func() bool { return a.cardFocused() && a.workspaceTab == sectionChanges })
	if a.worktreeStatuses != nil || tt.HasText("feature-tree") {
		t.Fatal("the worktrees were read before their tab was chosen")
	}
	// So is the Graph, whose reads wait for its tab.
	a.graphFilter.stale = false
	a.runCommitFilterMode(sectionGraph, "", false)
	if a.graphFilter.loading || !a.graphFilter.stale {
		t.Fatal("the graph was read before its tab was chosen")
	}
	if err := tt.Click("Show Graph"); err != nil {
		t.Fatal(err)
	}
	wait("the graph", func() bool {
		return a.workspaceTab == sectionGraph && !a.graphFilter.stale && !a.graphFilter.loading && a.cardFocused()
	})
	cardShot(t, tt, "card-graph")
	// The switch turns to the plain list and back within the card, whose tab
	// comes back in the mode it was left in.
	if err := tt.Click("Show commits"); err != nil {
		t.Fatal(err)
	}
	wait("the plain list", func() bool { return a.workspaceTab == sectionHistory && !a.historyFilter.stale && c.app == a })
	cardShot(t, tt, "card-commits")
	c.show(sectionChanges)
	c.show(sectionGraph)
	wait("the plain list again", func() bool { return a.workspaceTab == sectionHistory && a.cardFocused() })
	if err := tt.Click("Show graph"); err != nil {
		t.Fatal(err)
	}
	wait("the graph again", func() bool { return a.workspaceTab == sectionGraph && s.activeTab().isTerminals() })
	a.toggleMaximizeGraph()
	ended := false
	a.graphFilter.loading, a.graphFilter.cancel = true, func() { ended = true }
	c.show(sectionChanges)
	if !ended || a.graphFilter.loading || !a.graphFilter.stale || a.graphMax.on {
		t.Fatal("the graph is still read, or maximized, after its tab was left")
	}
	// Branches read their commits then too, and beside the terminal still.
	if a.branchCommitsBranch != "" || a.branchPage.ctx != nil {
		t.Fatal("the branches were read before their tab was chosen")
	}
	if err := tt.Click("Show Branches"); err != nil {
		t.Fatal(err)
	}
	wait("the branches' page", func() bool { return a.workspaceTab == sectionBranches && !a.sectionReading(sectionBranches) })
	a.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "feature"}}
	a.selectedBranch = 0
	a.snapshotSeq++ // the lists are of a snapshot
	redraw()
	wait("the branches", func() bool {
		return a.workspaceTab == sectionBranches && a.branchPage.ctx != nil && a.cardFocused()
	})
	cardShot(t, tt, "card-branches")
	reads := a.branchPage.ctx
	if err := tt.Click("Show Worktrees"); err != nil {
		t.Fatal(err)
	}
	if reads.Err() == nil {
		t.Fatal("the branches are still read")
	}
	// Showing the page reads the repository again, which here has no worktrees.
	wait("the page", func() bool { return a.workspaceTab == sectionWorktrees && len(a.snapshot.Worktrees) == 0 })
	a.snapshot.Worktrees = tree
	redraw()
	wait("the worktrees", func() bool {
		return a.workspaceTab == sectionWorktrees && tt.HasText("feature-tree") && a.cardFocused()
	})
	if !s.activeTab().isTerminals() {
		t.Fatal("the page was left")
	}
	cardShot(t, tt, "card-worktrees")
	c.turn(1)
	wait("the next tab", func() bool { return a.workspaceTab == sectionStash })
	if a.worktreeStatuses != nil {
		t.Fatal("the worktrees are still read")
	}
	c.turn(-1)
	wait("the tab before", func() bool { return a.workspaceTab == sectionWorktrees })
	// Past the last tab is the first, and the other way round.
	c.show(sectionIssues)
	c.turn(1)
	wait("the first tab", func() bool { return a.workspaceTab == sectionChanges })
	c.turn(-1)
	wait("the last tab", func() bool { return a.workspaceTab == sectionIssues })
	c.setOpen(false)
	wait("the section it had", func() bool { return a.workspaceTab == sectionBranches })
}

// The Editor in the card starts the language server of the file opened in it,
// as the repository's own tab does; reading a diff starts none.
func TestTerminalsCardStartsLanguageServers(t *testing.T) {
	started := make(chan string, 4)
	stubLanguageServerConnection(t, func(launch languageServerLaunch) (languageServerConnection, error) {
		started <- launch.Root
		return nil, errors.New("only asked")
	})
	_, tt, updated, repo := cardShell(t)
	a := repo.app
	if err := os.WriteFile(filepath.Join(a.snapshot.Root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Show the folder panel"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "Changes", func() bool { return a.cardFocused() && a.workspaceTab == sectionChanges })
	if len(started) != 0 {
		t.Fatal("Changes started a language server")
	}
	if err := tt.Click("Show Editor"); err != nil {
		t.Fatal(err)
	}
	a.openCodeFile("main.go", 1)
	redraw()
	terminalsWait(t, tt, updated, "gopls", func() bool { return len(started) > 0 })
	if root := <-started; root != a.snapshot.Root {
		t.Fatalf("gopls started in %q", root)
	}
}
