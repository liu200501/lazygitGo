package app

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestRecentPickerListsHistory(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: nativePath("/w/first-project"), LastOpened: timeNow()},
		recentRepository{Path: nativePath("/w/second-project"), LastOpened: timeNow()},
	)
	texts := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Recent folders", nativePath("/w/first-project"), nativePath("/w/second-project")} {
		if !strings.Contains(texts, want) {
			t.Errorf("picker does not show %q; texts=%v", want, tt.Texts())
		}
	}
	if a.state != stateEmpty {
		t.Fatalf("state changed without any action: %v", a.state)
	}
}

func TestRecentPickerOffersNoListWhenHistoryIsEmpty(t *testing.T) {
	_, tt, _ := recentTester(t)
	texts := strings.Join(tt.Texts(), " ")
	if strings.Contains(texts, "Recent folders") {
		t.Fatalf("the welcome text must stand in without history: %v", tt.Texts())
	}
	if !strings.Contains(texts, "Open a workspace") {
		t.Fatalf("welcome text missing: %v", tt.Texts())
	}
}

func TestRecentSearchOpensTheMatchingOriginalRepository(t *testing.T) {
	opener := &recordedOpener{snapshot: repository.Snapshot{Root: nativePath("/work/second"), Branch: "main"}}
	a := newApp(opener)
	a.state = stateEmpty
	a.recentRepositories = []recentRepository{
		{Path: nativePath("/work/first"), Name: "Alpha", LastOpened: timeNow()},
		{Path: nativePath("/work/second"), Name: "Beta", LastOpened: timeNow() - 60},
	}
	updates := newUpdates()
	a.update = updates.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Beta")
	redraw()
	tt.Frame()
	if len(a.visibleRecent) != 1 || a.visibleRecent[0] != 1 {
		t.Fatalf("filtered grid = %v, want original index [1]", a.visibleRecent)
	}
	if tt.HasText(nativePath("/work/first")) || !tt.HasText(nativePath("/work/second")) {
		t.Fatalf("search did not narrow the cards: %v", tt.Texts())
	}
	if err := tt.Click(nativePath("/work/second")); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		if a.state == stateReady && len(updates.done) == 0 {
			break
		}
		updates.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	if len(opener.opened) != 1 || opener.opened[0] != nativePath("/work/second") {
		t.Fatalf("filtered card opened %v, want /work/second", opener.opened)
	}
}

func TestRecentSearchNoMatchHasAHelpfulEmptyState(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: nativePath("/work/project"), LastOpened: timeNow()})
	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("nothing-here")
	redraw()
	tt.Frame()
	if !tt.HasText("No folders match your search") || tt.HasText(nativePath("/work/project")) {
		t.Fatalf("no-match state is missing or still shows the card: %v", tt.Texts())
	}
	if len(a.visibleRecent) != 0 {
		t.Fatalf("no-match grid contains %v", a.visibleRecent)
	}
}

func TestFilteredRecentRenameAndRemoveTargetTheOriginalCard(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: nativePath("/work/first"), Name: "Alpha", LastOpened: timeNow()},
		recentRepository{Path: nativePath("/work/second"), Name: "Beta", LastOpened: timeNow()})
	if err := tt.Click("Search recent folders"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Beta")
	redraw()
	tt.Frame()
	if err := tt.Click("More actions " + nativePath("/work/second")); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Rename"); err != nil {
		t.Fatal(err)
	}
	if a.renameRecentPath != nativePath("/work/second") || !a.showRenameRecent {
		t.Fatalf("rename targeted %q, open=%v", a.renameRecentPath, a.showRenameRecent)
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if err := tt.Click("More actions " + nativePath("/work/second")); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Remove from list"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if len(a.recentRepositories) != 1 || a.recentRepositories[0].Path != nativePath("/work/first") {
		t.Fatalf("remove left the wrong history: %+v", a.recentRepositories)
	}
}

func TestRecentRowContextMenuHidesEntry(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: nativePath("/w/keep"), LastOpened: timeNow()},
		recentRepository{Path: nativePath("/w/hide"), LastOpened: timeNow()})
	if err := tt.RightClick(nativePath("/w/hide")); err != nil {
		t.Fatalf("right click: %v", err)
	}
	redraw()
	tt.Frame()
	if a.state != stateEmpty {
		t.Fatalf("a right click must open the menu, not the repository: state=%v", a.state)
	}
	if !tt.HasText("Remove from list") {
		t.Fatalf("the row menu misses Remove from list: %v", tt.Texts())
	}
	if err := tt.Click("Remove from list"); err != nil {
		t.Fatalf("choose: %v", err)
	}
	// The menu defers the change to the next pass, so the frame that
	// still holds the menu keeps its rows.
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " ")
	if strings.Contains(texts, nativePath("/w/hide")) {
		t.Fatalf("entry was not hidden: %v", tt.Texts())
	}
	if !strings.Contains(texts, nativePath("/w/keep")) {
		t.Fatalf("the other entry went with it: %v", tt.Texts())
	}
	if len(a.recentRepositories) != 1 {
		t.Fatalf("history not updated: %+v", a.recentRepositories)
	}
}

