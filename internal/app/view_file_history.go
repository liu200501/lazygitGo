package app

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// fileHistoryPage is how many commits the drawer reads at a time: it shows
// the first page, and reads another as the list scrolls to the end, so a long
// file history keeps paging in rather than stopping at a fixed count.
const fileHistoryPage = 100

// commitFileMenu adds the actions of a changed file to m: read or restore its
// history, and copy either of its paths.
func (a *app) commitFileMenu(m *ui.Menu, commit *repository.Commit, file repository.CommitFile, services uiServices) {
	root := a.snapshot.Root
	a.openInEditorItems(m, file.Path)
	if commit != nil {
		m.Item(tr("Blame in a tab")).OnClick(handler(func() { a.beginCommitBlame(*commit, file.Path) }))
		m.Item(tr("Blame in built-in editor")).OnClick(handler(func() { a.openGitFileBlameInBuiltInEditor(root, file.Path) }))
	} else {
		m.Item(tr("Blame")).OnClick(handler(func() { a.openGitFileBlameInBuiltInEditor(root, file.Path) }))
	}
	m.Separator()
	m.Item(tr("Find file histories")).OnClick(handler(func() {
		if commit == nil {
			a.openFileHistory(file.Path)
		} else {
			a.openFileHistoryFrom(file.Path, *commit)
		}
	}))
	a.wholeFileMenuItem(m)
	if commit != nil {
		m.Item(tr("Download this file's diff")).Disabled(a.session == nil).
			OnClick(handler(func() { a.saveCommitFileDiff(*commit, file) }))
	}
	if commit != nil && a.jjHunks() {
		a.jjHistoryHunkMenu(m, *commit, file)
	}
	if commit != nil && a.customPatchActive() {
		m.Item(tr("Add file to Custom Patch")).Shortcut(a.menuKey("Historical files", ui.Ctrl, ui.KeyB)).
			Disabled(a.actionBusy || a.session == nil).OnClick(handler(func() { a.beginAddCustomPatchFile(*commit, file, nil) }))
	}
	if commit != nil {
		m.Item(tr("Restore this historical file")).Shortcut(a.menuKey("Historical files", ui.Shift, ui.KeyR)).
			Disabled(a.actionBusy || a.session == nil).OnClick(handler(func() { a.confirmRestoreCommitFile(*commit, file) }))
	}
	m.Separator()
	a.copyPathItems(m, services, file.Path)
}

// findFileHistories opens the drawer at once and reads the file's history
// inside it, since on a very large repository that read takes seconds and the
// click must not seem to do nothing. A working-tree file can be new or unknown
// to history; then the drawer closes again and the action reports that result
// instead of leaving an empty drawer open.
func (a *app) findFileHistories(path string) {
	if a.session == nil {
		return
	}
	a.openFileHistory(path)
	a.fileHistoryCloseIfEmpty = a.fileHistoryOpen
}

// openFileHistory opens the drawer that lists the commits that changed path,
// read from the repository rather than from the commits on screen.
func (a *app) openFileHistory(path string) {
	a.openFileHistoryFrom(path, repository.Commit{})
}

func (a *app) openFileHistoryFrom(path string, origin repository.Commit) {
	if a.editorOnlyWorkspace() {
		return
	}
	a.fileHistoryOpen = true
	a.fileHistoryCloseIfEmpty = false
	a.fileHistoryFollowing = false
	a.fileHistoryPath = path
	a.fileHistoryNames = nil
	a.fileHistoryRenameError = ""
	a.fileHistoryOrigin = origin
	a.fileHistoryCommits = nil
	a.fileHistorySelected = 0
	a.fileHistoryList.Choose(0)
	a.fileHistoryError = ""
	a.fileHistoryLoading = true
	a.fileHistoryMore = true
	a.fileHistoryMoreError = ""
	a.fileHistoryLoadingMore = false
	a.fileHistoryRead = 0
	a.fileHistoryToken++
	token := a.fileHistoryToken
	a.resetFileHistoryCommit()
	session := a.session
	if session == nil {
		a.fileHistoryLoading = false
		a.fileHistoryMore = false
		a.fileHistoryError = "No repository is open."
		return
	}
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	a.fileHistoryReadContext = ctx
	if origin.Hash != "" {
		// Show the entry point's details immediately. The completed Git log
		// replaces this provisional row and selects the same commit by hash.
		a.fileHistoryCommits = []repository.Commit{origin}
		a.fileHistoryList.ScrollTo(0, s.Start)
		a.loadFileHistoryCommit(origin, true)
	}
	go func() {
		defer a.recoverBackground()
		// Tracing renames takes seconds on a very large history. So the first
		// read leaves them out and shows at once; a second one then adds the
		// commits under earlier names.
		commits, read, more, err := readFileHistoryForDrawer(repository.WithoutRenameFollow(ctx), session, path, origin.Hash, origin.Hash)
		a.updateChanged(func() bool {
			if token != a.fileHistoryToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
				return false
			}
			a.fileHistoryLoading = false
			a.fileHistoryCommits = nil
			a.storeFileHistoryPage(commits, read, more)
			if err == nil && len(commits) > 0 && !a.jjMode() {
				a.fileHistoryFollowing = true
				go a.followFileHistoryRenames(ctx, session, path, origin, token, commitHashAt(commits, 0))
			}
			if origin.Hash != "" {
				index := a.keepFileHistoryOrigin(origin)
				a.fileHistorySelected = index
				a.fileHistoryList.Choose(index)
				a.fileHistoryList.ScrollTo(index, s.Center)
				if err != nil {
					a.fileHistoryMoreError = safeError(err)
				}
				return true
			}
			if err != nil {
				a.fileHistoryMore = false
				a.fileHistoryError = safeError(err)
				return true
			}
			if len(a.fileHistoryCommits) == 0 {
				if a.fileHistoryCloseIfEmpty {
					a.closeFileHistory()
					a.notify("", "No commits changed this file.", path)
				}
				return true
			}
			// Select through the list, not only the index: it tracks the
			// chosen row by key, so a stale choice from an earlier open
			// would otherwise leave the first commit unhighlighted.
			a.fileHistorySelected = 0
			a.fileHistoryList.Choose(0)
			a.fileHistoryList.ScrollTo(0, s.Start)
			a.loadFileHistoryCommit(a.fileHistoryCommits[0], true)
			return true
		})
	}()
}

