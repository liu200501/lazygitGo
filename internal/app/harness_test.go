package app

import (
	"bytes"
	"context"
	"fmt"
	"github.com/egoist/mygo/plugins/terminal"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// harness drives an app in a tester window, running the app's updates on the
// test goroutine as MyGo's Window.Update runs them on the UI loop.
type harness struct {
	app     *app
	tester  *ui.Tester
	updates *updates
}

// settle runs the updates queued so far, building a frame each time, until
// none is left. It also waits for the repository to open, which completes on a
// goroutine a plain drain can miss.
func (h *harness) settle(t *testing.T) {
	t.Helper()
	for range 8 {
		// On one core a background read a click just started has not run until
		// this goroutine yields; without it the checks below see "nothing
		// pending" while the work is still waiting for a turn.
		yieldToBackground()
		// The updates themselves are asked for, not their wakeups: a wait that ran
		// two at once leaves a wakeup behind that nothing follows.
		if h.app.state != stateReady {
			h.updates.waitForUpdate(t)
		} else if !h.updates.flushPending() {
			break
		}
		h.app.changed()
	}
	h.refresh()
}

// refresh shows state a test or an update changed directly.
func (h *harness) refresh() {
	yieldToBackground()
	// redraw also reaches a view a test made without the app's root.
	redraw()
	h.tester.Frame()
	h.finishFrames()
}

// finishFrames runs the frames the last one asked for, as a window would: a layout
// that follows its measured size is only right a frame later. The count is
// bounded because an animation asks for frames for as long as it runs.
func (h *harness) finishFrames() { finishFrames(h.tester) }

// finishFrames is harness.finishFrames for a test that drives its own tester.
func finishFrames(tt *ui.Tester) {
	for range 3 {
		if !tt.FrameRequested() {
			return
		}
		tt.Frame()
	}
}

// press presses a key and settles the frame it changed.
func (h *harness) press(t *testing.T, key ui.Key) {
	t.Helper()
	h.refresh()
	h.tester.Key(0, key)
	h.tester.Frame()
	h.settle(t)
}

// openSection shows a section the way the sidebar does: by its digit while it
// has a sidebar row. History is a mode of the Graph row, so it is opened by
// name.
func (h *harness) openSection(t *testing.T, section int) {
	t.Helper()
	h.refresh()
	row := slices.Index(h.app.visibleSections(), section)
	if section == sectionHistory || row < 0 || row >= len(sectionKeys) {
		h.app.setWorkspaceTab(section)
		h.refresh()
		h.settle(t)
		return
	}
	if section == sectionGraph {
		h.app.settings.CommitsAsHistory = false
	}
	h.press(t, sectionKeys[row])
}

// rightClick opens the context menu of the element showing label.
func (h *harness) rightClick(t *testing.T, label string) {
	t.Helper()
	// The row is found where the last layout put it; let the frames the page
	// asked for run first, or the click lands where the row used to be.
	for range 4 {
		h.refresh()
	}
	// The list may be rebuilt for state the test just changed; on a busy
	// machine that takes more than the frames above.
	for i := 0; i < 300; i++ {
		if _, ok := h.tester.Find(label); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
		h.updates.flushPending()
		h.refresh()
	}
	r, found := h.tester.Find(label)
	// A list row, when one has the name: the same text also shows in titles
	// and notices.
	if row, ok := h.tester.AccessByRole(ui.RoleListItem, label); ok {
		r, found = row.Bounds, true
	}
	if !found {
		t.Fatalf("no row shows %q", label)
	}
	h.tester.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.tester.Frame()
	h.settle(t)
}

func (h *harness) texts() []string { return h.tester.Texts() }

// written finds the description or comment on screen that contains text: the
// block editor shows those, which draws its own text and tells it to assistive
// technology.
func (h *harness) written(text string) (ui.AccessInfo, bool) {
	for _, info := range h.tester.AccessAll() {
		if info.Role == ui.RoleTextField && strings.Contains(info.Value, text) {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

// reads says text is on screen, in a description or comment or elsewhere.
func (h *harness) reads(text string) bool {
	_, ok := h.written(text)
	return ok || h.tester.HasText(text)
}

// testControlFullyVisible reports whether Click can reach the middle of label.
// Find returns unclipped layout geometry in 1.0; AccessAll also reports what
// remains after a scroll container or another clip has hidden part of it.
func testControlFullyVisible(tester *ui.Tester, label string) bool {
	bounds, found := tester.Find(label)
	if !found || bounds.W <= 0 || bounds.H <= 0 {
		return false
	}
	for _, info := range tester.AccessAll() {
		if info.Name != label || info.Offscreen {
			continue
		}
		visible := info.Bounds
		if visible.X <= bounds.X+0.5 && visible.Y <= bounds.Y+0.5 &&
			visible.X+visible.W+0.5 >= bounds.X+bounds.W &&
			visible.Y+visible.H+0.5 >= bounds.Y+bounds.H {
			return true
		}
	}
	return false
}

// scrollSettingIntoView scrolls the page until label is completely exposed,
// rather than merely present in Texts or positioned somewhere in the window.
// The right side of the dialog misses the custom-server form's nested text
// controls, while still reaching both the page and the catalog scroll views.
func scrollSettingIntoView(t *testing.T, tester *ui.Tester, refresh func(), label string) {
	t.Helper()
	// A step that overshoots is halved, so a tall setting is not jumped over
	// back and forth.
	step, last := float32(240), float32(0)
	for range 24 {
		if testControlFullyVisible(tester, label) {
			return
		}
		bounds, found := tester.Find(label)
		if !found {
			t.Fatalf("setting %q is not built: %q", label, tester.Texts())
		}
		point := ui.Point{X: 700, Y: 400}
		if dialog, ok := tester.AccessByRole(ui.RoleDialog, tr("Settings")); ok && !dialog.Offscreen && dialog.Bounds.W > 112 {
			point = ui.Point{X: dialog.Bounds.X + dialog.Bounds.W - 56, Y: dialog.Bounds.Y + dialog.Bounds.H/2}
		}
		direction := float32(1)
		if bounds.Y+bounds.H/2 < point.Y {
			direction = -1
		}
		if last != 0 && direction != last {
			step /= 2
		}
		last = direction
		delta := direction * step
		tester.Scroll(point, 0, delta)
		refresh()
	}
	t.Fatalf("could not scroll setting %q fully into view", label)
}

// waitFor runs updates and builds frames until cond holds.
func (h *harness) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	// Full-workspace recovery runs many short Git commands and an effect is
	// checked in a process of its own: seconds each, and more on Windows or
	// beside other tests. Only a failure waits this long.
	deadline := time.Now().Add(time.Minute)
	for !cond() {
		if !time.Now().Before(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		// A spinner goes when its time is up, and tests stop the repaint that
		// would tell (see TestMain), so look again now and then without an update.
		h.updates.awaitUpdate(100 * time.Millisecond)
		h.refresh()
	}
}

// requireClean fails the test when the view read signals once, made effects
// that follow nothing, or wrote signals while it was being made.
func requireClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if found := tt.Untracked(); len(found) > 0 {
		t.Errorf("untracked signal reads: %v", found)
	}
	if found := tt.StaticEffects(); len(found) > 0 {
		t.Errorf("effects that follow nothing: %v", found)
	}
	if found := tt.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written by a view: %v", found)
	}
}

func saveScreenshot(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	path := filepath.Join(dir, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// menuTestApp opens a repository with files and branches.
func menuTestApp(t *testing.T) *harness {
	t.Helper()
	h, _ := menuTestAppWithCalls(t)
	return h
}

// menuTestAppWithCalls opens the menu fixture and returns what its session was
// asked to do.
func menuTestAppWithCalls(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	calls := &callRecorder{}
	// Most tests exercise the interface, not the index: let them read files.
	originalRequires := codeSearchRequiresIndex
	codeSearchRequiresIndex = false
	t.Cleanup(func() { codeSearchRequiresIndex = originalRequires })
	a := newApp(fakeOpener{calls: calls, result: openResult{snapshot: repository.Snapshot{
		Root:     "/work/project",
		Branch:   "main",
		HeadHash: "c2c2c2c2",
		Files: []repository.File{
			{Path: "one.txt", Status: "M ", Staged: true, Tracked: true},
			{Path: "two.txt", Status: "??", Unstaged: true, Added: true},
		},
		Branches: []repository.Branch{
			{Name: "main", DisplayName: "main (local)", Head: true, Subject: "Native history", UpstreamRemote: "origin", UpstreamBranch: "main", Ahead: "?", Behind: "?"},
			{Name: "feature", DisplayName: "feature", Subject: "Desktop work"},
		},
		Commits: []repository.Commit{
			{Hash: "c2c2c2c2", ShortHash: "c2c2c2c", Subject: "Second commit", AuthorName: "Ada", AuthorEmail: "ada@example.com", Parents: []string{"c1c1c1c1"}},
			{Hash: "c1c1c1c1", ShortHash: "c1c1c1c", Subject: "Initial commit", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
		},
		Reflog: []repository.Commit{
			{Hash: "c2c2c2c2", ShortHash: "c2c2c2c", Subject: "checkout: moving from feature to main", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
		},
		Remotes: []repository.Remote{
			{Name: "origin", URLs: []string{"git@example.com:team/project.git"}, Branches: []repository.RemoteBranch{{Name: "main", RemoteName: "origin"}, {Name: "feature/menus", RemoteName: "origin"}}},
		},
		Tags: []repository.Tag{
			{Name: "v2.0.0", Message: "Current release"},
			{Name: "build/interim", Message: "Interim build"},
			{Name: "v1.0.0", Message: "Previous release"},
		},
	}}})
	// Established interaction fixtures retain the pre-Overview landing and
	// numeric section positions. Fresh-profile migration has dedicated tests.
	a.settings.OpenRepositoriesOnOverview = false
	a.settings.SectionOrder = slices.Clone(workspaceSectionIDs)
	// Most navigation fixtures exercise Changes; app startup itself defaults to Code.
	a.workspaceTab = sectionChanges
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	// Opening fetches in the background, which would add a call of its own to
	// what a test counts. The setting is back once the repository is open.
	interval := a.settings.AutoFetchInterval
	a.settings.AutoFetchInterval = 0
	h.open(t)
	a.settings.AutoFetchInterval = interval
	return h, calls
}

// requireMenuLabels checks that the drawn context menu shows every label of
// want. PopoverMenu draws the menu in the window instead of asking the system
// for one, so its labels show as texts.
func (h *harness) requireMenuLabels(t *testing.T, want ...string) {
	t.Helper()
	// A menu opens a frame or two after the click, later on a busy machine.
	for range 100 {
		missing := false
		texts := h.texts()
		for _, label := range want {
			if group, grouped := commitMenuGroups[label]; grouped && !slices.Contains(texts, label) {
				label = group
			}
			if !slices.Contains(texts, label) {
				missing = true
			}
		}
		if !missing {
			break
		}
		time.Sleep(10 * time.Millisecond)
		h.updates.flushPending()
		h.refresh()
	}
	texts := h.texts()
	for _, label := range want {
		// An action the commit menu groups in a submenu is not drawn until the
		// group opens; its group being offered is what this can see.
		if group, grouped := commitMenuGroups[label]; grouped && !slices.Contains(texts, label) {
			label = group
		}
		if !slices.Contains(texts, label) {
			t.Errorf("menu missing %q, texts %q", label, texts)
		}
	}
}

// commitMenuGroups names the submenu each commit action sits in, so tests
// reach it as a person does: through the group.
var commitMenuGroups = func() map[string]string {
	groups := map[string][]string{
		"Custom Patch": {"Add all files to Custom Patch", "Review Custom Patch"},
		"Rewrite change": {"Rebase change", "Revert this change", "Move edits into another change", "Squash into parent", "Split change", "Restore files from parent",
			"Abandon change", "Duplicate change", "Absorb into ancestors", "Evolution log"},
		"Copy": {"Copy commit hash", "Copy short hash", "Copy subject", "Copy commit message",
			"Copy author", "Copy web URL", "Copy lazygitGo link", "Copy patch", "Copy as Markdown",
			"Copy branch name"},
		"Rewrite history": {"Mark as base commit for rebase", "Cancel marked base commit", "Open Rebase TODO",
			"Interactive rebase from here", "Edit commit (pause rebase)", "Change author", "Reset author to me", "Add co-author", "Drop commit", "Amend with staged changes",
			"Create fixup commit from staged changes", "Apply fixups from this commit through HEAD",
			"Squash into older commit", "Fixup into older commit", "Move commit toward HEAD",
			"Move commit toward older history"},
		"Reset": {"Undo latest commit and keep changes staged", "Undo latest commit and keep changes unstaged",
			"Soft reset to this commit", "Mixed reset to this commit", "Hard reset to this commit",
			"Force checkout to this commit", "Force checkout", "Soft reset current branch to this",
			"Mixed reset current branch to this", "Hard reset current branch to this", "Hard reset to upstream"},
		"Create": {"Create a tag here", "Create a branch here", "Create worktree here", "Export as mailbox patch",
			"Check out new branch from here", "Create new branch from here", "Backup", "Move unpushed commits to new branch",
			"Open worktree", "Open in new worktree", "Open in new worktree (with config)"},
		"Bisect": {"Mark commit good (bisect)", "Mark commit bad (bisect)", "Skip commit (bisect)",
			"Start bisect from this commit"},
		"Compare": {"Compare commit with HEAD", "Compare first parent with commit", "Compare with current branch",
			"Compare with upstream", "Check merge conflicts against"},
		// The Branches menus.
		"Sync": {"Fast-forward", "Push with tags", "Force push with lease", "Rebase onto latest (with backup)",
			"Set upstream…", "Unset upstream", "Fetch to local", "Fetch remote", "Set as upstream", "Add fork remote"},
		"Pull request":            {"Show pull request", "New pull request…", "Open pull request in browser"},
		"Other ways to check out": {"Fetch and check out", "Checkout detached"},
		"Delete": {"Delete branch", "Force delete branch", "Delete remote branch", "Delete local and remote branch",
			"Force delete local and remote branch", "Remove from list", "Delete local branch", "Force delete local branch"},
		// The Changes list's More menu.
		"Commit":                {"Commit with a description", "Commit (amend last)", "Commit without hooks", "Absorb staged changes"},
		"Stash":                 {"Stash unstaged changes", "Stash staged changes", "Stash and keep staged changes"},
		"Patches and downloads": {"Apply patch", "Apply mailbox patch", "Download"},
		"Clean up and discard":  {"Discard unstaged changes", "Remove untracked files", "Remove untracked and ignored files"},
		"Sections and files":    {"Expand all sections", "Collapse all sections", "Expand all directories", "Collapse all directories"},
	}
	out := map[string]string{}
	for group, labels := range groups {
		for _, label := range labels {
			out[label] = group
		}
	}
	return out
}()

// menuOffers reports whether the open menu has label, in its submenu when the
// commit menu groups it. It chooses the item to find out, so call it where an
// absent item is the expected answer; the texts alone cannot say, because a
// submenu's items are not drawn until it opens.
func (h *harness) menuOffers(label string) bool {
	return chooseMenuPath(h.tester, label) == nil
}

// chooseMenuPath chooses label from the open menu, through its submenu when the
// commit menu groups it in one.
func chooseMenuPath(t *ui.Tester, label string) error {
	group, grouped := commitMenuGroups[label]
	if t.SystemMenu() == nil {
		// A menu drawn in the window: click its item, opening its group first.
		if !clickDrawnItem(t, label) && !(grouped && clickDrawnItem(t, group) && clickDrawnItem(t, label)) {
			return fmt.Errorf("ui: no drawn menu item %q: %q", label, t.Texts())
		}
		return nil
	}
	if err := t.ChooseMenuItem(label); err == nil {
		return nil
	} else if grouped {
		return t.ChooseMenuItem(group, label)
	} else {
		return err
	}
}

// clickDrawnItem clicks the enabled item named label of a menu drawn in the
// window, and reports whether one shows.
func clickDrawnItem(t *ui.Tester, label string) bool {
	for _, info := range t.AccessAll() {
		switch info.Role {
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
			if info.Name == label && info.Bounds.W > 0 && !info.Disabled {
				t.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
				t.Frame()
				return true
			}
		}
	}
	return false
}

// chooseMenuItem chooses the item from the open menu itself, rather than a
// matching button elsewhere in the frame (commit rows also have icon bars).
func (h *harness) chooseMenuItem(t *testing.T, label string) {
	t.Helper()
	if err := chooseMenuPath(h.tester, label); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	h.settle(t)
}

// changesTestApp opens a repository holding files in the Changes section, with
// a recorder the test reads to see what an icon asked the session to do.
func changesTestApp(t *testing.T, files []repository.File) (*harness, *callRecorder) {
	t.Helper()
	return changesTestAppIn(t, files, 1280, 800)
}

// changesTestAppIn is changesTestApp in a window of the given size, for the
// layouts both the default and the minimum window must hold.
func changesTestAppIn(t *testing.T, files []repository.File, width, height int) (*harness, *callRecorder) {
	t.Helper()
	calls := &callRecorder{}
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root:   "/work/project",
		Branch: "main",
		Files:  files,
		Commits: []repository.Commit{
			{Hash: "c1c1c1c1", ShortHash: "c1c1c1c", Subject: "Initial commit", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
		},
	}}, calls: calls})
	a.workspaceTab = sectionChanges
	// The side-by-side resolver is the default pane; these tests cover the
	// plain-markers editor, which the setting still offers.
	a.settings.ConflictResolverOff = true
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, float32(width), float32(height))
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	h.open(t)
	return h, calls
}

// historyHarness opens the menu fixture on the History section.
func historyHarness(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionHistory
	h.tester.Frame()
	h.settle(t)
	return h, calls
}

// open reads the repository the app's path names, as the picker's field does.
func (h *harness) open(t *testing.T) {
	t.Helper()
	h.tester.Frame()
	h.app.beginOpen()
	h.app.changed()
	h.settle(t)
}

// expectNoConfirmForTest is for the actions that run at once: it fails if one
// still asks, and otherwise lets the action's work start.
func (h *harness) expectNoConfirmForTest(t *testing.T) {
	t.Helper()
	h.tester.Frame()
	if h.app.confirm != nil {
		t.Fatalf("the action asked for a confirmation: %q", h.app.confirm.title)
	}
}

func (h *harness) confirmAttentionForTest(t *testing.T) {
	t.Helper()
	h.answerConfirm(t, "Continue")
}

// answerConfirm waits for a question and presses the button named label.
func (h *harness) answerConfirm(t *testing.T, label string) {
	t.Helper()
	h.waitFor(t, "operation confirmation", func() bool {
		return h.app.confirm != nil && !h.app.actionBusy && !h.app.confirm.disabled
	})
	if h.app.confirm == nil {
		t.Fatal("operation did not ask for confirmation")
	}
	if h.app.actionBusy {
		t.Fatal("operation started before confirmation")
	}
	h.refresh()
	if err := h.tester.Click(label); err != nil {
		t.Fatal(err)
	}
}

// chosenCommit reports the commit a test's detail view shows, read again after
// every change as the pages' own choosers are.
func chosenCommit(commit *repository.Commit) func() (repository.Commit, bool) {
	return func() (repository.Commit, bool) { return *commit, true }
}

// dragTo moves the pointer by dy from (x, y) with the button held, one frame
// per move, then releases it.
func dragTo(t *testing.T, tester *ui.Tester, x, y, dx, dy float32) {
	t.Helper()
	tester.Press(ui.Point{X: x, Y: y}, 0)
	tester.MoveTo(ui.Point{X: x + dx, Y: y + dy})
	tester.Frame()
	tester.Release(ui.Point{X: x + dx, Y: y + dy})
	tester.Frame()
}

// dragVerticalPaneGrip uses the visible, accessible sash in the measured
// pane. Header text bounds and independently rounded list geometry make a
// synthetic edge point miss the native splitter at different font metrics.
func dragVerticalPaneGrip(t *testing.T, tester *ui.Tester, pane ui.Rect, dividerY, deltaY float32) {
	t.Helper()
	closest := math.Inf(1)
	var grip ui.Rect
	found := false
	for _, info := range tester.AccessAll() {
		bounds := info.Bounds
		if info.Name != tr("Drag to resize") || info.Offscreen || bounds.W <= bounds.H ||
			bounds.X+bounds.W/2 < pane.X || bounds.X+bounds.W/2 > pane.X+pane.W {
			continue
		}
		distance := math.Abs(float64(bounds.Y + bounds.H/2 - dividerY))
		if distance < closest {
			closest = distance
			grip = bounds
			found = true
		}
	}
	if !found {
		t.Fatalf("no vertical pane grip for %+v at Y=%v", pane, dividerY)
	}
	dragTo(t, tester, grip.X+grip.W/2, grip.Y+grip.H/2, 0, deltaY)
}

// newLiveShell builds the tabbed window on a repository that can change.
func newLiveShell(t *testing.T, opener repositoryOpener) (*shell, *ui.Tester, *updates) {
	t.Helper()
	s := newShell(opener)
	s.setWindowActivity(windowForeground)
	s.settings = legacyWorkflowPreferences(s.settings)
	s.pathUserData = t.TempDir()
	updated := newUpdates()
	s.update = updated.update
	s.invalidate = func() {}
	s.start("")
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.Frame()
	if a := s.activeApp(); a != nil && a.historyLoading {
		updated.waitForUpdate(t)
	}
	return s, tt, updated
}

func nestedTreeCommitFiles() []repository.CommitFile {
	return []repository.CommitFile{
		{Path: "README.md", Status: "M"},
		{Path: "src/main.go", Status: "M"},
		{Path: "src/ui/app.go", Status: "A"},
		{Path: "z.txt", Status: "D"},
	}
}

func visibleCommitTreePaths(rows []fileTreeRow) []string {
	paths := make([]string, len(rows))
	for i, row := range rows {
		paths[i] = row.path
	}
	return paths
}

// hasNamed reports whether something on screen has the accessible name, which
// is how a field whose placeholder repeats its label is found.
func (h *harness) hasNamed(name string) bool {
	_, ok := h.tester.AccessNamed(name)
	return ok
}

func requireRect(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tester.Find(label)
	if !ok {
		t.Fatalf("missing %q: %q", label, tester.Texts())
	}
	return r
}

// newShellShot builds the tabbed window on the fixture repository, with more
// pages beside it so the strip shows the shapes it has: a pinned page, the
// picker, and the tasks that are open.
func newShellShot(t *testing.T, dark bool, theme string) (*shell, *ui.Tester, *updates, *tab) {
	t.Helper()
	s := newShell(screenshotOpener{snapshot: screenshotSnapshot()})
	s.setWindowActivity(windowForeground)
	s.settings = legacyWorkflowPreferences(defaultSettings())
	s.settings.Theme = theme
	s.pathUserData = t.TempDir()
	updated := newUpdates()
	s.update = updated.update
	s.invalidate = func() {}
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.SetDark(dark)
	s.start("/work/project")
	s.activeApp().workspaceTab = sectionChanges
	s.activeApp().changed()
	settleShot(t, tt, updated, func() bool {
		a := s.activeApp()
		return a != nil && a.state == stateReady &&
			(a.diffState != nil || a.diffError != "")
	})
	project := s.tabs[0]

	home := s.newTab("")
	pinned := s.newTab("/work/design-docs")
	pinned.pinned = true
	pinned.app.state = stateReady
	pinned.app.snapshot = repository.Snapshot{Root: "/work/design-docs", Branch: "main"}
	api := s.newTab("/work/api-server")
	api.app.state = stateReady
	api.app.path = "/work/api-server"
	api.app.snapshot = repository.Snapshot{
		Root: "/work/api-server", Branch: "release/2.4",
		Files: []repository.File{{Path: "main.go", Status: " M", Unstaged: true}},
	}
	// Pinned pages come first, as togglePin leaves them.
	s.tabs = []*tab{pinned, home, project, api}
	s.activate(s.indexOf(project))
	tt.Frame()
	return s, tt, updated, home
}

// settleShot runs the reads a screenshot state starts until they land, so the
// shot shows the detail they fill in rather than a spinner.
func settleShot(t *testing.T, tt *ui.Tester, updated *updates, cond func() bool) {
	t.Helper()
	for range 10 {
		redraw()
		tt.Frame()
		if cond() && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	redraw()
	tt.Frame()
	finishFrames(tt)
}

type screenshotOpener struct {
	snapshot repository.Snapshot
}

func (o screenshotOpener) Open(context.Context, string) (repository.Session, error) {
	return screenshotSession{snapshot: o.snapshot}, nil
}

type screenshotSession struct {
	fakeSession
	snapshot repository.Snapshot
}

func (s screenshotSession) Snapshot(context.Context) (repository.Snapshot, error) {
	return s.snapshot, nil
}

func (s screenshotSession) TagDetails(ctx context.Context, name string) (repository.TagDetails, error) {
	return fakeSession{snapshot: s.snapshot}.TagDetails(ctx, name)
}

func (s screenshotSession) MergeTag(context.Context, string, string, string) error { return nil }

func (s screenshotSession) ReviewedFiles(context.Context, []repository.File) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func (s screenshotSession) SetFileReviewed(context.Context, repository.File, bool) error {
	return nil
}

func (s screenshotSession) ConflictStages(context.Context, repository.File) (repository.ConflictStages, error) {
	return repository.ConflictStages{}, nil
}

func (s screenshotSession) Media(context.Context, repository.MediaRequest) (repository.MediaPair, error) {
	return repository.MediaPair{
		Old: repository.MediaBlob{Present: true, Data: screenshotMediaPNG(240, 140, color.RGBA{R: 44, G: 105, B: 170, A: 255})},
		New: repository.MediaBlob{Present: true, Data: screenshotMediaPNG(240, 140, color.RGBA{R: 76, G: 160, B: 112, A: 255})},
	}, nil
}

func (s screenshotSession) Diff(_ context.Context, file repository.File, options repository.DiffOptions) (repository.Diff, error) {
	if file.Path == "picture.png" {
		return repository.Diff{Patch: testBinaryImagePatch, Kind: "Unstaged"}, nil
	}
	if !file.Tracked {
		// A file git does not know is shown as the patch that adds it.
		return repository.Diff{Patch: screenshotNewFilePatch, Kind: "Untracked"}, nil
	}
	return repository.Diff{Patch: screenshotPatch, Kind: "Staged"}, nil
}

func (s screenshotSession) CompareFiles(context.Context, string, string, repository.DiffOptions) ([]repository.CommitFile, error) {
	return []repository.CommitFile{{Path: "changed.txt", Status: "M", LinesAdded: 2, LinesDeleted: 1}}, nil
}

func (s screenshotSession) CompareDiff(context.Context, string, string, repository.DiffOptions) (repository.Diff, error) {
	return repository.Diff{Patch: screenshotPatch, Kind: "Compare"}, nil
}

func (s screenshotSession) CompareFileDiff(context.Context, string, string, repository.CommitFile, repository.DiffOptions) (repository.Diff, error) {
	return repository.Diff{Patch: screenshotPatch, Kind: "Compare"}, nil
}

func (s screenshotSession) Stage(context.Context, repository.File) error { return nil }

func (s screenshotSession) Unstage(context.Context, repository.File) error { return nil }

func (s screenshotSession) ApplyCachedPatch(context.Context, string, bool) error { return nil }

func (s screenshotSession) ApplyWorkingTreePatch(context.Context, string, bool) error {
	return nil
}

func (s screenshotSession) PreviewPatch(_ context.Context, path string) (repository.PatchPreview, error) {
	return repository.PatchPreview{Path: path, Clean: true}, nil
}

func (s screenshotSession) PreviewPatchRequest(_ context.Context, request repository.PatchRequest) (repository.PatchPreview, error) {
	return repository.PatchPreview{Text: request.Text, Target: request.Target, Reverse: request.Reverse, ThreeWay: request.ThreeWay, Clean: true}, nil
}

func (s screenshotSession) ApplyPatch(context.Context, repository.PatchPreview) error { return nil }

func (s screenshotSession) DiscardFiles(context.Context, []repository.File) error { return nil }

func (s screenshotSession) WorkSnapshots(context.Context) ([]repository.WorkSnapshot, error) {
	return nil, nil
}

func (s screenshotSession) CreateCheckpoint(context.Context, string) (repository.WorkSnapshot, error) {
	return repository.WorkSnapshot{}, nil
}

func (s screenshotSession) RestoreWorkSnapshot(context.Context, repository.WorkSnapshot) error {
	return nil
}

func (s screenshotSession) DeleteWorkSnapshot(context.Context, repository.WorkSnapshot) error {
	return nil
}

func (s screenshotSession) Operations(context.Context) ([]repository.OperationRecord, error) {
	return nil, nil
}

func (s screenshotSession) DeleteOperation(context.Context, string) error { return nil }

func (s screenshotSession) UndoOperation(context.Context, string) error { return nil }

func (s screenshotSession) StageAll(context.Context) error { return nil }

func (s screenshotSession) UnstageAll(context.Context) error { return nil }

func (s screenshotSession) StageFiles(context.Context, []repository.File) error { return nil }

func (s screenshotSession) UnstageFiles(context.Context, []repository.File) error { return nil }

func (s screenshotSession) Commit(context.Context, string, string, bool) error { return nil }

func (s screenshotSession) CommitWithoutHooks(context.Context, string, string) error { return nil }

func (s screenshotSession) Undo(context.Context) error { return nil }

func (s screenshotSession) Redo(context.Context) error { return nil }

func (s screenshotSession) UndoExpected(context.Context, string) error { return nil }

func (s screenshotSession) RedoExpected(context.Context, string) error { return nil }

func (s screenshotSession) CommitMessage(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
	return repository.CommitMessage{Summary: commit.Subject}, nil
}

func (s screenshotSession) RewordCommit(context.Context, repository.Commit, string, string) error {
	return nil
}

func (s screenshotSession) SetCommitAuthor(context.Context, repository.Commit, string) error {
	return nil
}

func (s screenshotSession) PreviewCommitDates(context.Context, []repository.Commit, repository.CommitDateChange) (repository.CommitDatePreview, error) {
	return repository.CommitDatePreview{}, nil
}

func (s screenshotSession) SetCommitDates(context.Context, []repository.Commit, repository.CommitDateChange) error {
	return nil
}

func (s screenshotSession) ResetCommitAuthor(context.Context, repository.Commit) error { return nil }

func (s screenshotSession) AddCommitCoAuthor(context.Context, repository.Commit, string) error {
	return nil
}

func (s screenshotSession) DropCommit(context.Context, repository.Commit) error { return nil }

func (s screenshotSession) MoveCommit(context.Context, repository.Commit, repository.CommitMove) error {
	return nil
}

func (s screenshotSession) CombineCommit(context.Context, repository.Commit, repository.CombineMode) error {
	return nil
}

func (s screenshotSession) AmendCommit(context.Context, repository.Commit) error { return nil }

func (s screenshotSession) CreateFixupCommit(context.Context, repository.Commit) error {
	return nil
}

func (s screenshotSession) ApplyFixupCommits(context.Context, repository.Commit) error {
	return nil
}

func (s screenshotSession) Discard(context.Context, repository.File) error { return nil }

func (s screenshotSession) IgnoreFile(context.Context, repository.File) error { return nil }

func (s screenshotSession) ExcludeFile(context.Context, repository.File) error { return nil }

func (s screenshotSession) CheckoutBranch(context.Context, string) error { return nil }

func (s screenshotSession) CreateBranch(context.Context, string, string) error { return nil }

func (s screenshotSession) DeleteBranch(context.Context, string, bool) error { return nil }

func (s screenshotSession) RenameBranch(context.Context, string, string) error { return nil }

func (s screenshotSession) MergeBranch(context.Context, string) error { return nil }

func (s screenshotSession) Fetch(context.Context) error { return nil }

func (s screenshotSession) FetchRemote(context.Context, string) error { return nil }

func (s screenshotSession) Pull(context.Context) error { return nil }

func (s screenshotSession) PullWithStrategy(context.Context, repository.PullStrategy) error {
	return nil
}

func (s screenshotSession) Push(context.Context) error { return nil }

func (s screenshotSession) PullBranch(context.Context, string) error { return nil }

func (s screenshotSession) FastForwardBranch(context.Context, string) error { return nil }

func (s screenshotSession) RebaseOntoBranch(context.Context, string) error { return nil }

func (s screenshotSession) ForceCheckoutBranch(context.Context, string) error { return nil }

func (s screenshotSession) SetUpstream(context.Context, string, string, string) error {
	return nil
}

func (s screenshotSession) UnsetUpstream(context.Context, string) error { return nil }

func (s screenshotSession) CommandLog() *repository.CommandLog { return nil }

func (s screenshotSession) AddRemote(context.Context, string, string) error { return nil }

func (s screenshotSession) UpdateRemote(context.Context, string, string, string) error {
	return nil
}

func (s screenshotSession) RemoveRemote(context.Context, string) error { return nil }

func (s screenshotSession) CheckoutRemoteBranch(context.Context, string, string, string) error {
	return nil
}

func (s screenshotSession) DeleteRemoteBranch(context.Context, string, string) error {
	return nil
}

func (s screenshotSession) StashChanges(context.Context, string, bool) error { return nil }

func (s screenshotSession) StashSelectedFiles(context.Context, string, []repository.File, bool) error {
	return nil
}

func (s screenshotSession) StashPatch(context.Context, string, string, string, string) error {
	return nil
}

func (s screenshotSession) StashKeepingIndex(context.Context, string) error { return nil }
func (s screenshotSession) SaveFilesToStash(context.Context, string, []repository.File) error {
	return nil
}
func (s screenshotSession) StashFilesKeepingIndex(context.Context, string, []repository.File) error {
	return nil
}

func (s screenshotSession) StashUnstagedChanges(context.Context, string) error { return nil }

func (s screenshotSession) StashStagedChanges(context.Context, string) error {
	return nil
}

func (s screenshotSession) ApplyStash(context.Context, int, bool) error { return nil }

func (s screenshotSession) RenameStash(context.Context, int, string) error { return nil }

func (s screenshotSession) DropStash(context.Context, int) error { return nil }

func (s screenshotSession) StashFiles(context.Context, int) ([]repository.CommitFile, error) {
	return []repository.CommitFile{
		{Path: "internal/repository/session.go", Status: "M"},
		{Path: "docs/saved-work.md", Status: "A"},
	}, nil
}

func (s screenshotSession) StashFileDiff(context.Context, int, repository.CommitFile, repository.DiffOptions) (repository.Diff, error) {
	return repository.Diff{Patch: screenshotPatch, Kind: "Stash"}, nil
}

func (s screenshotSession) ApplyStashFile(context.Context, int, repository.CommitFile) error {
	return nil
}

func (s screenshotSession) DiscardStashFile(context.Context, int, repository.CommitFile, string) error {
	return nil
}

func (s screenshotSession) CreateTag(context.Context, string, string, string, bool) error {
	return nil
}

func (s screenshotSession) DeleteTag(context.Context, string) error { return nil }

func (s screenshotSession) PushTag(context.Context, string, string) error { return nil }

func (s screenshotSession) CherryPickCommit(context.Context, repository.Commit) error {
	return nil
}

func (s screenshotSession) RevertCommit(context.Context, repository.Commit) error { return nil }

func (s screenshotSession) CheckoutCommit(context.Context, repository.Commit) error { return nil }
func (s screenshotSession) ForceCheckoutCommit(context.Context, repository.Commit) error {
	return nil
}

func (s screenshotSession) UndoLatestCommit(context.Context, string, repository.Commit, repository.ResetMode) error {
	return nil
}

func (s screenshotSession) ResetToCommit(context.Context, repository.Commit, repository.ResetMode) error {
	return nil
}

func (s screenshotSession) ResolveConflict(context.Context, repository.File, bool) error {
	return nil
}

func (s screenshotSession) ContinueOperation(context.Context) error { return nil }

func (s screenshotSession) AbortOperation(context.Context) error { return nil }

func (s screenshotSession) CreateWorktree(context.Context, repository.WorktreeCreateOptions) error {
	return nil
}

func (s screenshotSession) ResolveCommit(context.Context, string) (string, error) {
	return "0123456789abcdef0123456789abcdef01234567", nil
}

func (s screenshotSession) DeleteWorktree(context.Context, string, bool) error { return nil }

func (s screenshotSession) MoveWorktree(context.Context, string, string, bool) error {
	return nil
}

func (s screenshotSession) FetchWorktree(context.Context, string) error { return nil }

func (s screenshotSession) PullWorktree(context.Context, string) error { return nil }

func (s screenshotSession) LockWorktree(context.Context, string, string) error { return nil }

func (s screenshotSession) UnlockWorktree(context.Context, string) error { return nil }

func (s screenshotSession) PreviewPruneWorktrees(context.Context, string) ([]string, error) {
	return nil, nil
}

func (s screenshotSession) PruneWorktrees(context.Context, string) error { return nil }

func (s screenshotSession) RepairWorktrees(context.Context, []string) error { return nil }

func (s screenshotSession) AddSubmodule(context.Context, string, string, string) error {
	return nil
}

func (s screenshotSession) UpdateSubmodule(context.Context, string) error { return nil }

func (s screenshotSession) DeleteSubmodule(context.Context, string) error { return nil }

func (s screenshotSession) BlameWorkingTreeFile(ctx context.Context, path string) ([]repository.BlameLine, error) {
	return requireHistorySession(s).BlameFile(ctx, repository.File{Path: path, Tracked: true})
}

func (s screenshotSession) BlameFile(context.Context, repository.File) ([]repository.BlameLine, error) {
	return []repository.BlameLine{
		{Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", Author: "Ada Lovelace", Date: "2026-01-01", Text: "package main"},
		{Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", Author: "Ada Lovelace", Date: "2026-01-01", Text: ""},
		{Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", Author: "Ada Lovelace", Date: "2026-01-01", Text: "import \"fmt\""},
		{Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", Author: "Ada Lovelace", Date: "2026-01-01", Text: ""},
		{Hash: "b2c3d4e5f60718293a4b5c6d7e8f901234567890", Author: "Alan Turing", Date: "2025-11-02", Text: "func main() {"},
		{Hash: "b2c3d4e5f60718293a4b5c6d7e8f901234567890", Author: "Alan Turing", Date: "2025-11-02", Text: "\tfmt.Println(\"Hello, lazygitGo\")"},
		{Hash: "b2c3d4e5f60718293a4b5c6d7e8f901234567890", Author: "Alan Turing", Date: "2025-11-02", Text: "}"},
	}, nil
}

func (s screenshotSession) CommitFiles(context.Context, repository.Commit) ([]repository.CommitFile, error) {
	return []repository.CommitFile{
		{Path: "internal/repository/session.go", Status: "M", LinesAdded: 100, LinesDeleted: 10},
		{Path: "main.go", Status: "M", LinesAdded: 8, LinesDeleted: 30},
		{Path: "docs/notes.md", Status: "A", LinesAdded: 24},
	}, nil
}

func (s screenshotSession) CommitFilesWithoutStats(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	return s.CommitFiles(ctx, commit)
}

func (s screenshotSession) RestoreCommitFile(context.Context, repository.Commit, repository.CommitFile) error {
	return nil
}

func (s screenshotSession) CommitFileDiff(context.Context, repository.Commit, repository.CommitFile, repository.DiffOptions) (repository.Diff, error) {
	return repository.Diff{Patch: screenshotPatch, Kind: "Commit"}, nil
}

func (s screenshotSession) WorkingTreeFilePatch(context.Context, repository.File) (string, error) {
	return fakeWorkingTreePatch, nil
}

func (s screenshotSession) CommitFilePatch(context.Context, repository.Commit, repository.CommitFile) (string, error) {
	return screenshotPatch, nil
}

func (s screenshotSession) PreviewPatchText(_ context.Context, text string) (repository.PatchPreview, error) {
	return repository.PatchPreview{Text: text, Clean: true}, nil
}

func (s screenshotSession) BranchCommits(context.Context, string, int) ([]repository.Commit, error) {
	return s.snapshot.Commits, nil
}

func (s screenshotSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	author := strings.ToLower(strings.TrimSpace(filter.Author))
	commits := make([]repository.Commit, 0, len(s.snapshot.Commits))
	for _, commit := range s.snapshot.Commits {
		if query != "" &&
			!strings.Contains(strings.ToLower(commit.Subject), query) &&
			!strings.Contains(strings.ToLower(commit.Hash), query) &&
			!strings.Contains(strings.ToLower(commit.ShortHash), query) {
			continue
		}
		if author != "" && !strings.Contains(strings.ToLower(commit.AuthorName), author) {
			continue
		}
		commits = append(commits, commit)
		if filter.Limit > 0 && len(commits) == filter.Limit {
			break
		}
	}
	return commits, nil
}

func (s screenshotSession) Authors(context.Context) ([]string, error) {
	seen := make(map[string]struct{})
	authors := make([]string, 0, 4)
	for _, commit := range s.snapshot.Commits {
		if commit.AuthorName == "" {
			continue
		}
		if _, ok := seen[commit.AuthorName]; ok {
			continue
		}
		seen[commit.AuthorName] = struct{}{}
		authors = append(authors, commit.AuthorName)
	}
	sort.Strings(authors)
	return authors, nil
}

func (s screenshotSession) FileCommits(_ context.Context, path string, limit, skip int) ([]repository.Commit, error) {
	commits := s.snapshot.Commits
	if skip >= len(commits) {
		return nil, nil
	}
	commits = commits[skip:]
	if limit > 0 && limit < len(commits) {
		commits = commits[:limit]
	}
	return commits, nil
}

func (s screenshotSession) FileCommitsIncluding(ctx context.Context, path, _ string, limit, skip int) ([]repository.Commit, error) {
	return s.FileCommits(ctx, path, limit, skip)
}

func (s screenshotSession) RecentCommits(_ context.Context, limit, skip int) ([]repository.Commit, error) {
	commits := s.snapshot.Commits
	if skip >= len(commits) {
		return nil, nil
	}
	commits = commits[skip:]
	if limit > 0 && limit < len(commits) {
		commits = commits[:limit]
	}
	return commits, nil
}

func (s screenshotSession) ForcePushWithLease(context.Context) error { return nil }

func (s screenshotSession) CherryPickCommits(context.Context, []repository.Commit) error { return nil }

func (s screenshotSession) EditCommitRange(context.Context, []repository.Commit, repository.CommitRangeAction) error {
	return nil
}

func screenshotSnapshot() repository.Snapshot {
	return repository.Snapshot{
		Root:   "/work/project",
		Branch: "main",
		Files: []repository.File{
			{Path: "internal/repository/session.go", Status: "M ", Staged: true, Tracked: true, LinesAdded: 12, LinesDeleted: 3},
			{Path: "main.go", Status: "MM", Staged: true, Unstaged: true, Tracked: true, LinesAdded: 40, LinesDeleted: 9},
			{Path: "ui/appevents.go", Status: " M", Unstaged: true, Tracked: true, LinesAdded: 5},
			{Path: "docs/notes.md", Status: "??", Unstaged: true, Added: true},
			{Path: "old.go", PreviousPath: "new.go", Status: "R ", Staged: true, Tracked: true},
		},
		Commits: []repository.Commit{
			{Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678", ShortHash: "a1b2c3d", Subject: "Add native file diffs and staging", AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", UnixTimestamp: 1_700_000_000, Marks: &repository.CommitMarks{Tags: []string{"v0.2.0"}}, Parents: []string{"b2c3d4e5f60718293a4b5c6d7e8f901234567890", "d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3"}},
			{Hash: "b2c3d4e5f60718293a4b5c6d7e8f901234567890", ShortHash: "b2c3d4e", Subject: "Build the working tree on Lazygit commands", AuthorName: "Alan Turing", AuthorEmail: "alan@example.com", UnixTimestamp: 1_699_999_000, Parents: []string{"c3d4e5f60718293a4b5c6d7e8f90123456789012"}},
			{Hash: "d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3", ShortHash: "d4e5f6a", Subject: "Draw the graph in native lanes", AuthorName: "Grace Hopper", AuthorEmail: "grace@example.com", UnixTimestamp: 1_699_998_500, Parents: []string{"c3d4e5f60718293a4b5c6d7e8f90123456789012"}},
			{Hash: "c3d4e5f60718293a4b5c6d7e8f90123456789012", ShortHash: "c3d4e5f", Subject: "Establish the native desktop foundation", AuthorName: "Ada Lovelace", AuthorEmail: "ada@example.com", UnixTimestamp: 1_699_998_000},
		},
		Branches: []repository.Branch{
			{Name: "main", DisplayName: "main", Head: true, Subject: "Add native file diffs and staging", UpstreamRemote: "origin", UpstreamBranch: "main", Ahead: "2", Behind: "0"},
			{Name: "feature/menus", DisplayName: "feature/menus", Subject: "Context menus"},
			{Name: "fix/stale-diff", DisplayName: "fix/stale-diff", Subject: "Cancel stale diff loads"},
		},
		Remotes: []repository.Remote{
			{Name: "origin", URLs: []string{"git@example.com:team/project.git"}, Branches: []repository.RemoteBranch{{Name: "main", RemoteName: "origin"}, {Name: "feature/menus", RemoteName: "origin"}, {Name: "fix/stale-diff", RemoteName: "origin"}}},
			{Name: "upstream", URLs: []string{"git@example.com:org/project.git"}},
		},
		Stashes: []repository.Stash{
			{Index: 0, Name: "WIP: native stash", Hash: "d4e5f607", Recency: "2m"},
			{Index: 1, Name: "On main: experiment", Hash: "e5f60718", Recency: "3h"},
		},
		Tags: []repository.Tag{
			{Name: "v0.2.0", Message: "Native file diffs"},
			{Name: "v0.1.0", Message: "First native release"},
		},
		Worktrees: []repository.Worktree{
			{Name: "project", Path: "/work/project", Branch: "main", Current: true, Main: true},
			{Name: "menus", Path: "/work/menus", Branch: "feature/menus"},
		},
		Submodules: []repository.Submodule{
			{Name: "library", Path: "vendor/library", URL: "git@example.com:team/library.git"},
		},
		Reflog: []repository.Commit{
			{Hash: "a1b2c3d4", ShortHash: "a1b2c3d", Subject: "checkout: moving from feature/menus to main", UnixTimestamp: 1_700_000_000},
			{Hash: "b2c3d4e5", ShortHash: "b2c3d4e", Subject: "commit: Native history", UnixTimestamp: 1_699_999_000},
		},
	}
}

func (screenshotOpener) Init(context.Context, string) error { return nil }

func screenshotMediaPNG(width, height int, fill color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, fill)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		panic(err)
	}
	return data.Bytes()
}

// screenshotNewFilePatch is what git shows for a file it does not know: the
// patch that adds it.
const screenshotNewFilePatch = `diff --git a/docs/notes.md b/docs/notes.md
new file mode 100644
index 0000000..1b2c3d4
--- /dev/null
+++ b/docs/notes.md
@@ -0,0 +1,6 @@
+# Notes
+
+What the window does, and why.
+
+The diff of a new file is its content, all of it added.
+Each line of it can be staged on its own.
`

const screenshotPatch = `diff --git a/one.txt b/one.txt
index 3b18e51..9de77ba 100644
--- a/one.txt
+++ b/one.txt
@@ -1,3 +1,4 @@
 first line
-second line
+second line, changed
 third line
+fourth line
`

// spanPlain reports whether a run of text is drawn without any style of its own.
func spanPlain(span ui.Span) bool { return reflect.ValueOf(span.Style).IsZero() }

// syncCacheCleanup runs reclamation synchronously for deterministic tests.
func syncCacheCleanup(t *testing.T) {
	t.Helper()
	previous := cacheCleanupAsync
	cacheCleanupAsync = func(fn func()) { fn() }
	t.Cleanup(func() { cacheCleanupAsync = previous })
}

func cacheTestRepository(t *testing.T, parent, name string) string {
	t.Helper()
	root := filepath.Join(parent, name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// writeCacheForRepository creates exactly the files production creates, using
// production's own path helpers so the tests cannot drift from the key format.
func writeCacheForRepository(t *testing.T, a *app, root string) (string, string) {
	t.Helper()
	indexDir := codeSearchIndexDirectory(a.pathCache, root)
	if indexDir == "" {
		t.Fatalf("no index directory for %q", root)
	}
	if err := os.MkdirAll(indexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexDir, "working_00001.flit"), []byte("shards"), 0o600); err != nil {
		t.Fatal(err)
	}
	recovery := codeRecoveryPath(a.pathUserData, root)
	if err := os.MkdirAll(filepath.Dir(recovery), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recovery, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return indexDir, recovery
}

func focusedButton(h *harness) (ui.AccessInfo, bool) {
	for _, info := range h.tester.AccessAll() {
		if info.Focused && info.Name != "" && info.Role != ui.RoleList && info.Role != ui.RoleGroup {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

var healthyGit = repository.GitInfo{Installed: true, VersionKnown: true, Version: repository.GitVersionInfo{Major: 2, Minor: 45}}

func captureTerminalOptions(t *testing.T) (<-chan terminal.Options, *atomic.Int32) {
	t.Helper()
	original := newTerminal
	starts := make(chan terminal.Options, terminalSessionLimit+1)
	peers := make(chan monitoredTerminalPeer, terminalSessionLimit+1)
	var calls atomic.Int32
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		calls.Add(1)
		options.Command = append([]string(nil), options.Command...)
		options.Env = append([]string(nil), options.Env...)
		starts <- options
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() {
		newTerminal = original
		for {
			select {
			case peer := <-peers:
				_ = peer.Close()
			default:
				return
			}
		}
	})
	return starts, &calls
}

func receiveTerminalOptions(t *testing.T, starts <-chan terminal.Options) terminal.Options {
	t.Helper()
	select {
	case options := <-starts:
		return options
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the terminal to start")
		return terminal.Options{}
	}
}

type monitoredTerminalPeer struct {
	net.Conn
	closed chan struct{}
}

// newMonitoredTerminal returns a real terminal over an in-memory connection.
// Closing the terminal must close the monitored side; the peer stays test-owned.
func newMonitoredTerminal(options terminal.Options, peers chan<- monitoredTerminalPeer) (*terminal.Terminal, error) {
	terminalSide, peerSide := net.Pipe()
	monitored := &monitoredTerminalConn{Conn: terminalSide, closed: make(chan struct{})}
	options.Conn = monitored
	options.NoBlink = true
	pane, err := terminal.New(options)
	if err != nil {
		_ = monitored.Close()
		_ = peerSide.Close()
		return nil, err
	}
	peers <- monitoredTerminalPeer{Conn: peerSide, closed: monitored.closed}
	return pane, nil
}

type monitoredTerminalConn struct {
	net.Conn
	closed chan struct{}
	once   sync.Once
}

func (c *monitoredTerminalConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

// doubleClickAt presses the second time of a double click on the element
// labeled or showing label.
func doubleClickAt(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	bounds, ok := tt.Find(label)
	if !ok {
		t.Fatalf("nothing to double click: %q", label)
	}
	point := ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2}
	tt.PressButton(point, 0, 2)
	tt.ReleaseButton(point, 0)
}

func realCommandHarness(t *testing.T) (*app, *ui.Tester, *updates) {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "--quiet", "--initial-branch=main", root},
		{"-C", root, "config", "user.name", "Log Test"},
		{"-C", root, "config", "user.email", "log@example.com"},
	} {
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, output)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("initial\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("git", "-C", root, "add", "--", "file.txt").CombinedOutput(); err != nil {
		t.Fatalf("stage seed file: %v %s", err, output)
	}
	if output, err := exec.Command("git", "-C", root, "commit", "-qm", "initial", "--", "file.txt").CombinedOutput(); err != nil {
		t.Fatalf("seed commit: %v %s", err, output)
	}
	// newLiveShell assigns the queued update to every page it opens, so a
	// background process cannot mutate app state while a frame builds.
	s, tester, updated := newLiveShell(t, repository.Opener{})
	// Real-session workflow fixtures predate Overview; keep their repository
	// landing and numeric navigation stable just like migrated user settings.
	s.settings.OpenRepositoriesOnOverview = false
	s.settings.SectionOrder = append([]string(nil), workspaceSectionIDs...)
	s.activeApp().settings = s.settings
	a := openLiveRepo(t, s, updated, root)
	for a.repositoryDetailsLoading {
		updated.waitForUpdate(t)
	}
	redraw()
	tester.Frame()
	// These are real sessions, not stateless fake snapshots. Close their
	// watcher, command-log listener and child processes with the test.
	t.Cleanup(s.shutdown)
	return a, tester, updated
}

// yieldToBackground lets the goroutines the app started run, which a test on
// fewer cores than goroutines would not otherwise see run before it looks.
func yieldToBackground() {
	for range 8 {
		runtime.Gosched()
	}
	time.Sleep(time.Millisecond)
}

func (s screenshotSession) GitHooksStatus(ctx context.Context, binary string) (repository.GitHooksStatus, error) {
	return fakeSession{}.GitHooksStatus(ctx, binary)
}
func (s screenshotSession) SetGitHooks(context.Context, string, repository.GitHookPlan) error {
	return nil
}
func (s screenshotSession) VerifyGitHooks(context.Context) error { return nil }
