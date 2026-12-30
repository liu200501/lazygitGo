package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo/ui"
)

func TestWorkbenchTimelineRoundTrip(t *testing.T) {
	repo, linked := workbenchFixture(t)
	if err := os.WriteFile(filepath.Join(linked, "change.txt"), []byte("new line\n"), 0644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, linked, "add", "change.txt")
	workbenchGit(t, linked, "commit", "-q", "-m", "linked change")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	group := overviewDef{ID: "team", Name: "Team", Days: 7, LastSeen: 100, Repos: []overviewRepo{{Path: linked, Name: "Checkout", Color: "#123456"}}}
	if err := saveOverviewConfig(s.pathUserData, overviewConfig{Overviews: []overviewDef{group}}); err != nil {
		t.Fatal(err)
	}
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	t.Cleanup(a.stopWorkbench)
	a.opener = repository.Opener{}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("Repository group")
	click("My groups")
	click("Team")
	if w.groups.all || w.groups.started || w.groups.ctx != nil || len(w.byRepo) != 1 {
		t.Fatal("group should scope the list without starting timeline reads")
	}
	if r, ok := w.repoAt(w.currentKey().repo); !ok || r.Path != linked || r.DisplayName() != "Checkout" {
		t.Fatalf("saved checkout not selected: %+v", r)
	}
	tab, n := s.activeTab(), len(s.tabs)
	click("Timeline")
	o := a.overview
	if o != w.groups || w.visible || o.seenBefore != 100 || overviewRanges[o.rangeIdx] != 7 {
		t.Fatal("wrong timeline or saved period")
	}
	waitWorkbench(t, updated, tt, func() bool { return !o.anyLoading() })
	if len(o.commits) != 2 || o.commits[0].Repo != linked {
		t.Fatalf("timeline: %+v %+v", o.commits, o.repos[linked])
	}
	var row overviewCommit
	for _, r := range o.commits {
		if r.Commit.Subject == "linked change" {
			row = r
		}
	}
	click("Checkout " + row.Commit.ShortHash + " linked change")
	click("View diff")
	waitWorkbench(t, updated, tt, func() bool { return a.commitDiffState != nil || a.commitDiffError != "" || a.commitFilesError != "" })
	if w.cv == nil || w.cv.dir != linked || len(a.commitFiles) != 1 || a.commitFiles[0].Path != "change.txt" || a.commitDiffState == nil {
		t.Fatalf("wrong diff: %v %s %s", a.commitFiles, a.commitFilesError, a.commitDiffError)
	}
	waitWorkbench(t, updated, tt, func() bool { return o.detail != nil && !o.detail.loading })
	requireClean(t, tt)
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "workbench-timeline", tt)
	}
	click("Close diff")
	click("Reveal in Workbench")
	if a.overview != nil || o.ctx != nil || !w.visible || w.cv != nil || w.currentKey().kind != wbRepo {
		t.Fatal("failed to return to the repository")
	}
	s.showOverview(group.ID, overviewShow)
	if a.overview != o || s.activeTab() != tab || len(s.tabs) != n || tab.title() != "Workbench" {
		t.Fatal("legacy request created another tab")
	}
	s.activate(0)
	if o.ctx != nil || w.visible {
		t.Fatal("hidden timeline still running")
	}
	s.showWorkbench()
	if o.ctx == nil || w.visible {
		t.Fatal("returning activated wrong view")
	}
	saved := loadOverviewConfig(s.pathUserData)
	if got := saved.byID(group.ID); got == nil || got.Repos[0] != group.Repos[0] || got.LastSeen < group.LastSeen || got.Days != 7 {
		t.Fatalf("lost group metadata: %+v", got)
	}
}