// keepFileHistoryOrigin returns the row of the commit the drawer was opened
// from. The file's own log can leave it out, as it does a merge whose parents
// carry the change; then it is kept as a row, in date order, so the selection
// and the files and diff already shown stay what they were.
func (a *app) keepFileHistoryOrigin(origin repository.Commit) int {
	index := slices.IndexFunc(a.fileHistoryCommits, func(commit repository.Commit) bool {
		return commit.Hash == origin.Hash
	})
	if index >= 0 {
		return index
	}
	index = len(a.fileHistoryCommits)
	for i, commit := range a.fileHistoryCommits {
		if commit.UnixTimestamp <= origin.UnixTimestamp {
			index = i
			break
		}
	}
	a.fileHistoryCommits = slices.Insert(a.fileHistoryCommits, index, origin)
	return index
}

// followFileHistoryRenames reads the history again with the file's earlier
// names and puts it in place of the one on screen, keeping the selected commit,
// which it reads as far as. A failed read leaves what is shown and says why.
func (a *app) followFileHistoryRenames(ctx context.Context, session repository.Session, path string, origin repository.Commit, token uint64, selected string) {
	defer a.recoverBackground()
	until := selected
	if origin.Hash != "" {
		until = origin.Hash
	}
	commits, read, more, err := readFileHistoryForDrawer(ctx, session, path, origin.Hash, until)
	var names []string
	if tracer, ok := session.(repository.FileNameTracer); ok && err == nil {
		names, err = tracer.FileHistoryNames(ctx, path, origin.Hash)
	}
	a.updateChanged(func() bool {
		if token != a.fileHistoryToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
			return false
		}
		a.fileHistoryFollowing = false
		if err != nil {
			a.fileHistoryRenameError = safeError(err)
			return true
		}
		if len(commits) == 0 {
			return true
		}
		a.fileHistoryNames = names
		selected := commitHashAt(a.fileHistoryCommits, a.fileHistorySelected)
		var chosen repository.Commit
		if selected != "" {
			chosen = a.fileHistoryCommits[a.fileHistorySelected]
		}
		a.fileHistoryCommits = nil
		a.storeFileHistoryPage(commits, read, more)
		if origin.Hash != "" {
			a.keepFileHistoryOrigin(origin)
		}
		// The row the user is on does not vanish, even if this read lacks it.
		if selected != "" {
			a.keepFileHistoryOrigin(chosen)
		}
		if selected != "" {
			a.fileHistorySelected = selectedCommitIndex(a.fileHistoryCommits, selected)
			a.fileHistoryList.Choose(a.fileHistorySelected)
		}
		return true
	})
}

// retryFileHistoryRenames reads the earlier names again after a failed read.
func (a *app) retryFileHistoryRenames() {
	session := a.session
	ctx := a.fileHistoryReadContext
	if session == nil || ctx == nil || a.fileHistoryFollowing {
		return
	}
	a.fileHistoryRenameError = ""
	a.fileHistoryFollowing = true
	go a.followFileHistoryRenames(ctx, session, a.fileHistoryPath, a.fileHistoryOrigin, a.fileHistoryToken,
		commitHashAt(a.fileHistoryCommits, a.fileHistorySelected))
}

// fileHistoryFileChoice is the file among a commit's that the drawer is about,
// under the name it had then, and whether the commit has one.
func (a *app) fileHistoryFileChoice(files []repository.CommitFile) (int, bool) {
	for _, name := range append([]string{a.fileHistoryPath}, a.fileHistoryNames...) {
		for i, file := range files {
			if file.Path == name {
				return i, true
			}
		}
	}
	for i, file := range files {
		if file.PreviousPath != "" && (file.PreviousPath == a.fileHistoryPath || slices.Contains(a.fileHistoryNames, file.PreviousPath)) {
			return i, true
		}
	}
	return 0, false
}

