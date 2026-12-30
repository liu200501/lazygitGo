package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pathLogs is the folder the crash log is written to, "" when unknown.
func (a *app) pathLogs() string {
	if a.window == nil {
		return ""
	}
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return ""
	}
	return dir
}

// Everything the application keeps on disk is listed on the Settings cache
// page, with where it is, how big it is, and whether it can be cleared. A
// store that is missing here is a store the user cannot see, so a new one
// belongs in cacheEntries.

type cacheEntryLocation int

const (
	// locationCache is the application's cache folder: reproducible data.
	locationCache cacheEntryLocation = iota
	// locationData is the user-data folder: it holds work and choices.
	locationData
	// locationRepositories is inside each repository's own .git folder.
	locationRepositories
	// locationLogs is the log folder.
	locationLogs
)

// cacheEntryClear says how a row is emptied from the page.
type cacheEntryClear int

const (
	// clearNever is data the page never deletes.
	clearNever cacheEntryClear = iota
	// clearIndexes, clearAvatars and clearFolder are what Clear cache removes.
	clearIndexes
	clearAvatars
	clearFolder
	// clearJournals deletes finished safety-journal entries, after asking: it is
	// the one store whose loss costs the user an Undo.
	clearJournals
)

type cacheEntry struct {
	id          string
	label       string
	description string
	location    cacheEntryLocation
	// folder is the directory (or, for a group of files, "") under the
	// location's root; journals are the repository-relative folder.
	folder string
	clear  cacheEntryClear
}

const (
	authorsCacheDirName = "authors"
	toolsDirName        = "tools"
	journalRelativePath = "lazygitgo/journal"
)

// cacheEntries is every store, in the order the page shows it.
var cacheEntries = []cacheEntry{
	{id: "flit", label: "Flit search indexes", location: locationCache, folder: codeSearchCacheDirName, clear: clearIndexes,
		description: "Indexes built and queried by Flit. They speed up full-text Code Search across local repository files without rescanning every file for every query."},
	{id: "legacy-index", label: "Previous search indexes", location: locationCache, folder: legacyCodeSearchCacheDirName, clear: clearFolder,
		description: "Search indexes left by an earlier version. This version builds its own indexes, so these are no longer used and can be deleted."},
	{id: "avatars", label: "Cached avatars", location: locationCache, folder: avatarCacheDirName, clear: clearAvatars,
		description: "Commit-author images shown next to commits. Caching avoids repeated downloads from Git hosting services."},
	{id: "authors", label: "Author lists", location: locationCache, folder: authorsCacheDirName, clear: clearFolder,
		description: "Who has committed to each repository, kept so that opening a very large history does not read all of it again."},
	{id: "recovery", label: "Unsaved editor recovery", location: locationData, folder: editorRecoveryDirName, clear: clearNever,
		description: "Copies of editor documents that were not saved, so that a crash or a closed window does not lose them. Never cleared here: it is your work."},
	{id: "effects", label: "Your background effects", location: locationData, folder: customEffectDir, clear: clearNever,
		description: "The background effects you added. Clearing the cache or updating the app never removes them. Manage them here: look at one, save it to a file or delete it."},
	{id: "tools", label: "Installed tools", location: locationData, folder: toolsDirName, clear: clearNever,
		description: "Language servers and helper programs the application downloaded. Remove one from Settings, where it can be installed again."},
	{id: "workspaces", label: "Repository view state", location: locationData, folder: workspaceDataDirName, clear: clearNever,
		description: "The filters and the position each repository was left at. Removed with the repository when it leaves the recent list."},
	{id: "settings", label: "Settings and history", location: locationData, clear: clearNever,
		description: "Settings, the recent repositories, the Command Palette history, window state and the updater's notes."},
	{id: "journals", label: "Git safety journals", location: locationRepositories, folder: journalRelativePath, clear: clearJournals,
		description: "The safety copies taken before an operation that can lose work, kept inside each repository's .git folder so that Undo can restore them. The list in Recovery & checkpoints shows them only while the safety journal is on, so space can be used while the list looks empty: entries written earlier stay on disk when the journal is turned off, and nothing deletes them until you do here. Not part of Clear cache: deleting them removes the Undo of those operations."},
	{id: "logs", label: "Logs", location: locationLogs, clear: clearNever,
		description: "Crashes and contained faults, written only when something goes wrong. The latest 5 crashes are kept."},
}

