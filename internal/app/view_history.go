package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) confirmCommitAction(revert bool) {
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.confirmCommitActionFor(commit, revert)
	}
}

// confirmCommitActionFor asks before cherry-picking or reverting commit.
// It backs both the details-pane buttons and the history row context menu.
func (a *app) confirmCommitActionFor(commit repository.Commit, revert bool) {
	if revert {
		a.confirmRevertCommits([]repository.Commit{commit}, nil)
		return
	}
	a.confirmCherryPickCommits([]repository.Commit{commit}, nil)
}

func (a *app) confirmAbortOperation() {
	if a.actionBusy || a.session == nil || a.snapshot.Operation == "" {
		return
	}
	operation := a.snapshot.Operation
	expected := snapshotOperationFingerprint(a.snapshot)
	a.askConfirm(confirmRequest{
		title:        "Abort Operation",
		message:      trf("Abort the current %s?", operation),
		detail:       "Git will restore the repository to its state before this operation began.",
		confirmLabel: "Abort",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Aborted the %s", operation), "",
				func(ctx context.Context, session repository.Session) error {
					return driveOperation(ctx, session, repository.OperationActionAbort, expected)
				}, nil)
		},
	})
}

// commitMessageDetailState is the lazily read, read-only message of the
// selected commit. Its generation rejects an A-B-A completion even when a
// backend returns a result after its context has been cancelled.
type commitMessageDetailState struct {
	hash            string
	message         repository.CommitMessage
	loading         bool
	showLoading     bool
	reserveHeight   bool
	cachedMessages  map[string]repository.CommitMessage
	cacheGeneration uint64
	error           string
	height          float32
	heightByCommit  map[string]float32
	raw             bool
	scroll          *ui.ScrollState
	cancel          context.CancelFunc
	generation      uint64
}

func (s *commitMessageDetailState) reset() {
	s.resetSelection()
	s.cachedMessages = nil
}

func (s *commitMessageDetailState) resetSelection() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.generation++
	s.hash = ""
	s.message = repository.CommitMessage{}
	s.loading = false
	s.showLoading = false
	s.reserveHeight = false
	s.error = ""
	scrollToTop(s.scroll)
}

func (a *app) requestCommitMessage(state *commitMessageDetailState, commit repository.Commit, visible func() bool) {
	if a.session == nil || state.hash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	reserveHeight := state.reserveHeight || state.message.Description != ""
	state.resetSelection()
	if state.cacheGeneration != repositoryGeneration {
		state.cachedMessages = nil
		state.cacheGeneration = repositoryGeneration
	}
	state.hash = commit.Hash
	if cached, ok := state.cachedMessages[commit.Hash]; ok {
		state.message = cached
		return
	}
	requestGeneration := state.generation
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	state.loading = true
	state.reserveHeight = reserveHeight

	// Fast reads render directly. Slow reads still get feedback for the
	// currently selected commit.
	timer := safeAfterFunc(200*time.Millisecond, func() {
		a.updateChanged(func() bool {
			if ctx.Err() != nil || state.generation != requestGeneration || !state.loading {
				return false
			}
			state.showLoading = true
			return visible()
		})
	})
	go func() {
		defer a.recoverBackground()
		defer cancel()
		defer timer.Stop()
		message, err := requireHistorySession(session).CommitMessage(ctx, commit)
		a.updateChanged(func() bool {
			if requestGeneration != state.generation || state.hash != commit.Hash {
				return false
			}
			state.cancel = nil
			state.loading = false
			state.showLoading = false
			state.reserveHeight = false
			if repositoryGeneration != a.generation {
				// An action rewrote the repository. Drop the key so the next
				// frame reads the selected commit again.
				state.hash = ""
				state.message = repository.CommitMessage{}
				return visible()
			}
			if err != nil {
				state.error = safeError(err)
				return visible()
			}
			state.message = message
			if state.cachedMessages == nil || len(state.cachedMessages) >= 128 {
				state.cachedMessages = make(map[string]repository.CommitMessage)
			}
			state.cachedMessages[commit.Hash] = message
			return visible()
		})
	}()
}

func (a *app) requestHistoryCommitMessage(commit repository.Commit) {
	a.requestCommitMessage(&a.commitDetailMessage, commit, a.commitDetailsVisible)
}

// resetCommitDetails drops what the commit detail pane read, so the next
// frame reads the chosen commit again after an action changed it.
func (a *app) resetCommitDetails() {
	a.commitDetailMessage.reset()
	a.historyDiffTarget = nil
	if a.cancelCommitFiles != nil {
		a.cancelCommitFiles()
		a.cancelCommitFiles = nil
	}
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
	}
	a.commitFilesGeneration++
	a.commitDiffGeneration++
	a.commitFilesHash = ""
	a.commitFiles = nil
	a.commitFilesLoading = false
	a.commitFilesError = ""
	a.selectedCommitFileRow = -1
	a.selectedCommitFile = -1
	a.commitDiffHash = ""
	a.commitDiffPath = ""
	a.commitDiffPatch = ""
	a.commitDiffState = nil
	a.commitDiffMedia = nil
	a.commitDiffLoading = false
	a.commitDiffError = ""
}

// commitDetailsVisible reports whether the shared commit file/diff model is
// on screen. Results still publish while another section is active, but only
// these sections need a frame for that publication.
func (a *app) commitDetailsVisible() bool {
	return isCommitSection(a.workspaceTab) || a.workspaceTab == sectionReflog || a.workspaceTab == sectionTags
}

// requestCommitDetails lists the files commit changed, unless the pane
// already holds them. It is asked for while the pane draws, so a read that an
// action dropped, or a newer choice replaced, starts again on the next frame
// rather than leaving the pane loading forever.
func (a *app) requestCommitDetails(commit repository.Commit) {
	if a.session == nil || a.commitFilesHash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	if a.cancelCommitFiles != nil {
		a.cancelCommitFiles()
	}
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
		// A quick return to this file needs to start the canceled read again.
		a.commitDiffHash = ""
	}
	a.commitFilesGeneration++
	a.commitDiffGeneration++
	requestGeneration := a.commitFilesGeneration
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.cancelCommitFiles = cancel
	a.commitFilesHash = commit.Hash
	a.commitFilesLoading = true
	a.commitFilesError = ""
	// The current details remain on screen until the next ones are ready.
	// In particular, do not flash a blank file list and diff between two
	// commits whose contents are both already painted.
	a.commitDiffLoading = false
	a.commitDiffError = ""

	go func() {
		defer a.recoverBackground()
		defer cancel()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				// An action rewrote the repository: drop the request so
				// the next frame reads the commit again.
				if requestGeneration == a.commitFilesGeneration && a.commitFilesHash == commit.Hash {
					a.cancelCommitFiles = nil
					a.commitFilesHash = ""
					a.commitFilesLoading = false
					return a.commitDetailsVisible()
				}
				return false
			}
			if requestGeneration != a.commitFilesGeneration || a.commitFilesHash != commit.Hash {
				return false
			}
			a.cancelCommitFiles = nil
			a.commitFilesLoading = false
			if err != nil {
				a.commitFilesError = safeError(err)
				return a.commitDetailsVisible()
			}
			a.commitFiles = files
			if len(files) == 0 {
				a.historyDiffTarget = nil
				// Nothing changed against the first parent (a merge whose result
				// equals it): the previous commit's diff must not stay behind.
				a.clearCommitDiff()
				a.selectedCommitFileRow = -1
				a.selectedCommitFile = -1
				return a.commitDetailsVisible()
			}
			a.selectedCommitFile = 0
			if target := a.historyDiffTarget; target != nil && target.hash == commit.Hash {
				matched := false
				for index, file := range files {
					if file.Path != target.path {
						continue
					}
					a.selectedCommitFile = index
					matched = true
					// Keep the requested file visible when its parent directories
					// were folded by an earlier commit.
					if a.fileTreeCollapsed == nil {
						a.fileTreeCollapsed = make(map[string]bool)
					}
					for _, directory := range fileTreeDirectories([]string{file.Path}) {
						a.fileTreeCollapsed[fileTreeCollapseKey(fileTreeCommitScope, directory)] = false
					}
					break
				}
				if !matched {
					a.historyDiffTarget = nil
				}
			}
			return a.commitDetailsVisible()
		})
	}()
}