// readFileHistoryForDrawer reads the newest page, and keeps reading in Git's own
// order until the commit at until is among them, when one is given. Every page
// comes from the same order, so the result needs no merge or timestamp sort and
// the commit can be below the first 100 rows.
func readFileHistoryForDrawer(ctx context.Context, session repository.Session, path, originHash, until string) (commits []repository.Commit, read int, more bool, err error) {
	history := requireHistorySession(session)
	seen := map[string]bool{}
	more = true
	for {
		var page []repository.Commit
		if originHash == "" {
			page, err = history.FileCommits(ctx, path, fileHistoryPage, read)
		} else {
			page, err = history.FileCommitsIncluding(ctx, path, originHash, fileHistoryPage, read)
		}
		if err != nil {
			return commits, read, true, err
		}
		read += len(page)
		more = len(page) == fileHistoryPage
		for _, commit := range page {
			if !seen[commit.Hash] {
				seen[commit.Hash] = true
				commits = append(commits, commit)
			}
		}
		// A chosen row is only looked for near the top, where the quick
		// read had it; the commit the drawer was opened from, however far.
		if !more || until == "" || seen[until] || (originHash == "" && read >= 5*fileHistoryPage) {
			return commits, read, more, nil
		}
	}
}

// loadMoreFileHistory reads the page of commits after those the drawer shows,
// as its list scrolls to the end, so a file changed hundreds of times pages
// in instead of stopping at the first read.
func (a *app) loadMoreFileHistory() {
	if !a.fileHistoryOpen || a.fileHistoryLoading || a.fileHistoryLoadingMore || a.fileHistoryFollowing ||
		!a.fileHistoryMore || a.fileHistoryMoreError != "" || a.fileHistoryRenameError != "" {
		return
	}
	session := a.session
	if session == nil {
		return
	}
	path := a.fileHistoryPath
	originHash := a.fileHistoryOrigin.Hash
	skip := a.fileHistoryRead
	token := a.fileHistoryToken
	a.fileHistoryLoadingMore = true
	ctx := a.fileHistoryReadContext
	if ctx == nil {
		ctx = a.repositoryWork.Context()
	}
	go func() {
		defer a.recoverBackground()
		history := requireHistorySession(session)
		var commits []repository.Commit
		var err error
		if originHash == "" {
			commits, err = history.FileCommits(ctx, path, fileHistoryPage, skip)
		} else {
			commits, err = history.FileCommitsIncluding(ctx, path, originHash, fileHistoryPage, skip)
		}
		a.updateChanged(func() bool {
			if token != a.fileHistoryToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
				return false
			}
			a.fileHistoryLoadingMore = false
			a.storeFileHistoryPage(commits, skip+len(commits), err != nil || len(commits) == fileHistoryPage)
			if err != nil {
				a.fileHistoryMoreError = safeError(err)
				return true
			}
			return true
		})
	}()
}

// storeFileHistoryPage appends in Git's order. read includes duplicate rows
// from a history that shifted between reads, so the next Git offset is exact.
func (a *app) storeFileHistoryPage(commits []repository.Commit, read int, more bool) {
	a.fileHistoryRead = read
	a.fileHistoryMore = more
	selected := commitHashAt(a.fileHistoryCommits, a.fileHistorySelected)
	seen := make(map[string]bool, len(a.fileHistoryCommits)+len(commits))
	for _, commit := range a.fileHistoryCommits {
		seen[commit.Hash] = true
	}
	for _, commit := range commits {
		if !seen[commit.Hash] {
			seen[commit.Hash] = true
			a.fileHistoryCommits = append(a.fileHistoryCommits, commit)
		}
	}
	if selected != "" {
		a.fileHistorySelected = selectedCommitIndex(a.fileHistoryCommits, selected)
		a.fileHistoryList.Choose(a.fileHistorySelected)
	}
}

// closeFileHistory hides the drawer and drops every read it had in flight.
func (a *app) closeFileHistory() {
	a.fileHistoryOpen = false
	a.fileHistoryReadContext = nil
	a.fileHistoryCloseIfEmpty = false
	a.fileHistoryFollowing = false
	a.fileHistoryToken++
	a.fileHistoryPath = ""
	a.fileHistoryNames = nil
	a.fileHistoryRenameError = ""
	a.fileHistoryOrigin = repository.Commit{}
	a.fileHistoryCommits = nil
	a.fileHistoryLoading = false
	a.fileHistoryError = ""
	a.fileHistorySelected = 0
	a.fileHistoryMore = false
	a.fileHistoryMoreError = ""
	a.fileHistoryLoadingMore = false
	a.fileHistoryRead = 0
	a.resetFileHistoryCommit()
}

func (a *app) openFileHistoryCommitInHistory(hash string) {
	if !a.sectionVisible(sectionHistory) {
		return
	}
	a.closeFileHistory()
	a.showCommitInHistory(hash)
}

// showCommitInHistory opens History on a commit, searching for it by hash when
// the loaded page or the active filter does not contain it.
func (a *app) showCommitInHistory(hash string) {
	a.showCommitInSection(sectionHistory, hash)
}

// showCommitInSection is showCommitInHistory for either commit list, History
// or Graph.
func (a *app) showCommitInSection(section int, hash string) {
	if !a.sectionVisible(section) {
		return
	}
	a.setWorkspaceTab(section)
	if section == sectionHistory {
		a.revealHistoryDayForHash(hash)
	}
	if section == sectionGraph {
		// The commit asked for wins over the Graph's own jump to HEAD.
		a.graphHeadSeen = a.snapshot.HeadHash
	}
	for index, commit := range a.visibleCommits() {
		if commit.Hash == hash {
			a.commitList.Choose(index)
			// The page was just opened, so its list has not been laid out: a
			// commit far down is out of reach until it has, and is scrolled to
			// again after the next frames.
			scrollAfterFrames(func() { a.commitList.ScrollTo(index, s.Center) })
			return
		}
	}

	// The file's commits can be older than the loaded History page or outside its filter.
	a.searchCommitInSection(section, hash)
}

