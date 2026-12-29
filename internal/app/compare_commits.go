package app

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const fileTreeCompareCommitScope = "compare-commit"

// commitComparisonSession is optional: a session that cannot list the commits
// between two revisions still compares files.
type commitComparisonSession interface {
	CompareCommits(ctx context.Context, from, to string, limit int) (repository.CommitComparison, error)
}

// compareMode is what "from → to" means; it is the index of the mode tab.
// Branch changes show what `to` adds on top of the point where the two
// diverged (Git's from...to), the answer to "what is on this branch that main
// does not have". Exact compares the two ends as they are now (Git's from..to),
// including whatever `from` gained since.
type compareMode = int

const (
	compareModeBranch compareMode = iota
	compareModeExact
	compareModeConflicts
)

// compareTab is the index of the results tab: the commits only the second ref
// has, the commits only the first has, or the changed files.
type compareTab = int

const (
	compareTabAhead compareTab = iota
	compareTabBehind
	compareTabFiles
)

// compareCommitsState holds the commit view of the applied comparison and the
// commit chosen in it. The fields after selected mirror what History and
// Branches keep for their chosen commit, so the shared commit detail renderer
// draws this one too (commitDetailBody).
type compareCommitsState struct {
	loaded     bool
	comparison repository.CommitComparison
	// equivalent is the commits whose change the other side has too, as after
	// a cherry-pick; hideEquivalent leaves them out of the lists.
	equivalent     map[string]bool
	hideEquivalent bool
	moreLoading    bool
	shown          compareShownCommits
	selected       int
	list           listState

	message         commitMessageDetailState
	filesHash       string
	filesLoading    bool
	filesError      string
	files           []repository.CommitFile
	fileRows        []fileTreeRow
	fileList        listState
	selectedFileRow int
	selectedFile    int
	filesHeight     float32
	filesWidth      float32
	filesCollapsed  bool

	diffHash    string
	diffPath    string
	diffPatch   string
	diffError   string
	diffLoading bool
	diffState   *editor.DiffState
	diffMedia   *mediaReview
	token       uint64
}

// compareCommitsSide is every commit read for the chosen tab.
func (a *app) compareCommitsSide() []repository.Commit {
	if filter := &a.compare.commitFilter; filter.narrows() {
		if a.compare.filterTab != a.compare.tab {
			return nil
		}
		return filter.matches
	}
	if a.compare.tab == compareTabBehind {
		return a.compare.commits.comparison.Behind
	}
	return a.compare.commits.comparison.Ahead
}

func (a *app) compareCommitsMore() bool {
	if filter := &a.compare.commitFilter; filter.narrows() {
		return filter.more && a.compare.filterTab == a.compare.tab
	}
	if a.compare.tab == compareTabBehind {
		return a.compare.commits.comparison.BehindMore
	}
	return a.compare.commits.comparison.AheadMore
}

// compareCommitsSelected is the commit chosen in the shown list.
func (a *app) compareCommitsSelected() (repository.Commit, bool) {
	shown := a.compareCommitsShown()
	index := a.compare.commits.selected
	if a.compareEffectiveTab() == compareTabFiles || index < 0 || index >= len(shown) {
		return repository.Commit{}, false
	}
	return shown[index], true
}

// compareCommitsAvailable reports whether the commit view has anything to
// show; otherwise the page falls back to the file view alone.
func (a *app) compareCommitsAvailable() bool {
	state := &a.compare.commits
	return state.loaded && len(state.comparison.Ahead)+len(state.comparison.Behind) > 0
}

func (a *app) compareEffectiveTab() compareTab {
	if a.compare.tab != compareTabFiles && !a.compareCommitsAvailable() {
		return compareTabFiles
	}
	return a.compare.tab
}

// compareFilesFrom is the revision the file view starts from: the merge base
// in branch mode, else the commit the typed ref named.
func (a *app) compareFilesFrom() string {
	return cmp.Or(a.compare.appliedBase, a.compare.pinnedFrom, a.compare.appliedFrom)
}

// compareFilesTo is the revision the file view ends at.
func (a *app) compareFilesTo() string {
	return cmp.Or(a.compare.pinnedTo, a.compare.appliedTo)
}

