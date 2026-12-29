package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	s "github.com/egoist/mygo/style"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// recentRepository is one repository or plain Editor folder the app opened,
// kept so the appropriate Home tab can offer it again on the next start.
type recentRepository struct {
	Path       string `json:"path"`
	LastOpened int64  `json:"lastOpened"`
	// EditorOnly keeps plain folders on Home's Editor tab, independently of
	// Git repositories. Existing history without this field remains Git history.
	EditorOnly bool `json:"editorOnly,omitempty"`
	// Name is the label the picker shows for this card instead of the
	// folder's name, "" while it has none. It is the user's name for the
	// card alone: the folder, and the repository in it, keep their own.
	Name string `json:"name,omitempty"`
	// Worktree remembers that this checkout is linked to another main
	// worktree, so the homepage can distinguish it without opening it first.
	Worktree bool `json:"worktree,omitempty"`
	// Branch and WorktreeName retain the identity shown beneath the card's
	// path. A detached worktree has no branch, so its own name is the fallback.
	Branch       string `json:"branch,omitempty"`
	WorktreeName string `json:"worktreeName,omitempty"`
	// RepositoryPath identifies the main worktree that owns this linked
	// checkout. It is distinct from Path, which remains the checkout itself.
	RepositoryPath string `json:"repositoryPath,omitempty"`
	// TabColor is the background the repository's tab keeps while open: one of
	// the accent swatches, or a #rrggbb custom color. Empty keeps the theme's
	// own tab background.
	TabColor string `json:"tabColor,omitempty"`
	// PerformanceHintOff records that the user asked not to be reminded about
	// repository performance settings for this repository. It lives in the
	// entry, so removing the entry from the recent list forgets the choice.
	PerformanceHintOff bool `json:"performanceHintOff,omitempty"`
	// Pinned keeps the card at the top of Home's list, whatever the sort, and
	// keeps it from falling off the history's cap.
	Pinned bool `json:"pinned,omitempty"`
	// InMore puts the card under More, the folded end of Home's list, and keeps
	// it from falling off the history's cap.
	InMore bool `json:"inMore,omitempty"`
	// LastFile is the file the Editor page last had open in this folder, as a
	// path inside it, so entering the page again opens it where it was left.
	LastFile string `json:"lastFile,omitempty"`
}

// recentNameLimit bounds a card's name, in characters, so a long one cannot
// outgrow the card it is drawn on.
const recentNameLimit = 40

// filterRecent returns the original indices of entries whose nickname, folder
// name, or path contains the query. Keeping indices rather than copies is what
// lets a filtered card retain all of the ordinary card actions.
func filterRecent(repositories []recentRepository, query string) []int {
	return filterRecentMode(repositories, query, nil)
}

// filterRecentMode is filterRecent restricted to one Home tab when editorOnly
// is non-nil. Its results remain indices into the shared, persistent history.
func filterRecentMode(repositories []recentRepository, query string, editorOnly *bool) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	visible := make([]int, 0, len(repositories))
	// Older history can hold one path both as a repository and as a plain
	// folder. Listing both would draw two cards for one workspace, so the
	// repository's card stands for it.
	repositoryPaths := map[string]bool{}
	if editorOnly == nil {
		for _, repo := range repositories {
			if !repo.EditorOnly {
				repositoryPaths[cleanRecentPath(repo.Path)] = true
			}
		}
	}
	for i, repo := range repositories {
		if editorOnly != nil && repo.EditorOnly != *editorOnly {
			continue
		}
		if editorOnly == nil && repo.EditorOnly && repositoryPaths[cleanRecentPath(repo.Path)] {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(repo.displayName()), query) ||
			strings.Contains(strings.ToLower(repo.Path), query) {
			visible = append(visible, i)
		}
	}
	return visible
}

// displayName is the card's title: the name given to the entry, or the
// folder's own while it has none.
func (r recentRepository) displayName() string {
	if name := strings.TrimSpace(r.Name); name != "" {
		return name
	}
	return repoName(r.Path)
}

// renamed reports whether the card carries a name of its own, rather than the
// folder's.
func (r recentRepository) renamed() bool {
	name := strings.TrimSpace(r.Name)
	return name != "" && name != repoName(r.Path)
}

// How many repositories the history keeps; the oldest falls off beyond it. The
// user chooses the number.
const (
	leastRecentRepositories   = 5
	mostRecentRepositories    = 100
	defaultRecentRepositories = 50
)

func normalizeRecentLimit(limit int) int {
	if limit == 0 {
		return defaultRecentRepositories
	}
	return min(max(limit, leastRecentRepositories), mostRecentRepositories)
}

// recentRepositoriesFile is the name of the history inside MyGo's user data
// directory (~/Library/Application Support, $XDG_CONFIG_HOME or %AppData%,
// joined with the application name).
const recentRepositoriesFile = "recent-repositories.json"