func TestRecentRowOpensTheRepositoryOnAClick(t *testing.T) {
	a, tt, updates := recentTester(t, recentRepository{Path: nativePath("/work/project"), LastOpened: timeNow()})
	if err := tt.Click(nativePath("/work/project")); err != nil {
		t.Fatalf("click row: %v", err)
	}
	for range 8 {
		if a.state == stateReady && len(updates.done) == 0 {
			break
		}
		updates.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	if a.state != stateReady {
		t.Fatalf("one click did not open the repository: state=%v err=%q", a.state, a.errMessage)
	}
	if a.path != nativePath("/work/project") {
		t.Fatalf("opened path is %q, want the clicked repository", a.path)
	}
	// Opening it again moves it to the front of the history.
	if a.recentRepositories[0].Path != nativePath("/work/project") {
		t.Fatalf("opened repository not remembered: %+v", a.recentRepositories)
	}
}

func TestLinkedWorktreeBadgeSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	first := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root: nativePath("/work/feature"), Branch: "feature",
		Worktrees: []repository.Worktree{
			{Name: "project", Path: nativePath("/work/project"), Branch: "main", Main: true},
			{Name: "feature", Path: nativePath("/work/feature"), Branch: "feature", Current: true},
		},
	}}})
	first.pathUserData = dir
	first.path = nativePath("/work/feature")
	updated := newUpdates()
	first.update = updated.update
	first.beginOpen()
	for range 8 {
		if first.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	if first.state != stateReady {
		t.Fatalf("linked worktree did not open: %q", first.errMessage)
	}
	if len(first.recentRepositories) != 1 || !first.recentRepositories[0].Worktree ||
		first.recentRepositories[0].Branch != "feature" || first.recentRepositories[0].WorktreeName != "feature" ||
		first.recentRepositories[0].RepositoryPath != nativePath("/work/project") {
		t.Fatalf("linked-worktree identity was not remembered: %+v", first.recentRepositories)
	}

	second := newApp(fakeOpener{})
	second.pathUserData = dir
	loadRecentHistoryForTest(t, second)
	tt := ui.NewTester(second.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if len(second.recentRepositories) != 1 || !second.recentRepositories[0].Worktree {
		t.Fatalf("linked-worktree identity was not restored: %+v", second.recentRepositories)
	}
	badge, found := tt.Find("Worktree · feature")
	if !found {
		t.Fatalf("recent linked worktree has no branch badge: %v", tt.Texts())
	}
	path, found := tt.Find(nativePath("/work/feature"))
	if !found || badge.Y <= path.Y {
		t.Fatalf("worktree badge is not on the line beneath its path: path=%+v badge=%+v", path, badge)
	}
	owner, found := tt.Find("Main worktree · project")
	// The badge is a rounded pill whose text is centred in its padding, so it may
	// sit a pixel off the neighbouring plain text while sharing its line.
	if !found || math.Abs(float64(owner.Y-badge.Y)) > 1 || owner.X < badge.X+badge.W {
		t.Fatalf("worktree card does not identify its owning repository cleanly: path=%+v owner=%+v badge=%+v texts=%v", path, owner, badge, tt.Texts())
	}
	if tt.HasText("Main worktree: " + nativePath("/work/project")) {
		t.Fatalf("worktree card repeats the noisy owner path: %v", tt.Texts())
	}
}

func TestLoadHistoryRecoversExistingWorktreeBadge(t *testing.T) {
	repositories := t.TempDir()
	mainRoot := filepath.Join(repositories, "project")
	linkedRoot := filepath.Join(repositories, "feature")
	linkedAlias := filepath.Join(repositories, "feature-alias")
	linkedGitDir := filepath.Join(mainRoot, ".git", "worktrees", "feature")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(mainRoot, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(filepath.Join(linkedRoot, ".git"), "gitdir: "+linkedGitDir+"\n")
	write(filepath.Join(linkedGitDir, "commondir"), "../..\n")
	write(filepath.Join(linkedGitDir, "HEAD"), "ref: refs/heads/feature\n")
	if err := os.Symlink(linkedRoot, linkedAlias); err != nil {
		t.Skipf("cannot create a worktree-path symlink: %v", err)
	}

	historyDir := t.TempDir()
	old := []recentRepository{
		{Path: mainRoot, LastOpened: 1},
		{Path: linkedAlias, LastOpened: 2},
	}
	if err := saveRecentRepositories(historyDir, old); err != nil {
		t.Fatal(err)
	}
	a := newApp(fakeOpener{})
	a.pathUserData = historyDir
	loadRecentHistoryForTest(t, a)
	if len(a.recentRepositories) != 2 || a.recentRepositories[0].Branch != "main" ||
		a.recentRepositories[0].Worktree || !a.recentRepositories[1].Worktree ||
		a.recentRepositories[1].Branch != "feature" || a.recentRepositories[1].WorktreeName != "feature" ||
		a.recentRepositories[1].Path != linkedRoot || a.recentRepositories[1].RepositoryPath != mainRoot {
		t.Fatalf("existing card identities were not recovered: %+v", a.recentRepositories)
	}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if _, found := tt.Find("Worktree · feature"); !found {
		t.Fatalf("older linked-worktree card has no badge: %v", tt.Texts())
	}
	if _, found := tt.Find(linkedRoot); !found {
		t.Fatalf("worktree card does not show its real absolute path: %v", tt.Texts())
	}
	if _, found := tt.Find(linkedAlias); found {
		t.Fatalf("worktree card still shows its alias instead of its real path: %v", tt.Texts())
	}
	if _, found := tt.Find("Main worktree · " + repoName(mainRoot)); !found {
		t.Fatalf("worktree card does not show its owning repository: %v", tt.Texts())
	}
}

func TestRecentCardIdentityBadgeIsBelowPath(t *testing.T) {
	for _, test := range []struct {
		name string
		repo recentRepository
		want string
	}{
		{
			name: "main repository branch",
			repo: recentRepository{Path: nativePath("/work/project"), Branch: "main", LastOpened: timeNow()},
			want: "main",
		},
		{
			name: "detached worktree name",
			repo: recentRepository{Path: nativePath("/work/feature"), Worktree: true, WorktreeName: "feature-tree", Branch: "(no branch)", LastOpened: timeNow()},
			want: "Worktree · feature-tree",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, tt, _ := recentTester(t, test.repo)
			path, pathFound := tt.Find(test.repo.Path)
			badge, badgeFound := tt.Find(test.want)
			if !pathFound || !badgeFound {
				t.Fatalf("missing path or identity badge %q: %v", test.want, tt.Texts())
			}
			if badge.Y <= path.Y {
				t.Fatalf("identity badge is not beneath the path: path=%+v badge=%+v", path, badge)
			}
		})
	}
}

func TestRecentCardLongIdentityBadgeStaysInsideCard(t *testing.T) {
	name := strings.Repeat("typography-window-", 12)
	repo := recentRepository{
		Path: nativePath("/work/long-feature"), Worktree: true, WorktreeName: name,
		Branch: "(no branch)", LastOpened: timeNow(),
	}
	_, tt, _ := recentTester(t, repo)
	card, cardFound := tt.Find("Open " + repo.Path)
	badge, badgeFound := tt.Find("Worktree · " + name)
	if !cardFound || !badgeFound {
		t.Fatalf("long identity badge is missing: %v", tt.Texts())
	}
	// The identity pill is capped at 300px and must stay inside its card.
	if badge.W > 300 || badge.X < card.X || badge.X+badge.W > card.X+card.W {
		t.Fatalf("long identity badge escaped its card: card=%+v badge=%+v", card, badge)
	}
}

func TestRecentWorktreeCardMetadataHasBottomClearance(t *testing.T) {
	repo := recentRepository{
		Path: nativePath("/work/feature"), Worktree: true, WorktreeName: "feature",
		Branch: "(no branch)", RepositoryPath: nativePath("/work/project"), LastOpened: timeNow(),
	}
	_, tt, _ := recentTester(t, repo)
	card, cardFound := tt.Find("Open " + repo.Path)
	footer, footerFound := tt.Find("Worktree · feature")
	if !cardFound || !footerFound {
		t.Fatalf("worktree card or metadata is missing: %v", tt.Texts())
	}
	if footer.Y+footer.H+8 > card.Y+card.H {
		t.Fatalf("worktree card metadata touches its bottom border: card=%+v footer=%+v", card, footer)
	}
}

func TestOpeningMissingRecentWorktreeOnlyNotifies(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "deleted-worktree")
	a := newApp(repository.Opener{})
	a.recentRepositories = []recentRepository{{
		Path: missing, Worktree: true, WorktreeName: "deleted-worktree", LastOpened: timeNow(),
	}}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	a.openRecent(missing)
	if a.state != stateEmpty || a.errMessage != "" || a.crash != "" {
		t.Fatalf("missing worktree left Home in a failed state: state=%v err=%q crash=%q", a.state, a.errMessage, a.crash)
	}
	if len(a.pendingToasts) != 1 {
		t.Fatalf("missing-worktree notifications = %+v", a.pendingToasts)
	}
	toast := a.pendingToasts[0]
	if toast.kind != "warning" || toast.title != "Open worktree" ||
		!strings.Contains(toast.description, "Repository folder no longer exists") {
		t.Fatalf("missing-worktree notification = %+v", toast)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if !tt.HasText("Repository folder no longer exists") || tt.HasText("Could not open repository") {
		t.Fatalf("missing-worktree result is not just a notification: %v", tt.Texts())
	}
}

func TestHistoryStaysVisibleAfterAFailedOpen(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: nativePath("/w/keep"), LastOpened: timeNow()})
	a.state = stateError
	a.errMessage = "not a Git repository"
	redraw()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Could not open repository", "not a Git repository",
		"Recent folders", nativePath("/w/keep")} {
		if !strings.Contains(texts, want) {
			t.Errorf("the failed open hides %q; texts=%v", want, tt.Texts())
		}
	}
}