// searchCommitInSection narrows a commit list to one commit by its hash,
// whether or not the list already holds it.
func (a *app) searchCommitInSection(section int, hash string) {
	if !a.sectionVisible(section) {
		return
	}
	a.setWorkspaceTab(section)
	query := a.commitQueryFor(section)
	query.reset()
	if section == sectionHistory {
		a.clearHistoryFolds()
	}
	query.applied = repository.CommitFilter{Query: hash}
	query.draft = query.applied
	query.limit = repository.SnapshotCommitLimit
	a.commitList.Choose(-1)
	a.resetCommitDetails()
	a.runCommitFilter(section, "")
}

// resetFileHistoryCommit drops the second and third columns, and the reads
// they had in flight.
func (a *app) resetFileHistoryCommit() {
	a.fileHistoryFiles = nil
	a.fileHistoryFilesLoading = false
	a.fileHistoryFilesError = ""
	a.fileHistoryFilesHash = ""
	a.fileHistoryFilesToken++
	a.fileHistorySelectedFile = -1
	a.resetFileHistoryDiff()
}

// resetFileHistoryDiff drops the diff column and the read it had in flight.
func (a *app) resetFileHistoryDiff() {
	a.fileHistoryDiffState = nil
	a.fileHistoryDiffMedia = nil
	a.fileHistoryDiffPatch = ""
	a.fileHistoryDiffLoading = false
	a.fileHistoryDiffError = ""
	a.fileHistoryDiffHash = ""
	a.fileHistoryDiffPath = ""
	a.fileHistoryDiffToken++
}

// loadFileHistoryCommit reads the files the chosen commit changed, then the
// diff of the file the drawer is about, or of the first file when that commit
// did not touch it directly.
func (a *app) loadFileHistoryCommit(commit repository.Commit, force bool) {
	if !a.fileHistoryOpen || a.session == nil {
		return
	}
	if !force && a.fileHistoryFilesHash == commit.Hash && (a.fileHistoryFilesLoading || a.fileHistoryFilesError == "") {
		return
	}
	a.fileHistoryFiles = nil
	a.fileHistorySelectedFile = -1
	a.fileHistoryFilesLoading = true
	a.fileHistoryFilesError = ""
	a.fileHistoryFilesHash = commit.Hash
	a.resetFileHistoryDiff()
	a.fileHistoryFilesToken++
	token := a.fileHistoryFilesToken
	path := a.fileHistoryPath
	session := a.session
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFilesWithoutStats(ctx, commit)
		a.updateChanged(func() bool {
			if token != a.fileHistoryFilesToken || !a.fileHistoryOpen || a.fileHistoryPath != path {
				return false
			}
			a.fileHistoryFilesLoading = false
			if err != nil {
				a.fileHistoryFilesError = safeError(err)
				return true
			}
			a.fileHistoryFiles = files
			if len(files) == 0 {
				return true
			}
			choice, _ := a.fileHistoryFileChoice(files)
			a.fileHistorySelectedFile = choice
			a.fileHistoryFileList.Choose(choice)
			a.fileHistoryFileList.ScrollTo(choice, s.Center)
			a.loadFileHistoryDiff(commit, files[choice], true)
			return true
		})
	}()
}

// loadFileHistoryDiff reads the diff of one file in one commit into the third
// column.
func (a *app) loadFileHistoryDiff(commit repository.Commit, file repository.CommitFile, force bool) {
	if !a.fileHistoryOpen || a.session == nil {
		return
	}
	if !force && a.fileHistoryDiffHash == commit.Hash && a.fileHistoryDiffPath == file.Path &&
		(a.fileHistoryDiffLoading || a.fileHistoryDiffError == "") {
		return
	}
	a.fileHistoryDiffState = nil
	a.fileHistoryDiffMedia = nil
	a.fileHistoryDiffPatch = ""
	a.fileHistoryDiffLoading = true
	a.fileHistoryDiffError = ""
	a.fileHistoryDiffHash = commit.Hash
	a.fileHistoryDiffPath = file.Path
	a.fileHistoryDiffToken++
	token := a.fileHistoryDiffToken
	session := a.session
	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	whole := a.diffWholeFile
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			return requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		})
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if token != a.fileHistoryDiffToken || !a.fileHistoryOpen {
				return false
			}
			a.fileHistoryDiffLoading = false
			if err != nil {
				a.fileHistoryDiffError = safeError(err)
				return true
			}
			a.showWholeFileResult(state, used, tooLarge)
			a.fileHistoryDiffPatch = diff.Patch
			// Bring the first change into view, as the Changes diff does,
			// so a hunk far down the file doesn't need a manual scroll.
			if state != nil && len(state.Hunks()) > 0 {
				state.GoToHunk(0)
			}
			a.fileHistoryDiffState = state
			a.fileHistoryDiffMedia = media
			return true
		})
	}()
}