// recentStorePath names the history file inside dir, "" when there is no
// directory to store it in.
func recentStorePath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, recentRepositoriesFile)
}

// recentTabColorHex returns the remembered tab background for path, if any.
func (a *app) recentTabColorHex(path string) (string, bool) {
	want := drawnRepoPath(path)
	for _, repo := range a.recentRepositories {
		if repo.EditorOnly {
			continue
		}
		if cleanRecentPath(repo.Path) == want && repo.TabColor != "" {
			return repo.TabColor, true
		}
	}
	return "", false
}

// recentTabColor returns the remembered tab background color for path, if any.
func (a *app) recentTabColor(path string) (s.Color, bool) {
	hex, ok := a.recentTabColorHex(path)
	if !ok {
		return s.Color{}, false
	}
	color, ok := parseCustomAccent(hex)
	return color, ok
}

// rememberTabColor stores path's tab background in the history, replacing
// whatever it had. Unknown or absent colors keep the remembered one as it is.
func (a *app) rememberTabColor(path, hex string) {
	if _, ok := parseCustomAccent(hex); !ok {
		return
	}
	a.changeTabColor(path, hex)
}

// setRecentTabColor gives the card for path the color, "" for none, in memory
// alone, so that every page of the window has it before one stores the
// history. It reports whether anything changed.
func (a *app) setRecentTabColor(path, hex string) bool {
	want := cleanRepoPath(path)
	changed := false
	for i := range a.recentRepositories {
		r := &a.recentRepositories[i]
		if !r.EditorOnly && r.TabColor != hex && cleanRecentPath(r.Path) == want {
			r.TabColor = hex
			changed = true
		}
	}
	if changed {
		a.historyRevision++
	}
	return changed
}

// changeTabColor does so on every page, Home among them, which shows the color
// too, and stores the history.
func (a *app) changeTabColor(path, hex string) {
	if !a.setRecentTabColor(path, hex) {
		return
	}
	if a.onRecentTabColor != nil {
		a.onRecentTabColor(path, hex)
	}
	_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
}

// setRecentPinned pins or unpins the card for path in the given tab of Home,
// and stores the history.
func (a *app) setRecentPinned(path string, editorOnly, pinned bool) {
	changed := false
	for i := range a.recentRepositories {
		r := &a.recentRepositories[i]
		if r.EditorOnly != editorOnly || r.Path != path || r.Pinned == pinned {
			continue
		}
		r.Pinned = pinned
		changed = true
	}
	if changed {
		a.historyRevision++
		_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
	}
}

// forgetTabColor clears path's remembered tab background, so the tab returns
// to the theme's own colors.
func (a *app) forgetTabColor(path string) { a.changeTabColor(path, "") }

// loadRecentRepository reads the history stored in the directory dir. It
// never fails the app: a missing or damaged file gives an empty history.
func loadRecentRepositories(dir string) []recentRepository {
	path := recentStorePath(dir)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var repositories []recentRepository
	if err := json.Unmarshal(data, &repositories); err != nil {
		return nil
	}
	return repositories
}