func TestEnterWithAnEmptyFieldOpensTheSelectedRow(t *testing.T) {
	opener := &recordedOpener{snapshot: repository.Snapshot{
		Root:   nativePath("/work/elsewhere"),
		Branch: "main",
	}}
	a := newApp(opener)
	a.state = stateEmpty
	a.recentRepositories = []recentRepository{{Path: nativePath("/w/chosen"), LastOpened: timeNow()}}
	updates := newUpdates()
	a.update = updates.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if a.path != "" {
		t.Fatalf("the picker must start with an empty field, got %q", a.path)
	}
	// The picker has no separate Open button: Enter in the field opens the
	// path it holds, or, while empty, the row the history highlights.
	openFixture(t, tt)
	for range 8 {
		if a.state == stateReady && len(updates.done) == 0 {
			break
		}
		updates.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	if a.state != stateReady {
		t.Fatalf("Enter did not use the highlighted row: state=%v err=%q", a.state, a.errMessage)
	}
	if len(opener.opened) != 1 || opener.opened[0] != nativePath("/w/chosen") {
		t.Fatalf("Enter used the field's inverse of the highlighted row: %v", opener.opened)
	}
}

// TestHistorySurvivesARestart is the promise of the picker: what an earlier
// run opened is on screen when the app starts again.
func TestHistorySurvivesARestart(t *testing.T) {
	dir := t.TempDir()

	// First run: the user opens a repository, which is written to disk.
	first := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root:   nativePath("/w/reopened"),
		Branch: "main",
	}}})
	first.pathUserData = dir
	first.state = stateEmpty
	first.path = nativePath("/w/reopened")
	updates := newUpdates()
	first.update = updates.update
	first.beginOpen()
	for range 8 {
		if first.state == stateReady && len(updates.done) == 0 {
			break
		}
		updates.waitForUpdate(t)
	}
	if first.state != stateReady {
		t.Fatalf("first run did not open the repository: state=%v err=%q", first.state, first.errMessage)
	}

	// Second run: a fresh app, as the launcher starts it, reads the file.
	second := newApp(fakeOpener{})
	second.pathUserData = dir
	loadRecentHistoryForTest(t, second)
	if len(second.recentRepositories) != 1 || second.recentRepositories[0].Path != nativePath("/w/reopened") {
		t.Fatalf("history lost across a restart: %+v", second.recentRepositories)
	}
	tt := ui.NewTester(second.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"Recent folders", nativePath("/w/reopened")} {
		if !strings.Contains(texts, want) {
			t.Errorf("homepage misses %q after a restart; texts=%v", want, tt.Texts())
		}
	}
}

