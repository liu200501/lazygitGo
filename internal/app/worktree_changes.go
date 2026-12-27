package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Worktrees page shows what a worktree has not committed the way a commit
// shows what it changed: the files, and the diff of the one chosen. A worktree's
// work is first made into a commit of its own (its HEAD plus everything staged,
// modified and untracked) without touching the worktree, and that commit is read
// with the readers the commit details use.

const fileTreeWorktreeScope = "worktree"

type worktreeChangesState struct {
	key      string
	building bool
	err      string
	token    uint64
	// buildToken is the build's own: files of a commit may be read meanwhile.
	buildToken uint64
	commit     repository.Commit

	filesHash    string
	filesLoading bool
	filesError   string
	files        []repository.CommitFile
	fileRows     []fileTreeRow
	fileList     listState
	selectedRow  int
	selected     int
	filesHeight  float32
	filesWidth   float32
	collapsed    bool

	diffHash    string
	diffPath    string
	diffPatch   string
	diffLoading bool
	diffError   string
	diffState   *editor.DiffState
	diffMedia   *mediaReview
}

func (a *app) initWorktreeChangesList() {
	state := &a.worktreeChanges
	state.selectedRow, state.selected = -1, -1
	state.filesHeight, state.filesWidth = 150, 300
	state.fileList.Selected = &state.selectedRow
	state.fileList.Key = func(row int) any { return fileTreeKey(state.fileRows, row) }
	state.fileList.Label = func(row int) string { return fileTreeLabel(state.fileRows, row) }
}

func worktreeDirty(w repository.Worktree) bool { return w.Staged+w.Modified+w.Untracked > 0 }

// worktreeChangesKey changes whenever what the worktree holds does, so the
// commit is made again after an edit.
func worktreeChangesKey(w repository.Worktree) string {
	return fmt.Sprintf("%s|%s|%d|%d|%d|%d", w.Path, w.Head, w.Staged, w.Modified, w.Untracked, w.LastCommitAt)
}

// requestWorktreeChanges makes the commit of the worktree's work, once for each
// state of it. A clean worktree has none.
func (a *app) requestWorktreeChanges(worktree repository.Worktree) {
	state := &a.worktreeChanges
	key := worktreeChangesKey(worktree)
	if state.key == key {
		return
	}
	reader, ok := a.session.(worktreeStateSession)
	state.key = key
	state.err = ""
	state.commit = repository.Commit{}
	state.filesHash, state.files, state.fileRows = "", nil, nil
	state.selectedRow, state.selected = -1, -1
	state.diffHash, state.diffPath, state.diffPatch = "", "", ""
	state.diffState, state.diffMedia, state.diffError = nil, nil, ""
	state.token++
	state.buildToken++
	token := state.buildToken
	if worktree.StatusDeferred || !worktreeDirty(worktree) || worktree.Missing {
		state.building = false
		return
	}
	if !ok {
		state.building = false
		state.err = tr("The changes of this worktree cannot be read here.")
		return
	}
	state.building = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		hash, err := reader.WorktreeStateCommit(ctx, worktree.Path)
		a.updateChanged(func() bool {
			if token != state.buildToken || generation != a.generation {
				return false
			}
			state.building = false
			if err != nil {
				state.err = safeError(err)
				return a.workspaceTab == sectionWorktrees
			}
			short := hash
			if len(short) > 8 {
				short = short[:8]
			}
			state.commit = repository.Commit{
				Hash: hash, ShortHash: short, Subject: worktree.Name,
				Parents: []string{hash + "^"},
			}
			return a.workspaceTab == sectionWorktrees
		})
	}()
}

func (a *app) requestWorktreeFiles(commit repository.Commit) {
	state := &a.worktreeChanges
	if a.session == nil || state.filesHash == commit.Hash {
		return
	}
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	state.token++
	token := state.token
	state.filesHash = commit.Hash
	state.filesLoading = true
	state.filesError = ""
	state.diffLoading = false
	state.diffError = ""
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			if token != state.token {
				return false
			}
			if generation != a.generation {
				state.filesHash = ""
				state.filesLoading = false
				return a.workspaceTab == sectionWorktrees
			}
			state.filesLoading = false
			if err != nil {
				state.filesError = safeError(err)
				return a.workspaceTab == sectionWorktrees
			}
			state.files = files
			if len(files) > 0 {
				state.selected = 0
			}
			return a.workspaceTab == sectionWorktrees
		})
	}()
}

func (a *app) selectWorktreeFileRow(row int) {
	state := &a.worktreeChanges
	chooseFileTreeRow(state.fileRows, row, &state.selectedRow, &state.selected)
	if state.selected >= 0 {
		return
	}
	state.token++
	state.diffHash, state.diffPath, state.diffPatch = "", "", ""
	state.diffState, state.diffMedia = nil, nil
	state.diffLoading, state.diffError = false, ""
}