// saveRecentRepositories writes the history to the directory dir, creating it
// when needed. The write is atomic: a crash mid-write leaves the last good
// file rather than a truncated one.
func saveRecentRepositories(dir string, repositories []recentRepository) error {
	path := recentStorePath(dir)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(repositories, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// rememberRecent puts path first in the history at now (Unix time), dropping
// a second entry for it and, past the cap, the entry opened longest ago. The
// name given to the entry stays with it, because it belongs to the repository
// rather than to one opening of it. It copies, so the caller's slice is never
// shared with the app's.
func rememberRecent(repositories []recentRepository, path string, now int64, limit int) []recentRepository {
	return rememberRecentMode(repositories, path, now, limit, false)
}

// rememberRecentMode keeps independent per-tab caps and identities in the
// shared history. The same folder may therefore be a Git and an Editor card,
// while opening one never evicts or reclassifies the other.
func rememberRecentMode(repositories []recentRepository, path string, now int64, limit int, editorOnly bool) []recentRepository {
	// Local cards name the checkout itself: make the path absolute and resolve
	// aliases, so a linked worktree never appears under an application's alias.
	path = cleanRepoPath(path)
	if path == "" || path == "." {
		return repositories
	}
	out := make([]recentRepository, 0, len(repositories)+1)
	out = append(out, recentRepository{Path: path, LastOpened: now, EditorOnly: editorOnly})
	kept := 1
	for _, r := range repositories {
		if r.EditorOnly != editorOnly {
			if r.InMore && cleanRecentPath(r.Path) == path {
				out[0].InMore = true
			}
			out = append(out, r)
			continue
		}
		if cleanRepoPath(r.Path) == path {
			out[0].Name = r.Name
			out[0].TabColor = r.TabColor
			out[0].PerformanceHintOff = r.PerformanceHintOff
			out[0].Pinned = r.Pinned
			out[0].InMore = out[0].InMore || r.InMore
			out[0].LastFile = r.LastFile
			continue
		}
		if r.InMore {
			out = append(out, r)
			continue
		}
		if kept < limit || r.Pinned {
			out = append(out, r)
			kept++
		}
	}
	return out
}

// recentNameForStorage turns what the field holds into the name an entry
// keeps: an empty name, or the folder's own, clears the name, and a long one
// stops at what a card or a pill can show.
func recentNameForStorage(path, name string) string {
	name = strings.TrimSpace(name)
	if name == repoName(path) {
		return ""
	}
	if runes := []rune(name); len(runes) > recentNameLimit {
		name = strings.TrimSpace(string(runes[:recentNameLimit]))
	}
	return name
}

// renameRecentEntry gives the entry for path the name, and stores the history.
// An empty name, or the folder's own, leaves the card showing the folder name.
// It reports whether anything changed.
func (a *app) renameRecentEntry(path, name string) bool {
	if !a.setRecentName(path, recentNameForStorage(path, name)) {
		return false
	}
	_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
	return true
}

// setRecentName changes the name the in-memory entry for path holds, without
// writing the history, so a name can reach every page of the window before
// one of them stores it.
func (a *app) setRecentName(path, name string) bool {
	want := cleanRecentPath(path)
	if a.recentNameOverrides == nil {
		a.recentNameOverrides = make(map[string]string)
	}
	a.recentNameOverrides[want] = name
	changed := false
	for i := range a.recentRepositories {
		if cleanRecentPath(a.recentRepositories[i].Path) != want ||
			a.recentRepositories[i].Name == name {
			continue
		}
		a.recentRepositories[i].Name = name
		changed = true
	}
	if changed {
		a.historyRevision++
	}
	return changed
}

// recentNameFor is the name the user gave the repository at path, "" while it
// has none. A page's pill takes it as its title, so the name a tab was given
// survives the frame that saved it.
func (a *app) recentNameFor(path string) string {
	want := cleanRecentPath(path)
	for _, r := range a.recentRepositories {
		if cleanRecentPath(r.Path) == want {
			return strings.TrimSpace(r.Name)
		}
	}
	return ""
}

// cleanRecentPath compares two ways of writing the same folder, without
// touching the file system: the entry keeps the path it was stored with.
func cleanRecentPath(path string) string {
	if remote, ok := canonicalRemoteReference(path); ok {
		return remote
	}
	return filepath.Clean(strings.TrimSpace(path))
}

type recentHistoryKey struct {
	path       string
	editorOnly bool
}

func recentKey(path string, editorOnly bool) recentHistoryKey {
	return recentHistoryKey{path: cleanRecentPath(path), editorOnly: editorOnly}
}

// openRecentRename opens the modal that names the entry for path. The field
// starts with the name the entry already has, so a mistyped one can be fixed,
// and an empty field leaves the folder's name showing.
func (a *app) openRecentRename(path string) {
	a.renameRecentFromTab = false
	a.startRenameRecent(path)
}

// openTabRename is openRecentRename for the window's tab menu, which asks for
// the page's name rather than the card's. They are one name.
func (a *app) openTabRename(path string) {
	a.renameRecentFromTab = true
	a.startRenameRecent(path)
}

func (a *app) startRenameRecent(path string) {
	a.renameRecentPath = path
	a.renameRecentName = ""
	want := cleanRecentPath(path)
	for _, r := range a.recentRepositories {
		if cleanRecentPath(r.Path) == want {
			a.renameRecentName = r.Name
		}
	}
	a.showRenameRecent = true
}

// beginRenameRecent applies the name the modal holds. The list is rewritten
// on the next build pass, as a removal is: the frame is reading it now.
func (a *app) beginRenameRecent() {
	path := a.renameRecentPath
	a.renameRecentFromTab = false
	if path == "" {
		a.showRenameRecent = false
		return
	}
	a.pendingRenamePath = path
	a.pendingRenameName = strings.TrimSpace(a.renameRecentName)
	a.pendingRename = true
	a.showRenameRecent = false
}

// dataDir is the per-user directory the app persists in, "" when unavailable
// (before a window exists, or with no user config directory).
func (a *app) dataDir() string {
	if a.pathUserData != "" {
		return a.pathUserData
	}
	if a.window != nil {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			a.pathUserData = dir
		}
	}
	return a.pathUserData
}

// recentIdentity is the small amount of Git metadata a recent card needs.
// Reading HEAD and commondir avoids opening every repository just to label it.
type recentIdentity struct {
	worktree       bool
	branch         string
	worktreeName   string
	repositoryPath string
}

// localRecentIdentity recovers cards written before their branch and worktree
// identity was stored. A linked worktree has a .git file whose private Git
// directory names its common directory; a submodule's .git file does not.
func localRecentIdentity(path string) (recentIdentity, bool) {
	if _, remote := canonicalRemoteReference(path); remote {
		return recentIdentity{}, false
	}
	root := filepath.Clean(path)
	dotGit := filepath.Join(root, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return recentIdentity{}, false
	}
	gitDir := dotGit
	identity := recentIdentity{}
	if !info.IsDir() {
		content, err := os.ReadFile(dotGit)
		if err != nil {
			return recentIdentity{}, false
		}
		line, _, _ := strings.Cut(string(content), "\n")
		target, found := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
		if !found || strings.TrimSpace(target) == "" {
			return recentIdentity{}, false
		}
		target = strings.TrimSpace(target)
		if !filepath.IsAbs(target) {
			target = filepath.Join(root, target)
		}
		gitDir = filepath.Clean(target)
		commonContent, commonErr := os.ReadFile(filepath.Join(gitDir, "commondir"))
		if commonErr == nil && strings.TrimSpace(string(commonContent)) != "" {
			identity.worktree = true
			identity.worktreeName = repoName(root)
			commonGitDir := strings.TrimSpace(string(commonContent))
			if !filepath.IsAbs(commonGitDir) {
				commonGitDir = filepath.Join(gitDir, commonGitDir)
			}
			commonGitDir = filepath.Clean(commonGitDir)
			// In Git's normal non-bare layout the shared directory is the main
			// worktree's .git directory. This recovers the owner without a Git
			// subprocess or a full repository snapshot.
			if filepath.Base(commonGitDir) == ".git" {
				identity.repositoryPath = cleanRepoPath(filepath.Dir(commonGitDir))
			}
		}
	}
	content, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return recentIdentity{}, false
	}
	head := strings.TrimSpace(string(content))
	if head == "" {
		return recentIdentity{}, false
	}
	identity.branch = strings.TrimPrefix(head, "ref: refs/heads/")
	if identity.branch == head {
		identity.branch = ""
	}
	return identity, true
}