// requestCommitFileDiff reads the diff of the file chosen in commit, unless
// it is already the one the pane shows.
func (a *app) requestCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	if target := a.historyDiffTarget; target != nil && (target.hash != commit.Hash || target.path != file.Path) {
		a.historyDiffTarget = nil
	}
	if a.session == nil || (a.commitDiffHash == commit.Hash && a.commitDiffPath == file.Path &&
		a.commitDiffOptions == a.diffOptions) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
	}
	a.commitDiffGeneration++
	requestGeneration := a.commitDiffGeneration
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.cancelCommitDiff = cancel
	a.stopLineSelection()
	a.commitDiffHash = commit.Hash
	a.commitDiffPath = file.Path
	a.commitDiffOptions = a.diffOptions
	a.commitDiffLoading = true
	a.commitDiffError = ""
	// Retain the previous diff until this request can replace it: progress
	// belongs beside content, not in place of the whole viewer.

	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	whole := a.diffWholeFile
	customPatchSelection := isCommitSection(a.workspaceTab)
	go func() {
		defer a.recoverBackground()
		defer cancel()
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			return requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		})
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
			if err == nil && state != nil && customPatchSelection && used.ContextLines != wholeFileContextLines {
				// The line numbers stay inert until selecting is asked for
				// (setCommitLineSelecting): a stray click while reading
				// history does nothing.
				state.OnLineSelection = safeEvent(func(clicked editor.DiffLineRange) {
					a.extendLineSelection(state, clicked)
				})
			}
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				if requestGeneration == a.commitDiffGeneration && a.commitDiffHash == commit.Hash && a.commitDiffPath == file.Path &&
					a.commitDiffOptions == options {
					a.cancelCommitDiff = nil
					a.commitDiffHash = ""
					a.commitDiffPath = ""
					a.commitDiffPatch = ""
					a.commitDiffLoading = false
					return a.commitDetailsVisible()
				}
				return false
			}
			if requestGeneration != a.commitDiffGeneration || a.commitDiffHash != commit.Hash || a.commitDiffPath != file.Path ||
				a.commitDiffOptions != options {
				return false
			}
			a.cancelCommitDiff = nil
			a.commitDiffLoading = false
			if err != nil {
				a.commitDiffError = safeError(err)
				return a.commitDetailsVisible()
			}
			a.showWholeFileResult(state, used, tooLarge)
			a.commitDiffPatch, a.commitDiffWhole = diff.Patch, diff.Whole
			a.noteFileLines(commit.Hash, &a.commitFiles, file.Path, diff.Patch)
			a.commitDiffState = state
			a.commitDiffMedia = media
			if target := a.historyDiffTarget; target != nil && target.hash == commit.Hash && target.path == file.Path && state == nil {
				a.historyDiffTarget = nil
			}
			return a.commitDetailsVisible()
		})
	}()
}

// requestMoreCommits reads the page of commits after those the list shows.
// History and the Graph call it while they draw, when the list reaches its
// end, so a long history pages in rather than stopping at the snapshot page.
func (a *app) requestMoreCommits() {
	if isCommitSection(a.workspaceTab) && a.commitQueryFor(a.workspaceTab).narrows() {
		a.requestMoreFilteredCommits(a.workspaceTab)
		return
	}
	if a.session == nil || a.commitsLoading || !a.commitsMore {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	a.commitsToken++
	token := a.commitsToken
	a.commitsLoading = true
	a.commitsError = ""
	skip := len(a.snapshot.Commits)
	ctx, cancel := context.WithCancel(a.snapshot.ReadContext(a.repositoryWork.Context()))
	a.commitsCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		commits, err := requireHistorySession(session).RecentCommits(ctx, repository.SnapshotCommitLimit, skip)
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.commitsToken {
				return false
			}
			a.commitsLoading = false
			if err != nil {
				a.commitsError = safeError(err)
				return isCommitSection(a.workspaceTab)
			}
			a.commitsMore = len(commits) == repository.SnapshotCommitLimit
			a.snapshot.Commits = append(a.snapshot.Commits, commits...)
			return isCommitSection(a.workspaceTab)
		})
	}()
}

// stopMoreCommits ends the read of older commits in flight.
func (a *app) stopMoreCommits() {
	if a.commitsCancel != nil {
		a.commitsCancel()
		a.commitsCancel = nil
	}
	a.commitsToken++
	a.commitsLoading = false
	a.commitsMore = true
}

// commitListFooter says whether older commits remain, and reports the read of
// them, under the commit list History and the Graph share. target names the
// page whose list it is under.
func (a *app) commitListFooter(target int) {
	type footer struct {
		narrowed, loading, more bool
		err                     string
	}
	ui.DynamicOn(live(func() footer {
		if query := a.commitQueryFor(target); query.narrows() {
			return footer{true, query.loading && query.paging, query.more, query.err}
		}
		return footer{false, a.commitsLoading, a.commitsMore, a.commitsError}
	}), func(state footer) {
		loading, failed, end := "Loading older commits", "Could not load older commits.", "Beginning of history"
		retry := func() {
			a.commitsError = ""
			a.requestMoreCommits()
		}
		if state.narrowed {
			loading, failed, end = "Loading older matches", "Could not load older matches.", "Every matching commit is shown"
			retry = func() {
				a.commitQueryFor(target).err = ""
				a.requestMoreFilteredCommits(target)
			}
		}
		muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1))
		switch {
		case state.loading:
			afterDelay(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner().Label(tr(loading))
					ui.Text(tr(loading + "…")).Style(muted)
				})
			})
		case state.err != "":
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr(failed)).Style(s.TextColor(s.Palette.Danger), smallText(1), s.Grow(1))
					navButton(tr("Retry")).OnClick(handler(retry))
				})
				ui.Text(state.err).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(state.err)
			})
		case !state.more:
			ui.Text(tr(end)).Style(muted)
		}
	})
}

func (a *app) historyView() {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		// History opens on the branch checked out, and follows a checkout
		// while it holds that default.
		a.keepCommitFilterDefault(sectionHistory)
		a.readStaleCommits(sectionHistory)
	})
	a.commitPagePanes(sectionHistory, a.historyListPane)
}

func (a *app) historyListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		a.historyListHeader()
		a.commitSelectionBar()
		ui.Show(live(func() bool { return len(a.visibleCommits()) > 0 }), func() {
			ui.DynamicOn(live(func() string { return a.historyFilter.err }), func(err string) {
				if err != "" {
					ui.Text(err).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true)).Tooltip(err)
				}
			})
			a.commitWindowBar(sectionHistory)
			ui.DynamicOn(live(a.historyRowsFace), func(face commitRowsFace) {
				a.commitListWithProgress(sectionHistory, func(commit repository.Commit, row ui.ListRow) { a.historyRow(commit, row, face.compact) })
			})
			a.commitListFooter(sectionHistory)
		}, func() {
			a.commitEmptyView(sectionHistory)
		})
	})
}

// historyRow is one commit of the History list. A day's first commit also
// carries that day's clickable heading; a folded day shows only the heading.
// It is made once for its commit; the marks and the heading that change
// without it are bound.
func (a *app) historyRow(commit repository.Commit, row ui.ListRow, compact bool) {
	outer := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0))
	outer.Children(func() {
		ui.DynamicOn(live(func() historyRowGroup { return a.historyRowGroupFor(commit) }), func(group historyRowGroup) {
			if group.startsDay {
				a.historyDayHeader(group, commit)
			}
			if group.startsDay && group.folded {
				return
			}
			a.historyCommitRowBody(commit, row, compact)
		})
	})
}