func (a *app) requestWorktreeFileDiff(commit repository.Commit, file repository.CommitFile) {
	state := &a.worktreeChanges
	if a.session == nil || (state.diffHash == commit.Hash && state.diffPath == file.Path) {
		return
	}
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	state.token++
	token := state.token
	state.diffHash, state.diffPath = commit.Hash, file.Path
	state.diffLoading = true
	state.diffError = ""
	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	whole := a.diffWholeFile
	go func() {
		defer a.recoverBackground()
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			return requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		})
		var diffState *editor.DiffState
		var media *mediaReview
		if err == nil {
			diffState, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
			if err == nil && diffState == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if token != state.token {
				return false
			}
			if generation != a.generation {
				state.diffHash, state.diffPath, state.diffPatch = "", "", ""
				state.diffLoading = false
				return a.workspaceTab == sectionWorktrees
			}
			state.diffLoading = false
			if err != nil {
				state.diffError = safeError(err)
				return a.workspaceTab == sectionWorktrees
			}
			a.showWholeFileResult(diffState, used, tooLarge)
			state.diffPatch = diff.Patch
			state.diffState = diffState
			state.diffMedia = media
			return a.workspaceTab == sectionWorktrees
		})
	}()
}

func (a *app) worktreeChangesViewState() commitDetailViewState {
	state := &a.worktreeChanges
	return commitDetailViewState{
		scope:      fileTreeWorktreeScope,
		filesTitle: "Uncommitted files",
		message:    &commitMessageDetailState{},
		filesHash:  &state.filesHash, filesLoading: &state.filesLoading, filesError: &state.filesError,
		files: &state.files, fileRows: &state.fileRows, fileList: &state.fileList,
		selectedFileRow: &state.selectedRow, selectedFile: &state.selected,
		filesHeight: &state.filesHeight, filesWidth: &state.filesWidth, filesCollapsed: &state.collapsed,
		diffLoading: &state.diffLoading, diffError: &state.diffError, diffPath: &state.diffPath,
		diffState: &state.diffState, diffMedia: &state.diffMedia,
		requestMessage: func(repository.Commit) {},
		requestDetails: a.requestWorktreeFiles,
		requestDiff:    a.requestWorktreeFileDiff,
		selectFileRow:  a.selectWorktreeFileRow,
	}
}

// worktreeChangesPane fills the rest of the detail card with the worktree's
// uncommitted files and the diff of the one chosen.
func (a *app) worktreeChangesPane(worktree repository.Worktree) {
	state := &a.worktreeChanges
	a.requestWorktreeChanges(worktree)
	ui.Watch(uiRevision().Get, func(_, _ int) {
		before := state.key
		a.requestWorktreeChanges(worktree)
		if state.key != before {
			redraw()
		}
	})
	type shape struct {
		building, reading bool
		err, statusErr    string
		hash              string
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.DynamicOn(live(func() shape {
			now := shape{building: state.building, err: state.err, hash: state.commit.Hash}
			if read := a.worktreeStatuses; read != nil {
				now.reading, now.statusErr = read.cancel != nil, read.err
			}
			return now
		}), func(now shape) {
			centred := s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))
			switch {
			case worktree.StatusDeferred:
				ui.Column().Style(centred).Children(func() {
					ui.Text(live(a.deferredWorktreeStatusLabel)).Style(s.TextColor(s.Palette.TextMuted))
					if a.worktreeStatuses != nil && !now.reading {
						if now.statusErr != "" {
							ui.Text(now.statusErr).Style(s.TextColor(s.Palette.Danger)).Selectable()
						}
						navButton(tr("Try again")).OnClick(handler(func() { a.requestWorktreeStatuses("", true) }))
					}
				})
			case !worktreeDirty(worktree):
				ui.Column().Style(centred).Children(func() {
					ui.Icon(worktreesIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("No uncommitted changes")).Style(s.TextColor(s.Palette.TextMuted))
				})
			case now.building:
				loadingPane("Reading the worktree's changes", "Reading the worktree's changes…")
			case now.err != "":
				ui.Column().Style(centred).Children(func() {
					ui.Text(now.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
					navButton(tr("Try again")).OnClick(handler(func() { state.key = "" }))
				})
			default:
				// What shapes the diff and re-reads the changes is a different kind
				// of control from the worktree's own actions, so it has a row of its
				// own: the options at the left and Expand at the right end, where
				// the other pages put the whole-window control.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
					a.diffViewOptionsWith(func() {
						iconButton("Refresh changes", "Read this worktree's changes again", refreshIcon,
							func() bool { return a.actionBusy }, func() {
								// The counts come from the repository's own read, then the
								// worktree's commit is made again from what it holds now.
								state.key = ""
								a.beginRefresh()
							})
					}, false)
					ui.Spacer().Style(s.Grow(1))
					a.expandDiffButton()
				})
				view := a.worktreeChangesViewState()
				// The files are read as soon as the commit exists, and the diff of
				// the one chosen after them.
				read := func() {
					if a.requestCommitDetailReads(state.commit, view, false) {
						redraw()
					}
				}
				a.requestCommitDetailReads(state.commit, view, false)
				ui.Watch(uiRevision().Get, func(_, _ int) { read() })
				a.commitFilesAndDiff(func() (repository.Commit, bool) { return state.commit, true }, view)
			}
		})
	})
}