// cacheEntryByID finds a row's definition.
func cacheEntryByID(id string) (cacheEntry, bool) {
	for _, entry := range cacheEntries {
		if entry.id == id {
			return entry, true
		}
	}
	return cacheEntry{}, false
}

// cacheRoots are the folders the rows are under.
type cacheRoots struct {
	cache, data, logs string
	// repositories are the local checkouts the journals are kept in.
	repositories []string
}

// path is where a row lives, for showing and opening. A row spread over every
// repository has no single place, so it names the pattern instead.
func (r cacheRoots) path(entry cacheEntry) string {
	switch entry.location {
	case locationCache:
		return joinIfSet(r.cache, entry.folder)
	case locationData:
		return joinIfSet(r.data, entry.folder)
	case locationLogs:
		return r.logs
	}
	return filepath.Join("<repository>", ".git", filepath.FromSlash(entry.folder))
}

func joinIfSet(root, folder string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, folder)
}

// measure is the size of every row. It reads the disk, so it runs off the UI
// thread.
func (r cacheRoots) measure() map[string]int64 {
	sizes := make(map[string]int64, len(cacheEntries))
	for _, entry := range cacheEntries {
		switch {
		case entry.id == "settings":
			sizes[entry.id] = topLevelFileBytes(r.data)
		case entry.location == locationRepositories:
			for _, repository := range r.repositories {
				for _, gitDir := range journalGitDirs(repository) {
					sizes[entry.id] += flit.DiskBytes(filepath.Join(gitDir, filepath.FromSlash(entry.folder)))
				}
			}
		default:
			if path := r.path(entry); path != "" {
				sizes[entry.id] = flit.DiskBytes(path)
			}
		}
	}
	return sizes
}

