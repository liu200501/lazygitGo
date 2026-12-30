package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestViewOpensRepository(t *testing.T) {
	updated := newUpdates()
	release := make(chan struct{})
	a := newApp(fakeOpener{
		release: release,
		result: openResult{snapshot: repository.Snapshot{
			Root:   "/work/project",
			Branch: "main",
			Head:   "a1b2c3d",
			Files: []repository.File{
				{Path: "one.txt", Status: "M ", Staged: true, Tracked: true},
				{Path: "two.txt", Status: "??", Unstaged: true, Added: true},
			},
			Commits: []repository.Commit{
				{Hash: "a1b2c3d4", ShortHash: "a1b2c3d", Subject: "Native history", AuthorName: "Ada", AuthorEmail: "ada@example.com"},
			},
			Branches: []repository.Branch{
				{Name: "main", DisplayName: "main", Head: true, Subject: "Native history"},
				{Name: "feature", DisplayName: "feature", Subject: "Desktop work"},
			},
			Remotes: []repository.Remote{
				{Name: "origin", URLs: []string{"git@example.com:team/project.git"}, Branches: []repository.RemoteBranch{{Name: "main", RemoteName: "origin"}, {Name: "feature", RemoteName: "origin"}}},
			},
			Stashes: []repository.Stash{
				{Index: 0, Name: "WIP: native stash", Hash: "stashhash", Recency: "2m"},
			},
			Tags: []repository.Tag{
				{Name: "v1.0.0", Message: "First native release"},
			},
			Worktrees: []repository.Worktree{
				{Name: "project", Path: "/work/project", Branch: "main", Current: true, Main: true},
				{Name: "feature-tree", Path: "/work/feature-tree", Branch: "feature"},
			},
			Submodules: []repository.Submodule{
				{Name: "library", Path: "vendor/library", URL: "git@example.com:team/library.git"},
			},
			Reflog: []repository.Commit{
				{Hash: "a1b2c3d4", ShortHash: "a1b2c3d", Subject: "checkout: moving from feature to main", UnixTimestamp: 1_700_000_000},
			},
		}},
	})
	// This walk covers every section, including the specialist tabs the
	// default set leaves out.
	a.settings.VisibleSections = append([]string(nil), workspaceSectionIDs...)
	a.workspaceTab = sectionChanges
	a.update = updated.update
	a.path = "/work/project"
	tt := ui.NewTester(a.view, 960, 900) // the worktree form is tall where text is 14 points
	t.Cleanup(tt.Close)

	openFixture(t, tt)
	close(release)
	updated.waitForUpdate(t)
	// The Changes section chooses its first file and reads its diff as it
	// builds, so the diff arrives one frame after the repository opens.
	redraw()
	tt.Frame()
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()

	for _, text := range []string{"main", "/work/project", "one.txt", "two.txt", "Staged", "File actions"} {
		if !tt.HasText(text) {
			t.Errorf("missing %q in texts %q", text, tt.Texts())
		}
	}
	// The staged file's status is its own letter at the end of the row.
	if _, ok := tt.Find("M"); !ok {
		t.Errorf("the staged row shows no status letter: %q", tt.Texts())
	}
	// The full commit form is one item of the panel's menu now: the inline
	// box commits staged changes.
	if err := tt.Click("⋯"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Commit with a description"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Create commit") {
		t.Fatalf("commit form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Graph"); err != nil {
		t.Fatal(err)
	}
	// The commit page opens as the Graph; its mode button leads to the list.
	if err := tt.Click("Show graph"); err != nil {
		t.Fatal(err)
	}
	updated.pump(t, tt, "the history", func() bool {
		return tt.HasText("Native history") && tt.HasText("Ada <ada@example.com>") && tt.HasText("Create a branch here")
	})
	if !tt.HasText("Native history") || !tt.HasText("Ada <ada@example.com>") {
		t.Fatalf("history not shown in texts %q", tt.Texts())
	}
	if !tt.HasText("Cherry-pick this commit") || !tt.HasText("More commit actions") {
		t.Fatalf("history actions not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Branches"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("feature") || !tt.HasText("Current") {
		t.Fatalf("branches not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("feature"); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"Checkout", "Merge into current", "Rename", "Delete"} {
		if !tt.HasText(action) {
			t.Fatalf("branch action %q not shown in texts %q", action, tt.Texts())
		}
	}
	if err := tt.Click("Rename"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("New branch name") || !tt.HasText("Cancel") {
		t.Fatalf("branch actions not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("New branch"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Branch name") || !tt.HasText("From branch") || !tt.HasText("Create branch") {
		t.Fatalf("branch form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	// Remotes are managed in the Branches page's Remote list now, not a page of
	// their own.
	for _, text := range []string{"REMOTE", "Remote branches", "Add remote", "Manage remotes"} {
		if !tt.HasText(text) {
			t.Fatalf("remote text %q not shown in texts %q", text, tt.Texts())
		}
	}
	if err := tt.Click("Add remote"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Remote name") || !tt.HasText("Remote URL") {
		t.Fatalf("remote form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Stash"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Saved work", "WIP: native stash", "Apply", "Pop", "Drop"} {
		if !tt.HasText(text) {
			t.Fatalf("stash text %q not shown in texts %q", text, tt.Texts())
		}
	}
	if err := tt.Click("Stash changes"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Stash message") || !tt.HasText("Include untracked") {
		t.Fatalf("stash form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Tags"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Repository tags", "v1.0.0", "First native release", "Push tag", "Delete tag"} {
		if !tt.HasText(text) {
			t.Fatalf("tag text %q not shown in texts %q", text, tt.Texts())
		}
	}
	if err := tt.Click("Create tag"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Tag name") || !tt.HasText("Target ref") || !tt.HasText("Annotated") {
		t.Fatalf("tag form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Worktrees"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Linked worktrees") || !tt.HasText("feature-tree") || !tt.HasText("Main worktree") {
		t.Fatalf("worktrees not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("feature-tree"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Open worktree") || !tt.HasText("Remove worktree") {
		t.Fatalf("worktree actions not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("New worktree"); err != nil {
		t.Fatal(err)
	}
	// The less used choices stay folded until asked for.
	if tt.HasText("Detached HEAD") {
		t.Fatal("the advanced worktree options started open")
	}
	if err := tt.Click("Advanced options"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Worktree path") || !tt.HasText("Base ref") || !tt.HasText("Detached HEAD") {
		t.Fatalf("worktree form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Submodules"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Configured submodules", "library", "vendor/library", "Initialize / update", "Delete"} {
		if !tt.HasText(text) {
			t.Fatalf("submodule text %q not shown in texts %q", text, tt.Texts())
		}
	}
	if err := tt.Click("Add submodule"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Submodule name") || !tt.HasText("Checkout path") || !tt.HasText("Repository URL") {
		t.Fatalf("submodule form not shown in texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Reflog"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Reflog") || !tt.HasText("checkout: moving from feature to main") {
		t.Fatalf("reflog not shown in texts %q", tt.Texts())
	}
}

func TestViewShowsOpenError(t *testing.T) {
	updated := newUpdates()
	release := make(chan struct{})
	a := newApp(fakeOpener{
		release: release,
		result:  openResult{err: errors.New("not a Git repository")},
	})
	a.update = updated.update
	a.path = t.TempDir()
	tt := ui.NewTester(a.view, 960, 640)
	t.Cleanup(tt.Close)

	openFixture(t, tt)
	close(release)
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()

	if !tt.HasText("Could not open repository") || !tt.HasText("not a Git repository") {
		t.Fatalf("unexpected texts %q", tt.Texts())
	}
}

func TestViewRequiresRepositoryPath(t *testing.T) {
	a := newApp(fakeOpener{})
	tt := ui.NewTester(a.view, 960, 640)
	t.Cleanup(tt.Close)

	openFixture(t, tt)

	if !tt.HasText("Choose a repository folder first.") {
		t.Fatalf("unexpected texts %q", tt.Texts())
	}
}

func TestViewShowsConflictRecoveryControls(t *testing.T) {
	originalRead := readWorkingFile
	t.Cleanup(func() { readWorkingFile = originalRead })
	readWorkingFile = func(string) ([]byte, error) {
		return []byte("top\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\nbottom\n"), nil
	}

	updated := newUpdates()
	release := make(chan struct{})
	a := newApp(fakeOpener{release: release, result: openResult{snapshot: repository.Snapshot{
		Root:      "/work/conflict",
		Branch:    "main",
		Operation: "merge",
		Files: []repository.File{
			{Path: "conflict.txt", Status: "UU", Unstaged: true, HasMergeConflicts: true},
		},
	}}})
	a.workspaceTab = sectionChanges
	a.update = updated.update
	a.path = "/work/conflict"
	tt := ui.NewTester(a.view, 960, 640)
	t.Cleanup(tt.Close)

	openFixture(t, tt)
	close(release)
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()

	for _, text := range []string{
		"MERGE", "Continue", "Abort", "Conflict", "Conflict 1 of 1",
		"Use current", "Use incoming", "Mark resolved", "Open file in editor",
	} {
		if !tt.HasText(text) {
			t.Fatalf("conflict control %q not shown in texts %q", text, tt.Texts())
		}
	}
	if !tt.HasText("Use both") {
		more := "More conflict actions"
		if !tt.HasText("More") {
			more = "Resolve"
		}
		finishFrames(tt)
		if err := tt.Click(more); err != nil {
			t.Fatalf("open compact Resolve actions: %v", err)
		}
		redraw()
		tt.Frame()
		if !tt.HasText("Use both") {
			t.Fatalf("Use both is not reachable from Apply: %q", tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()
	}
}

// Naming the card in the picker names the open page too: the one repository
// has one label wherever it shows.
func TestShellCardRenameReachesTheTab(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))
	repo := s.activeTab()
	if err := tt.Click("New tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	redraw()
	tt.Frame()
	updated.waitForHistory(t, s.activeTab().app)
	redraw()
	redraw()
	tt.Frame()

	if err := tt.RightClick(nativePath("/work/project")); err != nil {
		t.Fatal(err)
	}
	redraw()
	redraw()
	tt.Frame()
	if err := tt.Click("Rename"); err != nil {
		t.Fatal(err)
	}
	redraw()
	redraw()
	tt.Frame()
	tt.Type("Client site")
	redraw()
	redraw()
	tt.Frame()
	if err := tt.Click("Save name"); err != nil {
		t.Fatal(err)
	}
	redraw()
	redraw()
	tt.Frame()
	redraw()
	redraw()
	tt.Frame()

	if got := repo.title(); got != "Client site" {
		t.Fatalf("the tab kept %q, want the card's name", got)
	}
}