// recentIdentityForPath isolates per-card filesystem reads for nonblocking
// history tests. Production always uses localRecentIdentity.
var recentIdentityForPath = localRecentIdentity

// readRecentHistory loads stored cards and recovers their Git identity off the
// UI thread. Canonical path and HEAD/commondir reads may wait on a network or
// removable filesystem; they must never participate in Home rendering. It
// returns the paths whose Git card was turned into a plain-folder card
// because .git definitively no longer exists.
func readRecentHistory(dir string) ([]recentRepository, []string, bool) {
	repositories := loadRecentRepositories(dir)
	changed := false
	var demoted []string
	for i := range repositories {
		repo := &repositories[i]
		path := cleanRepoPath(repo.Path)
		if repo.Path != path {
			repo.Path = path
			changed = true
		}
		if repo.EditorOnly {
			continue
		}
		identity, ok := recentIdentityForPath(path)
		if !ok {
			// A Git card whose repository is definitively gone is not a
			// repository anymore: demote it to the plain-folder card the
			// folder already opens as, so Home never labels it with a
			// branch it no longer has. Anything uncertain keeps the card.
			if recentRepoGone(path) {
				*repo = demoteRecentCard(*repo)
				demoted = append(demoted, path)
				changed = true
			}
			continue
		}
		if repo.Worktree != identity.worktree || repo.Branch != identity.branch ||
			repo.WorktreeName != identity.worktreeName || repo.RepositoryPath != identity.repositoryPath {
			repo.Worktree = identity.worktree
			repo.Branch = identity.branch
			repo.WorktreeName = identity.worktreeName
			repo.RepositoryPath = identity.repositoryPath
			changed = true
		}
	}
	if len(demoted) > 0 {
		if collapsed, merged := dedupeRecentCards(repositories); merged {
			repositories = collapsed
			changed = true
		}
	}
	return repositories, demoted, changed
}

// demoteRecentCard turns a Git card whose repository is gone into the plain
// folder card it already opens as. Pinned, renamed and colored cards keep
// their own identity; only the Git metadata is dropped.
func demoteRecentCard(repo recentRepository) recentRepository {
	repo.EditorOnly = true
	repo.Worktree = false
	repo.Branch = ""
	repo.WorktreeName = ""
	repo.RepositoryPath = ""
	return repo
}