// shortCompareRef drops the namespace of a fully spelled ref for display.
func shortCompareRef(ref string) string {
	if ref == compareWorkingTree {
		return tr("Working tree")
	}
	for _, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		if strings.HasPrefix(ref, prefix) {
			return strings.TrimPrefix(ref, prefix)
		}
	}
	return ref
}

// shortCompareRevision is shortCompareRef that also abbreviates a full hash.
func shortCompareRevision(ref string) string {
	ref = shortCompareRef(ref)
	if len(ref) == 40 && strings.Trim(ref, "0123456789abcdef") == "" {
		return ref[:8]
	}
	return ref
}

// setCompareCommits installs a finished commit read and opens the tab that has
// something to show: the commits the second ref adds, else the first's, else
// the files.
func (a *app) setCompareCommits(comparison repository.CommitComparison) {
	a.resetCompareCommits()
	a.compare.commits.loaded = true
	a.compare.commits.comparison = comparison
	switch {
	case len(comparison.Ahead) > 0:
		a.compare.tab = compareTabAhead
	case len(comparison.Behind) > 0:
		a.compare.tab = compareTabBehind
	default:
		a.compare.tab = compareTabFiles
	}
}

// resetCompareCommits drops the commit view of the previous comparison. The
// room the files and diff share is the user's and survives it; a first
// comparison starts from the sizes History and Branches start from.
func (a *app) resetCompareCommits() {
	old := a.compare.commits
	state := compareCommitsState{
		selectedFileRow: -1, selectedFile: -1, hideEquivalent: old.hideEquivalent,
		filesHeight: old.filesHeight, filesWidth: old.filesWidth, filesCollapsed: old.filesCollapsed,
	}
	if state.filesHeight <= 0 {
		state.filesHeight = 150
	}
	if state.filesWidth <= 0 {
		state.filesWidth = 300
	}
	a.compare.commits = state
}

// chooseCompareTab changes the results tab. The commit list is a different one
// on each side, so the choice starts at its first commit.
func (a *app) chooseCompareTab() {
	a.compare.commits.selected = 0
	a.clearCompareDiff()
	if a.compare.tab != compareTabFiles && a.compare.tab != a.compare.filterTab {
		a.readCompareFilter("")
	}
}

func (a *app) requestCompareCommitMessage(commit repository.Commit) {
	a.requestCommitMessage(&a.compare.commits.message, commit, func() bool {
		return a.workspaceTab == sectionCompare
	})
}

// requestCompareCommitFiles lists the files the chosen commit changed, unless
// the pane already holds them. It is asked for while the pane draws, so a read
// an action dropped starts again on the next frame. The files and the diff
// read the commit's own hashes, so neither touches the working tree.
func (a *app) requestCompareCommitFiles(commit repository.Commit) {
	state := &a.compare.commits
	if a.session == nil || state.filesHash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	state.token++
	token := state.token
	state.filesHash = commit.Hash
	state.filesLoading = true
	state.filesError = ""
	// Keep the last painted files and diff while this commit loads; the shared
	// renderer shows progress beside that content.
	state.diffLoading = false
	state.diffError = ""
	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			current := &a.compare.commits
			if token != current.token {
				return false
			}
			if repositoryGeneration != a.generation {
				current.filesHash = ""
				current.filesLoading = false
				return a.workspaceTab == sectionCompare
			}
			if current.filesHash != commit.Hash {
				return false
			}
			current.filesLoading = false
			if err != nil {
				current.filesError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			current.files = files
			if len(files) > 0 {
				current.selectedFile = 0
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// requestCompareCommitFileDiff reads the diff of the file chosen in the chosen
// commit, unless it is already the one on screen.
func (a *app) requestCompareCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	state := &a.compare.commits
	if a.session == nil || (state.diffHash == commit.Hash && state.diffPath == file.Path) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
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
			current := &a.compare.commits
			if token != current.token {
				return false
			}
			if repositoryGeneration != a.generation {
				current.diffHash, current.diffPath, current.diffPatch = "", "", ""
				current.diffLoading = false
				return a.workspaceTab == sectionCompare
			}
			if current.diffHash != commit.Hash || current.diffPath != file.Path {
				return false
			}
			current.diffLoading = false
			if err != nil {
				current.diffError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			a.showWholeFileResult(diffState, used, tooLarge)
			current.diffPatch = diff.Patch
			current.diffState = diffState
			current.diffMedia = media
			return a.workspaceTab == sectionCompare
		})
	}()
}

