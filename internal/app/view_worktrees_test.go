package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestOpenWorktreePreservesRemoteWorkspace(t *testing.T) {
	a := &app{location: workspace.Location{Kind: workspace.SSH, ProfileID: "prod", Root: "/srv/main"}}
	var opened string
	a.claimOpen = func(path string) bool {
		opened = path
		return true
	}

	a.openWorktree(repository.Worktree{Path: "/srv/feature"})

	if opened != "ssh://prod/srv/feature" {
		t.Fatalf("opened worktree = %q, want ssh://prod/srv/feature", opened)
	}
}

func TestOpenWorktreeInNewTabPreservesRemoteWorkspace(t *testing.T) {
	a := &app{location: workspace.Location{Kind: workspace.SSH, ProfileID: "prod", Root: "/srv/main"}}
	var opened string
	a.openTab = func(path string, _ openPolicy) { opened = path }
	a.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/srv/feature"}}
	a.selectedWorktree = 0

	a.openSelectedWorktreeInTab()

	if opened != "ssh://prod/srv/feature" {
		t.Fatalf("new-tab worktree = %q, want ssh://prod/srv/feature", opened)
	}
	if a.path != "" {
		t.Fatalf("new-tab action replaced the current page path with %q", a.path)
	}
}

func TestWorktreeOpenPathLeavesLocalPathUnchanged(t *testing.T) {
	a := &app{location: workspace.Location{Kind: workspace.Local, Root: "/work/main"}}
	const worktreePath = "relative/../feature"
	if got := a.worktreeOpenPath(worktreePath); got != worktreePath {
		t.Fatalf("local worktree path = %q, want unchanged %q", got, worktreePath)
	}
}

func TestWorktreeNewTabActionsUseSelectedExplicitTarget(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionWorktrees
	h.app.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature"}}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	opened := ""
	h.app.openTab = func(path string, _ openPolicy) { opened = path }
	h.refresh()

	// "Open worktree" opens the worktree in a new tab, or focuses its tab.
	if err := h.tester.Click("Open worktree"); err != nil {
		t.Fatal(err)
	}
	if opened != "/work/feature" || h.app.path != "/work/project" {
		t.Fatalf("toolbar opened %q and current page is %q", opened, h.app.path)
	}

	h.rightClick(t, "feature")
	h.requireMenuLabels(t, "Open worktree")
	opened = ""
	h.chooseMenuItem(t, "Open worktree")
	if opened != "/work/feature" {
		t.Fatalf("row menu opened %q, want the selected worktree", opened)
	}
}

func TestWorktreeMaintenanceActionsReachSession(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionWorktrees
	h.app.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature"}}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	h.app.openTab = func(string, openPolicy) {}
	h.refresh()
	// The repository-wide upkeep lives in the row menu, beside the worktree's
	// own actions, rather than as toolbar buttons.
	h.rightClick(t, "feature")
	h.requireMenuLabels(t, "New temporary worktree", "Repair worktree metadata", "Prune stale worktree records")
	h.press(t, ui.KeyEscape)
	h.refresh()
	if _, found := h.tester.Find("Open worktree"); !found {
		t.Fatalf("the Open worktree button is missing from %q", h.tester.Texts())
	}
	for _, label := range []string{
		"Open worktree in editor", "Open worktree terminal", "Compare worktree",
		"Move worktree", "Lock worktree", "Remove worktree",
	} {
		bounds, found := h.tester.Find(label)
		if !found {
			t.Fatalf("worktree icon action %q is missing from %q", label, h.tester.Texts())
		}
		if bounds.W > 40 || bounds.H > 30 {
			t.Fatalf("worktree action %q is not a compact icon button: bounds=%+v", label, bounds)
		}
	}

	h.app.toggleSelectedWorktreeLock()
	if !h.app.showWorktreeLockForm {
		t.Fatal("locking did not open its reason form")
	}
	h.app.beginLockWorktree()
	h.waitFor(t, "worktree lock", func() bool {
		return calls.has("lock-worktree:/work/feature:lazygitGo") && !h.app.actionBusy
	})

	h.app.repairWorktrees()
	if !h.app.showWorktreeRepairForm {
		t.Fatal("repair did not open its path form")
	}
	h.app.beginRepairWorktrees()
	h.waitFor(t, "worktree repair", func() bool { return calls.has("repair-worktrees") && !h.app.actionBusy })

	h.app.confirmPruneWorktrees()
	h.waitFor(t, "worktree prune preview", func() bool { return !h.app.worktreePruneLoading })
	h.app.beginPruneWorktrees()
	if h.app.confirm == nil || !h.app.confirm.destructive || h.app.confirm.confirmLabel != "Prune" {
		t.Fatal("prune did not require its explicit destructive confirmation")
	}
	if calls.has("prune-worktrees") {
		t.Fatal("prune ran before confirmation")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "worktree prune", func() bool { return calls.has("prune-worktrees") && !h.app.actionBusy })

	h.app.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature"}}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	h.app.confirmDeleteSelectedWorktree()
	if h.app.confirm == nil || !h.app.confirm.destructive || h.app.confirm.confirmLabel != "Remove" {
		t.Fatal("remove did not require its explicit destructive confirmation")
	}
	h.app.cancelConfirm()
	if calls.has("delete-worktree:/work/feature:false") {
		t.Fatal("canceling worktree removal still deleted the worktree")
	}
	h.app.confirmForceDeleteSelectedWorktree()
	if h.app.confirm == nil || h.app.confirm.confirmLabel != "Force remove" {
		t.Fatal("force remove did not require its explicit confirmation")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "forced worktree removal", func() bool {
		return calls.has("delete-worktree:/work/feature:true") && !h.app.actionBusy
	})
}

