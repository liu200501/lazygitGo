package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// wbListWithDiff is the share of the width the list keeps while a diff is open.
const wbListWithDiff float32 = 34

// wbCommitFilesLimit bounds the files listed for one commit; the count is whole.
const wbCommitFilesLimit = 300

// wbCommitView is the commit open in the Workbench. What it shows is drawn by
// the repository tab's own commit details (title, message, changed files as a
// tree, the diff and its tools), fed by reads straight from Git: no repository
// session is opened, and a commit of thousands of files costs a list and one
// patch at a time. The files, message and diff live in the commit-detail fields
// of this tab's app, which no repository page uses here.
type wbCommitView struct {
	commit repository.Commit
	dir    string
	ctx    context.Context
	cancel context.CancelFunc
}

// openWorkbenchCommit shows a commit of the chosen row beside the history.
func (a *app) openWorkbenchCommit(w *workbenchState, commit repository.Commit) {
	dir, _, _, _, ok := w.detailTarget(w.mem.selected)
	if !ok {
		return
	}
	a.openWorkbenchDiffAt(w, dir, commit)
}

func (a *app) openWorkbenchDiffAt(w *workbenchState, dir string, commit repository.Commit) {
	if w.cv != nil && w.cv.commit.Hash == commit.Hash && w.cv.dir == dir {
		return
	}
	if !w.layoutDefaulted {
		// The files above and the diff below, until the user picks otherwise:
		// the page is narrow. Only this page's own choice is set, not the saved one.
		w.layoutDefaulted, a.commitDetailsLayout = true, commitDetailsTopBottom
	}
	if a.overview == nil && w.cv == nil {
		// A diff needs room: the list gives way while it is open, and the diff
		// grows from nothing, both over a moment.
		listTo := w.mem.listPercent
		if listTo > wbListWithDiff {
			w.listBeforeDiff, listTo = w.mem.listPercent, wbListWithDiff
		}
		w.easeSplit(w.mem.listPercent, listTo, 100, w.mem.diffPercent)
	}
	// Moving to another commit keeps the panes as the user left them.
	listCollapsed, detailsCollapsed := w.mem.listCollapsed, w.mem.detailsCollapsed
	a.closeWorkbenchCommit(w)
	w.mem.listCollapsed, w.mem.detailsCollapsed = listCollapsed, detailsCollapsed
	ctx, cancel := context.WithCancel(context.Background())
	w.cv = &wbCommitView{commit: commit, dir: dir, ctx: ctx, cancel: cancel}
}

func (a *app) closeWorkbenchCommit(w *workbenchState) {
	if w.cv != nil {
		w.cv.cancel()
		w.cv = nil
	}
	// The detail fields are the repository pages' too: leave them as new.
	a.resetCommitDetails()
	a.commitDiffOptions = repository.DiffOptions{}
	// Nothing is left to make room for: both panes come back.
	if a.overview == nil {
		w.mem.listCollapsed, w.mem.detailsCollapsed = false, false
	}
}

// closeWorkbenchDiff is the user's way out of the diff: the list takes back the
// width it gave up.
func (a *app) closeWorkbenchDiff(w *workbenchState) {
	a.closeWorkbenchCommit(w)
	if w.listBeforeDiff > 0 {
		w.easeSplit(w.mem.listPercent, w.listBeforeDiff, w.mem.diffPercent, w.mem.diffPercent)
		w.listBeforeDiff = 0
	}
}

// workbenchCommitState is the commit details' view of the open commit: the
// repository tab's state, with its reads pointed at Git directly and what acts
// on a repository left out.
func (a *app) workbenchCommitState(w *workbenchState) commitDetailViewState {
	state := a.historyCommitDetailViewState()
	state.tree = false
	state.dialog, state.otherRepository = true, true
	state.toolbarActions = func(commit repository.Commit) {
		if cv := w.cv; cv != nil && a.openOverviewCommitTab != nil {
			iconButton("Open commit in its tab", "Open this commit in the repository's tab", openInTabIcon, nil,
				func() { a.openOverviewCommitTab(cv.dir, commit) })
		}
	}
	state.titleAction = func() {
		a.workbenchMaximizeButton(w)
		iconButton("Close diff", "Close the diff", closeIcon, nil, func() { a.closeWorkbenchDiff(w) })
	}
	state.requestMessage = func(commit repository.Commit) { a.requestWorkbenchMessage(w, commit) }
	state.requestDetails = func(commit repository.Commit) { a.requestWorkbenchFiles(w, commit) }
	state.requestDiff = func(commit repository.Commit, file repository.CommitFile) {
		a.requestWorkbenchFileDiff(w, commit, file)
	}
	state.fileMenu = func(m *ui.Menu, _ repository.Commit, file repository.CommitFile, services uiServices) {
		if cv := w.cv; cv != nil {
			dir := cv.dir
			m.Item(tr("Open in built-in editor")).Disabled(a.openEditorFile == nil).
				OnClick(handler(func() { a.openEditorFile(dir, file.Path) }))
			a.editorSubmenu(m, filepath.Join(dir, filepath.FromSlash(file.Path)), 0)
			m.Separator()
		}
		m.Item(tr("Copy path")).OnClick(handler(func() { a.notifyCopied(services, "path", file.Path) }))
	}
	return state
}

// workbenchCommitDetails draws the open commit.
func (a *app) workbenchCommitDetails(w *workbenchState) {
	chosen := func() (repository.Commit, bool) {
		if w.cv == nil {
			return repository.Commit{}, false
		}
		return w.cv.commit, true
	}
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16), s.Overflow(s.Clip))).
		Label(tr("Workbench diff")).Children(func() {
		a.commitDetailBody(chosen, "Select a commit", nil, a.workbenchCommitState(w))
	})
}