// topLevelFileBytes adds up the files directly in a folder, not its subfolders.
func topLevelFileBytes(directory string) int64 {
	if directory == "" {
		return 0
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return 0
	}
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if info, err := entry.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

// clearCacheFolder empties one of the plain regenerable folders and returns
// what it freed. Only a row that allows clearing can be emptied.
func clearCacheFolder(cacheDir string, entry cacheEntry) int64 {
	if cacheDir == "" || entry.clear != clearFolder || entry.location != locationCache ||
		entry.folder == "" || strings.ContainsAny(entry.folder, `/\`) {
		return 0
	}
	directory := filepath.Join(cacheDir, entry.folder)
	before := flit.DiskBytes(directory)
	_ = os.RemoveAll(directory)
	return max(before-flit.DiskBytes(directory), 0)
}

// journalGitDirs are the Git directories whose journals belong to a checkout:
// its .git, and the folder of each linked worktree in it.
func journalGitDirs(repository string) []string {
	gitDir := filepath.Join(repository, ".git")
	if info, err := os.Stat(gitDir); err != nil || !info.IsDir() {
		return nil
	}
	dirs := []string{gitDir}
	linked, _ := os.ReadDir(filepath.Join(gitDir, "worktrees"))
	for _, entry := range linked {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(gitDir, "worktrees", entry.Name()))
		}
	}
	return dirs
}

// localRecentRepositories are the checkouts on this computer that were opened.
func localRecentRepositories(dataDir string) []string {
	var paths []string
	for _, recent := range loadRecentRepositories(dataDir) {
		if recent.EditorOnly || recent.Path == "" || strings.Contains(recent.Path, "://") {
			continue
		}
		paths = append(paths, recent.Path)
	}
	return paths
}

// cacheInventoryRows draws the total, then every store with its place, its size
// and what can be done to it.
func (a *app) cacheInventoryRows(totalDescription string) {
	row := func(label, description string, size func() int64, extra func()) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
			revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
			cacheInfoBadge(label, description)
			if label == "Total cache" {
				ui.Text(tr("(All repos)")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
			ui.Spacer()
			if extra != nil {
				extra()
			}
			ui.Text(live(func() string { return formatRemoteTransferBytes(size()) })).
				Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent), s.MinWidth(76)).Tooltip(tr(description))
		})
	}
	row("Total cache", totalDescription, func() int64 { return a.cacheUsage.totalBytes() }, nil)
	section := func(title string) {
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.Margin(8, 0, 0, 0))
	}
	roots := func() cacheRoots { return cacheRoots{cache: a.pathCache, data: a.pathUserData, logs: a.pathLogs()} }
	var drawEntry func(entry cacheEntry)
	draw := func(entry cacheEntry) {
		id := entry.id
		if id == "legacy-index" {
			// Only a machine upgraded from an earlier version has these.
			ui.DynamicOn(live(func() bool { return a.cacheUsage.rowBytes(id) > 0 }), func(present bool) {
				if present {
					drawEntry(entry)
				}
			})
			return
		}
		drawEntry(entry)
	}
	drawEntry = func(entry cacheEntry) {
		id := entry.id
		ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
			row(entry.label, entry.description, func() int64 { return a.cacheUsage.rowBytes(id) }, func() { a.cacheEntryControls(entry, roots) })
			if path := roots().path(entry); path != "" {
				ui.Text(path).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0)).
					Tooltip(path).Label(trf("%s location", tr(entry.label)))
			}
		})
	}
	section("Removed by Clear cache")
	for _, entry := range cacheEntries {
		if entry.clear != clearNever && entry.clear != clearJournals {
			draw(entry)
		}
	}
	section("Kept")
	row("Total kept", "Work, choices and safety copies. Only the safety journals can be deleted here, after a confirmation.", func() int64 { return a.cacheUsage.keptBytes() }, nil)
	for _, entry := range cacheEntries {
		if entry.clear == clearNever || entry.clear == clearJournals {
			draw(entry)
		}
	}
	a.homeImagePlaces()
}

// homeImagePlaces says where the kept Home images are, which the app only reads.
func (a *app) homeImagePlaces() {
	ui.DynamicOn(live(func() string { return strings.Join(homeImages(a.settings), "\x00") }), func(joined string) {
		if joined == "" {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
				ui.Text(tr("Home images")).Style(s.FontWeight(s.Bold))
				cacheInfoBadge("Home images", "The pictures chosen for the Home background. They stay where you chose them: the app makes no copy, and clearing never touches them.")
			})
			for i, path := range strings.Split(joined, "\x00") {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinHeight(30)).Children(func() {
					ui.Text(path).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).
						Tooltip(path)
					iconButton("Show in folder", "Show this image in the file manager", folderIcon, func() bool {
						_, err := os.Stat(path)
						return err != nil
					}, func() { revealCodeItemInFolder(path) }).Label(trf("Show image %d in folder", i+1))
				})
			}
		})
	})
}

// cacheEntryControls are a row's buttons: open its folder, and for a store
// that can be recreated, empty just that one.
func (a *app) cacheEntryControls(entry cacheEntry, roots func() cacheRoots) {
	path := roots().path(entry)
	if path != "" && entry.location != locationRepositories {
		iconButton("Show in folder", "Show this folder in the file manager", folderIcon, func() bool {
			_, err := os.Stat(path)
			return err != nil
		}, func() { revealCodeItemInFolder(path) }).Label(trf("Show %s in folder", tr(entry.label)))
	}
	if entry.id == "effects" {
		iconButton("Manage background effects", "View, save to a file, change or delete the effects you added", editIcon, nil, a.openEffectsManager)
	}
	switch entry.clear {
	case clearIndexes:
		iconButton("Manage repositories", "Choose which recent repository's search index to clear", searchIcon,
			func() bool { return a.cacheCleanupBusy }, a.openRepositoryCaches)
	case clearAvatars:
		iconButton("Clear avatars", "Clear author-image downloads shared by every repository", trashIcon,
			func() bool { return a.cacheCleanupBusy || a.confirm != nil || a.cacheUsage.avatarBytes == 0 }, a.confirmAvatarCaches)
	case clearJournals:
		iconButton("Clear "+entry.label, "Delete the finished safety-journal entries of every recent repository. Their Undo is lost.", trashIcon,
			func() bool { return a.cacheCleanupBusy || a.confirm != nil || a.cacheUsage.rowBytes(entry.id) == 0 },
			a.confirmClearJournals)
	case clearFolder:
		iconButton("Clear "+entry.label, "Delete only this store. It is recreated when needed.", trashIcon,
			func() bool { return a.cacheCleanupBusy || a.confirm != nil || a.cacheUsage.rowBytes(entry.id) == 0 },
			func() { a.confirmClearCacheFolder(entry) })
	}
}

// confirmClearCacheFolder asks, then empties one regenerable folder.
func (a *app) confirmClearCacheFolder(entry cacheEntry) {
	if a.pathCache == "" || a.cacheCleanupBusy || a.confirm != nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Clear " + entry.label,
		message:      trf("Clear %s?", tr(entry.label)),
		detail:       trf("Approximately %s will be reclaimed. It is read again when needed.", formatRemoteTransferBytes(a.cacheUsage.rowBytes(entry.id))),
		confirmLabel: "Clear",
		destructive:  true,
		run:          func() { a.clearCacheEntry(entry) },
	})
}

func (a *app) clearCacheEntry(entry cacheEntry) {
	if a.pathCache == "" || a.cacheCleanupBusy {
		return
	}
	a.cacheCleanupBusy = true
	a.cacheCleanupSerial++
	cacheDir := a.pathCache
	cacheCleanupAsync(func() {
		defer a.recoverBackground()
		freed := clearCacheFolder(cacheDir, entry)
		a.update(func() {
			a.cacheCleanupBusy = false
			a.invalidateCacheUsage()
			a.notify("success", trf("%s cleared", tr(entry.label)), trf("Freed %s.", formatRemoteTransferBytes(freed)))
		})
	})
}

// confirmClearJournals asks before deleting safety journals: unlike a cache,
// what they hold cannot be recreated, and the Undo of those operations goes.
func (a *app) confirmClearJournals() {
	if a.cacheCleanupBusy || a.confirm != nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:   "Clear Git safety journals",
		message: "Delete the safety journals of every recent repository?",
		detail: trf("Approximately %s will be reclaimed. The operations they record can no longer be undone from the journal. An operation still running or a paused rebase keeps its entry. Saved recovery points are not affected.",
			formatRemoteTransferBytes(a.cacheUsage.rowBytes("journals"))),
		confirmLabel: "Delete",
		destructive:  true,
		run:          a.clearSafetyJournals,
	})
}

func (a *app) clearSafetyJournals() {
	if a.cacheCleanupBusy {
		return
	}
	a.cacheCleanupBusy = true
	a.cacheCleanupSerial++
	dataDir := a.pathUserData
	cacheCleanupAsync(func() {
		defer a.recoverBackground()
		var freed int64
		var kept int
		for _, checkout := range localRecentRepositories(dataDir) {
			for _, gitDir := range journalGitDirs(checkout) {
				f, k := repository.ClearSafetyJournal(gitDir)
				freed, kept = freed+f, kept+k
			}
		}
		a.update(func() {
			a.cacheCleanupBusy = false
			a.invalidateCacheUsage()
			detail := trf("Freed %s.", formatRemoteTransferBytes(freed))
			if kept > 0 {
				detail = trf("Freed %s. %d entries of running operations were kept.", formatRemoteTransferBytes(freed), kept)
			}
			// What the Recovery & checkpoints list shows is what was deleted:
			// take it off the screen now, and read the repository again.
			if kept == 0 {
				a.snapshot.Operations = nil
			}
			a.requestQuietRefresh()
			a.notify("success", "Git safety journals cleared", detail)
		})
	})
}

// openClearEverything asks before deleting every store that is not the user's
// work or choices: the caches, the repository view state, the safety journals
// and the logs. Unsaved editor recovery, installed tools, settings and history
// stay.
func (a *app) openClearEverything() {
	if a.pathCache == "" || a.cacheCleanupBusy || a.confirm != nil {
		return
	}
	total := a.cacheUsage.totalBytes()
	for _, id := range []string{"workspaces", "journals", "logs"} {
		total += a.cacheUsage.rowBytes(id)
	}
	a.askConfirm(confirmRequest{
		title:   "Clear everything",
		message: "Delete all caches, view state, safety journals and logs?",
		detail: trf("Approximately %s will be reclaimed. The operations in the safety journals can no longer be undone. Unsaved editor recovery, installed tools, settings and history are kept.",
			formatRemoteTransferBytes(total)),
		confirmLabel: "Delete",
		destructive:  true,
		run:          a.clearEverything,
	})
}

func (a *app) clearEverything() {
	if a.pathCache == "" || a.cacheCleanupBusy {
		return
	}
	a.cacheCleanupBusy = true
	a.cacheCleanupSerial++
	a.notify("info", "Clearing cache…", "")
	cacheDir, dataDir, logs := a.pathCache, a.pathUserData, a.pathLogs()
	a.invalidateSearchIndexBeforeCacheClear()
	cacheCleanupAsync(func() {
		defer a.recoverBackground()
		freed := clearRegenerableCaches(cacheDir)
		if dataDir != "" {
			directory := filepath.Join(dataDir, workspaceDataDirName)
			before := flit.DiskBytes(directory)
			_ = os.RemoveAll(directory)
			freed += max(before-flit.DiskBytes(directory), 0)
			for _, checkout := range localRecentRepositories(dataDir) {
				for _, gitDir := range journalGitDirs(checkout) {
					f, _ := repository.ClearSafetyJournal(gitDir)
					freed += f
				}
			}
		}
		if logs != "" {
			if entries, err := os.ReadDir(logs); err == nil {
				for _, entry := range entries {
					if info, infoErr := entry.Info(); infoErr == nil && !entry.IsDir() && os.Remove(filepath.Join(logs, entry.Name())) == nil {
						freed += info.Size()
					}
				}
			}
		}
		a.update(func() {
			a.cacheCleanupBusy = false
			a.invalidateCacheUsage()
			a.snapshot.Operations = nil
			a.requestQuietRefresh()
			a.notify("success", "Everything cleared", trf("Freed %s.", formatRemoteTransferBytes(freed)))
		})
	})
}

// clearEverythingRow is set apart at the foot of the page, in red and away from
// the header's icons, so that it is not pressed for Clear cache.
func (a *app) clearEverythingRow() {
	const description = "Delete the caches and also the repository view state, the Git safety journals and the logs. Unsaved editor recovery, installed tools, settings and history are kept."
	ui.Divider()
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.MinHeight(40)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				revealSetting(ui.Text(tr("Clear everything")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger)), "Clear everything")
				infoBadge("Clear everything", tr(description), tr("Clear cache removes only the first four rows. Unsaved editor recovery, installed tools and settings are never cleared from here; Git safety journals only after you confirm."))
			})
		})
		button := iconTextButtonState("Clear everything", description, trashAllIcon, false,
			func() bool { return a.cacheCleanupBusy || a.confirm != nil }, a.openClearEverything)
		button.Style(s.TextColor(s.Palette.Danger), s.BorderColor(s.Palette.Danger.Alpha(0.5)),
			s.Hover(s.Background(s.Palette.Danger.Alpha(0.14))))
	})
}
