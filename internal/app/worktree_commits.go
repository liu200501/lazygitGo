package app

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Worktrees page lists the commits of the chosen worktree as Branches does
// those of a branch, under a row for what it has not committed. Either is shown
// by the same files and diff (worktreeChangesState holds them).

type worktreeCommitsState struct {
	// path is the worktree whose commits these are, and head what it had out as
	// they were read. An empty head reads them again.
	path, head string
	// rows are the uncommitted changes, a commit without a hash, and the commits.
	rows []repository.Commit
	list listState
	row  int
	// settled says a row was chosen: by the user, or by what the worktree holds.
	settled bool

	loading, loadingMore, more bool
	limit                      int
	err, moreErr               string
	token                      uint64
	cancel                     context.CancelFunc

	message            commitMessageDetailState
	width, height      float32
	collapsed, stacked bool
}

func (a *app) initWorktreeCommitsList() {
	state := &a.worktreeCommits
	state.rows = make([]repository.Commit, 1)
	state.width, state.height = 320, 200
	state.list.Selected = &state.row
	state.list.Key = func(row int) any { return a.commitRowKey(state.rows, row) }
	state.list.Chosen = a.chooseWorktreeCommit
	state.list.loadAtEnd(func() bool { return state.loading || state.loadingMore }, a.requestMoreWorktreeCommits)
}

func (a *app) chooseWorktreeCommit(row int) {
	state := &a.worktreeCommits
	if row >= 0 && row < len(state.rows) {
		state.row, state.settled = row, true
	}
}

// chosenWorktreeCommit is the commit shown, false for the uncommitted changes.
func (a *app) chosenWorktreeCommit() (repository.Commit, bool) {
	state := &a.worktreeCommits
	if state.row <= 0 || state.row >= len(state.rows) {
		return repository.Commit{}, false
	}
	return state.rows[state.row], true
}

// stopWorktreeCommits ends a read under way as the page is left; the page reads
// again what it lacks when it is next shown.
func (a *app) stopWorktreeCommits() {
	state := &a.worktreeCommits
	if state.cancel == nil {
		return
	}
	state.cancel()
	state.cancel = nil
	state.token++
	if state.loading {
		state.head = ""
	}
	state.loading, state.loadingMore = false, false
}

// syncWorktreeCommits reads the commits of the worktree on show when it is
// another one or its HEAD moved, and chooses the first row to show: its changes
// when it has some, or else its newest commit.
func (a *app) syncWorktreeCommits(worktree repository.Worktree) {
	state := &a.worktreeCommits
	if state.path != worktree.Path {
		a.stopWorktreeCommits()
		state.path, state.head = worktree.Path, ""
		state.rows, state.row, state.settled = make([]repository.Commit, 1), 0, false
		state.err, state.moreErr, state.more, state.limit = "", "", false, 0
		state.message.reset()
	}
	if worktree.Head != "" && state.head != worktree.Head {
		state.head = worktree.Head
		a.readWorktreeCommits(max(state.limit, repository.SnapshotCommitLimit), false)
	}
	if state.settled || worktree.StatusDeferred {
		return
	}
	if worktreeDirty(worktree) {
		state.settled = true
	} else if len(state.rows) > 1 {
		state.row, state.settled = 1, true
	}
}

func (a *app) requestMoreWorktreeCommits() {
	state := &a.worktreeCommits
	if a.workspaceTab != sectionWorktrees || state.head == "" || state.loading || state.loadingMore || !state.more {
		return
	}
	a.readWorktreeCommits(state.limit+repository.SnapshotCommitLimit, true)
}

func (a *app) readWorktreeCommits(limit int, more bool) {
	state := &a.worktreeCommits
	if a.session == nil {
		state.head = ""
		return
	}
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.snapshot.ReadContext(a.repositoryWork.Context()))
	state.cancel = cancel
	state.token++
	token, generation, session, head := state.token, a.generation, a.session, state.head
	state.loading, state.loadingMore, state.err, state.moreErr = !more, more, "", ""
	go func() {
		defer a.recoverBackground()
		defer cancel()
		commits, err := requireBranchCommitsSession(session).BranchCommits(ctx, head, limit)
		a.updateChanged(func() bool {
			if token != state.token {
				return false
			}
			state.cancel, state.loading, state.loadingMore = nil, false, false
			shown := a.workspaceTab == sectionWorktrees
			switch {
			case generation != a.generation:
				// An action changed the repository meanwhile: read it again.
				state.head = ""
				return shown
			case err != nil && more:
				state.moreErr = safeError(err)
				return shown
			case err != nil:
				state.err = safeError(err)
				return shown
			}
			chosen, _ := a.chosenWorktreeCommit()
			state.rows = append(make([]repository.Commit, 1, len(commits)+1), commits...)
			state.limit, state.more = limit, len(commits) >= limit
			if chosen.Hash != "" {
				// The one being read stays chosen; rewritten, the newest is next.
				state.row = min(max(selectedCommitIndex(commits, chosen.Hash), 0)+1, len(commits))
			}
			return shown
		})
	}()
}