func TestWorkbenchGroupMembershipAndSelection(t *testing.T) {
	repo, _ := workbenchFixture(t)
	second, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	t.Cleanup(a.stopWorkbench)
	a.addWorkbenchPaths(w, []string{second})
	for _, label := range []string{"Repository group", "New group"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	o := w.groups
	o.setup.name = "Team"
	o.setup.selected = map[string]bool{second: true}
	redraw()
	tt.Frame()
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.setup.open || o.all || len(o.followed()) != 1 || o.followed()[0].Path != second {
		t.Fatalf("create group: %+v", o.setup)
	}
	id := o.cur().ID
	a.selectWorkbenchGroup("")
	w.mem.query = "alpha"
	w.search()
	a.showTimeline([]string{repo})
	if len(o.followed()) != 1 || o.followed()[0].Path != repo {
		t.Fatal("selection leaked other repositories")
	}
	a.showTimeline(nil)
	if len(o.followed()) != 2 {
		t.Fatal("selection did not clear")
	}
	a.showRepositories("")
	if w.mem.query != "alpha" {
		t.Fatal("lost repository search")
	}
	a.selectWorkbenchGroup(id)
	a.removeWorkbenchPaths(w, []string{second})
	if len(o.followed()) != 0 || len(w.nodes()) != 0 {
		t.Fatal("group membership did not update")
	}
	if len(workbench.NewStore(s.pathUserData).LoadConfig().Repos) != 2 {
		t.Fatal("group removal removed a repository from Workbench")
	}
}

func TestWorkbenchHeaderStaysPutAcrossViews(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	s.showWorkbench()
	t.Cleanup(s.activeApp().stopWorkbench)
	bounds := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r
	}
	for _, width := range []int{1280, 800} {
		tt.Resize(float32(width), 800)
		tt.Frame()
		before := map[string]ui.Rect{}
		for _, label := range []string{"Workbench header", "Repository group"} {
			before[label] = bounds(label)
		}
		for _, view := range []string{"Timeline", "Repositories"} {
			if err := tt.Click(view); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if (s.activeApp().overview != nil) != (view == "Timeline") {
				t.Fatalf("did not switch to %s", view)
			}
			for label, want := range before {
				if got := bounds(label); got != want {
					t.Errorf("%dpx %s: %s moved from %v to %v", width, view, label, want, got)
				}
			}
		}
	}
}

func TestWorkbenchViewSwitchNamesOnlyTheShownView(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	s.showWorkbench()
	t.Cleanup(s.activeApp().stopWorkbench)
	tt.Resize(1280, 800)
	tt.Frame()
	width := func(label string) float32 {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r.W
	}
	// The shown view carries its name, so it is wider than the other, which is
	// its icon alone.
	if width("Repositories") <= width("Timeline")+20 {
		t.Fatalf("Repositories is shown but not named: %v against %v", width("Repositories"), width("Timeline"))
	}
	if err := tt.Click("Timeline"); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		tt.Frame()
	}
	if width("Timeline") <= width("Repositories")+20 {
		t.Fatalf("Timeline is shown but not named: %v against %v", width("Timeline"), width("Repositories"))
	}
}

// The user's own groups sit in a "My groups" submenu of the group menu: it is
// there from the start and dimmed until the user has made a group.
func TestWorkbenchMyGroupsSubmenuIsDimmedWithoutGroups(t *testing.T) {
	disabled := func(withGroup bool) bool {
		repo, _ := workbenchFixture(t)
		s, tt, updated := newShellTester(t, repository.Snapshot{})
		if withGroup {
			group := overviewDef{ID: "team", Name: "Team", Days: 7, Repos: []overviewRepo{{Path: repo}}}
			if err := saveOverviewConfig(s.pathUserData, overviewConfig{Overviews: []overviewDef{group}}); err != nil {
				t.Fatal(err)
			}
		}
		showTestWorkbench(t, s, tt, updated, repo)
		t.Cleanup(s.activeApp().stopWorkbench)
		if err := tt.Click("Repository group"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for _, info := range tt.AccessAll() {
			if info.Name == "My groups" {
				return info.Disabled
			}
		}
		t.Fatalf("no My groups item among %q", tt.Texts())
		return false
	}
	if !disabled(false) {
		t.Fatal("My groups is usable with no group made")
	}
	if disabled(true) {
		t.Fatal("My groups is dimmed although a group exists")
	}
}

// A row's menu keeps its many actions in submenus: the ways to open it, what to
// copy and what concerns the repository. The copy entries are not loose in it.
func TestWorkbenchRowMenuGroupsItsActionsInSubmenus(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	showTestWorkbench(t, s, tt, updated, repo)
	t.Cleanup(s.activeApp().stopWorkbench)
	s.activeApp().openTab = func(string, openPolicy) {}
	tt.Resize(1280, 460)
	tt.Frame()
	tt.RightClickAt(ui.Point{X: 150, Y: 189})
	tt.Frame()
	named := func(label string) bool {
		for _, info := range tt.AccessAll() {
			if info.Name == label {
				return true
			}
		}
		return false
	}
	for _, label := range []string{"Open in", "Copy", "Repository", "View timeline", "Remove from list"} {
		if !named(label) {
			t.Fatalf("the row's menu has no %q among %q", label, tt.Texts())
		}
	}
	for _, label := range []string{"Copy absolute path", "Pin to top", "Set nickname"} {
		if named(label) {
			t.Fatalf("%q is loose in the row's menu, not in a submenu", label)
		}
	}
}