// historyCommitRowBody is a commit's own row under its day's heading.
func (a *app) historyCommitRowBody(commit repository.Commit, row ui.ListRow, compact bool) {
	marked := live(func() bool { return a.markedBaseCommit.Hash != "" && a.markedBaseCommit.Hash == commit.Hash })
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), restyled(func(t *ui.Theme) s.Attr {
		padding := s.Padding(8, 8+scrollbarGutter(t), 8, 8)
		if compact {
			padding = s.Padding(6, 8+scrollbarGutter(t), 6, 8)
		}
		if marked() {
			return s.Of(padding, s.Background(t.Warning.Alpha(0.12)), s.BorderWidth(1),
				s.BorderColor(t.Warning.Alpha(0.55)), s.Radius(t.Radius))
		}
		return padding
	}))
	element.Children(func() {
		a.commitSelectionCheckbox(commit)
		if compact {
			// One line: the subject, then who, at the right.
			a.commitSubjectText(commit, row, s.Grow(1))
			ui.Show(marked, func() { rowBadge(tr("Rebase base"), row.Selected) })
			a.commitAuthorText(commit, row.Selected, commitMetaStyle(row), s.Width(130), s.NoShrink(true))
			return
		}
		a.authorAvatarSized(commit, a.avatarSize)
		a.commitRowText(commit, row, func() {
			ui.Show(marked, func() { rowBadge(tr("Rebase base"), row.Selected) })
		})
		a.commitDiffStatBlocks(commit, row.Selected)
	})
	a.commitRowInput(element, commit, row, func(m *ui.Menu, services uiServices) {
		a.commitRowMenu(m, commit, services)
	})
}

// commitRowText is a commit row's subject over its ID, author and age; marks
// adds what a list says about the commit after the ID.
func (a *app) commitRowText(commit repository.Commit, row ui.ListRow, marks func()) {
	secondary := commitMetaStyle(row)
	ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
		a.commitSubjectText(commit, row)
		ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
			// The IDs stay whole in a narrow list; the author gives way.
			ui.Text(commit.ShortHash).Style(secondary, s.SingleLine(true), s.Shrink(0))
			jjCommitMarks(commit, secondary, row.Selected)
			marks()
			a.commitAuthorText(commit, row.Selected, secondary, s.MinWidth(0))
			if relTime(commit.UnixTimestamp) != "" {
				ui.Text(live(func() string { return relTime(commit.UnixTimestamp) })).Style(secondary, s.SingleLine(true), s.Shrink(0))
			}
		})
	})
}

// commitSubject names a jj commit without a description the way jj does.
func commitSubject(commit repository.Commit) string {
	if commit.Subject == "" && commit.ChangeID() != "" {
		return tr("(no description set)")
	}
	return commit.Subject
}

// jjCommitMarks shows what jj knows about a commit and Git does not.
func jjCommitMarks(commit repository.Commit, secondary s.Attr, selected func() bool) {
	if commit.ChangeID() == "" {
		return
	}
	ui.Text(commit.ChangeID()[:min(len(commit.ChangeID()), 8)]).Style(secondary, s.SingleLine(true), s.Shrink(0)).Tooltip(tr("jj change ID"))
	if commit.WorkingCopy {
		rowBadge(tr("Working copy"), selected).Style(s.Shrink(0))
	}
	if commit.Conflict {
		rowBadge(tr("Conflict"), selected).Style(s.Shrink(0))
	}
	if commit.Empty {
		rowBadge(tr("Empty"), selected).Style(s.Shrink(0))
	}
	if commit.Immutable {
		rowBadge(tr("Immutable"), selected).Style(s.Shrink(0))
	}
	if commit.Divergent {
		rowBadge(tr("Divergent"), selected).Style(s.Shrink(0)).
			Tooltip(tr("This change has more than one version. Keep one and abandon the others."))
	}
}

// commitRowInput gives a commit row its batch click and its context menu. A
// right click chooses the row first, so the highlight and the menu agree.
func (a *app) commitRowInput(element ui.Element, commit repository.Commit, row ui.ListRow, menu func(*ui.Menu, uiServices)) {
	a.commitRowClick(element, commit, row, nil, menu)
}

// commitRowClick is commitRowInput for a row that does something more on a
// click, after choosing the commit.
func (a *app) commitRowClick(element ui.Element, commit repository.Commit, row ui.ListRow, clicked func(), menu func(*ui.Menu, uiServices)) {
	list := a.batchList()
	choose := func() { list.chooseRow(row.Index()) }
	services := currentServices()
	tintChecked(row, func() bool { return a.commitSelecting() && a.commitSelection[commit.Hash] })
	element.OnClick(handler(func() {
		choose()
		list.Focus()
		if a.commitSelecting() {
			a.toggleCommitForBatch(commit)
		}
		if clicked != nil {
			clicked()
		}
	}))
	element.ObserveInput(a.rightClickChooses(handler(choose)))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		choose()
		menu(m, services)
		redraw()
	}))
}

// historyListHeader keeps the title, match count and controls on the first
// line. The applied filter, including a long branch name, gets the second.
func (a *app) historyListHeader() {
	filtered := func() bool { return a.historyFilter.narrows() }
	ui.Column().Style(s.Gap(6)).Children(func() {
		header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(4))
		size := header.Size()
		header.Children(func() {
			a.commitModeButton(func() bool {
				width := size.Get().Width
				return width > 0 && width < historyHeaderNameWidth
			})
			type status struct{ filtered, loading, failed, room bool }
			ui.DynamicOn(live(func() status {
				return status{filtered(), a.historyFilter.loading, a.historyFilter.err != "", headerHasRoomForCount(size)}
			}), func(state status) {
				switch {
				case !state.room:
				case !state.filtered:
				case state.loading: // the list says so
				case !state.failed:
					commitCountBadge(func() (int, bool) { return a.historyFilter.base + len(a.historyFilter.matches), a.historyFilter.more })
				}
			})
			rebase := headerAction{
				rank: 5,
				show: a.canMutateGitWorkspace,
				button: func() {
					commitHeaderButton("Open Rebase TODO", "Start or inspect a real Git rebase plan", rebaseIcon, a.openRebaseWorkspace)
				},
				menu: menuAction("Open Rebase TODO", nil, a.openRebaseWorkspace),
				icon: rebaseIcon,
			}
			changes := headerAction{
				rank: 3,
				show: a.historyChangesAvailable,
				button: func() {
					commitHeaderButton(historyChangesLabel, "Find text added or removed in commit history", fileCodeIcon, func() {
						a.openHistoryChanges(nil)
					})
				},
				menu: menuAction(historyChangesLabel, nil, func() { a.openHistoryChanges(nil) }),
				icon: fileCodeIcon,
			}
			headerActions([]headerAction{
				refreshAction(a.repositoryRefresh("Refresh commits", "Reload the commit list"), 1),
				rebase,
				a.commitSelectionAction(2),
				rowStyleAction(4, func() bool { return a.settings.HistoryRowsCompact }, a.toggleHistoryRows),
				changes,
				filterAction("Search and filter the commit list", filtered, func() { a.openCommitFilter(sectionHistory) }),
				a.commitsStackedAction(6),
			}, nil, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionHistory], "Collapse list pane") })
		})
		filterBadgeRow(func() []string {
			if filtered() {
				return commitFilterParts(a.historyFilter.applied)
			}
			return nil
		}, func() {
			clearFilterButton("Clear every filter and show all commits", func() { a.clearCommitFilter(sectionHistory) })
		})
		// Clearing the filter drops the default of the checked-out branch:
		// the list is every branch's commits, and the page says so.
		ui.Show(live(func() bool {
			return !a.jjMode() && !filtered() && !a.historyFilter.defaulted && !a.historyFilter.pending && a.snapshot.Branch != ""
		}), func() {
			ui.Row().Children(func() {
				pillBadge(tr("All branches")).Style(onBackground(), s.TextColor(s.Palette.AccentText)).
					Tooltip(tr("Showing the commits of every branch. Filter by branch to narrow the list."))
			})
		})
	})
}