// fileHistoryDrawer is the drawer listing the commits that changed a file,
// the files of the chosen commit, and the diff of the chosen file. Its outward
// edge and both inner dividers drag.
func (a *app) fileHistoryDrawer(overlayTopInset s.Attr) {
	modalOverlay(func() bool { return a.fileHistoryOpen }, func() {
		back := ui.Row().Modal().Style(s.Position(s.Absolute), s.Left(0), overlayTopInset, s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(0, 0, 0, 0.3)))
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.registerHelpOverlayKeys(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeFileHistory))
		// The drawer's share of the width, and the dimmed page it leaves on
		// the left for the divider to move.
		width := func() float32 {
			if a.fileHistoryWidth < 30 {
				return 80
			}
			return min(a.fileHistoryWidth, fileHistoryMaxWidth)
		}
		a.fileHistoryWidth = width()
		size := back.Size()
		back.Children(func() {
			// Click-away area, drawer, and an invisible handle on the drawer's
			// left edge: no line or grip is drawn, only the resize cursor.
			ui.Box().Tooltip(tr("Close the file history")).OnClick(handler(a.closeFileHistory)).
				Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0),
					restyled(func(*ui.Theme) s.Attr { return s.Width(s.Percent(100 - width())) }))
			ui.Column().Role(ui.RoleDialog).Label(tr("File history")).
				Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Padding(islandGap/2), s.Gap(0),
					restyled(func(t *ui.Theme) s.Attr {
						return s.Of(s.Width(s.Percent(width())), s.Background(islandBackdrop(t)))
					})).
				Children(a.fileHistoryPanel)
			handle := ui.Box().Label(tr("Drag to resize")).
				Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Width(10), s.Translate(-5, 0), s.Cursor(s.CursorResizeEW),
					restyled(func(*ui.Theme) s.Attr { return s.Left(s.Percent(100 - width())) }))
			var from, start float32
			dragging := false
			handle.OnPointer(safeEvent(func(event ui.PointerEvent) {
				switch event.Kind {
				case ui.PointerPress:
					dragging, from, start = event.Button == 0, width(), event.Window.X
				case ui.PointerMove:
					if total := ui.Untrack(size.Get).Width; dragging && total > 0 {
						a.fileHistoryWidth = min(max(from-(event.Window.X-start)*100/total, 30), fileHistoryMaxWidth)
						redraw()
					}
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
				}
			}))
		})
	})
}

// fileHistoryPanel is the drawer's contents: its header, then the three
// columns.
func (a *app) fileHistoryPanel() {
	islandCard(ui.Column().Style(s.Gap(5), s.Padding(10, 12), s.NoShrink(true))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.DynamicOn(liveBool(func() bool { return a.fileHistoryWidth >= fileHistoryMaxWidth }), func(maximized bool) {
				if maximized {
					iconButton("Restore file history width", "Show the drawer at the width it had", narrowIcon, nil, a.toggleFileHistoryMaximized)
					return
				}
				iconButton("Maximize file history", "Give the drawer the whole width", widenIcon, nil, a.toggleFileHistoryMaximized)
			})
			ui.Icon(historyIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
			ui.Text(tr("File history")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
			ui.DynamicOn(live(func() string {
				n := len(a.fileHistoryCommits)
				switch {
				case n == 0:
					return ""
				case a.fileHistoryMore:
					return trf("%d+ commits", n)
				}
				return trf("%d commits", n)
			}), func(label string) {
				if label != "" {
					pillBadge(label)
				}
			})
			iconButton("Close file history", "Escape", closeIcon, nil, a.closeFileHistory)
		})
		services := currentServices()
		ui.DynamicOn(live(func() string { return a.fileHistoryPath }), func(path string) {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				fileTypeMark(path, 13, func() bool { return false })
				ui.Text(path).Selectable().Tooltip(path).
					Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
				flatIconButton("Copy file path", "Copy the file path", copyIcon, 14, 3, nil,
					func() { a.notifyCopied(services, "relative path", path) })
			})
		})
	})
	collapsiblePaneSplitPercent(&a.fileHistoryCommitPercent, &a.fileHistoryCommitsCollapsed,
		"Expand file history commits", a.fileHistoryCommitsView, func() {
			collapsiblePaneSplitPercent(&a.fileHistoryFilePercent, &a.fileHistoryFilesCollapsed,
				"Expand changed files", a.fileHistoryFilesView, a.fileHistoryDiffView)
		})
}