// A card's name is the card's alone: its More menu opens a modal that names
// it, and the repository's path is untouched.
func TestRecentCardNameIsRenamedFromMoreMenu(t *testing.T) {
	dir := t.TempDir()
	a, tt, _ := recentTester(t,
		recentRepository{Path: nativePath("/w/client/project"), LastOpened: timeNow()},
		recentRepository{Path: nativePath("/w/other/project"), LastOpened: timeNow() - 60},
	)
	a.pathUserData = dir
	if err := tt.Click("More actions " + nativePath("/w/client/project")); err != nil {
		t.Fatalf("open the card actions: %v", err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Rename"); err != nil {
		t.Fatalf("open the rename modal: %v", err)
	}
	redraw()
	tt.Frame()
	if !a.showRenameRecent {
		t.Fatal("the More menu opened no rename modal")
	}
	if a.state != stateEmpty {
		t.Fatalf("renaming must name the card, not open it: state=%v", a.state)
	}
	for _, want := range []string{"Rename repository", "Card name", "Save name"} {
		if !tt.HasText(want) {
			t.Fatalf("the rename modal is missing %q: %v", want, tt.Texts())
		}
	}
	tt.Type("Client site")
	redraw()
	tt.Frame()
	if err := tt.Click("Save name"); err != nil {
		t.Fatalf("save the name: %v", err)
	}
	// The frame that holds the form leaves the list to the next pass, as a
	// removal does.
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()

	if a.showRenameRecent {
		t.Fatal("saving left the rename modal open")
	}
	if got := a.recentRepositories[0].Name; got != "Client site" {
		t.Fatalf("the card's name is %q, want Client site", got)
	}
	if got := a.recentRepositories[0].Path; got != nativePath("/w/client/project") {
		t.Fatalf("the repository path changed to %q", got)
	}
	texts := strings.Join(tt.Texts(), " ")
	if !strings.Contains(texts, "Client site") {
		t.Fatalf("the renamed card still shows its folder name: %v", tt.Texts())
	}
	// The name is written to the store, so the next start shows it.
	stored := loadRecentRepositories(dir)
	if len(stored) != 2 || stored[0].Name != "Client site" ||
		stored[0].Path != nativePath("/w/client/project") {
		t.Fatalf("the name did not reach the store: %+v", stored)
	}
}

// Escape closes the rename modal without touching the name.
func TestRecentRenameEscapeLeavesTheNameAlone(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: nativePath("/w/project"), LastOpened: timeNow(), Name: "Old name"},
	)
	if err := tt.Click("More actions " + nativePath("/w/project")); err != nil {
		t.Fatalf("open the card actions: %v", err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Rename"); err != nil {
		t.Fatalf("open the rename modal: %v", err)
	}
	redraw()
	tt.Frame()
	tt.Type("New name")
	redraw()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if a.showRenameRecent {
		t.Fatal("Escape left the rename modal open")
	}
	if got := a.recentRepositories[0].Name; got != "Old name" {
		t.Fatalf("Escape changed the name to %q", got)
	}
}