func TestLockedAndPrunableWorktreeStateIsVisible(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionWorktrees
	h.app.snapshot.Worktrees = []repository.Worktree{{
		Name: "archive", Path: "/media/archive", Branch: "archive",
		Locked: true, LockReason: "External drive", Prunable: true, PruneReason: "gitdir is missing",
	}}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	h.refresh()
	for _, label := range []string{"Locked", "Stale", "Locked: External drive", "Prunable: gitdir is missing", "Unlock"} {
		if !h.tester.HasText(label) {
			t.Fatalf("worktree state %q is missing from %q", label, h.tester.Texts())
		}
	}

	h.app.toggleSelectedWorktreeLock()
	h.waitFor(t, "worktree unlock", func() bool {
		return calls.has("unlock-worktree:/media/archive") && !h.app.actionBusy
	})
}

func TestWorktreeRowsKeepOneLineForLongNamesAndBranches(t *testing.T) {
	for _, width := range []int{900, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			h, _ := menuTestAppWithCalls(t)
			h.app.workspaceTab = sectionWorktrees
			h.app.filePaneWidth = 300
			h.app.snapshot.Worktrees = []repository.Worktree{
				{Name: "short", Path: "/work/short", Branch: "main"},
				{Name: "dyson-link-mp-2", Path: "/work/dyson-link-mp-2", Branch: "feature/WMP-14622-ship-ticket-with-worktrees-and-many-more-words", Current: true},
				{Name: strings.Repeat("long-worktree-name-", 6), Path: "/work/long-worktree", Branch: strings.Repeat("feature/long-branch-name-", 5)},
				{Name: "locked-worktree-with-a-long-name", Path: "/work/locked-worktree", Branch: "feature/long-branch-with-status", Locked: true, Prunable: true, Modified: 12, Ahead: 3, Behind: 2},
			}
			h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
			h.tester.Resize(float32(width), float32(760))
			h.refresh()
			var rowHeight float32
			for _, tree := range h.app.snapshot.Worktrees {
				row, ok := h.tester.AccessByRole(ui.RoleListItem, tree.Name)
				if !ok {
					t.Fatalf("missing worktree row %q", tree.Name)
				}
				if rowHeight == 0 {
					rowHeight = row.Bounds.H
				}
				if row.Bounds.H != rowHeight {
					t.Fatalf("%q wrapped: height=%v, short row=%v", tree.Name, row.Bounds.H, rowHeight)
				}
			}
			target := h.app.snapshot.Worktrees[1]
			row, _ := h.tester.AccessByRole(ui.RoleListItem, target.Name)
			h.tester.MoveTo(ui.Point{X: row.Bounds.X + 5, Y: row.Bounds.Y + row.Bounds.H/2})
			h.refresh()
			hovered, _ := h.tester.AccessByRole(ui.RoleListItem, target.Name)
			if hovered.Bounds.H != rowHeight {
				t.Fatal("hover changed the worktree row height")
			}
			if err := h.tester.Click(target.Name); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			selected, _ := h.tester.AccessByRole(ui.RoleListItem, target.Name)
			if selected.Bounds.H != rowHeight || h.app.selectedWorktree != 1 {
				t.Fatal("selecting a long worktree changed its height or selected the wrong target")
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, fmt.Sprintf("worktree-single-line-%d", width), h.tester)
			}
		})
	}
}