// worktreeCommitsPanes fill the rest of the detail card: the commits of the
// worktree, and what the chosen one changed.
func (a *app) worktreeCommitsPanes(worktree repository.Worktree) {
	state := &a.worktreeCommits
	a.syncWorktreeCommits(worktree)
	ui.Watch(uiRevision().Get, func(_, _ int) {
		type shown struct {
			head         string
			row          int
			loading, set bool
		}
		now := func() shown { return shown{state.head, state.row, state.loading, state.settled} }
		before := now()
		a.syncWorktreeCommits(worktree)
		if now() != before {
			redraw()
		}
	})
	commits := func() { a.worktreeCommitsView(worktree) }
	detail := func() { a.worktreeCommitDetail(worktree) }
	a.stackingPane(&state.stacked).Children(func() {
		// The details have tabs only where the user put them below, so that
		// they are made again as either changes.
		type lane struct{ stacked, tabbed bool }
		ui.DynamicOn(live(func() lane { return lane{state.stacked || a.commitsStacked(), a.commitsStacked()} }), func(now lane) {
			if now.stacked {
				collapsiblePaneSplitVerticalLined(&state.height, &state.collapsed, "Expand commit list", aboveDivider(commits), detail)
				return
			}
			collapsiblePaneSplitInCard(&state.width, &state.collapsed, "Expand commit list", commits, detail)
		})
	})
}

func (a *app) worktreeCommitDetail(worktree repository.Worktree) {
	room := s.PaddingStart(16)
	if ui.Untrack(func() bool { return a.worktreeCommits.stacked || a.commitsStacked() }) {
		// Under the list, it keeps clear of the divider and the card's bottom.
		room = s.Padding(10, 0, 12, 0)
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), room).Children(func() {
		ui.DynamicOn(live(func() bool { _, ok := a.chosenWorktreeCommit(); return ok }), func(commit bool) {
			if !commit {
				a.worktreeChangesPane(worktree)
				return
			}
			view := a.worktreeChangesViewState()
			view.filesTitle, view.message = "", &a.worktreeCommits.message
			view.tabbed, view.tree = a.commitsStacked(), true
			view.requestMessage = func(commit repository.Commit) {
				a.requestCommitMessage(view.message, commit, func() bool { return a.workspaceTab == sectionWorktrees })
			}
			a.commitDetailBody(a.chosenWorktreeCommit, "Select a commit to see its files and diff.",
				func(commit repository.Commit) { a.commitActionBar(commit, worktree.Current) }, view)
		})
	})
}

func (a *app) worktreeCommitsView(worktree repository.Worktree) {
	state := &a.worktreeCommits
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(0, 6, 0, 0)).Children(func() {
			ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Commits")).Style(s.FontWeight(s.Bold))
			ui.Show(live(func() bool { return len(state.rows) > 1 }), func() {
				commitCountBadge(func() (int, bool) { return len(state.rows) - 1, state.more })
			})
			ui.Spacer().Style(s.Grow(1))
			a.commitsStackedAction(0).button()
			paneCollapseButton(&state.collapsed, "Collapse commit list")
		})
		list := a.keyboardList(&state.list, func() []repository.Commit { return state.rows }, commitRowKey,
			func(commit repository.Commit, row ui.ListRow) {
				if commit.Hash == "" {
					a.worktreeUncommittedRow(worktree, row)
					return
				}
				a.branchCommitRow(commit, row, worktree.Current)
			})
		list.RowLabel(func(commit repository.Commit) string {
			if commit.Hash == "" {
				return tr("Uncommitted changes")
			}
			return commit.Subject
		})
		list.Style(s.Grow(1), s.MinHeight(0))
		a.worktreeCommitsFooter()
	})
}

// worktreeUncommittedRow is the row over the commits, for the work in the folder.
func (a *app) worktreeUncommittedRow(worktree repository.Worktree, row ui.ListRow) {
	secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(6, 8+scrollbarGutter(t), 6, 8)
	}))
	element.OnClick(handler(func() {
		a.worktreeCommits.list.chooseRow(row.Index())
		a.worktreeCommits.list.Focus()
	}))
	element.Children(func() {
		ui.Box().Style(s.Width(a.avatarSize), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(changesIcon).Style(s.FontSize(15), secondary)
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Uncommitted changes")).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			ui.Text(live(func() string {
				switch {
				case worktree.StatusDeferred:
					return a.deferredWorktreeStatusLabel()
				case !worktreeDirty(worktree):
					return tr("Clean")
				}
				return trf("%d changes", worktree.Staged+worktree.Modified+worktree.Untracked)
			})).Style(secondary, smallText(1), s.SingleLine(true), s.MinWidth(0))
		})
	})
}

func (a *app) worktreeCommitsFooter() {
	state := &a.worktreeCommits
	type footer struct {
		loading, more, end bool
		err                string
	}
	ui.DynamicOn(live(func() footer {
		now := footer{loading: state.loading && len(state.rows) == 1, more: state.loadingMore, err: state.err}
		if now.err == "" {
			now.err = state.moreErr
		}
		now.end = !state.loading && !state.more && len(state.rows) > 1
		return now
	}), func(now footer) {
		label := ""
		switch {
		case now.loading:
			label = "Loading commits"
		case now.more:
			label = "Loading older commits"
		case now.err != "":
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger), smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1)).
					Tooltip(now.err)
				navButton(tr("Retry")).OnClick(handler(func() {
					if state.err != "" {
						state.head = ""
						return
					}
					a.requestMoreWorktreeCommits()
				}))
			})
			return
		case now.end:
			mutedNote(tr("Beginning of history"))
			return
		default:
			return
		}
		afterDelay(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Spinner().Label(tr(label))
				mutedNote(tr(label))
			})
		})
	})
}
