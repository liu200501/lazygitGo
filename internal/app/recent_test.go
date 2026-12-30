package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestRememberRecentMovesToFrontAndDropsDuplicates(t *testing.T) {
	references := []recentRepository{{Path: nativePath("/w/a"), LastOpened: 1}, {Path: nativePath("/w/b"), LastOpened: 2}}
	out := rememberRecent(references, nativePath("/w/b"), 99, defaultRecentRepositories)
	if len(out) != 2 {
		t.Fatalf("want 2 repositories, got %d", len(out))
	}
	if out[0].Path != nativePath("/w/b") || out[0].LastOpened != 99 {
		t.Fatalf("reopened repository is not first with the new time: %+v", out[0])
	}
	if out[1].Path != nativePath("/w/a") {
		t.Fatalf("older repository missing: %+v", out)
	}
	// The caller's slice is never shared with the app's copy.
	references[0].Path = "/changed"
	if out[1].Path != nativePath("/w/a") {
		t.Fatalf("rememberRecent returned a slice sharing its input: %+v", out)
	}
}

func TestRememberRecentCapsTheListAndIgnoresEmptyPaths(t *testing.T) {
	var out []recentRepository
	for i := range defaultRecentRepositories + 3 {
		out = rememberRecent(out, repoPath(i), int64(i), defaultRecentRepositories)
	}
	if len(out) != defaultRecentRepositories {
		t.Fatalf("want %d stored, got %d", defaultRecentRepositories, len(out))
	}
	if out[0].Path != repoPath(defaultRecentRepositories+2) {
		t.Fatalf("newest repository should be first, got %q", out[0].Path)
	}
	if kept := rememberRecent(out, "  ", 1, defaultRecentRepositories); len(kept) != len(out) {
		t.Fatalf("an empty path must not enter the list: %+v", kept)
	}
}

func TestRememberRecentSeparatesRemoteProfilesAndCanonicalizesRoots(t *testing.T) {
	references := []recentRepository{{Path: "ssh://first/work/old/../project", LastOpened: 1, Name: "Remote"}}
	references = rememberRecent(references, "ssh://first/work/project", 2, defaultRecentRepositories)
	references = rememberRecent(references, "ssh://first/work/./project/../project", 3, defaultRecentRepositories)
	if len(references) != 1 || references[0].Path != "ssh://first/work/project" ||
		references[0].LastOpened != 3 || references[0].Name != "Remote" {
		t.Fatalf("canonical remote reopen created incorrect history: %+v", references)
	}
	references = rememberRecent(references, "ssh://second/work/project", 4, defaultRecentRepositories)
	if len(references) != 2 {
		t.Fatalf("identical roots on different SSH profiles were deduplicated: %+v", references)
	}
}

func TestRememberOpenedKeepsRemoteWorktreeRepositoryIdentity(t *testing.T) {
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "builder", Root: "/srv/feature"}
	a.snapshot = repository.Snapshot{
		Root: "/srv/feature", Branch: "feature",
		Worktrees: []repository.Worktree{
			{Name: "project", Path: "/srv/project", Branch: "main", Main: true},
			{Name: "feature", Path: "/srv/feature", Branch: "feature", Current: true},
		},
	}
	a.rememberOpened(a.location.String())
	if len(a.recentRepositories) != 1 || a.recentRepositories[0].Path != "ssh://builder/srv/feature" ||
		a.recentRepositories[0].RepositoryPath != "ssh://builder/srv/project" {
		t.Fatalf("remote worktree ownership was not preserved: %+v", a.recentRepositories)
	}
}

func TestRememberRecentStoresTheRealAbsoluteWorktreePath(t *testing.T) {
	root := t.TempDir()
	worktree := filepath.Join(root, "feature")
	if err := os.Mkdir(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "feature-alias")
	if err := os.Symlink(worktree, alias); err != nil {
		t.Skipf("cannot create a worktree-path symlink: %v", err)
	}
	relative, err := filepath.Rel(mustWorkingDirectory(t), alias)
	if err != nil {
		t.Fatal(err)
	}
	got := rememberRecent(nil, relative, 99, defaultRecentRepositories)
	real, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != real || !filepath.IsAbs(got[0].Path) {
		t.Fatalf("worktree path is not its real absolute location: got %+v, want %q", got, real)
	}
}