// The lock and move dialogs take Enter in their field, as their buttons do.
func TestWorktreeLockAndMoveFormsTakeEnter(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionWorktrees
	h.app.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature"}}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	h.refresh()

	h.app.toggleSelectedWorktreeLock()
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "lock by Enter", func() bool {
		return calls.has("lock-worktree:/work/feature:lazygitGo") && !h.app.actionBusy
	})
}

// The detail of a worktree says how much disk its folder takes, measured off the
// UI loop and shown once known.
func TestWorktreeDetailShowsItsDiskSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), make([]byte, 3000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.bin"), make([]byte, 2500), 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionWorktrees
	h.app.snapshot.Worktrees = []repository.Worktree{
		{Name: "root", Path: t.TempDir(), Branch: "main", Main: true, Modified: 3},
		{Name: "wt", Path: dir, Branch: "feature/x", Current: true},
	}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 1, 1
	h.tester.Resize(1280, 760)
	h.refresh()
	h.waitFor(t, "the worktree size", func() bool {
		h.refresh()
		return slices.Contains(h.tester.Texts(), "5.5 kB")
	})
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "worktree-size", h.tester)
	}
}

// The main worktree heads the list wherever it comes in the repository's own
// order, and the others keep theirs.
func TestWorktreeListKeepsTheMainWorktreeFirst(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.Worktrees = []repository.Worktree{
		{Name: "a", Path: "/work/a", Branch: "a"},
		{Name: "b", Path: "/work/b", Branch: "b"},
		{Name: "root", Path: "/work/root", Branch: "main", Main: true},
		{Name: "c", Path: "/work/c", Branch: "c"},
	}
	got := h.app.visibleWorktrees()
	if !slices.Equal(got, []int{2, 0, 1, 3}) {
		t.Fatalf("order = %v, want the main worktree first and the rest as they were", got)
	}
}

// "New worktree from here" opens the create form at what the row has out: a new
// branch off its branch, named so that no local branch has the name, or the
// commit of a detached one.
func TestNewWorktreeFromHereStartsAtTheRow(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.Root = "/work/project"
	h.app.snapshot.Branches = []repository.Branch{{Name: "feature"}, {Name: "feature-2"}}
	h.app.beginWorktreeFrom(repository.Worktree{Name: "feature", Path: "/work/feature", Branch: "feature", Head: "abc1234"})
	a := h.app
	if !a.showWorktreeForm || a.worktreeBase != "refs/heads/feature" || a.worktreeBranch != "feature-3" || a.worktreeDetach {
		t.Fatalf("branch row: form=%v base=%q branch=%q detach=%v", a.showWorktreeForm, a.worktreeBase, a.worktreeBranch, a.worktreeDetach)
	}
	if !strings.Contains(a.worktreePath, "feature-3") {
		t.Fatalf("path %q does not follow the new branch", a.worktreePath)
	}
	a.showWorktreeForm = false
	a.beginWorktreeFrom(repository.Worktree{Name: "det", Path: "/work/det", Head: "abc1234"})
	if a.worktreeBase != "abc1234" || a.worktreeBranch != "" || !a.worktreeDetach {
		t.Fatalf("detached row: base=%q branch=%q detach=%v", a.worktreeBase, a.worktreeBranch, a.worktreeDetach)
	}
}

// Tag rows keep one height whatever their messages say: a long message is cut
// short on its row, not wrapped onto more lines.
func TestTagRowsKeepOneHeightForLongMessages(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionTags
	h.app.filePaneWidth = 300
	h.app.snapshot.Tags = []repository.Tag{
		{Name: "v1.0"},
		{Name: "v1.1", Message: "short"},
		{Name: "v1.2", Message: strings.Repeat("a long release message that would wrap onto several lines ", 4)},
	}
	h.app.selectedTagRow, h.app.selectedTag = 0, 0
	h.tester.Resize(900, 600)
	h.refresh()
	var heights []float32
	for _, tag := range h.app.snapshot.Tags {
		row, ok := h.tester.AccessByRole(ui.RoleListItem, tag.Name)
		if !ok {
			t.Fatalf("missing tag row %q", tag.Name)
		}
		heights = append(heights, row.Bounds.H)
	}
	if heights[1] != heights[2] {
		t.Fatalf("a long message changed the row height: %v", heights)
	}
}