// commitEmptyView explains an empty commit list: a filter with no matches, a
// read still running, a failed read, or a repository without commits. target
// names the page, History or the Graph, so the clear and retry controls act on
// the filter that emptied it.
func (a *app) commitEmptyView(target int) {
	// loading is what is being read, if anything. One read follows another as a
	// repository opens, and the wait for the spinner must not start anew.
	type empty struct {
		loading  string
		filtered bool
		err      string
	}
	ui.DynamicOn(live(func() empty {
		query := a.commitQueryFor(target)
		if a.repositoryDetailsLoading || (query.narrows() && query.loading) {
			return empty{loading: query.readingLabel()}
		}
		return empty{filtered: query.narrows(), err: query.err}
	}), func(state empty) {
		centered := func() ui.Element {
			return ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24))
		}
		muted := s.Of(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
		title := s.Of(s.FontWeight(s.Bold), s.TextAlign(s.Center))
		switch {
		case state.loading == searchingCommits:
			loadingPane(searchingCommits, "Searching commits…")
		case state.loading != "":
			// A progressive core has no commits until its deferred history
			// lands. That is a loading state, not an empty repository.
			loadingPane(state.loading, "Reading the branch's history…")
		case state.filtered && state.err != "":
			centered().Children(func() {
				ui.Icon(filterIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Danger))
				ui.Text(tr("The filter could not read the commits.")).Style(title)
				ui.Text(state.err).Style(muted)
				navPrimaryButton(tr("Retry")).Label(tr("Try again")).OnClick(handler(func() {
					a.commitQueryFor(target).err = ""
					a.runCommitFilter(target, "")
				}))
			})
		case state.filtered:
			centered().Children(func() {
				ui.Icon(filterIcon).Style(s.FontSize(24), s.TextColor(s.Palette.TextMuted))
				ui.Text(tr("No commits match the filter.")).Style(title)
				ui.Text(tr("Clear the filter to see every commit again.")).Style(muted)
				navButton(tr("Clear filters")).OnClick(handler(func() { a.clearCommitFilter(target) }))
			})
		default:
			centered().Children(func() {
				ui.Text(tr("No commits yet")).Style(muted)
			})
		}
	})
}

// commitDetailPane is the chosen History or Graph commit. The card itself is
// also used by Reflog, whose entries name commits but offer different actions.
func (a *app) commitDetailPane() {
	a.commitDetailCard(a.selectedVisibleCommit, "Select a commit",
		func(commit repository.Commit) { a.commitActionBar(commit, true) })
}

// selectCommitFileRow chooses a row of the commit's file list.
func (a *app) selectCommitFileRow(row int) {
	chooseFileTreeRow(a.commitFileRows, row, &a.selectedCommitFileRow, &a.selectedCommitFile)
	if a.selectedCommitFile >= 0 {
		return
	}
	// A directory has no diff.
	a.clearCommitDiff()
}

// clearCommitDiff cancels and versions the old diff request, so even a
// non-cooperative reader cannot repaint or populate the pane later, and drops
// the diff on screen. A commit with no files, or a folder row, shows none.
func (a *app) clearCommitDiff() {
	if a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
	}
	a.commitDiffGeneration++
	a.commitDiffHash = ""
	a.commitDiffPath = ""
	a.commitDiffPatch = ""
	a.commitDiffState = nil
	a.commitDiffMedia = nil
	a.commitDiffLoading = false
	a.commitDiffError = ""
}

const (
	commitDetailsLeftRight = iota
	commitDetailsTopBottom
	commitDetailsPaneGap float32 = 12
)

// commitDetailsLayoutControl switches the changed files and their diff between
// side-by-side and stacked panes. The two icons stay visible together so the
// current choice is clear without opening a menu.
func (a *app) commitDetailsLayoutControl() {
	paneLayoutControl(func() int { return a.commitDetailsLayout }, func(layout int) {
		a.commitDetailsLayout = layout
		// The Workbench page's layout is its own: it starts top/bottom and
		// changing it there does not change the other pages.
		if a.workbench != nil {
			return
		}
		a.settings.CommitDetailsLayout = layout
		a.saveSettings()
	})
}

// paneLayoutControl is the choice between commitDetailsLeftRight and
// commitDetailsTopBottom, as two icons.
func paneLayoutControl(layout func() int, choose func(int)) {
	track := ui.Row().Role(ui.RoleGroup).Label(tr("Commit details layout")).
		Style(s.Align(s.Center), s.Padding(2), s.Gap(2), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	track.Children(func() {
		for i, option := range []struct {
			label string
			icon  *ui.SVG
		}{
			{"Switch layout (Left/Right)", splitIcon},
			{"Switch layout (Top/Bottom)", diffUnifiedIcon},
		} {
			chosen := liveBool(func() bool { return layout() == i })
			segment := navButtonBase().Label(tr(option.label)).Tooltip(tr(option.label)).Checked(chosen)
			segment.Style(s.Width(26), s.Height(22), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
				restyled(func(t *ui.Theme) s.Attr {
					radius := s.Of(s.Radius(max(t.Radius-2, 0)), s.BorderWidth(1))
					if chosen() {
						return s.Of(radius, s.Background(t.Accent.Alpha(0.14)), s.TextColor(t.Accent), s.BorderColor(t.Accent.Alpha(0.55)))
					}
					return s.Of(radius, s.BorderColor(t.Border.Alpha(0)), s.Hover(s.Background(t.SurfaceHover)))
				}))
			segment.OnClick(handler(func() {
				if layout() != i {
					choose(i)
				}
			}))
			segment.Children(func() { ui.Icon(option.icon).Style(s.FontSize(14)) })
		}
	})
}

// commitDetailsSplit keeps independent divider positions for the two layouts,
// so trying one never loses the size the user chose in the other. Each pane
// leaves half the visual gap beside the divider, keeping the draggable line
// centered in open space instead of pressed against either pane's content.
func (a *app) commitDetailsSplit(first, second func()) ui.Element {
	return a.commitDetailsSplitWith(&a.commitFilesWidth, &a.commitFilesHeight,
		&a.commitFilesCollapsed, first, second)
}

// commitDetailsSplitWith shares the layout while keeping each data source's
// divider and collapse state independent.
func (a *app) commitDetailsSplitWith(width, height *float32, collapsed *bool,
	first, second func()) ui.Element {
	host := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	size := host.Size()
	// A pane too narrow for the files beside the diff stacks them instead, so
	// the file list keeps its search and collapse controls whatever layout is
	// chosen.
	ui.Watch(func() float32 {
		// While a pane slides, the width changes every frame: the layout is
		// chosen again when it stops.
		if panesSliding() > 0 {
			return -1
		}
		return size.Get().Width
	}, func(w, _ float32) {
		if w <= 0 {
			return
		}
		if a.commitDetailsNarrow == nil {
			a.commitDetailsNarrow = map[*float32]bool{}
		}
		// A hysteresis band keeps the layout from flipping at the threshold.
		narrow := a.commitDetailsNarrow[width]
		switch {
		case w < commitDetailsMinSideBySide:
			narrow = true
		case w > commitDetailsMinSideBySide+40:
			narrow = false
		}
		if narrow != a.commitDetailsNarrow[width] {
			a.commitDetailsNarrow[width] = narrow
			redraw()
		}
	})
	host.Children(func() {
		ui.DynamicOn(live(func() bool {
			return a.commitDetailsLayout == commitDetailsTopBottom || a.commitDetailsNarrow[width]
		}), func(vertical bool) {
			const inset = commitDetailsPaneGap / 2
			pane := func(before bool, content func()) func() {
				var padding s.Attr
				switch {
				case vertical && before:
					padding = s.Padding(0, 0, inset, 0)
				case vertical:
					padding = s.Padding(inset, 0, 0, 0)
				case before:
					padding = s.Padding(0, inset, 0, 0)
				default:
					padding = s.Padding(0, 0, 0, inset)
				}
				return func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), padding).Children(content)
				}
			}
			if vertical {
				collapsiblePaneSplitVertical(height, collapsed, "Expand changed files", pane(true, first), pane(false, second))
				return
			}
			collapsiblePaneSplitNested(width, collapsed, "Expand changed files", pane(true, first), pane(false, second))
		})
	})
	return host
}