func mustWorkingDirectory(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDelayedRecentHistoryLoadMergesWithoutBlockingNewerCards(t *testing.T) {
	dir := t.TempDir()
	stored := []recentRepository{
		{Path: nativePath("/w/stored"), LastOpened: 1, Name: "Stored name"},
		{Path: nativePath("/w/loaded-only"), LastOpened: 2, Name: "Loaded"},
	}
	if err := saveRecentRepositories(dir, stored); err != nil {
		t.Fatal(err)
	}
	originalIdentity := recentIdentityForPath
	t.Cleanup(func() { recentIdentityForPath = originalIdentity })
	release := make(chan struct{})
	recentIdentityForPath = func(string) (recentIdentity, bool) {
		<-release
		return recentIdentity{}, false
	}

	a := newApp(fakeOpener{})
	a.pathUserData = dir
	updated := newUpdates()
	a.update = updated.update
	a.recentRepositories = []recentRepository{
		{Path: nativePath("/w/current"), LastOpened: 4, Name: "Current"},
		{Path: nativePath("/w/stored"), LastOpened: 3, Name: "Edited meanwhile"},
	}
	a.historyRevision = 1
	a.loadHistory()
	if !a.historyLoading || a.historyLoaded {
		t.Fatal("history did not enter its background-loading state")
	}
	if len(a.recentRepositories) != 2 || a.recentRepositories[1].Name != "Edited meanwhile" {
		t.Fatalf("starting the delayed read replaced newer cards: %+v", a.recentRepositories)
	}
	// Another tab can rename a card before this tab has loaded that card.
	a.setRecentName(nativePath("/w/loaded-only"), "Renamed before arrival")
	close(release)
	updated.waitForUpdate(t)
	if a.historyLoading || !a.historyLoaded {
		t.Fatal("the completed background read did not settle history state")
	}
	want := []recentRepository{
		{Path: nativePath("/w/current"), LastOpened: 4, Name: "Current"},
		{Path: nativePath("/w/stored"), LastOpened: 3, Name: "Edited meanwhile"},
		{Path: nativePath("/w/loaded-only"), LastOpened: 2, Name: "Renamed before arrival"},
	}
	if len(a.recentRepositories) != len(want) {
		t.Fatalf("merged history = %+v, want %+v", a.recentRepositories, want)
	}
	for index := range want {
		if a.recentRepositories[index] != want[index] {
			t.Fatalf("merged history[%d] = %+v, want %+v", index, a.recentRepositories[index], want[index])
		}
	}
}

func TestRecentStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := []recentRepository{{Path: nativePath("/w/a"), LastOpened: 42}, {Path: nativePath("/w/b"), LastOpened: 7}}
	if err := saveRecentRepositories(dir, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got := loadRecentRepositories(dir)
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("round trip changed the history: want %+v, got %+v", want, got)
	}
	if !filepath.IsAbs(recentStorePath(dir)) {
		t.Fatalf("history path is not absolute: %q", recentStorePath(dir))
	}
}

func TestRecentStoreToleratesAMissingOrDamagedFile(t *testing.T) {
	dir := t.TempDir()
	missing := loadRecentRepositories(dir)
	if missing != nil {
		t.Fatalf("a missing file must give an empty history, got %+v", missing)
	}
	if err := os.WriteFile(recentStorePath(dir), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	damaged := loadRecentRepositories(dir)
	if damaged != nil {
		t.Fatalf("a damaged file must give an empty history, got %+v", damaged)
	}
	// No directory to store in is not an error either.
	if err := saveRecentRepositories("", nil); err != nil {
		t.Fatalf("saving without a directory: %v", err)
	}
}

// recentTester builds an app still on the picker with the given history.
func recentTester(t *testing.T, repositories ...recentRepository) (*app, *ui.Tester, *updates) {
	t.Helper()
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root:   nativePath("/work/project"),
		Branch: "main",
		Files:  []repository.File{{Path: "one.txt", Status: "M ", Staged: true, Tracked: true}},
	}}})
	a.state = stateEmpty
	a.recentRepositories = repositories
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	// Build one frame so the labels exist to click.
	tt.Frame()
	return a, tt, updated
}

func TestFilterRecentMatchesNamesAndPathsWithoutLosingOriginalIndices(t *testing.T) {
	repositories := []recentRepository{
		{Path: nativePath("/work/api"), Name: "Backend service"},
		{Path: nativePath("/work/website")},
		{Path: nativePath("/work/mobile"), Name: "Client app"},
	}
	got := filterRecent(repositories, "CLIENT")
	if len(got) != 1 || got[0] != 2 {
		t.Fatalf("nickname match = %v, want original index [2]", got)
	}
	got = filterRecent(repositories, "site")
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("path match = %v, want original index [1]", got)
	}
	got = filterRecent(repositories, "work")
	if len(got) != 3 {
		t.Fatalf("shared path should match every entry, got %v", got)
	}
	if got := filterRecent(repositories, "missing"); len(got) != 0 {
		t.Fatalf("unmatched filter returned %v", got)
	}
}