// fileHistoryCommitsView is the first column: the commits that changed the
// file, newest first.
func (a *app) fileHistoryCommitsView() {
	visible := func() []repository.Commit {
		rows := a.fileHistoryVisibleCommits()
		a.fileHistoryRows = rows
		commits := make([]repository.Commit, 0, len(rows))
		for _, source := range rows {
			commits = append(commits, a.fileHistoryCommits[source])
		}
		return commits
	}
	muted := s.TextColor(s.Palette.TextMuted)
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(10))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(commitIcon).Style(s.FontSize(13), muted)
			ui.Text(tr("Commits")).Style(s.FontWeight(s.Bold))
			// Once some commits are listed, more being read shows as a small
			// spinner here, never over the rows.
			ui.Show(liveBool(func() bool {
				return len(a.fileHistoryCommits) > 0 && (a.fileHistoryLoading || a.fileHistoryLoadingMore || a.fileHistoryFollowing)
			}), func() {
				ui.Spinner().Label(tr("Loading older commits")).Tooltip(tr("Loading older commits…"))
			})
			ui.Spacer().Style(s.Grow(1))
			a.fileHistoryFinderButton()
			paneCollapseButton(&a.fileHistoryCommitsCollapsed, "Collapse file history commits")
		})
		ui.Watch(uiRevision().Get, func(_, _ int) {
			a.fileHistoryRows = a.fileHistoryVisibleCommits()
			row, source := a.fileHistoryRow, a.fileHistorySelected
			a.syncFileHistoryRow()
			if row != a.fileHistoryRow || source != a.fileHistorySelected {
				redraw()
			}
		})
		a.fileHistoryFinderRow(func() int { return len(a.fileHistoryVisibleCommits()) },
			func() int { return len(a.fileHistoryCommits) })
		type shown struct {
			loading, none, filtered bool
			err                     string
		}
		ui.DynamicOn(live(func() shown {
			return shown{a.fileHistoryLoading && len(a.fileHistoryCommits) == 0, len(a.fileHistoryCommits) == 0,
				len(a.fileHistoryVisibleCommits()) == 0, a.fileHistoryError}
		}), func(now shown) {
			switch {
			case now.loading:
				loadingPane("Loading file history", "Reading the file's history…")
			case now.err != "":
				ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
					ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
					navButton(tr("Try again")).OnClick(handler(func() {
						a.openFileHistoryFrom(a.fileHistoryPath, a.fileHistoryOrigin)
					}))
				})
			case now.none:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("No commits changed this file.")).Style(muted)
				})
			case now.filtered:
				listSearchEmpty("No commits match this filter")
			default:
				a.fileHistoryList.Chosen = a.chooseFileHistoryRow
				// Scrolling to the last commit reads the page below it, so the
				// history pages in as the list is scrolled rather than ending
				// at the first read.
				a.fileHistoryList.EndReached = func(int) { a.loadMoreFileHistory() }
				list := a.keyboardList(&a.fileHistoryList, visible,
					func(commit repository.Commit) string { return commit.Hash }, a.fileHistoryCommitRow)
				list.Style(s.Grow(1), s.MinHeight(0))
				a.fileHistoryFooter()
			}
		})
	})
}

// chooseFileHistoryRow shows the files of the commit on row.
func (a *app) chooseFileHistoryRow(row int) {
	if row < 0 || row >= len(a.fileHistoryRows) || a.fileHistoryRows[row] >= len(a.fileHistoryCommits) {
		return
	}
	a.fileHistorySelected = a.fileHistoryRows[row]
	a.fileHistoryRow = row
	a.loadFileHistoryCommit(a.fileHistoryCommits[a.fileHistorySelected], false)
}

func (a *app) fileHistoryCommitRow(commit repository.Commit, row ui.ListRow) {
	services := currentServices()
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(6, 8+scrollbarGutter(t), 6, 8)
	}))
	hover := ui.NewSignal(false)
	element.OnHover(safeEvent(func(in bool) { hover.Set(in) }))
	element.Children(func() {
		secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
		a.authorAvatarSized(commit, a.avatarSize)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(commit.Subject).Style(s.SingleLine(true))
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(commit.ShortHash).Style(secondary)
				a.commitAuthorText(commit, row.Selected, secondary, s.MinWidth(0))
				if commit.UnixTimestamp != 0 {
					ui.Text(live(func() string { return relTime(commit.UnixTimestamp) })).Style(secondary, s.SingleLine(true))
				}
			})
		})
		ui.Show(func() bool { return hover.Get() && a.sectionVisible(sectionHistory) }, func() {
			button := ui.ButtonBase().Style(s.Padding(3), s.NoShrink(true)).
				Label(tr("Open in History")).Tooltip(tr("Open this commit in History")).
				OnClick(handler(func() { a.openFileHistoryCommitInHistory(commit.Hash) }))
			button.Children(func() {
				ui.Icon(historyIcon).Style(secondary, themed(func(t *ui.Theme) s.Attr { return s.FontSize(rowActionIconSize(t)) }))
			})
		})
	})
	element.ObserveInput(a.rightClickChooses(handler(func() {
		if a.fileHistoryRow != row.Index() {
			a.chooseFileHistoryRow(row.Index())
		}
	})))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.commitRowMenu(m, commit, services)
		redraw()
	}))
}

// fileHistoryFooter says that older commits are on their way, or could not be
// read.
func (a *app) fileHistoryFooter() {
	type footer struct {
		loading bool
		err     string
		renames string
	}
	ui.DynamicOn(live(func() footer {
		// With commits listed the header's spinner says it instead.
		return footer{(a.fileHistoryLoading || a.fileHistoryLoadingMore || a.fileHistoryFollowing) && len(a.fileHistoryCommits) == 0, a.fileHistoryMoreError, a.fileHistoryRenameError}
	}), func(now footer) {
		switch {
		case now.renames != "":
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Could not read the history before renames.")).Style(s.TextColor(s.Palette.Danger), smallText(1), s.Grow(1))
					navButton(tr("Retry")).OnClick(handler(a.retryFileHistoryRenames))
				})
				ui.Text(now.renames).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(now.renames)
			})
		case now.loading:
			// Over the list, so reading a page does not move it.
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Row().PassThrough(true).Style(s.MaxWidth(s.Percent(94)), s.Padding(5, 8), s.Gap(8), s.Align(s.Center),
					s.Background(s.Palette.Background), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
					ui.Spinner().Label(tr("Loading older commits"))
					mutedNote(tr("Loading older commits…"))
				})
			})
		case now.err != "":
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Could not load older commits.")).Style(s.TextColor(s.Palette.Danger), smallText(1), s.Grow(1))
					navButton(tr("Retry")).OnClick(handler(func() {
						a.fileHistoryMoreError = ""
						a.loadMoreFileHistory()
					}))
				})
				ui.Text(now.err).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(now.err)
			})
		}
	})
}