// recentRepoGone reports whether a local folder is a directory whose .git
// definitively does not exist. Anything uncertain — a missing or unreadable
// folder, a network drive out of reach, a .git this cannot stat — keeps the
// card unchanged: a demotion must never guess.
func recentRepoGone(path string) bool {
	if _, remote := canonicalRemoteReference(path); remote {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	_, err = os.Stat(filepath.Join(path, ".git"))
	return errors.Is(err, os.ErrNotExist)
}

// dedupeRecentCards collapses duplicate cards for one path within one mode,
// keeping the most recently opened entry and folding the user's metadata —
// pin, name, tab color, performance-hint dismissal — from either into it. A
// demoted Git card and an older Editor card for one folder leave exactly one
// card behind.
func dedupeRecentCards(repositories []recentRepository) ([]recentRepository, bool) {
	out := make([]recentRepository, 0, len(repositories))
	keepers := make(map[recentHistoryKey]int, len(repositories))
	merged := false
	for _, card := range repositories {
		key := recentKey(card.Path, card.EditorOnly)
		if keeper, ok := keepers[key]; ok {
			out[keeper] = mergeRecentCards(out[keeper], card)
			merged = true
			continue
		}
		keepers[key] = len(out)
		out = append(out, card)
	}
	return out, merged
}

// mergeRecentCards folds b into a by keeping whichever was opened later and
// carrying over the metadata either of them holds.
func mergeRecentCards(a, b recentRepository) recentRepository {
	keep, drop := a, b
	if b.LastOpened > a.LastOpened {
		keep, drop = b, a
	}
	if drop.Pinned {
		keep.Pinned = true
	}
	if drop.InMore {
		keep.InMore = true
	}
	if drop.PerformanceHintOff {
		keep.PerformanceHintOff = true
	}
	if strings.TrimSpace(keep.Name) == "" {
		keep.Name = drop.Name
	}
	if strings.TrimSpace(keep.TabColor) == "" {
		keep.TabColor = drop.TabColor
	}
	return keep
}

// mergeRecentHistory preserves changes made while history was loading. An
// existing in-memory card is newer than the delayed file snapshot; unread
// cards are appended without replacing it. demoted names the paths the load
// turned into plain-folder cards because their .git is definitively gone: an
// in-memory Git card for one of those is stale, however new it is, because
// the folder cannot be a repository again until Git is used in it.
func mergeRecentHistory(current, loaded []recentRepository, demoted []string) []recentRepository {
	if len(demoted) > 0 {
		gone := make(map[string]bool, len(demoted))
		for _, path := range demoted {
			gone[cleanRecentPath(path)] = true
		}
		kept := make([]recentRepository, 0, len(current))
		for _, repo := range current {
			if !repo.EditorOnly && gone[cleanRecentPath(repo.Path)] {
				continue
			}
			kept = append(kept, repo)
		}
		current = kept
	}
	out := append([]recentRepository(nil), current...)
	seen := make(map[recentHistoryKey]struct{}, len(current)+len(loaded))
	for _, repo := range current {
		seen[recentKey(repo.Path, repo.EditorOnly)] = struct{}{}
	}
	for _, repo := range loaded {
		key := recentKey(repo.Path, repo.EditorOnly)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, repo)
	}
	return out
}

func (a *app) applyRecentNameOverrides() {
	for i := range a.recentRepositories {
		path := cleanRecentPath(a.recentRepositories[i].Path)
		if name, ok := a.recentNameOverrides[path]; ok {
			a.recentRepositories[i].Name = name
		}
	}
}

// loadHistory starts the stored-history read once the data directory is known.
// The directory can be unavailable before a window exists, so it is called
// again then. Home remains usable with the current in-memory cards while the
// worker runs; the result and any migration write return to the UI thread.
func (a *app) loadHistory() {
	if a.historyLoading || a.historyLoaded {
		return
	}
	dir := a.dataDir()
	if dir == "" {
		return
	}
	a.historyLoading = true
	// Only the app's own small file is read here, as the settings are: Home has
	// to know at once whether there is a list, and how long it is.
	a.recentStored, a.historyStarted = loadRecentRepositories(dir), time.Now()
	started := a.historyStarted
	revision := a.historyRevision
	go func() {
		defer a.recoverBackground()
		repositories, demoted, changed := readRecentHistory(dir)
		time.Sleep(openingSkeletonRemaining(recentSkeletonStart(started)))
		a.update(func() {
			a.recentStored = nil
			a.recentRepositories = mergeRecentHistory(a.recentRepositories, repositories, demoted)
			a.applyRecentNameOverrides()
			a.applyRecentMoreOverrides()
			a.historyLoading = false
			a.historyLoaded = true
			a.skipNewsForNewUser()
			a.scanRecentFolders()
			if changed && revision == a.historyRevision {
				// Do not let a persistence write undo the responsiveness gained
				// by moving branch reads off the UI thread. A card edited meanwhile
				// has already persisted its own newer state, so skip this migration.
				repositories := append([]recentRepository(nil), a.recentRepositories...)
				go func() {
					defer a.recoverBackground()
					_ = saveRecentRepositories(dir, repositories)
				}()
			}
		})
	}()
}