// commitDetailsMinSideBySide is the narrowest pane that still holds a file list
// and a diff side by side with their controls.
const commitDetailsMinSideBySide = float32(420)

// commitDetailViewState binds the shared commit-detail renderer to one data
// source. Keeping these as pointers preserves History and Branches' separate
// selections, async reads, keyboard identities, and pane sizes.
type commitDetailViewState struct {
	scope string
	// tree offers every file of the commit beside those it changed.
	tree            bool
	message         *commitMessageDetailState
	requestMessage  func(repository.Commit)
	filesHash       *string
	filesLoading    *bool
	filesError      *string
	files           *[]repository.CommitFile
	fileRows        *[]fileTreeRow
	fileList        *listState
	selectedFileRow *int
	selectedFile    *int
	filesHeight     *float32
	filesWidth      *float32
	filesCollapsed  *bool
	diffLoading     *bool
	diffError       *string
	diffPath        *string
	diffState       **editor.DiffState
	diffMedia       **mediaReview
	requestDetails  func(repository.Commit)
	requestDiff     func(repository.Commit, repository.CommitFile)
	selectFileRow   func(int)
	// filesTitle heads the file list; empty reads "Commit files".
	filesTitle string
	// fileMenu, when set, replaces the right-click menu of a file row, and
	// fileActions adds icon buttons to a row on the pointer's row or the chosen
	// one. The Stash page uses both for applying and discarding one saved file.
	fileMenu    func(m *ui.Menu, commit repository.Commit, file repository.CommitFile, services uiServices)
	fileActions func(commit repository.Commit, file repository.CommitFile, selected func() bool)
	// fileNote, when set, adds to a file row what this source knows of it, and
	// fileLead puts a control before its name.
	fileNote func(commit repository.Commit, path string, selected func() bool)
	fileLead func(path string)
	// filesActions adds buttons to the file list's header, and filesBar a line
	// under it.
	filesActions []headerAction
	filesBar     func()
	// linesUnknown leaves out the lines added and deleted, which this source
	// does not count.
	linesUnknown bool
	// diffNote, when set, says why the chosen file has no diff.
	diffNote func() string
	// tabbed shows the message and the changes in tabs, one at a time.
	tabbed bool
	// dialog says the panes are in a dialog, which leaves out what acts on
	// the page behind it.
	dialog bool
	// otherRepository says the commit is not the open repository's, so what is
	// read through the session is left out.
	otherRepository bool
	// toolbarActions, when set, are icon buttons after the diff options, on
	// the same row.
	toolbarActions func(repository.Commit)
	// titleAction is a button at the right end of the title row.
	titleAction func()
}

func (a *app) historyCommitDetailViewState() commitDetailViewState {
	return commitDetailViewState{
		scope:          fileTreeCommitScope,
		tree:           true,
		message:        &a.commitDetailMessage,
		requestMessage: a.requestHistoryCommitMessage,
		filesHash:      &a.commitFilesHash, filesLoading: &a.commitFilesLoading, filesError: &a.commitFilesError,
		files: &a.commitFiles, fileRows: &a.commitFileRows, fileList: &a.commitFileList,
		selectedFileRow: &a.selectedCommitFileRow, selectedFile: &a.selectedCommitFile,
		filesHeight: &a.commitFilesHeight, filesWidth: &a.commitFilesWidth, filesCollapsed: &a.commitFilesCollapsed,
		diffLoading: &a.commitDiffLoading, diffError: &a.commitDiffError, diffPath: &a.commitDiffPath,
		diffState: &a.commitDiffState, diffMedia: &a.commitDiffMedia,
		requestDetails: a.requestCommitDetails, requestDiff: a.requestCommitFileDiff,
		selectFileRow: a.selectCommitFileRow,
	}
}

// commitDetailCard shows the commit chosen reports, with the History page's
// reads and selections.
func (a *app) commitDetailCard(chosen func() (repository.Commit, bool), emptyLabel string,
	actionIcons func(repository.Commit)) {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
		a.commitDetailBody(chosen, emptyLabel, actionIcons, a.historyCommitDetailViewState())
	})
}

const commitMessageDefaultHeight = float32(120)

// commitMessageBody shows the message read-only. When a body is present,
// commitDetailBody places this view above a draggable middle divider.
func (a *app) commitMessageBody(commit func() (repository.Commit, bool), state commitDetailViewState) {
	a.commitDescriptionView(commit, state, lazyScroll(&state.message.scroll), true)
}

// commitDetailBody is the one presentation used by History, Graph, Reflog,
// and Branches. Data loading and commit actions remain specific to the caller.
func (a *app) commitDetailBody(chosen func() (repository.Commit, bool), emptyLabel string,
	actionIcons func(repository.Commit), state commitDetailViewState) {
	a.commitDetailBodyWithOptions(chosen, emptyLabel, actionIcons, state, false, nil)
}

// commitDetailMetadataBody reuses the commit metadata and Markdown body
// without duplicating the files/diff that the fullscreen diff already owns.
func (a *app) commitDetailMetadataBody(chosen func() (repository.Commit, bool), state commitDetailViewState, scrollState *ui.ScrollState) {
	a.commitDetailBodyWithOptions(chosen, "Select a commit", nil, state, true, scrollState)
}

// requestCommitDetailReads starts the reads the shown commit still lacks. Each
// request skips what it already holds, so it is safe after every change; it
// reports whether one changed what the pane shows.
func (a *app) requestCommitDetailReads(commit repository.Commit, state commitDetailViewState, metadataOnly bool) bool {
	before := commitDetailReadState(state)
	// Read even while the details are folded: the header offers the description
	// only when there is one.
	state.requestMessage(commit)
	if !state.otherRepository {
		a.requestCommitSignature(commit)
	}
	if !metadataOnly && !commit.IsInternalRecoveryMetadata() {
		state.requestDetails(commit)
		files := *state.files
		if files != nil {
			*state.fileRows = a.syncCommitFileRows(state, files)
			normalizeFileTreeRow(*state.fileRows, state.selectedFileRow, state.selectedFile)
			if at := *state.selectedFile; at >= 0 && at < len(files) && !*state.filesLoading && *state.filesError == "" {
				state.requestDiff(commit, files[at])
			}
		}
	}
	return before != commitDetailReadState(state)
}

type commitDetailRead struct {
	message, files, diff               string
	messageLoading, filesLoading, load bool
	rows, row, file                    int
}

func commitDetailReadState(state commitDetailViewState) commitDetailRead {
	return commitDetailRead{
		message: state.message.hash, files: *state.filesHash, diff: *state.diffPath,
		messageLoading: state.message.loading, filesLoading: *state.filesLoading, load: *state.diffLoading,
		rows: len(*state.fileRows), row: *state.selectedFileRow, file: *state.selectedFile,
	}
}