func (a *app) selectCompareCommitFileRow(row int) {
	state := &a.compare.commits
	chooseFileTreeRow(state.fileRows, row, &state.selectedFileRow, &state.selectedFile)
	if state.selectedFile >= 0 {
		return
	}
	a.resetCompareCommitDiff()
}

// resetCompareCommitDiff drops the commit diff, so it is read again, with the
// diff options now in force.
func (a *app) resetCompareCommitDiff() {
	state := &a.compare.commits
	state.token++
	state.diffHash, state.diffPath, state.diffPatch = "", "", ""
	state.diffState, state.diffMedia = nil, nil
	state.diffLoading = false
	state.diffError = ""
}

// compareCommitDetailViewState binds the Compare page's commit to the detail
// renderer History, Graph, Reflog and Branches share.
func (a *app) compareCommitDetailViewState() commitDetailViewState {
	state := &a.compare.commits
	// The shared renderer draws a list whose chosen row is this state's; History
	// and Branches bind theirs once at start, this one is replaced with each
	// comparison, so it is bound each time.
	state.fileList.Selected = &state.selectedFileRow
	state.fileList.Key = func(row int) any { return fileTreeKey(state.fileRows, row) }
	state.fileList.Label = func(row int) string { return fileTreeLabel(state.fileRows, row) }
	return commitDetailViewState{
		scope:          fileTreeCompareCommitScope,
		message:        &state.message,
		requestMessage: a.requestCompareCommitMessage,
		filesHash:      &state.filesHash, filesLoading: &state.filesLoading, filesError: &state.filesError,
		files: &state.files, fileRows: &state.fileRows, fileList: &state.fileList,
		selectedFileRow: &state.selectedFileRow, selectedFile: &state.selectedFile,
		filesHeight: &state.filesHeight, filesWidth: &state.filesWidth, filesCollapsed: &state.filesCollapsed,
		diffLoading: &state.diffLoading, diffError: &state.diffError, diffPath: &state.diffPath,
		diffState: &state.diffState, diffMedia: &state.diffMedia,
		requestDetails: a.requestCompareCommitFiles, requestDiff: a.requestCompareCommitFileDiff,
		selectFileRow: a.selectCompareCommitFileRow,
	}
}

// compareModeTabs chooses what the refs mean. Changing it re-reads an applied
// comparison at once.
func (a *app) compareModeTabs() {
	modes := [...]struct{ label, tooltip string }{
		compareModeBranch:    {"Branch changes", "Compare the common ancestor with the To ref to see what changed on that side since the refs diverged."},
		compareModeExact:     {"Exact difference", "Compare the current contents of the From and To refs, including changes made on either side."},
		compareModeConflicts: {"Conflicts", "Check whether merging the To ref into the From ref would conflict. Read-only: nothing in your repository changes."},
	}
	tabs := ui.TabsBase(bindFunc(func() int { return int(a.compare.mode) }, func(index int) {
		a.compare.mode = index
		a.refreshAppliedCompare()
	}))
	recordedInput(tabs.List)
	window := ui.Current()
	tabs.List.Label(tr("Compare as")).Style(s.Direction(s.Horizontal), themed(func(t *ui.Theme) s.Attr { return s.Gap(t.Space(1)) }))
	tabs.List.Children(func() {
		for index, mode := range modes {
			tab := tabs.Tab().Tooltip(tr(mode.tooltip))
			tab.Style(themed(func(t *ui.Theme) s.Attr { return s.Padding(t.Space(2), t.Space(3)) }),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.TextColor(s.Palette.TextMuted),
				s.Hover(s.TextColor(s.Palette.Text)),
				s.Checked(s.TextColor(s.Palette.Text), s.FontWeight(s.Bold)))
			tab.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
				if int(a.compare.mode) != index {
					return
				}
				theme := ui.Untrack(window.Theme)
				inset, height := theme.Space(1.5), theme.Space(0.5)
				p.Fill(ui.Rect{X: r.X + inset, Y: r.Y + r.H - height, W: r.W - 2*inset, H: height}, theme.Accent, height/2)
			}))
			ui.Watch(live(func() int { return int(a.compare.mode) }), func(_, _ int) { tab.Repaint() })
			tab.Children(func() { ui.Text(tr(mode.label)).Style(s.SingleLine(true)) })
		}
	})
}