// rememberOpened keeps a repository the app just opened in the history and
// stores it. Failures are silent: the picker simply starts empty next time.
func (a *app) rememberOpened(path string) {
	if a.cardOnly {
		return
	}
	before := append([]recentRepository(nil), a.recentRepositories...)
	a.recentRepositories = rememberRecent(a.recentRepositories, path, timeNow(), normalizeRecentLimit(a.settings.RecentLimit))
	want := cleanRepoPath(path)
	worktreeName := ""
	for _, worktree := range a.snapshot.Worktrees {
		if worktree.Current {
			worktreeName = worktree.Name
		}
	}
	linked := a.openedLinkedWorktree()
	repositoryPath := a.openedMainWorktreePath()
	if !linked {
		repositoryPath = ""
	}
	for i := range a.recentRepositories {
		if !a.recentRepositories[i].EditorOnly && cleanRecentPath(a.recentRepositories[i].Path) == want {
			a.recentRepositories[i].Worktree = linked
			a.recentRepositories[i].Branch = a.snapshot.Branch
			a.recentRepositories[i].WorktreeName = worktreeName
			a.recentRepositories[i].RepositoryPath = repositoryPath
			break
		}
	}
	a.historyRevision++
	_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
	a.cleanupEvictedRecents(before)
}

// rememberOpenedFolder records a plain Editor workspace without inventing Git
// metadata or adding it to Recent repositories.
func (a *app) rememberOpenedFolder(path string) {
	if a.cardOnly {
		return
	}
	before := append([]recentRepository(nil), a.recentRepositories...)
	a.recentRepositories = rememberRecentMode(a.recentRepositories, path, timeNow(), normalizeRecentLimit(a.settings.RecentLimit), true)
	a.historyRevision++
	_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
	a.cleanupEvictedRecents(before)
}

// noteRecentBranch keeps the Home card for the open repository honest when a
// quiet refresh finds a branch the card does not hold — a branch moved from a
// terminal, by a fetch, or inside the window. Only the card for the open
// repository is touched, the slice scan is tiny, and the disk write happens
// off the UI thread, so a refresh never blocks the paint.
func (a *app) noteRecentBranch(snapshot repository.Snapshot) {
	if a.session == nil || a.location.IsRemote() {
		return
	}
	root := strings.TrimSpace(snapshot.Root)
	if root == "" {
		return
	}
	branch := strings.TrimSpace(snapshot.Branch)
	if branch == "(no branch)" {
		branch = ""
	}
	// Canonicalize once the same way cards were stored: git may report a
	// different spelling than the path the user typed.
	want := cleanRepoPath(root)
	for i := range a.recentRepositories {
		card := &a.recentRepositories[i]
		if card.EditorOnly || cleanRepoPath(card.Path) != want {
			continue
		}
		if strings.TrimSpace(card.Branch) == branch {
			return
		}
		card.Branch = branch
		a.historyRevision++
		updated := append([]recentRepository(nil), a.recentRepositories...)
		dir := a.dataDir()
		go func() {
			defer a.recoverBackground()
			_ = saveRecentRepositories(dir, updated)
		}()
		return
	}
}

// forgetRecent removes one card from the history, leaving the same path on
// the other Home tab alone. Its conventional GC also removes now-unowned
// cache paths and editor recovery, as the Home card action has always done.
func (a *app) forgetRecent(path string, editorOnly bool) {
	a.forgetRecentWithCachePolicy(path, editorOnly, true)
}

// forgetRecentKeepingRecovery is deliberately separate from the manual Home
// GC: a Cache-page action forgets the card, not unsaved editor contents.
func (a *app) forgetRecentKeepingRecovery(path string, editorOnly bool) {
	a.forgetRecentWithCachePolicy(path, editorOnly, false)
}

func (a *app) forgetRecentWithCachePolicy(path string, editorOnly, reclaimCaches bool) {
	before := append([]recentRepository(nil), a.recentRepositories...)
	kept := make([]recentRepository, 0, len(a.recentRepositories))
	for _, r := range a.recentRepositories {
		if r.Path != path || r.EditorOnly != editorOnly {
			kept = append(kept, r)
		}
	}
	a.recentRepositories = kept
	a.historyRevision++
	_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
	a.cleanupEvictedRecentsKeeping(before, !reclaimCaches)
}

// localFolderMissing is non-nil only when a local folder definitively does not
// exist. A permission error, a drive that is out of reach or anything else
// uncertain is not "gone", so a card is never marked on a guess. It is a
// variable so tests, which open made-up paths, can stand in for the disk.
var localFolderMissing = statFolderMissing