// fileHistoryFilesView is the second column: the files the chosen commit
// changed.
func (a *app) fileHistoryFilesView() {
	selected := func() (repository.Commit, bool) {
		if a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
			return repository.Commit{}, false
		}
		return a.fileHistoryCommits[a.fileHistorySelected], true
	}
	visible := func() []repository.CommitFile {
		rows := a.fileHistoryVisibleFiles()
		a.fileHistoryFileRows = rows
		files := make([]repository.CommitFile, 0, len(rows))
		for _, source := range rows {
			files = append(files, a.fileHistoryFiles[source])
		}
		return files
	}
	muted := s.TextColor(s.Palette.TextMuted)
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(10))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Icon(folderIcon).Style(s.FontSize(13), muted)
			ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true), s.MinWidth(0))
			ui.DynamicOn(live(func() string { commit, _ := selected(); return commit.ShortHash }), func(hash string) {
				if hash != "" {
					pillBadge(hash)
				}
			})
			a.fileHistoryFilesFinderButton()
			paneCollapseButton(&a.fileHistoryFilesCollapsed, "Collapse changed files")
		})
		ui.Watch(uiRevision().Get, func(_, _ int) {
			a.fileHistoryFileRows = a.fileHistoryVisibleFiles()
			row, source := a.fileHistoryFileRow, a.fileHistorySelectedFile
			a.syncFileHistoryFileRow()
			if row != a.fileHistoryFileRow || source != a.fileHistorySelectedFile {
				redraw()
			}
		})
		a.fileHistoryFilesFinderRow(func() int { return len(a.fileHistoryVisibleFiles()) },
			func() int { return len(a.fileHistoryFiles) })
		type shown struct {
			loading, none, filtered bool
			err                     string
		}
		ui.DynamicOn(live(func() shown {
			_, ok := selected()
			return shown{a.fileHistoryFilesLoading, len(a.fileHistoryFiles) == 0 || !ok,
				len(a.fileHistoryVisibleFiles()) == 0, a.fileHistoryFilesError}
		}), func(now shown) {
			switch {
			case now.loading:
				loadingPane("Loading commit files", "Reading the commit's files…")
			case now.err != "":
				ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
					ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
					navButton(tr("Try again")).OnClick(handler(func() {
						if commit, ok := selected(); ok {
							a.loadFileHistoryCommit(commit, true)
						}
					}))
				})
			case now.none:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("Choose a commit to see its files.")).Style(muted)
				})
			case now.filtered:
				listSearchEmpty("No files match this filter")
			default:
				a.fileHistoryFileList.Chosen = a.chooseFileHistoryFileRow
				list := a.keyboardList(&a.fileHistoryFileList, visible,
					func(file repository.CommitFile) repository.CommitFile { return file }, a.fileHistoryFileListRow)
				list.Style(s.Grow(1), s.MinHeight(0))
			}
		})
	})
}

// chooseFileHistoryFileRow shows the diff of the file on row.
func (a *app) chooseFileHistoryFileRow(row int) {
	// A menu action on an earlier row (Find file histories…) reloads the drawer
	// and empties the list while its rows are still there.
	if row < 0 || row >= len(a.fileHistoryFileRows) || a.fileHistoryFileRows[row] >= len(a.fileHistoryFiles) ||
		a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
		return
	}
	a.fileHistorySelectedFile = a.fileHistoryFileRows[row]
	a.fileHistoryFileRow = row
	a.loadFileHistoryDiff(a.fileHistoryCommits[a.fileHistorySelected], a.fileHistoryFiles[a.fileHistorySelectedFile], false)
}

func (a *app) fileHistoryFileListRow(file repository.CommitFile, row ui.ListRow) {
	services := currentServices()
	window := ui.Current()
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 8))
	element.Children(func() {
		fileTypeMark(file.Path, 13, row.Selected)
		ui.Text(file.Path).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(file.Path)
		if file.PreviousPath != "" {
			ui.Text("← "+file.PreviousPath).Style(smallText(1), s.SingleLine(true), themed(func(t *ui.Theme) s.Attr {
				return s.TextColor(secondaryRowColor(t, row))
			}))
		}
		statusSlot(statusLetter(file.Status), s.Dynamic(func() s.Attr {
			if row.Selected() {
				return statusLetterOnHighlight(statusLetter(file.Status))
			}
			return s.TextColor(diffFileStyle(window.Theme(), file.Status))
		}))
	})
	a.keepDiffTabOnDoubleClick(element, file.Path, a.rightClickChooses(handler(func() {
		if a.fileHistoryFileRow != row.Index() {
			a.chooseFileHistoryFileRow(row.Index())
		}
	})))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.chooseFileHistoryFileRow(row.Index())
		if a.fileHistorySelected >= 0 && a.fileHistorySelected < len(a.fileHistoryCommits) {
			commit := a.fileHistoryCommits[a.fileHistorySelected]
			a.commitFileMenu(m, &commit, file, services)
		}
		redraw()
	}))
}