// commitDetailBodyWithOptions optionally restricts the shared renderer to
// metadata and message content for the expandable full-window detail pane.
// chosen is read again after every change.
func (a *app) commitDetailBodyWithOptions(chosen func() (repository.Commit, bool), emptyLabel string,
	actionIcons func(repository.Commit), state commitDetailViewState, metadataOnly bool, scrollState *ui.ScrollState) {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if commit, ok := chosen(); ok && a.requestCommitDetailReads(commit, state, metadataOnly) {
			redraw()
		}
	})
	ui.Show(live(func() bool { _, ok := chosen(); return ok }), func() {
		if state.tabbed {
			a.commitDetailTabs(chosen, actionIcons, state)
			return
		}
		a.commitDetailHeader(chosen, actionIcons, state, metadataOnly)
		type shape struct{ folded, internal, described bool }
		ui.DynamicOn(live(func() shape {
			commit, _ := chosen()
			internal := commit.IsInternalRecoveryMetadata()
			folded := !metadataOnly && a.settings.CommitInfoCollapsed && !internal
			return shape{folded, internal,
				!folded && (state.message.reserveHeight || state.message.message.Description != "")}
		}), func(now shape) {
			switch {
			case metadataOnly:
				a.commitDescriptionView(chosen, state, scrollState, false)
			case now.folded:
				a.commitFilesTabs(chosen, state)
			case now.internal:
				a.commitMessageBody(chosen, state)
				internalRecoveryMetadataNotice()
			case now.described:
				a.commitDescriptionSplit(chosen, state, func() { a.commitFilesTabs(chosen, state) })
			default:
				a.commitMessageBody(chosen, state)
				a.commitFilesTabs(chosen, state)
			}
		})
	}, func() {
		icon := historyIcon
		switch {
		case state.scope == fileTreeStashScope:
			icon = stashIcon
		case a.workspaceTab == sectionReflog:
			icon = reflogIcon
		}
		a.emptyRegion("empty-commit-details", tr(emptyLabel),
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
			emptyMark(icon, emptyLabel)
		})
	})
}

// commitDetailHeader is the title, actions and metadata of the shown commit.
// It is made anew for another commit; the files and diff below are not.
func (a *app) commitDetailHeader(chosen func() (repository.Commit, bool), actionIcons func(repository.Commit),
	state commitDetailViewState, metadataOnly bool) {
	type identity struct {
		hash, tags, coAuthors string
		folded, described     bool
		tab                   int
		signature             repository.CommitSignature
	}
	// The title and the buttons are made apart from what is read after the
	// commit is chosen, which would otherwise shut a menu open over them.
	type heading struct {
		hash, subject string
		subjects      commitSubjectsFace
		tab           int
	}
	ui.DynamicOn(live(func() heading {
		commit, _ := chosen()
		return heading{commit.Hash, commit.Subject, a.commitSubjectsFace(), a.workspaceTab}
	}), func(shown heading) {
		commit, ok := ui.Untrack(func() commitChoice {
			commit, ok := chosen()
			return commitChoice{commit, ok}
		}).split()
		if !ok {
			return
		}
		services := currentServices()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			// The flexible host reserves the title row's space; only the text
			// itself owns the tooltip, not the empty space to its right.
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				title := a.taggedSubject(commitSubject(commit), nil, smallText(0),
					[]s.Attr{s.FontSize(18), s.FontWeight(s.Bold)}).Style(s.AlignSelf(s.Start))
				// The title is text worth taking: a double click copies it.
				title.OnPointer(safeEvent(func(event ui.PointerEvent) {
					if event.Kind == ui.PointerPress && event.Button == 0 && event.Clicks == 2 {
						a.notifyCopied(services, "title", commit.Subject)
						redraw()
					}
				}))
			})
			if state.titleAction != nil {
				state.titleAction()
			}
			if !metadataOnly && !state.dialog {
				if shown.tab == sectionCompare {
					a.compareDetailMaxButton()
				} else {
					a.expandDiffButton()
				}
			}
		})
		// The commit's actions and the diff's options share one line where there is
		// room, and take one each in a narrow pane.
		part := func(id string, body func()) {
			a.keyboardBar(id, ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true), s.MaxWidth(s.Percent(100))), body)
		}
		if actionIcons != nil || !metadataOnly {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.GapX(16), s.GapY(6), s.Wrap(true), s.Padding(4, 0)).Children(func() {
				if actionIcons != nil {
					part("actions", func() { actionIcons(commit) })
				}
				if metadataOnly {
					return
				}
				a.diffViewOptionsWith(a.commitDetailsLayoutControl, false)
				if state.toolbarActions != nil {
					part("actions", func() { state.toolbarActions(commit) })
				}
			})
		}
		if !metadataOnly && !state.dialog {
			a.customPatchBar()
		}
	})
	coAuthorsOf := func(commit repository.Commit) []coAuthor {
		// The Co-authored-by lines are known once the message is read.
		if m := state.message; m.hash == commit.Hash && !m.loading && m.error == "" {
			return commitCoAuthors(m.message.Description)
		}
		return nil
	}
	ui.DynamicOn(live(func() identity {
		commit, _ := chosen()
		labels := make([]string, 0, 2)
		for _, other := range coAuthorsOf(commit) {
			labels = append(labels, other.label())
		}
		var signature repository.CommitSignature
		if !state.otherRepository {
			signature = a.commitSignatures.known[commit.Hash]
		}
		return identity{commit.Hash, strings.Join(commit.Tags(), ", "), strings.Join(labels, "\n"),
			!metadataOnly && a.settings.CommitInfoCollapsed && !commit.IsInternalRecoveryMetadata(),
			state.message.message.Description != "", a.workspaceTab, signature}
	}), func(shown identity) {
		commit, ok := ui.Untrack(func() commitChoice {
			commit, ok := chosen()
			return commitChoice{commit, ok}
		}).split()
		if !ok {
			return
		}
		services := currentServices()
		copyLabel := "Copy commit hash"
		if shown.tab == sectionReflog {
			copyLabel = "Copy reflog commit hash"
		}
		// The author, the time and the description can be folded away, so the
		// files and the diff below get the room; the choice is kept between runs.
		if metadataOnly {
			a.commitHashRow(commit, copyLabel)
		}
		facts := func() {
			if !metadataOnly {
				a.commitHashRowWith(commit, copyLabel, func() {
					a.commitDescriptionButton(commit, state.message)
					a.commitInfoToggle()
				})
			}
			if shown.folded {
				return
			}
			muted := s.TextColor(s.Palette.TextMuted)
			// When it was made follows who made it: how long ago, then the
			// date itself, which a double click copies.
			when := func() {
				if relTime(commit.UnixTimestamp) == "" {
					return
				}
				made := time.Unix(commit.UnixTimestamp, 0)
				date := made.Format("2006-01-02 15:04:05")
				text := ui.Text(live(func() string {
					return relTime(commit.UnixTimestamp) + " (" + date + ")"
				})).Style(muted, s.SingleLine(true)).Tooltip(made.Format("2006-01-02 15:04:05 MST -07:00"))
				text.OnPointer(safeEvent(func(event ui.PointerEvent) {
					if event.Kind == ui.PointerPress && event.Button == 0 && event.Clicks == 2 {
						a.notifyCopied(services, "date", date)
						redraw()
					}
				}))
			}
			if commit.AuthorName != "" || commit.AuthorEmail != "" {
				person := func(avatar repository.Commit, label, tooltip string, coAuthor bool) {
					a.authorCardTrigger(avatar, coAuthor).Children(func() {
						a.authorAvatarSized(avatar, a.avatarSize)
						ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(tooltip)
					})
				}
				// The co-authors follow the author, on the same line while they fit.
				coAuthors := ui.Untrack(func() []coAuthor { return coAuthorsOf(commit) })
				ui.Row().Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					switch {
					case commit.AuthorName == "":
						person(commit, commit.AuthorEmail, commit.AuthorEmail, false)
					case commit.AuthorEmail == "":
						person(commit, commit.AuthorName, commit.AuthorName, false)
					default:
						who := fmt.Sprintf("%s <%s>", commit.AuthorName, commit.AuthorEmail)
						person(commit, who, who, false)
					}
					for _, other := range coAuthors {
						person(repository.Commit{Hash: commit.Hash, AuthorName: other.Name, AuthorEmail: other.Email},
							other.label(), trf("Co-author: %s", other.label()), true)
					}
					when()
					commitSignaturePill(shown.signature)
				})
			} else {
				when()
				commitSignaturePill(shown.signature)
			}
			if len(commit.Tags()) > 0 {
				ui.Text(trf("Tags: %s", shown.tags)).Style(muted)
			}
		}
		if metadataOnly {
			facts()
			return
		}
		// The hash and what it heads are one band, open or folded. With a
		// description below, the band runs on into it.
		described := shown.described && !shown.folded
		band := ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(10), s.Padding(4, 8), commitFactsBand(!described))
		if described {
			band.Style(s.Padding(4, 8, 8, 8), s.MarginBottom(-10))
		}
		band.Children(facts)
	})
}