func statFolderMissing(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// recentFolderGone reports whether the last check found this card's folder
// gone. Remote cards are never checked.
func (a *app) recentFolderGone(path string) bool {
	return a.recentGone[cleanRecentPath(path)]
}

// noteRecentWorktrees remembers whether a card's repository has a linked
// worktree to open, and reports whether that is news.
func (a *app) noteRecentWorktrees(path string, linked bool) bool {
	path = cleanRecentPath(path)
	if a.recentNoWorktrees[path] == !linked {
		return false
	}
	if a.recentNoWorktrees == nil {
		a.recentNoWorktrees = map[string]bool{}
	}
	a.recentNoWorktrees[path] = !linked
	return true
}

// localLinkedWorktrees says whether a repository has a linked worktree whose
// folder is there, from Git's own records, without running Git. known is false
// where they cannot be read.
func localLinkedWorktrees(root string) (linked, known bool) {
	gitDir := filepath.Join(root, ".git")
	info, err := os.Stat(gitDir)
	if err != nil {
		return false, false
	}
	if !info.IsDir() {
		content, err := os.ReadFile(gitDir)
		target, found := strings.CutPrefix(strings.TrimSpace(string(content)), "gitdir:")
		if err != nil || !found {
			return false, false
		}
		gitDir = strings.TrimSpace(target)
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(root, gitDir)
		}
		// A linked worktree is itself one; a submodule keeps its own records.
		if _, err := os.Stat(filepath.Join(gitDir, "commondir")); err == nil {
			return true, true
		}
	}
	records := filepath.Join(gitDir, "worktrees")
	entries, err := os.ReadDir(records)
	if err != nil {
		return false, os.IsNotExist(err)
	}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(records, entry.Name(), "gitdir"))
		if err != nil {
			continue
		}
		link := strings.TrimSpace(string(content))
		if !filepath.IsAbs(link) {
			link = filepath.Join(records, entry.Name(), link)
		}
		if _, err := os.Stat(link); err == nil {
			return true, true
		}
	}
	return false, true
}

// scanRecentFolders checks, off the UI thread and one folder at a time, which
// cards no longer have a folder. A slow or unreachable drive only delays its
// own card's mark; Home never waits for it.
func (a *app) scanRecentFolders() {
	seen := map[string]bool{}
	for _, repo := range a.recentRepositories {
		if _, remote := canonicalRemoteReference(repo.Path); remote {
			continue
		}
		path := cleanRecentPath(repo.Path)
		if seen[path] {
			continue
		}
		seen[path] = true
		go func() {
			defer a.recoverBackground()
			gone := localFolderMissing(path) != nil
			linked, known := localLinkedWorktrees(path)
			a.updateChanged(func() bool {
				changed := known && a.noteRecentWorktrees(path, linked)
				if a.recentGone[path] == gone {
					return changed
				}
				if a.recentGone == nil {
					a.recentGone = map[string]bool{}
				}
				a.recentGone[path] = gone
				return true
			})
		}()
	}
}

// recentHas reports whether a card for this folder is in the history, on
// either Home tab.
func (a *app) recentHas(path string) bool {
	want := cleanRecentPath(path)
	for _, repo := range a.recentRepositories {
		if cleanRecentPath(repo.Path) == want {
			return true
		}
	}
	return false
}

// forgetMissingRepository removes the folder a failed open found gone from the
// history on both tabs, with the caches kept for it, and leaves the error.
func (a *app) forgetMissingRepository() {
	path := a.errMissingPath
	if path == "" {
		return
	}
	for _, editorOnly := range [...]bool{false, true} {
		for _, repo := range a.recentRepositories {
			if cleanRecentPath(repo.Path) == cleanRecentPath(path) && repo.EditorOnly == editorOnly {
				a.forgetRecent(repo.Path, editorOnly)
				break
			}
		}
	}
	a.errMissingPath, a.errMessage = "", ""
	if a.path == path {
		a.path = ""
	}
	a.state = stateEmpty
	a.selectedRecent = -1
}

// recentWorktree reports the identity already remembered for this card. It
// lets a deleted linked checkout fail gently without guessing from its name.
func (a *app) recentWorktree(path string) bool {
	want := cleanRecentPath(path)
	for _, repo := range a.recentRepositories {
		if !repo.EditorOnly && cleanRecentPath(repo.Path) == want {
			return repo.Worktree
		}
	}
	return false
}

// pickerOpenPolicy opens any folder: a repository as a Git workspace, and a
// plain folder in the Editor with the offer to turn Git on.
func (a *app) pickerOpenPolicy() openPolicy {
	return openAllowPlainEditor
}

// openRecent fills the Home path field and opens the selected workspace.
func (a *app) openRecent(path string) {
	a.recentMoreOpen = false
	a.path = path
	a.beginOpenWithPolicy(a.pickerOpenPolicy())
}

// openFromPicker opens what the path field holds, or, while the field is
// empty, the history row the list highlights: Enter and Open then reopen the
// chosen repository instead of complaining about the empty field.
func (a *app) openFromPicker() {
	if strings.TrimSpace(a.path) == "" &&
		a.selectedRecent >= 0 && a.selectedRecent < len(a.recentRepositories) {
		selected := a.recentRepositories[a.selectedRecent]
		a.openRecent(selected.Path)
		return
	}
	if address, ok := gitAddress(a.path); ok {
		if a.openCloneFormFor(address) {
			a.path = ""
		}
		return
	}
	a.openAddress(a.pickerOpenPolicy())
}