// fileHistoryDiffView is the third column: the diff of the chosen file in the
// chosen commit.
func (a *app) fileHistoryDiffView() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(10))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(diffUnifiedIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("File diff")).Style(s.FontWeight(s.Bold))
			ui.DynamicOn(live(func() string {
				if a.diffTabsVisible() {
					return ""
				}
				return a.fileHistoryDiffPath
			}), func(path string) {
				if path != "" {
					ui.Text(path).Tooltip(path).
						Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				}
			})
		})
		a.diffTabStrip()
		ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(a.diffViewOptions)
		hash := func() string {
			if a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
				return ""
			}
			return a.fileHistoryCommits[a.fileHistorySelected].Hash
		}
		a.blameTabs(func() string {
			source, _ := a.diffFileSource()
			label, _ := source.currentLabel()
			return label
		})
		// The Blame tab belongs to one file of one commit.
		ui.Watch(live(func() string {
			source, _ := a.diffFileSource()
			label, _ := source.currentLabel()
			return hash() + "\x00" + label
		}), func(_, _ string) { a.followCommitBlameTab(hash()) })
		ui.DynamicOn(live(func() bool { return a.blameTabOn(hash()) }), func(blame bool) {
			if blame {
				a.blameTabBody(a.blameTabPath)
				return
			}
			a.fileHistoryDiffBody()
		})
	})
}

// fileHistoryDiffBody is the diff of the chosen file of the commit, or why
// there is none.
func (a *app) fileHistoryDiffBody() {
	{
		type shown struct {
			loading bool
			err     string
			diff    *editor.DiffState
			media   *mediaReview
			path    string
		}
		ui.DynamicOn(live(func() shown {
			now := shown{loading: a.fileHistoryDiffLoading, err: a.fileHistoryDiffError, diff: a.fileHistoryDiffState}
			if now.diff == nil {
				now.media, now.path = a.fileHistoryDiffMedia, a.fileHistoryDiffPath
			}
			return now
		}), func(now shown) {
			switch {
			case now.loading:
				loadingPane("Loading file diff", "Reading the file's diff…")
			case now.err != "":
				ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
					ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
					navButton(tr("Try again")).OnClick(handler(func() {
						if a.fileHistorySelected >= 0 && a.fileHistorySelected < len(a.fileHistoryCommits) &&
							a.fileHistorySelectedFile >= 0 && a.fileHistorySelectedFile < len(a.fileHistoryFiles) {
							a.loadFileHistoryDiff(a.fileHistoryCommits[a.fileHistorySelected],
								a.fileHistoryFiles[a.fileHistorySelectedFile], true)
						}
					}))
				})
			case now.diff != nil:
				a.keyboardDiffViewer(now.diff)
			case now.media != nil:
				mediaReviewView(now.media, now.path)
			default:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("Choose a file to see its diff.")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}
		})
	}
}

// fileHistorySubtitle names the commit whose file the drawer is showing, for
// the full-window diff's header.
func fileHistorySubtitle(commits []repository.Commit, hash string) string {
	for _, commit := range commits {
		if commit.Hash != hash {
			continue
		}
		subject := commit.ShortHash
		if commit.Subject != "" {
			subject += " · " + commit.Subject
		}
		return subject
	}
	return ""
}

// diffFileStyle colors a changed file's status letter, as the commit detail
// panes do.
func diffFileStyle(theme *ui.Theme, status string) s.Color {
	switch {
	case status == "":
		return theme.TextMuted
	case status[0] == 'A':
		return theme.Success
	case status[0] == 'D':
		return theme.Danger
	case status[0] == 'R' || status[0] == 'C':
		return theme.Accent
	default:
		return theme.Warning
	}
}

// fileHistoryMaxWidth is the widest the drawer goes, in percent of the window:
// what the maximize button gives it.
const fileHistoryMaxWidth float32 = 96

// toggleFileHistoryMaximized gives the drawer its widest width, or puts back
// the width it had before.
func (a *app) toggleFileHistoryMaximized() {
	if a.fileHistoryWidth >= fileHistoryMaxWidth {
		a.fileHistoryWidth = a.fileHistoryRestoreWidth
		if a.fileHistoryWidth < 30 || a.fileHistoryWidth >= fileHistoryMaxWidth {
			a.fileHistoryWidth = 80
		}
		return
	}
	a.fileHistoryRestoreWidth = a.fileHistoryWidth
	a.fileHistoryWidth = fileHistoryMaxWidth
}

// scrollAfterFrames scrolls now and again after the next two frames. A list that
// has just been shown only knows how tall its rows are once it is drawn, so a
// jump to a deep row lands short until then.
func scrollAfterFrames(scroll func()) {
	scroll()
	// Outside a window, as in a test, there is no frame to wait for.
	defer func() { _ = recover() }()
	ui.AfterFrame(safeEvent0(func() {
		scroll()
		redraw()
		ui.AfterFrame(safeEvent0(func() {
			scroll()
			redraw()
		}))
	}))
}