// An empty name, or the folder's own, leaves the card showing the folder
// name; the context menu offers the same rename as the pencil.
func TestRecentRenameClearsBackToTheFolderName(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: nativePath("/w/project"), LastOpened: timeNow(), Name: "Nickname"},
	)
	if err := tt.RightClick(nativePath("/w/project")); err != nil {
		t.Fatalf("right click: %v", err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Rename") {
		t.Fatalf("the row menu misses Rename: %v", tt.Texts())
	}
	if err := tt.Click("Rename"); err != nil {
		t.Fatalf("choose Rename: %v", err)
	}
	redraw()
	tt.Frame()
	if !a.showRenameRecent {
		t.Fatal("Rename opened no modal")
	}
	// The field starts on the name the card holds, so it can be replaced.
	if a.renameRecentName != "Nickname" {
		t.Fatalf("the field starts at %q, want the card's name", a.renameRecentName)
	}
	a.renameRecentName = ""
	if err := tt.Click("Save name"); err != nil {
		t.Fatalf("save the empty name: %v", err)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if got := a.recentRepositories[0].Name; got != "" {
		t.Fatalf("the card kept the name %q", got)
	}
	texts := strings.Join(tt.Texts(), " ")
	if strings.Contains(texts, "Nickname") || !strings.Contains(texts, "project") {
		t.Fatalf("the card does not fall back to its folder name: %v", tt.Texts())
	}
}

// Enter in the rename field saves the name, and is not also the picker's key
// to open the repository behind the modal.
func TestRecentRenameSavesOnEnter(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: nativePath("/w/project"), LastOpened: timeNow()},
	)
	if err := tt.Click("More actions " + nativePath("/w/project")); err != nil {
		t.Fatalf("open the card actions: %v", err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Rename"); err != nil {
		t.Fatalf("open the rename modal: %v", err)
	}
	redraw()
	tt.Frame()
	tt.Type("House")
	redraw()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if a.showRenameRecent {
		t.Fatal("Enter left the rename modal open")
	}
	if a.state != stateEmpty {
		t.Fatalf("Enter in the field opened the repository: state=%v", a.state)
	}
	if got := a.recentRepositories[0].Name; got != "House" {
		t.Fatalf("Enter saved the name %q", got)
	}
}