// confirmMissingPickerFolder turns a typed, nonexistent local path into an
// explicit creation choice. Recent entries keep their existing missing-folder
// recovery, and remote paths remain the SSH browser's responsibility.
func (a *app) confirmMissingPickerFolder(policy openPolicy) bool {
	if _, ok := a.opener.(workspaceFolderCreator); !ok {
		return false
	}
	path := cleanRepoPath(a.path)
	if path == "" {
		return false
	}
	if _, remote := canonicalRemoteReference(path); remote {
		return false
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	a.path = path
	a.askConfirm(confirmRequest{
		title:        "Create workspace folder?",
		message:      "This folder does not exist. Create it and open it as a workspace?",
		detail:       path,
		confirmLabel: "Create",
		run:          func() { a.createWorkspaceFolder(path, policy) },
	})
	return true
}

// applyPendingRecent applies a context menu's deferred removal, or the name a
// dialog gave, as the page follows a change of its state. The views may have
// read the old list by then, so a change asks for another redraw.
func (a *app) applyPendingRecent() {
	if a.pendingForget != "" {
		a.forgetRecent(a.pendingForget, a.pendingForgetEditorOnly)
		a.pendingForget = ""
		a.pendingForgetEditorOnly = false
		if a.selectedRecent >= len(a.recentRepositories) {
			a.selectedRecent = len(a.recentRepositories) - 1
		}
		redraw()
	}
	if a.pendingRename {
		path := a.pendingRenamePath
		name := a.pendingRenameName
		a.renameRecentEntry(path, name)
		if a.onRecentRenamed != nil {
			a.onRecentRenamed(path, recentNameForStorage(path, name))
		}
		a.pendingRenamePath = ""
		a.pendingRenameName = ""
		a.pendingRename = false
		redraw()
	}
}

// recentEntryForOpenFolder is the history entry of the folder this page shows,
// of the kind (Git repository or plain Editor folder) the page is.
func (a *app) recentEntryForOpenFolder() *recentRepository {
	want := cleanRepoPath(a.snapshot.Root)
	editorOnly := a.editorOnlyWorkspace()
	for i := range a.recentRepositories {
		r := &a.recentRepositories[i]
		if r.EditorOnly == editorOnly && cleanRecentPath(r.Path) == want {
			return r
		}
	}
	return nil
}

// rememberCodeFile keeps the file the Editor page just opened in the folder's
// history entry. Nothing is written when it is the file already remembered.
func (a *app) rememberCodeFile(file string) {
	if isScratchCodePath(file) {
		return
	}
	r := a.recentEntryForOpenFolder()
	if r == nil || r.LastFile == file {
		return
	}
	r.LastFile = file
	_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
}

// restoreLastFileLimit is the largest file the page opens on its own: a huge
// one is left for the user to open, not loaded as the page appears.
const restoreLastFileLimit = 8 << 20

// restoreLastCodeFile opens the file the Editor page had open last time, once
// per visit to a folder, when nothing is open yet. It never gets in the way:
// whatever is wrong with the remembered file (gone, now a folder, unreadable,
// too big, a path that leaves the folder) it opens nothing and says nothing.
// The explorer then selects the file, unfolding the folders above it.
func (a *app) restoreLastCodeFile() {
	if a.code.lastFileRestored || !a.code.filesLoaded || a.code.filesError != "" {
		return
	}
	a.code.lastFileRestored = true
	// This runs while the page is drawn; nothing that goes wrong here may take
	// the window down.
	defer func() { _ = recover() }()
	r := a.recentEntryForOpenFolder()
	if len(a.code.allTabs()) > 0 || a.snapshot.Root == "" {
		return
	}
	file := a.resume.Code
	if file == "" && r != nil {
		file = r.LastFile
	}
	if file == "" {
		return
	}
	forget := func() {
		a.resume.Code = ""
		if r != nil && r.LastFile == file {
			r.LastFile = ""
			_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
		}
	}
	if !validCodeRelativePath(file) || !slices.Contains(a.code.files, file) {
		// The file left the folder (or the history names nonsense): forget it.
		forget()
		return
	}
	if !a.location.IsRemote() {
		info, err := os.Stat(filepath.Join(a.snapshot.Root, filepath.FromSlash(file)))
		if err != nil || !info.Mode().IsRegular() {
			forget()
			return
		}
		if info.Size() > restoreLastFileLimit {
			return
		}
	}
	if file == a.resume.Code {
		a.openCodeLocation(file, a.resume.Line, a.resume.Column)
	} else {
		a.openCodeFile(file, 0)
	}
	a.revealCodeFile(file)
}