// requestWorkbenchMessage reads the message of the open commit.
func (a *app) requestWorkbenchMessage(w *workbenchState, commit repository.Commit) {
	state, cv := &a.commitDetailMessage, w.cv
	if cv == nil || state.hash == commit.Hash {
		return
	}
	state.resetSelection()
	state.hash, state.loading = commit.Hash, true
	generation, git := state.generation, w.git
	go func() {
		defer a.recoverBackground()
		text, err := git.ReadCommitMessage(cv.ctx, cv.dir, commit.Hash)
		if cv.ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.cv != cv || state.generation != generation {
				return
			}
			state.loading, state.showLoading, state.reserveHeight = false, false, false
			if err != nil {
				state.error = safeError(err)
				return
			}
			summary, description, _ := strings.Cut(text, "\n")
			state.message = repository.CommitMessage{Summary: strings.TrimSpace(summary), Description: strings.TrimSpace(description)}
		})
	}()
}

// requestWorkbenchFiles lists the files of the open commit with their lines.
func (a *app) requestWorkbenchFiles(w *workbenchState, commit repository.Commit) {
	cv := w.cv
	if cv == nil || a.commitFilesHash == commit.Hash {
		return
	}
	a.commitFilesHash, a.commitFilesLoading, a.commitFilesError = commit.Hash, true, ""
	git := w.git
	go func() {
		defer a.recoverBackground()
		stats, total, skipped, err := git.ReadCommitStats(cv.ctx, cv.dir, commit.Hash, wbCommitFilesLimit)
		if cv.ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.cv != cv || a.commitFilesHash != commit.Hash {
				return
			}
			a.commitFilesLoading = false
			if err != nil {
				a.commitFilesError = safeError(err)
				return
			}
			files := make([]repository.CommitFile, 0, len(stats))
			for _, st := range stats {
				files = append(files, repository.CommitFile{Path: st.Path, Status: st.Status,
					LinesAdded: st.Added, LinesDeleted: st.Deleted, LinesSkipped: skipped})
			}
			_ = total
			a.commitFiles = files
			if len(files) == 0 {
				a.clearCommitDiff()
				a.selectedCommitFileRow, a.selectedCommitFile = -1, -1
				return
			}
			a.selectedCommitFile = 0
		})
	}()
}

// requestWorkbenchFileDiff reads the patch of one file of the open commit, and
// the same patch with the whole file around it, so the viewer can expand the
// lines between changes.
func (a *app) requestWorkbenchFileDiff(w *workbenchState, commit repository.Commit, file repository.CommitFile) {
	cv := w.cv
	if cv == nil || (a.commitDiffHash == commit.Hash && a.commitDiffPath == file.Path && a.commitDiffOptions == a.diffOptions) {
		return
	}
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
	}
	a.commitDiffGeneration++
	generation := a.commitDiffGeneration
	ctx, cancel := context.WithCancel(cv.ctx)
	a.cancelCommitDiff = cancel
	a.commitDiffHash, a.commitDiffPath, a.commitDiffOptions = commit.Hash, file.Path, a.diffOptions
	a.commitDiffLoading, a.commitDiffError = true, ""
	layout, wrap, options, whole, git := a.diffLayout(), a.diffWrap, a.diffOptions, a.diffWholeFile, w.git
	go func() {
		defer a.recoverBackground()
		defer cancel()
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(o repository.DiffOptions) (repository.Diff, error) {
			patch, err := git.ReadCommitPatchContext(ctx, cv.dir, commit.Hash, file.Path, o.ContextLines, o.IgnoreWhitespace)
			return repository.Diff{Patch: patch}, err
		})
		var state *editor.DiffState
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
		}
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.workbench != w || w.cv != cv || generation != a.commitDiffGeneration {
				return
			}
			a.cancelCommitDiff = nil
			a.commitDiffLoading = false
			switch {
			case errors.Is(err, workbench.ErrOutputTooLarge):
				a.commitDiffError = tr("This file's diff is too large to show here. Open the commit in its tab.")
			case err != nil:
				a.commitDiffError = safeError(err)
			default:
				a.showWholeFileResult(state, used, tooLarge)
				a.commitDiffPatch, a.commitDiffWhole = diff.Patch, diff.Whole
				a.commitDiffState = state
			}
		})
	}()
}

// workbenchMaximizeButton gives the open commit the whole window by shutting the
// list and the details, and gives them back. It reads the panes as they are: with
// both shut by hand it says Restore and opens them.
func (a *app) workbenchMaximizeButton(w *workbenchState) {
	on := func() bool { return w.mem.listCollapsed && w.mem.detailsCollapsed }
	button := compactIconButton(navButton(""))
	button.Label(live(func() string {
		if on() {
			return tr("Restore panel")
		}
		return tr("Maximize panel")
	})).Tooltip(live(func() string {
		if on() {
			return tr("Show the side panes again")
		}
		return tr("Give this panel the whole window")
	}))
	button.OnClick(handler(func() {
		if on() {
			list, details := w.mem.beforeMax.list, w.mem.beforeMax.details
			if list && details {
				list, details = false, false
			}
			w.mem.listCollapsed, w.mem.detailsCollapsed = list, details
			return
		}
		w.mem.beforeMax.list, w.mem.beforeMax.details = w.mem.listCollapsed, w.mem.detailsCollapsed
		w.mem.listCollapsed, w.mem.detailsCollapsed = true, true
	}))
	button.Children(func() {
		ui.Icon(live(func() *ui.SVG {
			if on() {
				return narrowIcon
			}
			return widenIcon
		})).Style(s.FontSize(14))
	})
}