// commitFactsBand is the faint background of the hash, author, time and
// description. closed rounds its bottom, where nothing runs on from it.
func commitFactsBand(closed bool) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		bottom := float32(0)
		if closed {
			bottom = t.Radius
		}
		return s.Of(s.Radius(t.Radius, t.Radius, bottom, bottom), s.Background(t.Text.Alpha(0.025)))
	})
}

type commitChoice struct {
	commit repository.Commit
	ok     bool
}

func (c commitChoice) split() (repository.Commit, bool) { return c.commit, c.ok }

// commitFilesAndDiff is the changed files of a commit beside the diff of the one
// chosen, on the sash the user drags. The commit details and the Worktrees page
// both draw their changes with it. The caller starts the reads.
func (a *app) commitFilesAndDiff(chosen func() (repository.Commit, bool), state commitDetailViewState) {
	commit := func() repository.Commit {
		commit, _ := chosen()
		return commit
	}
	// A commit with no files keeps both panes, the list saying 0: swapping them
	// for one message made moving between commits jump.
	type shape struct {
		waiting, unread bool
		err             string
	}
	ui.DynamicOn(live(func() shape {
		files := *state.files
		return shape{
			waiting: *state.filesLoading && files == nil,
			unread:  files == nil,
			err:     *state.filesError,
		}
	}), func(now shape) {
		if now.waiting {
			loadingPane("Loading commit details", "Loading commit details…")
			return
		}
		if now.err != "" {
			ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
		}
		if now.unread {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				navButton(tr("Load changed files")).OnClick(handler(func() {
					// Drop the failed read's key so this click reads it again.
					*state.filesHash = ""
					state.requestDetails(commit())
				}))
			})
			return
		}
		a.commitDetailsSplitWith(state.filesWidth, state.filesHeight, state.filesCollapsed,
			func() { a.commitFileColumn(commit, state) },
			func() { a.commitDiffColumn(commit, state) })
	})
}

// commitFileColumn is the changed files of the commit, as a tree or a list.
func (a *app) commitFileColumn(commit func() repository.Commit, state commitDetailViewState) {
	files := func() []repository.CommitFile { return *state.files }
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(6)).Children(func() {
		a.keyboardBar("files", ui.Row().Style(s.Align(s.Center), s.Gap(4)), func() {
			ui.Icon(folderIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(tr(cmp.Or(state.filesTitle, "Diff"))).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			pillBadge(live(func() string { return strconv.Itoa(len(files())) })).Style(s.NoShrink(true))
			// Made anew as the files arrive, which can be after the commit
			// is chosen, and as loading them all counts their lines.
			type counted struct {
				hash    string
				state   *largeCommitState
				skipped bool
			}
			ui.DynamicOn(live(func() counted {
				hash, shown := commit().Hash, files()
				if len(shown) == 0 {
					return counted{hash: hash}
				}
				large := a.largeCommitFor(hash)
				if large.seen {
					return counted{hash, large, large.skipped}
				}
				return counted{hash, large, shown[0].LinesSkipped}
			}), func(counted) {
				a.largeCommitBadge(ui.Untrack(commit), ui.Untrack(files), state)
			})
			a.delayedSpinner("commit-files-header", func() bool { return *state.filesLoading }, "Loading commit details")
			// A narrow list keeps its title on one line: the buttons without
			// room go into the "⋯" menu.
			headerActions(append(slices.Clone(state.filesActions), a.commitFileFinderAction(1), a.fileTreeModeAction(2)), nil, func() {
				paneCollapseButton(state.filesCollapsed, "Collapse changed files").Style(s.Margin(0, 8, 0, 0))
			})
		})
		a.commitFileFinderRow(files)
		if state.filesBar != nil {
			state.filesBar()
		}
		ui.Show(live(func() bool { return len(*state.fileRows) == 0 && a.commitFileFinderQuery() != "" }), func() {
			listSearchEmpty("No files match this filter")
		}, func() {
			guides := treeGuidesOf(func() []fileTreeRow { return *state.fileRows })
			state.fileList.Chosen = state.selectFileRow
			var cache commitFileRowsCache
			list := a.keyboardList(state.fileList,
				func() []commitFileRow { return cache.get(commit().Hash, files(), *state.fileRows) },
				commitFileRow.key,
				func(item commitFileRow, row ui.ListRow) { a.commitFileListRow(item, row, commit, state, guides) })
			list.Style(s.Grow(1), s.MinHeight(0))
			// A programmatic choice has no list input for MyGo to reveal.
			ui.Watch(live(func() int { return *state.selectedFileRow }), func(row, _ int) {
				if row >= 0 {
					state.fileList.ScrollIntoView(row)
				}
			})
		})
	})
}

// commitFileRow is one row of a commit's file list: a folder, or a file with
// what its row shows.
type commitFileRow struct {
	commit string
	tree   fileTreeRow
	file   repository.CommitFile
}

type commitFileKey struct {
	commit, name string
	directory    bool
	file         repository.CommitFile
}

func (r commitFileRow) key() commitFileKey {
	if r.tree.isDirectory() {
		return commitFileKey{commit: r.commit, name: r.tree.path, directory: true}
	}
	return commitFileKey{commit: r.commit, name: r.tree.name, file: r.file}
}

// commitFileRowsCache keeps a list's rows while what they are made of stays the
// same. A list reads its rows again for each row it draws, so making them anew
// each time cost the square of the files of a large commit.
type commitFileRowsCache struct{ items []commitFileRow }

func (c *commitFileRowsCache) get(hash string, files []repository.CommitFile, rows []fileTreeRow) []commitFileRow {
	at := 0
	for _, row := range rows {
		item := commitFileRow{commit: hash, tree: row}
		if !row.isDirectory() {
			if row.source < 0 || row.source >= len(files) {
				continue
			}
			item.file = files[row.source]
		}
		if at >= len(c.items) || c.items[at] != item {
			c.items = commitFileRows(hash, files, rows)
			return c.items
		}
		at++
	}
	if at != len(c.items) {
		c.items = commitFileRows(hash, files, rows)
	}
	return c.items
}

func commitFileRows(hash string, files []repository.CommitFile, rows []fileTreeRow) []commitFileRow {
	items := make([]commitFileRow, 0, len(rows))
	for _, row := range rows {
		item := commitFileRow{commit: hash, tree: row}
		if !row.isDirectory() {
			if row.source < 0 || row.source >= len(files) {
				continue
			}
			item.file = files[row.source]
		}
		items = append(items, item)
	}
	return items
}

