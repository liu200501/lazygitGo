package app

import (
	"os"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo/ui"
)

func TestWorkbenchLayout(t *testing.T) {
	a := newApp(fakeOpener{})
	w := newWorkbenchState(workbenchMemory{})
	a.workbench = w
	now := time.Now().Unix()
	for i, path := range []string{
		"/home/dev/work/Acme/Group/Night/gadget",
		"/home/dev/work/Tools/lazygitGo",
		"/home/dev/work/Acme/Group/Alpha/gadget",
		"/home/dev/work/Acme/Sample/gadget",
		"/home/dev/work/Suite/demo-app",
		"/home/dev/work/Tools/mygo",
		"/home/dev/work/Tools/notes",
		"/tmp/conflict-demo",
	} {
		branch := "main"
		if i == 0 {
			branch = "feature_alpha_research"
		}
		r := workbench.Repo{
			ID: path, Path: path,
			Worktrees: []workbench.Worktree{{
				Path: path, Branch: branch, Main: true,
				Status: workbench.Status{Changed: int32(6 - i%7), Untracked: 1, Stamp: workbench.Stamp{At: now}},
			}},
			Branches: []workbench.Branch{
				{Name: branch, Upstream: "origin/" + branch, Commit: now - 1200},
				{Name: "fix_1234567", Commit: now - 86400},
			},
		}
		if i == 1 {
			r.Worktrees[0].Status.Changed = 0
			r.Worktrees[0].Status.Untracked = 0
		}
		if i == 3 {
			r.Worktrees = append(r.Worktrees, workbench.Worktree{
				Path: path + "-wt", Branch: "fix_1234567",
				Status: workbench.Status{Changed: 2, Stamp: workbench.Stamp{At: now}},
			})
		}
		if i == 7 {
			r.Meta.Err = "Folder no longer exists"
			r.Worktrees = nil
			r.Branches = nil
		}
		r.Link()
		w.repos = append(w.repos, r)
	}
	w.rebuild()
	if w.qualifiers[w.repos[0].ID] != "Night" || w.qualifiers[w.repos[1].ID] != "" {
		t.Fatal(w.qualifiers)
	}
	a.settings.Theme = "Windows 98"
	tt := ui.NewTester(func() { newUI(); a.attachUI(); followSettings(func() *app { return a }); a.workbenchView() }, 1360, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	shot := func(name string) {
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "workbench-"+name, tt)
		}
	}
	shot("repos")
	heading, ok := tt.Find("Night/gadget")
	if !ok {
		t.Fatal("missing repository path")
	}
	toggle := func(point ui.Point, want int) {
		t.Helper()
		tt.ClickAt(point)
		tt.Frame()
		if len(w.nodes()) != want {
			t.Fatalf("single click at %v: got %v, want %d rows", point, kinds(w), want)
		}
	}
	toggle(heading.Center(), 10)
	arrow, ok := tt.Find("Open or close")
	if !ok {
		t.Fatal("missing chevron")
	}
	toggle(arrow.Center(), 8)
	toggle(heading.Center(), 10)
	shot("tree")
	if !tt.HasExactText("Folder no longer exists") {
		t.Fatal("missing folder status")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	// The filter dialog lists the result as the tree, worktrees or branches.
	filter := func(set func(d *wbFilterDraft)) {
		t.Helper()
		click("Filter")
		if !w.filterOpen {
			t.Fatal("the filter dialog did not open")
		}
		set(&w.filterDraft)
		click("Apply")
		if w.filterOpen {
			t.Fatal("applying the filters left the dialog open")
		}
	}
	filter(func(d *wbFilterDraft) { d.layout = "worktrees" })
	if w.mem.view != wbWorktree || len(w.nodes()) != 1 {
		t.Fatal("worktrees list")
	}
	if tt.HasExactText("Main checkout") {
		t.Fatal("a repository's own folder is not a worktree and must not be listed as one")
	}
	a.settings.Theme = "Tokyo Night"
	redraw()
	tt.Frame()
	shot("worktrees")
	filter(func(d *wbFilterDraft) { d.changes = "changed" })
	if len(w.nodes()) != 1 {
		t.Fatal("expected the one dirty linked worktree")
	}
	filter(func(d *wbFilterDraft) { *d = wbFilterDraft{wbFilters: wbFilters{layout: "branches"}} })
	shot("all-branches")
	filter(func(d *wbFilterDraft) { d.checkout = "not" })
	if len(w.nodes()) != 6 {
		t.Fatalf("expected unchecked branches, view %d filters %+v count %d", w.mem.view, w.mem.flt, len(w.nodes()))
	}
	tt.Resize(760, 620)
	tt.Frame()
	shot("branches")
	filter(func(d *wbFilterDraft) { *d = wbFilterDraft{} })
	if w.mem.view != 0 || len(w.nodes()) != 10 {
		t.Fatalf("restore expanded tree: %v", kinds(w))
	}
	var opened string
	a.openTab = func(path string, _ openPolicy) { opened = path }
	click("Search Workbench")
	tt.Type("alpha_research")
	tt.Frame()
	if len(w.results.Repos) != 1 || len(w.results.Worktrees) != 1 {
		t.Fatal("missing search results")
	}
	tt.Key(0, ui.KeyEnter)
	if opened != w.repos[0].Path {
		t.Fatalf("search opened %q", opened)
	}
	click("Clear search")
	click("Search Workbench")
	tt.Type("conflict-demo")
	tt.Frame()
	if len(w.nodes()) != 1 || w.currentKey().repo != "/tmp/conflict-demo" {
		t.Fatal("missing repository was not searchable")
	}
	// Both panes have a collapse button from the start. Shutting the details
	// gives the table the whole width and leaves a rail to open them again.
	tt.Resize(1360, 820)
	tt.Frame()
	click("Clear search")
	for _, label := range []string{"Collapse the list", "Collapse the details"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("%q is missing with no diff open", label)
		}
	}
	click("Collapse the details")
	tt.Frame()
	if !w.mem.infoShut {
		t.Fatal("the details did not shut")
	}
	if _, ok := tt.Find("Show the details"); !ok {
		t.Fatal("no rail to open the details again")
	}
	click("Show the details")
	tt.Frame()
	if w.mem.infoShut {
		t.Fatal("the details did not open again")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked: %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static: %v", e)
	}
}