func TestOpenedRepositoryIsRemembered(t *testing.T) {
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{
		Root: nativePath("/work/new-project"), Branch: "main",
	}}})
	updated := newUpdates()
	a.update = updated.update
	a.state = stateEmpty
	a.path = nativePath("/work/new-project") + "/"
	a.beginOpen()
	for range 8 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	if a.state != stateReady {
		t.Fatalf("open failed: state=%v err=%q", a.state, a.errMessage)
	}
	if len(a.recentRepositories) != 1 || a.recentRepositories[0].Path != nativePath("/work/new-project") {
		t.Fatalf("history not kept after an open: %+v", a.recentRepositories)
	}
}

func TestOpeningMissingRecentWorktreeWithExistingTabOnlyNotifies(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "deleted-worktree")
	if err := os.Mkdir(missing, 0o700); err != nil {
		t.Fatal(err)
	}
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	home := s.activeTab()
	opened := readyShellTab(s, missing)
	s.activate(s.indexOf(opened))
	tt.Frame()
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	s.activate(s.indexOf(home))
	home.app.recentRepositories = []recentRepository{{
		Path: missing, Worktree: true, WorktreeName: "deleted-worktree", LastOpened: timeNow(),
	}}
	tt.Frame()
	home.app.openRecent(missing)
	if s.activeTab() != home {
		t.Fatalf("missing worktree activated its stale page instead of Home: %v", s.tabTitles())
	}
	if title := home.title(); title != "Home" {
		t.Fatalf("missing worktree renamed Home to %q", title)
	}
	if home.app.state != stateEmpty || home.app.errMessage != "" || home.app.crash != "" {
		t.Fatalf("missing worktree left Home in a failed state: state=%v err=%q crash=%q", home.app.state, home.app.errMessage, home.app.crash)
	}
	if len(home.app.pendingToasts) != 1 {
		t.Fatalf("missing-worktree notifications = %+v", home.app.pendingToasts)
	}
	toast := home.app.pendingToasts[0]
	if toast.kind != "warning" || toast.title != "Open worktree" ||
		!strings.Contains(toast.description, "Repository folder no longer exists") {
		t.Fatalf("missing-worktree notification = %+v", toast)
	}
	tt.Frame()
	if tt.HasText("Could not open repository") {
		t.Fatalf("missing worktree showed an error screen: %v", tt.Texts())
	}
}

func TestHistoryWaitsForTheDataDirectory(t *testing.T) {
	dir := t.TempDir()
	want := []recentRepository{{Path: nativePath("/w/waited"), LastOpened: 5}}
	if err := saveRecentRepositories(dir, want); err != nil {
		t.Fatalf("save: %v", err)
	}

	a := newApp(fakeOpener{})
	// Before a window exists there may be no directory to read from; the
	// picker then starts empty instead of failing, and tries again.
	loadRecentHistoryForTest(t, a)
	if a.historyLoaded {
		t.Fatal("the history must not be considered read without a directory")
	}
	if len(a.recentRepositories) != 0 {
		t.Fatalf("nothing could have been read: %+v", a.recentRepositories)
	}

	a.pathUserData = dir
	loadRecentHistoryForTest(t, a)
	if !a.historyLoaded || len(a.recentRepositories) != 1 ||
		a.recentRepositories[0].Path != nativePath("/w/waited") {
		t.Fatalf("history not read once the directory was known: loaded=%v %+v",
			a.historyLoaded, a.recentRepositories)
	}

	// Reading it again never overwrites what the running app has in memory.
	a.recentRepositories = nil
	loadRecentHistoryForTest(t, a)
	if a.recentRepositories != nil {
		t.Fatalf("the file was re-read on a later pass: %+v", a.recentRepositories)
	}
}

// recordedOpener remembers the paths it was asked to open, so a test can
// check which repository the picker handed over.
type recordedOpener struct {
	snapshot repository.Snapshot
	opened   []string
	inited   []string
	initErr  error
	// notRepository makes Open refuse until Init has run, as a plain folder
	// does, and lets the picker adopt it afterwards.
	notRepository bool
}

func (o *recordedOpener) Open(_ context.Context, path string) (repository.Session, error) {
	o.opened = append(o.opened, path)
	if o.notRepository {
		return nil, repository.ErrNotRepository
	}
	return fakeSession{snapshot: o.snapshot}, nil
}

func (o *recordedOpener) Init(_ context.Context, path string) error {
	o.inited = append(o.inited, path)
	if o.initErr != nil {
		return o.initErr
	}
	o.notRepository = false
	return nil
}

func (o *recordedOpener) CreateWorkspaceFolder(_ context.Context, path string) error {
	return os.MkdirAll(path, 0o755)
}