// compareSummary is the one-line account of the comparison: where the two
// diverged, and what the files changed in total.
func (a *app) compareSummary() {
	type shown struct {
		from, to, base        string
		loaded                bool
		files, added, deleted int
	}
	ui.DynamicOn(live(func() shown {
		now := shown{from: shortCompareRef(a.compare.appliedFrom), to: shortCompareRef(a.compare.appliedTo),
			files: len(a.compare.files), loaded: a.compare.commits.loaded, base: a.compare.commits.comparison.MergeBase}
		for _, file := range a.compare.files {
			now.added += file.LinesAdded
			now.deleted += file.LinesDeleted
		}
		return now
	}), func(now shown) {
		window := ui.Current()
		muted := ui.Untrack(window.Theme).TextMuted
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			if now.loaded {
				if now.base != "" {
					cockpitChipTip(trf("merge base %s", now.base[:min(len(now.base), 8)]),
						trf("The latest commit %s and %s have in common", now.from, now.to)+"\n"+now.base, muted, nil)
				} else {
					cockpitChipTip(tr("no common history"),
						tr("These refs share no commits; Branch changes compares them directly."), muted, nil)
				}
			}
			cockpitChip(trf("%d files changed", now.files), muted, nil)
			if now.added+now.deleted > 0 {
				ui.Text("+"+groupedNumber(now.added)).Style(s.TextColor(s.Palette.Success), smallText(1))
				ui.Text("−"+groupedNumber(now.deleted)).Style(s.TextColor(s.Palette.Danger), smallText(1))
			}
		})
	})
}

// compareResultTabs is one row of tabs for the whole result: the commits only
// the second ref has, those only the first has, and the changed files.
func (a *app) compareResultTabs() {
	count := func(n int, more bool) string {
		if more {
			return fmt.Sprintf("%d+", n)
		}
		return fmt.Sprintf("%d", n)
	}
	side := func(commits []repository.Commit, more bool) string {
		picked := a.equivalentCount(commits)
		text := count(len(commits)-picked, more)
		if picked > 0 {
			text += " (" + trf("+%d picked", picked) + ")"
		}
		return text
	}
	ui.DynamicOn(live(func() [3]string {
		if !a.compareCommitsAvailable() {
			return [3]string{}
		}
		found := a.compare.commits.comparison
		from, to := shortCompareRef(a.compare.appliedFrom), shortCompareRef(a.compare.appliedTo)
		return [3]string{
			trf("Only in %s", to) + " · " + side(found.Ahead, found.AheadMore),
			trf("Only in %s", from) + " · " + side(found.Behind, found.BehindMore),
			tr("Files") + " · " + count(len(a.compare.files), false),
		}
	}), func(labels [3]string) {
		if labels[0] == "" {
			return
		}
		tab := bindFunc(func() int { return int(a.compare.tab) }, func(index int) {
			a.compare.tab = index
			a.chooseCompareTab()
		})
		recordedInput(ui.Tabs(tab, labels[:]...).Element).Label(tr("Comparison results"))
	})
}

// compareCommitsView is the commit tabs: the commits on one side of the
// comparison, and the shared detail of the chosen one.
func (a *app) compareCommitsView() {
	center := s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	collapsiblePaneSplitNested(a.compareListWidth(), &a.workspacePaneCollapsed[sectionCompare],
		"Expand list pane", func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, comparePaneDividerInset/4, 0, 0)).Children(func() {
				islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(a.compareCommitList)
			})
		}, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 0, 0, comparePaneDividerInset/4)).Children(func() {
				islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
					// The detail is shown once: here, or in the full-size view,
					// so its lists and scroll positions stay unambiguous.
					ui.Show(live(func() bool { return a.compare.detailMax }), func() {
						ui.Column().Style(center).Children(func() {
							ui.Text(tr("Shown in the full-size view.")).Style(s.TextColor(s.Palette.TextMuted))
						})
					}, a.compareCommitDetail)
				})
			})
		})
	a.compareDetailModal()
}