func (a *app) commitFileListRow(item commitFileRow, row ui.ListRow, commit func() repository.Commit,
	state commitDetailViewState, guides treeGuideSource) {
	choose := func() {
		state.selectFileRow(row.Index())
	}
	if item.tree.isDirectory() {
		ui.DynamicOn(row.Selected, func(selected bool) {
			directory := a.fileTreeDirectoryRow(state.scope, item.tree, selected, foldOnly)
			noContextMenu(directory)
			guides.decorate(directory, item.tree, row)
		})
		return
	}
	file := item.file
	window := ui.Current()
	services := currentServices()
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
		s.Padding(6, 8, 6, float32(8+16*item.tree.depth)))
	if state.fileActions != nil {
		// The buttons show on the pointer's row and the chosen one. They are taller
		// than a line of text, so without room kept for them a row would grow when
		// they appeared and shrink when they left.
		element.Style(themed(func(t *ui.Theme) s.Attr { return s.MinHeight(12 + rowIconButtonHeight(t) + 2) }))
	}
	hover := ui.NewSignal(false)
	element.OnHover(safeEvent(func(in bool) { hover.Set(in) }))
	guides.decorate(element, item.tree, row).Children(func() {
		if state.fileLead != nil {
			state.fileLead(file.Path)
		}
		fileTypeMark(file.Path, 13, row.Selected)
		ui.Text(item.tree.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(file.Path)
		if state.fileNote != nil {
			state.fileNote(commit(), file.Path, row.Selected)
		}
		if state.fileActions != nil {
			ui.Show(func() bool { return hover.Get() || row.Selected() }, func() {
				listRowActions(func() { state.fileActions(commit(), file, row.Selected) })
			})
		}
		if !state.linesUnknown {
			ui.DynamicOn(row.Selected, func(selected bool) { commitFileDiffStat(file, selected) })
		}
		statusSlot(statusLetter(file.Status), s.Dynamic(func() s.Attr {
			if row.Selected() {
				return statusLetterOnHighlight(statusLetter(file.Status))
			}
			return s.TextColor(window.Theme().Warning)
		}))
	})
	a.keepDiffTabOnDoubleClick(element, file.Path, a.rightClickChooses(handler(func() {
		state.fileList.Choose(row.Index())
		choose()
	})))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		current := commit()
		if state.fileMenu != nil {
			state.fileMenu(m, current, file, services)
			return
		}
		a.commitFileMenu(m, &current, file, services)
	}))
}

// commitDiffColumn shows the diff of the chosen file.
func (a *app) commitDiffColumn(commit func() repository.Commit, state commitDetailViewState) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		a.diffTabStrip()
		a.blameTabs(func() string {
			source, _ := a.diffFileSource()
			label, _ := source.currentLabel()
			return label
		})
		// The Blame tab belongs to one file of one commit.
		ui.Watch(live(func() string {
			source, _ := a.diffFileSource()
			label, _ := source.currentLabel()
			return commit().Hash + "\x00" + label
		}), func(_, _ string) { a.followCommitBlameTab(commit().Hash) })
		ui.DynamicOn(live(func() bool { return a.blameTabOn(commit().Hash) }), func(blame bool) {
			if blame {
				a.blameTabBody(a.blameTabPath)
				return
			}
			a.commitDiffBody(commit, state)
		})
	})
}

// commitDiffBody is the diff of the chosen file, or why there is none.
func (a *app) commitDiffBody(commit func() repository.Commit, state commitDetailViewState) {
	{
		type shown struct {
			loading, empty bool
			holding        bool
			err, path      string
			note           string
			diff           *editor.DiffState
			media          *mediaReview
			commit         string
		}
		// The last commit this pane said changes nothing: its message stays
		// while the next one is read, unless that proves slow.
		var said repository.Commit
		ui.DynamicOn(live(func() shown {
			if said.Hash != "" && *state.filesLoading && *state.files != nil && len(*state.files) == 0 {
				return shown{holding: true}
			}
			hasDiff := *state.diffState != nil || *state.diffMedia != nil
			now := shown{
				loading: (*state.filesLoading || *state.diffLoading) && !hasDiff,
				err:     *state.diffError,
				diff:    *state.diffState,
				media:   *state.diffMedia,
				empty:   len(*state.files) == 0 && !*state.filesLoading && *state.filesError == "",
			}
			if now.diff == nil {
				now.path = *state.diffPath
				now.commit = commit().Hash
				if state.diffNote != nil {
					now.note = state.diffNote()
				}
			}
			return now
		}), func(now shown) {
			switch {
			case now.holding:
				held := said
				afterDelay(func() { loadingPaneNow("Loading diff", "Loading diff…") }, func() { emptyCommitNotice(held) })
			case now.loading:
				loadingPane("Loading diff", "Loading diff…")
			case now.err != "":
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
			case now.diff != nil:
				if state.dialog {
					// No full-window control: it would open behind the dialog.
					a.keyboardDiffViewerWithID(now.diff, "dialog-diff")
					return
				}
				a.keyboardDiffViewer(now.diff)
			case now.note != "" && now.media == nil:
				commitNotice(tr(now.note), "")
			case now.empty:
				said = ui.Untrack(commit)
				emptyCommitNotice(said)
			default:
				noTextualDiffOrMedia(now.media, now.path)
			}
		})
	}
}

// emptyCommitNotice says why a commit lists no files. A merge is compared with
// its first parent, so one whose result equals it kept nothing from the other
// parents; that is a finding about the merge, not a failed read.
func emptyCommitNotice(commit repository.Commit) {
	title, detail := tr("This commit changes no files"), ""
	if commit.RecoveryPoint {
		title = tr("Recovery snapshot")
		detail = tr("This recovery snapshot has no changes against its first parent. Its saved index, untracked files, and recovery metadata are retained in the other parents. Nothing failed to load.")
	} else if commit.IsInternalRecoveryHelper() {
		title = tr("Internal recovery structure")
		detail = tr("This helper commit has no changes against its first parent. Nothing failed to load.")
	} else if len(commit.Parents) > 1 && commit.ChangeID() == "" {
		title = tr("No changes against the first parent")
		detail = trf("This merge produced the same files as its first parent (%s), so nothing from the other parent changed the result. Its other parents differ from it, but those changes were not kept.",
			shortParentHash(commit.Parents[0]))
	}
	commitNotice(title, detail)
}

func commitNotice(title, detail string) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(16)).Children(func() {
		ui.Text(title).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
		if detail != "" {
			ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), smallText(1))
		}
	})
}

func internalRecoveryMetadataNotice() {
	commitNotice(tr("Internal recovery structure"),
		tr("This commit stores the app's recovery archive. Its raw tree is intentionally not diffed because it can contain the full index, worktree, and pinned objects."))
}

func shortParentHash(hash string) string {
	return hash[:min(len(hash), 7)]
}

// commitDescriptionButton opens the whole description, whether or not the
// details that show it are folded away. A commit without one has no button.
func (a *app) commitDescriptionButton(commit repository.Commit, message *commitMessageDetailState) {
	description := func() string {
		if message.hash != commit.Hash {
			return ""
		}
		return message.message.Description
	}
	ui.DynamicOn(live(func() bool { return description() != "" }), func(described bool) {
		if described {
			flatIconButton("Expand description", "Read the whole description", descriptionIcon, 14, 3, nil, func() {
				a.openCommitDescription(commit, description(), message.raw)
			})
		}
	})
}

// commitInfoToggle folds or unfolds the author, time and description of the
// commit shown in the detail pane.
func (a *app) commitInfoToggle() {
	folded := liveBool(func() bool { return a.settings.CommitInfoCollapsed })
	words := func() (string, string) {
		if folded() {
			return tr("Show commit information"), tr("Show the author, time and description")
		}
		return tr("Hide commit information"), tr("Hide the author, time and description to give the files and diff more room")
	}
	button := navButtonBase().Label(func() string { label, _ := words(); return label }).
		Tooltip(func() string { _, tooltip := words(); return tooltip })
	barMember(button)
	// Folded, the button shows it, as the diff options show what is on, so
	// the hidden information is not mistaken for missing.
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), restyled(func(t *ui.Theme) s.Attr {
		if folded() {
			return s.Of(s.Radius(t.Radius), s.Background(t.Accent.Alpha(0.22)), s.BorderWidth(1),
				s.BorderColor(t.Accent.Alpha(0.55)), s.TextColor(t.Accent), s.Hover(s.Background(t.Accent.Alpha(0.32))))
		}
		return s.Of(s.Radius(t.Radius), s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
	}))
	button.OnClick(handler(func() {
		a.settings.CommitInfoCollapsed = !a.settings.CommitInfoCollapsed
		a.applySettingsChange()
	}))
	button.Children(func() {
		ui.DynamicOn(folded, func(collapsed bool) {
			icon := chevronUpIcon
			if collapsed {
				icon = chevronDownIcon
			}
			ui.Icon(icon).Style(s.FontSize(14))
		})
	})
}