// repoPath names a distinct repository path for index i.
func repoPath(i int) string {
	return nativePath("/work/repo-") + string(rune('a'+i))
}

// The name given to a card survives opening the repository again: it belongs
// to the card, not to one opening of it.
func TestRememberRecentKeepsTheCardName(t *testing.T) {
	out := rememberRecent([]recentRepository{
		{Path: nativePath("/w/a"), LastOpened: 1, Name: "Client site"},
	}, nativePath("/w/a"), 99, defaultRecentRepositories)
	if out[0].Name != "Client site" {
		t.Fatalf("reopening dropped the card's name: %+v", out[0])
	}
	if out[0].LastOpened != 99 {
		t.Fatalf("reopening did not move the entry to now: %+v", out[0])
	}
}

// A name is bounded to what a card can show, and the folder's own name is
// the same as having none: the card falls back to it either way.
func TestRecentCardNameIsBoundedAndFallsBackToTheFolderName(t *testing.T) {
	a, _, _ := recentTester(t,
		recentRepository{Path: nativePath("/w/project"), LastOpened: timeNow()},
	)
	a.pathUserData = t.TempDir()
	long := "名" + strings.Repeat("字", recentNameLimit+5)
	if !a.renameRecentEntry(nativePath("/w/project"), long) {
		t.Fatal("the name was not stored")
	}
	if got := []rune(a.recentRepositories[0].Name); len(got) != recentNameLimit {
		t.Fatalf("the name was stored %d characters long, want %d", len(got), recentNameLimit)
	}
	if got := a.recentRepositories[0].displayName(); got != a.recentRepositories[0].Name {
		t.Fatalf("the card shows %q, not the name given", got)
	}

	if !a.renameRecentEntry(nativePath("/w/project"), "project") {
		t.Fatal("the folder's own name was not taken as a clearing")
	}
	if got := a.recentRepositories[0].Name; got != "" {
		t.Fatalf("the card kept the name %q", got)
	}
	if got := a.recentRepositories[0].displayName(); got != "project" {
		t.Fatalf("the card shows %q, want the folder name", got)
	}
}

// A repository that opened with degraded optional data tells the user once,
// with the details from the snapshot.
func TestOpenedSnapshotWithWarningsNotifiesTheUser(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/late")})
	s.pathUserData = t.TempDir()
	a := s.activeApp()
	if a == nil {
		t.Fatal("no active page")
	}
	snapshot := repository.Snapshot{
		Root:     nativePath("/work/late"),
		Branch:   "main",
		Warnings: []string{"Repository operations could not be read: permission denied"},
	}
	updated := newUpdates()
	a.update = updated.update
	a.state = stateEmpty
	a.snapshot = repository.Snapshot{}
	a.installOpenedRepository(nil, snapshot)
	if len(a.pendingToasts) != 1 {
		t.Fatalf("degraded open produced %d notifications, want 1", len(a.pendingToasts))
	}
	toast := a.pendingToasts[0]
	if toast.title != "Repository opened with limited data" {
		t.Fatalf("degraded open toast title = %q", toast.title)
	}
	if !strings.Contains(toast.description, "permission denied") {
		t.Fatalf("degraded open toast did not carry the reason: %q", toast.description)
	}
}

// rememberOpened rebuilds the history entry for a reopened repository: the
// remembered tab color must survive it.
func TestRememberOpenedKeepsTabColor(t *testing.T) {
	a := newApp(pathOpener{})
	a.pathUserData = t.TempDir()
	a.recentRepositories = []recentRepository{{Path: nativePath("/work/project"), TabColor: "#c56f6f"}}
	a.snapshot = repository.Snapshot{Root: nativePath("/work/project"), Branch: "main"}
	a.rememberOpened(nativePath("/work/project"))
	for _, repo := range a.recentRepositories {
		if cleanRepoPath(repo.Path) == nativePath("/work/project") {
			if repo.TabColor != "#c56f6f" {
				t.Fatalf("rememberOpened dropped the tab color: %q", repo.TabColor)
			}
			return
		}
	}
	t.Fatal("the repository lost its recent entry")
}

func TestRecentLimitIsTheUsersChoice(t *testing.T) {
	for chosen, want := range map[int]int{0: defaultRecentRepositories, 1: 5, 20: 20, 500: 100} {
		if got := normalizeRecentLimit(chosen); got != want {
			t.Fatalf("limit %d gives %d, want %d", chosen, got, want)
		}
	}
	var out []recentRepository
	for i := range 30 {
		out = rememberRecent(out, repoPath(i), int64(i), 20)
	}
	if len(out) != 20 {
		t.Fatalf("kept %d, want 20", len(out))
	}
}