// compareCommitDetail is the chosen commit of a comparison.
func (a *app) compareCommitDetail() {
	a.commitDetailBody(a.compareCommitsSelected, "Select a commit to see its files and diff.",
		func(commit repository.Commit) { a.commitActionBar(commit, false) },
		a.compareCommitDetailViewState())
}

// compareDetailModal is the chosen commit's detail at the size of the window,
// with a button to close it. It closes by itself when the commit goes away.
func (a *app) compareDetailModal() {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if _, ok := a.compareCommitsSelected(); !ok && a.compare.detailMax {
			a.compare.detailMax = false
			redraw()
		}
	})
	modalOverlay(func() bool { return a.compare.detailMax }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(func() { a.compare.detailMax = false }))
		back.Children(func() {
			ui.Column().Role(ui.RoleDialog).Label(tr("Commit")).Style(s.Width(s.Percent(100)), s.Height(s.Percent(100)),
				s.Padding(16), s.Gap(10), s.Background(s.Palette.Background)).Children(a.compareCommitDetail)
		})
	})
}

func (a *app) compareCommitList() {
	state := &a.compare.commits
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Icon(commitIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
		ui.Text(tr("Commits")).Style(s.FontWeight(s.Bold))
		commitCountBadge(func() (int, bool) { return len(a.compareCommitsShown()), a.compareCommitsMore() })
		ui.Spacer()
		if a.canFilterCompareCommits() {
			commitFilterButton("Search and filter the commit list", a.compare.commitFilter.narrows,
				func() { a.openCommitFilter(sectionCompare) })
		}
		paneCollapseButton(&a.workspacePaneCollapsed[sectionCompare], "Collapse list pane")
	})
	search := searchField(bind(&a.compare.commitSearch)).Placeholder(tr("Search commits"))
	a.sectionSearch[sectionCompare] = recordedField(search.Element).Label(tr("Search commits")).Style(s.Width(s.Fill))
	a.compareEquivalentToggle()
	filterBadgeRow(func() []string { return commitFilterParts(a.compare.commitFilter.applied) }, func() {
		clearFilterButton("Clear every filter and show all commits", func() { a.clearCommitFilter(sectionCompare) })
	})
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if shown := a.compareCommitsShown(); len(shown) > 0 && (state.selected < 0 || state.selected >= len(shown)) {
			state.selected = 0
			redraw()
		}
	})
	state.list.Selected = &state.selected
	state.list.Key = func(index int) any { return a.compareCommitsShown()[index].Hash }
	state.list.Label = func(index int) string { return a.compareCommitsShown()[index].Subject }
	ui.Show(live(func() bool { return len(a.compareCommitsShown()) == 0 }), func() {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string {
				if filter := &a.compare.commitFilter; filter.loading {
					return tr("Searching commits…")
				} else if filter.err != "" {
					return filter.err
				} else if filter.narrows() && len(filter.matches) == 0 {
					return tr("No commits match the filter.")
				}
				if len(a.compareCommitsSide()) > 0 {
					return tr("No commits match this filter")
				}
				ref := shortCompareRef(a.compare.appliedTo)
				if a.compare.tab == compareTabBehind {
					ref = shortCompareRef(a.compare.appliedFrom)
				}
				return trf("No commits only in %s.", ref)
			})).Style(s.TextColor(s.Palette.TextMuted))
		})
	}, func() {
		list := a.keyboardList(&state.list, a.compareCommitsShown,
			func(commit repository.Commit) string { return commit.Hash }, a.compareCommitRow)
		list.Style(s.Grow(1), s.MinHeight(0))
	})
	ui.Show(live(a.compareCommitsMore), func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string { return trf("Showing the newest %d commits.", len(a.compareCommitsSide())) })).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.MinWidth(0))
			navButton(tr("Load more")).Disabled(liveBool(func() bool { return a.compare.commits.moreLoading || a.compare.commitFilter.loading })).
				OnClick(handler(a.loadMoreCompareCommits))
		})
	})
}

