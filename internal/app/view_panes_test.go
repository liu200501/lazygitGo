package app

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarDividerResizesTheWorkspace(t *testing.T) {
	h := menuTestApp(t)

	before := h.app.navPaneWidth
	// The divider is the split's line, one DIP wide, islandGap/2 in from the
	// window's edge where the islands float.
	dragTo(t, h.tester, islandGap/2+before+0.5, 300, 40, 0)

	if h.app.navPaneWidth < before+30 {
		t.Fatalf("the sidebar did not follow the divider: %v -> %v", before, h.app.navPaneWidth)
	}
	// The section pane gives way rather than running off the window.
	rect, ok := h.tester.Find("one.txt")
	if !ok {
		t.Fatal("the file list disappeared")
	}
	if rect.X < h.app.navPaneWidth {
		t.Errorf("the section starts at x=%v, inside the sidebar %v", rect.X, h.app.navPaneWidth)
	}
}

func TestPaneTogglesStayAtTheTopRightAndRestoreAtTheZeroEdge(t *testing.T) {
	h := menuTestApp(t)
	collapse, ok := h.tester.Find("Collapse workspace sidebar")
	if !ok {
		t.Fatal("the workspace sidebar has no collapse control")
	}
	if collapse.W != paneToggleSize || collapse.H != paneToggleHeight || collapse.W <= collapse.H {
		t.Fatalf("the collapse control is %vx%v, want a consistent rectangle", collapse.W, collapse.H)
	}
	seam := islandGap/2 + h.app.navPaneWidth
	if got := collapse.X + collapse.W; got >= seam {
		t.Fatalf("the collapse control ends at %v, outside the island card before %v", got, seam)
	}
	workspace, ok := h.tester.Find("Workspace")
	if !ok || collapse.Y > workspace.Y+workspace.H+paneToggleTopInset {
		t.Fatalf("the collapse control is not at the pane's top-right: control=%+v heading=%+v", collapse, workspace)
	}

	if err := h.tester.Click("Collapse workspace sidebar"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	restore, ok := h.tester.Find("Expand workspace sidebar")
	if !ok {
		t.Fatal("the collapsed workspace sidebar has no restore control")
	}
	zeroEdgeCenter := islandGap + paneToggleSize/2 // host padding plus its lane inset
	if got := restore.X + restore.W/2; got != zeroEdgeCenter {
		t.Fatalf("the restore control centers at %v, want zero-edge lane %v", got, zeroEdgeCenter)
	}
	heading, ok := h.tester.Find("Changes")
	if !ok || restore.X+restore.W > heading.X {
		t.Fatalf("the restore control covers the remaining pane: control=%+v heading=%+v", restore, heading)
	}
}

func TestWorkspacePanelsCollapseAndRestore(t *testing.T) {
	h := menuTestApp(t)

	collapse, ok := h.tester.Find("Collapse workspace sidebar")
	if !ok {
		t.Fatalf("the workspace sidebar has no collapse control: %q", h.texts())
	}
	if err := h.tester.Click("Collapse workspace sidebar"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.navPaneCollapsed || !h.tester.HasText("Expand workspace sidebar") {
		t.Fatalf("the workspace sidebar did not collapse: %q", h.texts())
	}
	restore, ok := h.tester.Find("Expand workspace sidebar")
	if !ok {
		t.Fatalf("the collapsed workspace sidebar has no restore control: %q", h.texts())
	}
	if restore.X >= collapse.X-paneToggleSize {
		t.Fatalf("the restore control stayed at x=%v after the pane at x=%v collapsed", restore.X, collapse.X)
	}

	if err := h.tester.Click("Collapse file list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.filePaneCollapsed || !h.tester.HasText("Expand file list") {
		t.Fatalf("the file list did not collapse: %q", h.texts())
	}
	if h.tester.HasText("Search files") {
		t.Fatalf("the collapsed file list still drew its controls: %q", h.texts())
	}

	if err := h.tester.Click("Expand file list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.filePaneCollapsed || !h.tester.HasText("Collapse file list") {
		t.Fatalf("the file list did not return: %q", h.texts())
	}
	if err := h.tester.Click("Expand workspace sidebar"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.navPaneCollapsed || !h.tester.HasText("Collapse workspace sidebar") {
		t.Fatalf("the workspace sidebar did not return: %q", h.texts())
	}
	// An extra pass catches controls that accidentally kept an expired build
	// element while disappearing and returning.
	h.refresh()
}

func TestEveryDetailPageCollapsesAndRestoresItsListPane(t *testing.T) {
	pages := []struct {
		name    string
		section int
		title   string
	}{
		{"history", sectionHistory, "Commits"},
		{"graph", sectionGraph, "Compact rows"},
		{"branches", sectionBranches, "Local"},
		{"stash", sectionStash, "Saved work"},
		{"tags", sectionTags, "Repository tags"},
		{"worktrees", sectionWorktrees, "Linked worktrees"},
		{"submodules", sectionSubmodules, "Configured submodules"},
		{"reflog", sectionReflog, "Refresh reflog"},
	}

	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			h := menuTestApp(t)
			h.app.workspaceTab = page.section
			h.refresh()
			if !h.tester.HasText(page.title) {
				t.Fatalf("the %s list did not render: %q", page.name, h.texts())
			}
			if err := h.tester.Click("Collapse list pane"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if !h.app.workspacePaneCollapsed[page.section] || !h.tester.HasText("Expand list pane") {
				t.Fatalf("the %s list did not collapse: %q", page.name, h.texts())
			}
			if h.tester.HasText(page.title) {
				t.Fatalf("the collapsed %s list still rendered", page.name)
			}

			if err := h.tester.Click("Expand list pane"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if h.app.workspacePaneCollapsed[page.section] || !h.tester.HasText(page.title) {
				t.Fatalf("the %s list did not return: %q", page.name, h.texts())
			}
			// Catch stale elements after the list disappears and returns.
			h.refresh()
		})
	}
}

func TestBranchesCommitListCollapsesAndRestores(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionBranches
	h.refresh()

	if err := h.tester.Click("Collapse commit list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.branchCommitsCollapsed || !h.tester.HasText("Expand commit list") {
		t.Fatalf("the branch commits did not collapse: %q", h.texts())
	}
	if err := h.tester.Click("Expand commit list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.branchCommitsCollapsed || !h.tester.HasText("Collapse commit list") {
		t.Fatalf("the branch commits did not return: %q", h.texts())
	}
	h.refresh()
}

// Nested collapsed panes all own one slim rail. The parent's padding already
// places each host after the previous rail, so adding the earlier lanes again
// makes inner rails wider and pushes their content and icons out of alignment.
func TestNestedCollapsedPanesUseIdenticalRails(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionBranches
	h.app.navPaneCollapsed = true
	h.app.workspacePaneCollapsed[sectionBranches] = true
	h.app.branchCommitsCollapsed = true
	h.refresh()

	labels := []string{"Expand workspace sidebar", "Expand list pane", "Expand commit list"}
	controls := make([]ui.Rect, len(labels))
	for i, label := range labels {
		control, ok := h.tester.Find(label)
		if !ok {
			t.Fatalf("the collapsed panes have no %q control: %q", label, h.texts())
		}
		if control.W != paneToggleSize || control.H != paneToggleHeight {
			t.Errorf("%q is %vx%v, want the standard %vx%v control",
				label, control.W, control.H, paneToggleSize, paneToggleHeight)
		}
		controls[i] = control
		if i == 0 {
			continue
		}
		// The commit list lives inside the branch card, whose own margin,
		// border, and padding remain around its rail. They are not extra width.
		parentInset := float32(0)
		if label == "Expand commit list" {
			parentInset = islandGap/2 + 1 + 16
		}
		want := paneToggleSize + islandGap + parentInset
		if got := control.X - controls[i-1].X; got != want {
			t.Errorf("%q starts %v after the previous icon, want %v including its parent inset",
				label, got, want)
		}
	}

	// Sample below the icons, where only the rail's own backdrop is drawn. In
	// particular, the nested rail must not inherit the surrounding card face.
	image := h.tester.Image()
	railColor := func(control ui.Rect) color.RGBA {
		x := int(control.X + control.W/2)
		y := int(control.Y + control.H + 32)
		return color.RGBAModel.Convert(image.At(x, y)).(color.RGBA)
	}
	want := railColor(controls[0])
	for i, control := range controls[1:] {
		if got := railColor(control); got != want {
			t.Errorf("%q has rail color %v, want the shared %v", labels[i+1], got, want)
		}
	}
}

func TestDetailPagesRememberCollapseStateIndependently(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionHistory
	h.refresh()
	if err := h.tester.Click("Collapse list pane"); err != nil {
		t.Fatal(err)
	}
	h.refresh()

	h.app.workspaceTab = sectionGraph
	h.refresh()
	if !h.tester.HasText("Compact rows") || !h.tester.HasText("Collapse list pane") {
		t.Fatalf("collapsing History also hid Graph's list: %q", h.texts())
	}

	h.app.workspaceTab = sectionHistory
	h.refresh()
	if !h.tester.HasText("Expand list pane") || h.tester.HasText("Commits") {
		t.Fatalf("History forgot that its list was collapsed: %q", h.texts())
	}
}