func (a *app) compareCommitRow(commit repository.Commit, row ui.ListRow) {
	services := currentServices()
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(6, 8+scrollbarGutter(t), 6, 8)
	}))
	hover := ui.NewSignal(false)
	element.OnHover(safeEvent(func(in bool) { hover.Set(in) }))
	element.Children(func() {
		secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
		detail := func(text string) ui.Element {
			return ui.Text(text).Style(secondary, s.SingleLine(true), s.MinWidth(0))
		}
		a.authorAvatarSized(commit, a.avatarSize)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(commit.Subject).Style(s.SingleLine(true)).Tooltip(commit.Subject)
			ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
				detail(commit.ShortHash)
				detail(commit.AuthorName).Tooltip(commit.AuthorName)
				if commit.UnixTimestamp != 0 {
					ui.Text(live(func() string { return relTime(commit.UnixTimestamp) })).
						Style(secondary, s.SingleLine(true), s.MinWidth(0))
				}
			})
		})
		ui.Show(live(func() bool { return a.compare.commits.equivalent[commit.Hash] }), func() {
			pillBadge(tr("Picked")).Style(s.NoShrink(true)).Tooltip(tr(equivalentCommitTooltip))
		})
		ui.Show(func() bool { return hover.Get() && a.sectionVisible(sectionHistory) }, func() {
			button := ui.ButtonBase().Style(s.Padding(3), s.NoShrink(true)).
				Label(tr("Open in History")).Tooltip(tr("Open this commit in History")).
				OnClick(handler(func() { a.showCommitInHistory(commit.Hash) }))
			button.Children(func() {
				ui.Icon(historyIcon).Style(secondary, themed(func(t *ui.Theme) s.Attr { return s.FontSize(rowActionIconSize(t)) }))
			})
		})
	})
	element.ObserveInput(a.rightClickChooses(handler(func() { a.compare.commits.selected = row.Index() })))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.commitRowMenuWithHistory(m, commit, services, false)
		redraw()
	}))
}

// compareShownDiff is the diff on screen in the Compare section, for the
// full-window view and the save action.
func (a *app) compareShownDiff() (shownDiff, bool) {
	if a.compareEffectiveTab() != compareTabFiles {
		state := &a.compare.commits
		commit, ok := a.compareCommitsSelected()
		if !ok || state.selectedFile < 0 || state.selectedFile >= len(state.files) {
			return shownDiff{}, false
		}
		file := state.files[state.selectedFile]
		return shownDiff{
			title:    file.Path,
			subtitle: commit.ShortHash + " " + commit.Subject,
			path:     file.Path,
			patch:    state.diffPatch,
			state:    state.diffState,
			media:    state.diffMedia,
		}, true
	}
	if a.compare.selected < 0 || a.compare.selected >= len(a.compare.files) {
		return shownDiff{}, false
	}
	file := a.compare.files[a.compare.selected]
	return shownDiff{
		title:    file.Path,
		subtitle: shortCompareRevision(cmp.Or(a.compare.appliedBase, a.compare.appliedFrom)) + " → " + shortCompareRevision(a.compare.appliedTo),
		path:     file.Path,
		patch:    a.compare.diffPatch,
		state:    a.compare.diffState,
		media:    a.compare.diffMedia,
	}, true
}

// compareDetailMaxButton opens the commit detail in the full-size modal, or
// closes it from inside. It stands in for the pane maximize button, which the Compare page has no use for.
func (a *app) compareDetailMaxButton() {
	ui.DynamicOn(live(func() bool { return a.compare.detailMax }), func(maximized bool) {
		if maximized {
			// In the modal the same spot, on the title's line, closes it.
			iconButton("Close", "Escape", closeIcon, nil, func() { a.compare.detailMax = false })
			return
		}
		button := navButtonBase().Label(tr("Maximize")).Tooltip(tr("Show this commit in a full-size view"))
		button.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		button.Children(func() { ui.Icon(expandIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text)) })
		button.OnClick(handler(func() { a.compare.detailMax = true }))
	})
}
