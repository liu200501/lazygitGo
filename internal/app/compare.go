package app

import (
	"context"
	"errors"
	s "github.com/egoist/mygo/style"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// comparisonState owns the page's drafts, applied read options, and results.
// Applied values never alias the editable form: a background read keeps the
// refs and options it started with even when the user changes the next one.
type comparisonState struct {
	from    string
	to      string
	context string
	options repository.DiffOptions
	mode    compareMode
	tab     compareTab

	appliedFrom    string
	appliedTo      string
	appliedOptions repository.DiffOptions
	// appliedBase is the revision the file view starts from when it is not the
	// typed ref: the merge base of a branch-changes comparison.
	appliedBase string
	// pinnedFrom and pinnedTo are the commits the applied refs named when the
	// comparison was read, or the refs where they could not be resolved. The
	// diffs are read from them, so a ref that moves later cannot disagree with
	// the list.
	pinnedFrom   string
	pinnedTo     string
	appliedMode  compareMode
	place        comparePlace
	reviewed     map[string]bool
	reviewBusy   bool
	refSearch    compareRefSearch
	commits      compareCommitsState
	conflicts    compareConflictsState
	files        []repository.CommitFile
	filesLoading bool
	filesError   string
	// ambiguous is a ref that named several commits, to choose one of.
	ambiguous *repository.AmbiguousRevisionError

	// commitSearch narrows the commit tabs.
	commitSearch string
	// commitFilter is the filter dialog's choices for them, read by Git for
	// the tab filterTab names.
	commitFilter commitQuery
	filterTab    compareTab

	fileSearch  string
	fileRows    []fileTreeRow
	selected    int
	selectedRow int
	list        listState
	listWidth   float32

	diffKey          string
	diffPatch        string
	diffState        *editor.DiffState
	diffMedia        *mediaReview
	diffLoading      bool
	diffError        string
	wholeDiffLoading bool
	token            uint64
	// detailMax shows the chosen commit's detail in a full-size modal.
	detailMax bool
	// inDetailModal is set while the modal draws, so its body leaves out the
	// button that opens it.
	inDetailModal bool
}

// openCompare switches to the comparison page without disturbing another
// section's selection or diff. The latest commit is a useful default only when
// it has a parent; a root-only repository asks for its starting ref explicitly.
func (a *app) openCompare() {
	if a.state != stateReady || a.session == nil {
		return
	}
	if !a.sectionVisible(sectionCompare) {
		a.settings.VisibleSections = append(a.settings.VisibleSections, workspaceSectionIDs[sectionCompare])
		a.settings.VisibleSections = normalizeVisibleSections(a.settings.VisibleSections)
	}
	a.setWorkspaceTab(sectionCompare)
	if a.compare.context == "" {
		a.compare.context = "3"
	}
	if a.compare.from == "" && a.compare.to == "" && len(a.snapshot.Commits) > 0 {
		a.compare.to = "HEAD"
		if base := a.compareDefaultBase(); base != "" {
			a.compare.from = base
		} else if len(a.snapshot.Commits[0].Parents) > 0 {
			a.compare.from = "HEAD~1"
		}
	}
}

// closeCompare rejects anything the comparison page's reads still have in
// flight. Completed results remain so a new comparison can reuse its options.
func (a *app) closeCompare() {
	a.compare.token++
	a.compare.filesLoading = false
	a.compare.diffLoading = false
	a.compare.wholeDiffLoading = false
	a.compare.diffKey = ""
}

// resetComparison drops every ref and result belonging to the old repository.
func (a *app) resetComparison() {
	a.closeCompare()
	a.compare.from = ""
	a.compare.to = ""
	a.compare.context = "3"
	a.compare.options = repository.DiffOptions{ContextLines: 3}
	a.compare.appliedFrom = ""
	a.compare.appliedTo = ""
	a.compare.appliedBase = ""
	a.compare.pinnedFrom, a.compare.pinnedTo = "", ""
	a.compare.place = comparePlace{}
	a.resetCompareCommits()
	a.compare.appliedOptions = repository.DiffOptions{}
	a.compare.files = nil
	a.compare.filesError = ""
	a.compare.reviewed, a.compare.reviewBusy = nil, false
	a.compare.commitSearch = ""
	a.compare.commitFilter.reset()
	a.stopCompareRefSearch()
	a.compare.ambiguous = nil
	a.compare.fileSearch = ""
	a.compare.fileRows = nil
	a.compare.selected = -1
	a.compare.selectedRow = -1
	a.compare.diffKey = ""
	a.compare.diffPatch = ""
	a.compare.diffState, a.compare.diffMedia = nil, nil
	a.compare.diffError = ""
	a.compare.wholeDiffLoading = false
	a.compare.detailMax = false
}

// resetComparePage restores the initial controls without reloading results.
func (a *app) resetComparePage() {
	a.resetComparison()
	a.openCompare()
}

// beginCompare applies the current drafts and starts a new file-list read.
// Changing either refs or an option invalidates both the list and file diff.
func (a *app) beginCompare() {
	if a.session == nil || a.compare.filesLoading {
		return
	}
	from, to := strings.TrimSpace(a.compare.from), strings.TrimSpace(a.compare.to)
	if from == "" || to == "" {
		a.compare.filesError = tr("Choose both refs to compare.")
		return
	}
	contextLines, err := strconv.Atoi(a.compare.context)
	if err != nil || contextLines < 0 {
		a.compare.filesError = tr("Choose a valid diff context.")
		return
	}
	options := repository.DiffOptions{
		IgnoreWhitespace: a.compare.options.IgnoreWhitespace,
		ContextLines:     contextLines,
	}
	a.rememberComparePlace(from, to)
	a.compare.from, a.compare.to = from, to
	a.compare.options = options
	a.compare.appliedFrom, a.compare.appliedTo = from, to
	a.compare.appliedMode = a.compare.mode
	a.compare.pinnedFrom, a.compare.pinnedTo = "", ""
	a.compare.appliedOptions = options
	a.compare.files = nil
	a.compare.reviewed, a.compare.reviewBusy = nil, false
	a.compare.appliedBase = ""
	a.resetCompareCommits()
	a.dropCompareMatches()
	a.compare.filesLoading = true
	a.compare.filesError = ""
	a.compare.ambiguous = nil
	a.compare.selected = -1
	a.compare.selectedRow = -1
	a.compare.diffKey = ""
	a.compare.diffPatch = ""
	a.compare.diffState, a.compare.diffMedia = nil, nil
	a.compare.diffLoading = false
	a.compare.diffError = ""
	a.compare.wholeDiffLoading = false
	a.compare.token++
	if a.compare.mode == compareModeConflicts {
		a.startConflictCheck(from, to)
		return
	}

	session := a.session
	generation := a.generation
	token := a.compare.token
	mode := a.compare.mode
	root, jj := a.snapshot.Root, a.jjMode()
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		readFrom, readTo, pinned, err := pinComparison(ctx, session, root, jj, from, to)
		// The commits only one side has, and where the two diverged. A session
		// that cannot list them, or a read that fails, still compares files:
		// the file read below reports any real problem with the refs.
		var comparison repository.CommitComparison
		haveCommits := false
		if lister, ok := session.(commitComparisonSession); ok && err == nil {
			if result, commitErr := lister.CompareCommits(ctx, readFrom, readTo, repository.CompareCommitsLimit); commitErr == nil {
				comparison, haveCommits = result, true
			}
		}
		base := readFrom
		if mode == compareModeBranch && haveCommits && comparison.MergeBase != "" {
			base = comparison.MergeBase
		}
		var files []repository.CommitFile
		if err == nil {
			files, err = requireHistorySession(session).CompareFiles(ctx, base, readTo, options)
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			a.compare.filesLoading = false
			if err != nil {
				a.compare.filesError = safeError(err)
				errors.As(err, &a.compare.ambiguous)
				return a.workspaceTab == sectionCompare
			}
			if files == nil {
				files = []repository.CommitFile{}
			}
			a.compare.files = files
			a.compare.pinnedFrom, a.compare.pinnedTo = readFrom, readTo
			if base != readFrom {
				a.compare.appliedBase = base
			}
			if haveCommits {
				a.setCompareCommits(comparison)
			}
			a.restoreComparePlace()
			a.readCompareFilter(a.compare.place.commit)
			a.rememberCompareRefs(from, to)
			a.requestCompareReviewed()
			if pinned && haveCommits {
				a.requestEquivalentCommits()
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// comparePlace is what the reader was looking at in a comparison: the results
// tab, the commit chosen in it and the chosen file.
type comparePlace struct {
	kept   bool
	tab    compareTab
	commit string
	path   string
}

// rememberComparePlace keeps the reader's place when the comparison about to
// start reads the same refs again, as an option change or a refresh does, and
// drops it for a different one. A read replaced before it finished has no place
// of its own, so the one it was to restore stays.
func (a *app) rememberComparePlace(from, to string) {
	if from != a.compare.appliedFrom || to != a.compare.appliedTo || a.compare.mode != a.compare.appliedMode {
		a.compare.place = comparePlace{}
		a.compare.commitSearch = ""
		a.compare.commitFilter.reset()
		return
	}
	if a.compare.files == nil {
		return
	}
	place := comparePlace{kept: true, tab: a.compareEffectiveTab()}
	if commit, ok := a.compareCommitsSelected(); ok {
		place.commit = commit.Hash
	}
	if a.compare.selected >= 0 && a.compare.selected < len(a.compare.files) {
		place.path = a.compare.files[a.compare.selected].Path
	}
	a.compare.place = place
}

// restoreComparePlace chooses what a finished read shows: the remembered place
// where it still exists, else the first file and the tab already chosen.
func (a *app) restoreComparePlace() {
	place := a.compare.place
	a.compare.selected = -1
	if len(a.compare.files) > 0 {
		a.compare.selected = max(0, slices.IndexFunc(a.compare.files, func(file repository.CommitFile) bool {
			return place.kept && file.Path == place.path
		}))
	}
	if !place.kept || a.compare.mode == compareModeConflicts {
		return
	}
	found := a.compare.commits.comparison
	if place.tab == compareTabFiles || place.tab == compareTabAhead && len(found.Ahead) > 0 ||
		place.tab == compareTabBehind && len(found.Behind) > 0 {
		a.compare.tab = place.tab
	}
	if at := slices.IndexFunc(a.compareCommitsShown(), func(commit repository.Commit) bool {
		return commit.Hash == place.commit
	}); at >= 0 {
		a.compare.commits.selected = at
	}
}

// revisionPinSession is optional: a session that cannot resolve the refs first
// is compared by their names.
type revisionPinSession interface {
	PinRevisions(ctx context.Context, from, to string) (string, string, error)
}

// pinComparison is the commits to read a comparison from: what the two refs
// name now, and the working tree as it stands. Refs that cannot be resolved
// are read by name, pinned false; the reads then report what is wrong with them.
func pinComparison(ctx context.Context, session repository.Session, root string, jj bool, from, to string) (string, string, bool, error) {
	for _, end := range []*string{&from, &to} {
		if *end != compareWorkingTree {
			continue
		}
		if jj {
			// jj keeps the working copy as a commit of its own.
			*end = "@"
			continue
		}
		states, ok := session.(worktreeStateSession)
		if !ok {
			return "", "", false, errors.New(tr("The working tree cannot be compared here."))
		}
		state, err := states.WorktreeStateCommit(ctx, root)
		if err != nil {
			return "", "", false, err
		}
		*end = state
	}
	if pinner, ok := session.(revisionPinSession); ok {
		if pinnedFrom, pinnedTo, err := pinner.PinRevisions(ctx, from, to); err == nil {
			return pinnedFrom, pinnedTo, true, nil
		}
	}
	return from, to, false, nil
}

// startComparison opens the page and compares two refs in the given mode, not
// the one the page was left in. It replaces a comparison still being read.
func (a *app) startComparison(from, to string, mode compareMode) {
	a.closeCompare()
	a.openCompare()
	a.compare.from, a.compare.to, a.compare.mode = from, to, mode
	a.beginCompare()
}

// refreshAppliedCompare reloads after an option change only once a comparison
// has been applied; editing a fresh form does not start reads on every click.
func (a *app) refreshAppliedCompare() {
	if a.compare.appliedFrom != "" && !a.compare.filesLoading {
		a.beginCompare()
		return
	}
	if a.compare.appliedFrom != "" {
		// A new choice supersedes the read in flight. Allow the replacement.
		a.compare.filesLoading = false
		a.beginCompare()
	}
}

// swapCompare reverses the drafts and immediately reverses an applied result.
func (a *app) swapCompare() {
	a.compare.from, a.compare.to = a.compare.to, a.compare.from
	if a.compare.appliedFrom != "" {
		if a.compare.filesLoading {
			a.compare.filesLoading = false
		}
		a.beginCompare()
	}
}

// syncCompareFileRows filters without losing the source index Git actions use,
// then adds the shared directory hierarchy. Filtering or changing modes moves
// the selection to the first visible file when its previous file is hidden.
func (a *app) syncCompareFileRows() []fileTreeRow {
	previous := a.compare.selected
	visible := filteredSourceRows(len(a.compare.files), a.compare.fileSearch, func(index int) string {
		file := a.compare.files[index]
		return file.Path + "\n" + file.PreviousPath
	})
	paths := make([]string, len(visible))
	for index, source := range visible {
		paths[index] = a.compare.files[source].Path
	}
	rows := a.fileTreeRows(fileTreeCompareScope, paths)
	for index := range rows {
		if !rows[index].isDirectory() {
			rows[index].source = visible[rows[index].source]
		}
	}
	all := make([]string, len(a.compare.files))
	for index, file := range a.compare.files {
		all[index] = file.Path
	}
	keepFileTreeRow(rows, all, func(source int) bool { return slices.Contains(visible, source) },
		selectedFileTreeDirectory(a.compare.fileRows, a.compare.selectedRow), &a.compare.selectedRow, &a.compare.selected)
	if a.compare.selected != previous {
		a.clearCompareDiff()
	}
	return rows
}

// selectCompareFileRow separates visible tree rows from their source files. A
// directory has no diff, so choosing one also drops any old file patch.
func (a *app) selectCompareFileRow(row int) {
	previous := a.compare.selected
	chooseFileTreeRow(a.compare.fileRows, row, &a.compare.selectedRow, &a.compare.selected)
	if a.compare.selected != previous || a.compare.selected < 0 {
		a.clearCompareDiff()
	}
}

func (a *app) clearCompareDiff() {
	a.compare.conflicts.hunks = 0
	a.compare.diffKey = ""
	a.compare.diffPatch = ""
	a.compare.diffState, a.compare.diffMedia = nil, nil
	a.compare.diffLoading = false
	a.compare.diffError = ""
}

// compareFileMenu is the context menu of a compared file's row. A comparison
// spans two revisions rather than one commit, so it offers the actions that
// need no commit: the checked-out file, its blame and history, and its paths.
func (a *app) compareFileMenu(m *ui.Menu, row int, services uiServices) {
	if row < 0 || row >= len(a.compare.fileRows) || a.compare.fileRows[row].isDirectory() {
		return
	}
	file := a.compare.files[a.compare.fileRows[row].source]
	if a.canReviewCompared() {
		reviewed := a.compare.reviewed[file.Path]
		label := "Mark reviewed"
		if reviewed {
			label = "Mark unreviewed"
		}
		m.Item(tr(label)).Disabled(a.compare.reviewBusy).OnClick(handler(func() { a.setComparedReviewed(file.Path, !reviewed) }))
		m.Separator()
	}
	a.commitFileMenu(m, nil, file, services)
}

// selectCompareSource also serves the full-window file list, where changing a
// file must start its read even though the ordinary page is behind the overlay.
func (a *app) selectCompareSource(source int) {
	previous := a.compare.selected
	a.compare.selected = source
	a.compare.fileRows = a.syncCompareFileRows()
	if a.compare.selected != previous || a.compare.selected < 0 {
		a.clearCompareDiff()
	}
	a.requestCompareFileDiff()
}

// requestCompareFileDiff reads the selected file with exactly the options that
// produced its list. diffKey rejects a slower response for a previous file;
// token and generation reject responses for a previous comparison or repo.
func (a *app) requestCompareFileDiff() {
	if a.compare.filesLoading || a.compare.filesError != "" ||
		a.compare.selected < 0 || a.compare.selected >= len(a.compare.files) {
		return
	}
	file := a.compare.files[a.compare.selected]
	a.startCompareDiff(file.Path, a.compareFilesFrom(), a.compareFilesTo(), file)
}

// comparePage puts display options beside the title and both refs in one
// compact action row, leaving the rest of the workspace to files and diffs.
const compareDiffActionSize float32 = 22

// compareDiffActionButton is deliberately smaller than the ordinary diff
// toolbar: these actions sit beside the file title rather than on their own row.
func compareDiffActionButton(label, tooltip string, icon *ui.SVG, active bool, disabled func() bool, run func()) ui.Element {
	var button ui.Element
	if active {
		button = navPrimaryButton("")
	} else {
		button = navButton("")
	}
	button.Style(s.Width(compareDiffActionSize), s.Height(compareDiffActionSize), s.Padding(0),
		s.Align(s.Center), s.Justify(s.Center)).Label(tr(label)).Tooltip(tr(tooltip))
	if disabled != nil {
		button.Disabled(liveBool(disabled))
	}
	button.Children(func() { ui.Icon(icon).Style(s.FontSize(12)) })
	button.OnClick(handler(run))
	return button
}

// compareDiffViewOptions keeps the patch-read and presentation actions in one
// compact title-bar group, followed by download and fullscreen.
func (a *app) compareDiffViewOptions(fullscreen bool) {
	type options struct {
		whitespace, split, connectors, wrap, moved, functions, max, whole bool
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.DynamicOn(live(func() options {
			return options{a.compare.options.IgnoreWhitespace, a.diffSplit, diffConnectors.Load(), a.diffWrap,
				diffMovedLines.Load(), diffFoldFunctions.Load(), a.paneMax.on, a.diffWholeFile}
		}), func(now options) {
			compareDiffActionButton("Toggle whitespace-only diff changes", "Alt+W · Hide or show whitespace-only changes",
				diffWhitespaceIcon, now.whitespace, nil, a.toggleDiffWhitespace)
			compareDiffActionButton("Show whole file", wholeFileTooltip, wholeFileIcon, now.whole, nil, a.toggleWholeFile)

			// The icon is the layout in use, lit while it is side by side; the
			// tooltip says what a click does.
			layoutTooltip, layoutIcon := "Switch to side-by-side diff", diffUnifiedIcon
			if now.split {
				layoutTooltip, layoutIcon = "Switch to unified diff", diffSplitIcon
			}
			compareDiffActionButton("Toggle diff layout", layoutTooltip, layoutIcon, now.split, nil, a.toggleDiffLayout)
			if now.split {
				tip := "Show connecting bands between the sides"
				if now.connectors {
					tip = "Hide connecting bands between the sides"
				}
				compareDiffActionButton("Toggle diff connectors", tip, diffConnectorsIcon, now.connectors, nil, a.toggleDiffConnectors)
			}
			wrapTooltip := "Long lines scroll sideways — click to wrap them"
			if now.wrap {
				wrapTooltip = "Long lines are wrapped — click to scroll them sideways"
			}
			compareDiffActionButton("Toggle diff line wrapping", wrapTooltip, diffWrapIcon, now.wrap, nil, a.toggleDiffWrap)
			movedTooltip := "Mark lines that moved within the file (if any)"
			if now.moved {
				movedTooltip = "Hide the moved-line notes"
			}
			compareDiffActionButton("Fold diffs by function", diffFoldFunctionsTooltip(now.functions), diffFoldFunctionsIcon, now.functions, nil, a.toggleDiffFoldFunctions)
			compareDiffActionButton("Toggle moved-line notes", movedTooltip, diffMovedLinesIcon, now.moved, nil, a.toggleDiffMovedLines)
			compareDiffActionButton("Save diff", "Save this diff to a file", exportIcon, false, func() bool {
				shown, ok := a.activeDiff()
				return !ok || shown.patch == ""
			}, a.exportDiff)
			if fullscreen {
				compareDiffActionButton("Restore diff view", "Restore diff view", shrinkIcon, false, nil, a.closeDiffFullscreen)
				return
			}
			label, tip, icon := "Maximize panel", "Give this panel the whole window", widenIcon
			if now.max {
				label, tip, icon = "Restore panel", "Show the side panes again", narrowIcon
			}
			compareDiffActionButton(label, tip, icon, false, nil, a.toggleMaximizePane)
		})
	})
}

const (
	compareControlHeight    float32 = 32
	comparePaneDividerInset float32 = 8
)

// swapRefsTooltip says what swapping does in each mode: the two read the
// direction very differently, which the icon alone cannot show.
const fetchAndCompareTooltip = "Fetch from the remotes, then run the comparison again.\nRemote refs such as origin/main move to what the remote has now; your local branches do not change."

// fetchAndCompare brings the remote-tracking refs up to date, which a
// comparison only reads as of the last fetch, and then reads the applied
// comparison again.
func (a *app) fetchAndCompare() {
	if a.compare.appliedFrom == "" {
		return
	}
	a.beginRepositoryActionMessage(tr(a.fetchSuccessMessage()), "", func(ctx context.Context, session repository.Session) error {
		return a.fetchWithSetting(ctx, session)
	}, func() {
		if a.compare.appliedFrom != "" {
			a.compare.filesLoading = false
			a.beginCompare()
		}
	})
}

const swapRefsTooltip = "Swap the From and To refs.\nBranch changes: shows what To added since the refs diverged, so swapping shows the other side's changes.\nExact difference: compares the same two ends, so swapping only reverses additions and deletions."

func compareHeaderIconButton(label, tooltip string, icon *ui.SVG, disabled func() bool, run func()) {
	button := navButton("").Style(s.Width(compareControlHeight), s.Height(compareControlHeight), s.Padding(0),
		s.Align(s.Center), s.Justify(s.Center), iconFrame(), classicBevel(true)).Label(tr(label)).Tooltip(tr(tooltip))
	if disabled != nil {
		button.Disabled(liveBool(disabled))
	}
	button.Children(func() { ui.Icon(icon).Style(s.FontSize(14)) })
	button.OnClick(handler(run))
}

func (a *app) comparePage() {
	unnamed := func() bool {
		return strings.TrimSpace(a.compare.from) == "" || strings.TrimSpace(a.compare.to) == ""
	}
	cannot := func() bool { return unnamed() || a.compare.filesLoading }
	begin := func() {
		if !cannot() {
			a.beginCompare()
		}
	}
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0))).Children(func() {
		ui.Column().Style(s.Gap(8), s.Padding(10, 12)).Children(func() {
			// The title and the two modes share a row: the page keeps its height
			// for the results below.
			ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Wrap(true)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(compareIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Compare refs")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				})
				a.compareModeTabs()
			})
			fromExample, toExample := "main or HEAD~1", "feature or HEAD"
			if a.jjMode() {
				fromExample, toExample = "main or @-", "feature or @"
			}
			ui.Row().Style(s.Align(s.End), s.Gap(8)).Children(func() {
				a.compareRefField(func() string { from, _ := a.compareRefCaptions(); return from },
					"From ref", fromExample, &a.compare.from, begin)
				compareHeaderIconButton("Swap refs", swapRefsTooltip, swapIcon, unnamed, a.swapCompare)
				a.compareRefField(func() string { _, to := a.compareRefCaptions(); return to },
					"To ref", toExample, &a.compare.to, begin)
				framedConfirm(tr("Compare"), false).Style(s.Height(compareControlHeight)).
					Tooltip(tr("Read the changed files and their diffs")).
					Disabled(liveBool(cannot)).OnClick(handler(begin))
				ui.Row().Style(s.Align(s.Center), s.Gap(iconButtonGap)).Children(func() {
					compareHeaderIconButton("Refresh comparison", "Refresh comparison", refreshIcon, func() bool {
						return a.compare.appliedFrom == "" || a.compare.filesLoading
					}, a.refreshAppliedCompare)
					compareHeaderIconButton("Fetch and compare again", fetchAndCompareTooltip, fetchIcon, func() bool {
						return a.compare.appliedFrom == "" || a.compare.filesLoading || a.actionBusy || len(a.snapshot.Remotes) == 0
					}, a.fetchAndCompare)
					ui.Show(liveBool(func() bool { return a.requestCreateInApp() && len(a.snapshot.Remotes) > 0 }), func() {
						compareHeaderIconButton("New pull request", "Open a pull or merge request for the compared branch", pullRequestIcon, func() bool {
							return a.comparedRequestBranch() == (repository.RequestBranch{})
						}, a.newRequestFromCompare)
					})
					compareHeaderIconButton("Cancel comparison", "Cancel comparison", closeIcon, nil, a.resetComparePage)
				})
			})
			ui.DynamicOn(live(a.compareDirection), func(direction string) {
				if direction != "" {
					ui.Text(direction).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true)).Tooltip(direction)
				}
			})
		})
		ui.Divider().Style(s.Width(s.Fill))
		ui.Column().Role(ui.RoleRegion).Label(tr("Comparison results")).
			Style(s.Grow(1), s.MinHeight(0), s.Padding(10, 12)).Children(a.compareResults)
	})
}

// compareRefCaptions names the role of each ref. A hosting merge request is
// written source → target, the reverse of a diff's from → to, so the two
// inputs say which one is the branch being merged into.
func (a *app) compareRefCaptions() (from, to string) {
	if a.compareMergeMode() {
		return "Base (merge target)", "Compare (changes to merge)"
	}
	return "From ref", "To ref"
}

// compareDirection says in one sentence what the two refs will show, or "" until
// both are chosen.
func (a *app) compareDirection() string {
	from, to := strings.TrimSpace(a.compare.from), strings.TrimSpace(a.compare.to)
	if from == "" || to == "" {
		return ""
	}
	from, to = shortCompareRevision(from), shortCompareRevision(to)
	if a.compare.mode == compareModeConflicts {
		return ""
	}
	if a.compare.mode == compareModeBranch {
		return trf("Shows what merging %[1]s into %[2]s would bring in.", to, from)
	}
	return trf("Shows every difference from %[1]s to %[2]s, including changes made on either side.", from, to)
}

// compareRefField is a ref input under the caption naming its role.
func (a *app) compareRefField(caption func() string, label, placeholder string, value *string, submit func()) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Text(live(func() string { return tr(caption()) })).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
		ui.Row().Children(func() { a.compareRefInput(label, placeholder, value, submit) })
	})
}

// compareRefInput keeps revisions editable while offering known branches and
// tags. Unlike a closed combobox, an unmatched value is a valid Git revision.
func (a *app) compareRefInput(label, placeholder string, value *string, submit func()) {
	combo := ui.ComboboxBase(bind(value))
	combo.Input.Placeholder(tr(placeholder))
	// Enter while typing takes the best match, as the highlighted choice
	// does; otherwise it starts the comparison.
	combo.Input.OnSubmit(handler(func() {
		if combo.Open() && combo.Filtering() {
			if choice, ok := a.compareBestChoice(combo.Filter()); ok {
				*value = choice
				combo.Close()
				return
			}
		}
		submit()
	}))
	rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	recordedInput(sunken(combo.Input.Element)).Label(tr(label)).Style(s.Grow(1), s.MinWidth(0), s.Height(compareControlHeight),
		s.Padding(7, 10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
	window := ui.Current()
	combo.Popup(func(panel ui.Element) {
		panel.Style(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded)
		filterPopupList(ui.Untrack(window.Theme), func() {
			typed := func() string {
				if !combo.Filtering() {
					return ""
				}
				return strings.TrimSpace(combo.Filter())
			}
			ui.Watch(live(typed), func(_, text string) { a.searchCompareRefs(text) })
			ui.DynamicOn(live(func() string {
				choices := a.compareChoices(combo.Filter(), combo.Filtering())
				lines := make([]string, len(choices))
				for index, choice := range choices {
					lines[index] = choice.value + "\x01" + choice.label
				}
				return strings.Join(lines, "\x00")
			}), func(lines string) {
				if lines == "" {
					return
				}
				for _, line := range strings.Split(lines, "\x00") {
					ref, shown, _ := strings.Cut(line, "\x01")
					combo.Item(ref).Style(s.Padding(7, 10), s.Checked(s.Background(s.Palette.SurfaceHover))).
						Children(func() { ui.Text(shown).Style(s.SingleLine(true)).Tooltip(shown) })
				}
			})
			comboEmpty(combo, tr("No matches"))
		})
	})
}

// preferShortRef writes a full ref as the name people use ("main",
// "origin/main") when that name picks out only that ref. Where a branch, a tag
// or a remote branch share the name, Git would pick for the user, so the full
// ref stays.
func (a *app) preferShortRef(ref string) string {
	var short string
	switch {
	case strings.HasPrefix(ref, "refs/heads/"):
		short = strings.TrimPrefix(ref, "refs/heads/")
	case strings.HasPrefix(ref, "refs/remotes/"):
		short = strings.TrimPrefix(ref, "refs/remotes/")
	case strings.HasPrefix(ref, "refs/tags/"):
		short = strings.TrimPrefix(ref, "refs/tags/")
	default:
		return ref
	}
	if short == "" || short == "HEAD" || strings.HasPrefix(short, "-") {
		return ref
	}
	uses := a.refNameUses()[short]
	if uses != 1 {
		return ref
	}
	return short
}

// refNameUses counts how many refs each short name could mean: a local branch,
// a tag and a remote branch each use theirs. It is built once per snapshot, as
// a repository can have thousands of refs and the choices ask for every one.
func (a *app) refNameUses() map[string]int {
	if a.refUsesSeq == a.snapshotSeq && a.refUses != nil {
		return a.refUses
	}
	uses := make(map[string]int, len(a.snapshot.Branches)+len(a.snapshot.Tags))
	for _, branch := range a.snapshot.Branches {
		uses[branch.Name]++
	}
	for _, tag := range a.snapshot.Tags {
		uses[tag.Name]++
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			name := branch.RemoteName
			if name == "" {
				name = remote.Name
			}
			uses[name+"/"+branch.Name]++
		}
	}
	a.refUses, a.refUsesSeq = uses, a.snapshotSeq
	return uses
}

func (a *app) compareResults() {
	ui.DynamicOn(live(func() bool { return a.compare.mode == compareModeConflicts }), func(conflicts bool) {
		if conflicts {
			a.compareConflictsView()
			return
		}
		a.compareFileResults()
	})
}

func (a *app) compareFileResults() {
	type shown struct {
		loading, unread, none, nothing, commits bool
		err                                     string
	}
	center := s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	muted := s.TextColor(s.Palette.TextMuted)
	ui.DynamicOn(live(func() shown {
		commits := a.compareCommitsAvailable()
		return shown{a.compare.filesLoading, a.compare.files == nil, len(a.compare.files) == 0 && !commits,
			len(a.compare.files) == 0, commits, a.compare.filesError}
	}), func(now shown) {
		switch {
		case now.loading:
			ui.Row().Style(center, s.Gap(8)).Children(func() {
				ui.Spinner().Label(tr("Loading comparison"))
				ui.Text(tr("Loading comparison…")).Style(muted)
			})
		case now.err != "":
			ui.Column().Style(center, s.Gap(10)).Children(func() {
				ui.Text(tr("The comparison could not be read.")).Style(s.FontWeight(s.Bold))
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				a.compareCandidates()
				navButton(tr("Try again")).OnClick(handler(a.beginCompare))
			})
		case now.unread:
			a.emptyRegion("empty-compare", tr("Choose two refs, then Compare."), ui.Column().Style(center, s.Gap(6))).Children(func() {
				ui.Text(tr("Choose two refs, then Compare.")).Style(s.FontWeight(s.Bold))
				help := "Use branch names, tags, commit hashes, or revisions such as HEAD~3."
				if a.jjMode() {
					help = "Use bookmark names, change IDs, commit hashes, or revsets such as @--."
				}
				ui.Text(tr(help)).Style(muted)
			})
		case now.none:
			a.emptyRegion("empty-compare", tr("No changes between these refs."), ui.Column().Style(center)).Children(func() {
				ui.Text(tr("No changes between these refs.")).Style(muted)
			})
		default:
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
				if now.commits {
					// The result tabs and the account of the comparison share a row.
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						a.compareResultTabs()
						ui.Spacer()
						a.compareSummary()
					})
				} else {
					a.compareSummary()
				}
				ui.DynamicOn(live(func() bool { return a.compareEffectiveTab() != compareTabFiles }), func(commitsTab bool) {
					switch {
					case commitsTab:
						a.compareCommitsView()
					case now.nothing:
						ui.Column().Style(center).Children(func() {
							ui.Text(tr("No changes between these refs.")).Style(muted)
						})
					default:
						a.compareFilesView()
					}
				})
			})
		}
	})
}

// compareFilesView is the file tab: the changed files and the chosen diff.
func (a *app) compareFilesView() {
	key := func() string { return a.compare.appliedFrom + "..." + a.compare.appliedTo }
	var cache commitFileRowsCache
	files := func() []commitFileRow {
		a.compare.fileRows = a.syncCompareFileRows()
		return cache.get(key(), a.compare.files, a.compare.fileRows)
	}
	ui.Watch(uiRevision().Get, func(_, _ int) {
		a.compare.fileRows = a.syncCompareFileRows()
		row, source := a.compare.selectedRow, a.compare.selected
		normalizeFileTreeRow(a.compare.fileRows, &a.compare.selectedRow, &a.compare.selected)
		if row != a.compare.selectedRow || source != a.compare.selected {
			redraw()
		}
	})
	collapsiblePaneSplitNested(a.compareListWidth(), &a.workspacePaneCollapsed[sectionCompare],
		"Expand list pane", func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(7), s.Padding(0, comparePaneDividerInset, 0, 0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					paneTitle(folderIcon, "Changed files")
					ui.Spacer()
					pillBadge(live(func() string { return strconv.Itoa(len(a.compare.files)) }))
					a.fileTreeModeButton()
					paneCollapseButton(&a.workspacePaneCollapsed[sectionCompare], "Collapse list pane")
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					search := searchField(bind(&a.compare.fileSearch)).Placeholder(tr("Search files"))
					a.sectionSearch[sectionCompare] = recordedField(search.Element).Label(tr("Search files")).Style(s.Grow(1))
					a.searchNavigationButtons(func() bool { return strings.TrimSpace(a.compare.fileSearch) != "" })
					a.exportCompareDiffButton()
				})
				a.compareReviewProgress()
				ui.Show(live(func() bool { return len(files()) == 0 }), func() {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(tr("No files match this filter")).Style(s.TextColor(s.Palette.TextMuted))
					})
				}, func() {
					a.compare.list.Chosen = a.selectCompareFileRow
					list := a.keyboardList(&a.compare.list, files, commitFileRow.key, a.compareFileListRow)
					list.Style(s.Grow(1), s.MinHeight(0))
				})
			})
		}, a.compareDiffPane)
}

func (a *app) compareFileListRow(item commitFileRow, row ui.ListRow) {
	guides := treeGuidesOf(func() []fileTreeRow { return a.compare.fileRows })
	if item.tree.isDirectory() {
		ui.DynamicOn(row.Selected, func(selected bool) {
			directory := a.fileTreeDirectoryRow(fileTreeCompareScope, item.tree, selected, foldOnly)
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
	guides.decorate(element, item.tree, row).Children(func() {
		fileTypeMark(file.Path, 13, row.Selected)
		ui.Text(item.tree.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(file.Path)
		if a.compare.mode != compareModeConflicts {
			// A conflict's files are not counted: there is no line figure to show.
			ui.DynamicOn(row.Selected, func(selected bool) { commitFileDiffStat(file, selected) })
			a.compareReviewControl(row, file.Path)
		}
		statusSlot(statusLetter(file.Status), s.Dynamic(func() s.Attr {
			if row.Selected() {
				return statusLetterOnHighlight(statusLetter(file.Status))
			}
			return s.TextColor(window.Theme().Warning)
		}))
	})
	a.keepDiffTabOnDoubleClick(element, file.Path, a.rightClickChooses(handler(func() {
		a.compare.list.Choose(row.Index())
		a.selectCompareFileRow(row.Index())
	})))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.compareFileMenu(m, row.Index(), services)
		redraw()
	}))
}

// compareDiffPane is the chosen file's diff, with its view options.
func (a *app) compareDiffPane() {
	chosen := func() string {
		if a.compare.selected < 0 || a.compare.selected >= len(a.compare.files) {
			return ""
		}
		return a.compare.files[a.compare.selected].Path
	}
	center := s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	muted := s.TextColor(s.Palette.TextMuted)
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(7), s.Padding(0, 0, 0, comparePaneDividerInset)).Children(func() {
		ui.DynamicOn(live(chosen), func(path string) {
			if path == "" {
				a.emptyRegion("empty-compare-diff", tr("Select a file to see its diff."), ui.Column().Style(center)).Children(func() {
					ui.Text(tr("Select a file to see its diff.")).Style(muted)
				})
				return
			}
			a.diffTabStrip()
			a.compareConflictNote(path)
			ui.Row().Role(ui.RoleRegion).Label(tr("File diff")).Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Show(live(a.diffTabsVisible), func() { ui.Spacer() }, func() {
					ui.Text(path).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(path)
				})
				a.compareDiffViewOptions(false)
			})
			ui.Watch(uiRevision().Get, func(_, _ int) {
				loading, state, failed := a.compare.diffLoading, a.compare.diffState, a.compare.diffError
				a.requestCompareFileDiff()
				if loading != a.compare.diffLoading || state != a.compare.diffState || failed != a.compare.diffError {
					redraw()
				}
			})
			type shown struct {
				loading bool
				err     string
				diff    *editor.DiffState
				media   *mediaReview
			}
			ui.DynamicOn(live(func() shown {
				return shown{a.compare.diffLoading, a.compare.diffError, a.compare.diffState, a.compare.diffMedia}
			}), func(now shown) {
				switch {
				case now.loading:
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Spinner().Label(tr("Loading diff"))
						ui.Text(tr("Loading diff…")).Style(muted)
					})
				case now.err != "":
					ui.Text(now.err).Selectable().Style(s.TextColor(s.Palette.Danger))
				case now.diff != nil:
					a.keyboardDiffViewer(now.diff)
				case now.media != nil:
					mediaReviewView(now.media, path)
				default:
					ui.Column().Style(center).Children(func() {
						reasons := a.compareConflictReasons(path)
						if len(reasons) == 0 {
							ui.Text(tr("No textual diff")).Style(muted)
							return
						}
						ui.Column().Style(s.MaxWidth(s.Percent(90)), s.Padding(14, 16), s.Gap(10), s.BorderWidth(1),
							s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
							themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Icon(conflictIcon).Style(s.FontSize(16), s.NoShrink(true), s.TextColor(s.Palette.Warning))
								ui.Text(tr("No textual diff")).Style(s.FontWeight(s.Bold))
							})
							ui.Text(tr("This conflict has no text to compare, as a binary file, a link or a mode change. Git said:")).Style(muted, smallText(1))
							ui.Column().Style(s.Gap(4), s.Padding(8, 10), s.Background(s.Palette.Background),
								themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
								for _, reason := range reasons {
									ui.Text(reason).Selectable().Style(s.Font(a.settings.BufferFont), smallText(1))
								}
							})
						})
					})
				}
			})
		})
	})
}

// startCompareDiff reads one file's diff between two revisions with the
// options that produced the file list. key names what is being read, so a
// slower response for another file is dropped; token and generation reject
// responses for a previous comparison or repository.
func (a *app) startCompareDiff(key, from, to string, file repository.CommitFile) {
	if a.compare.mode == compareModeConflicts {
		key += "\x00" + strconv.Itoa(int(a.compare.conflicts.view))
	}
	if a.compare.diffKey == key {
		return
	}
	a.compare.diffKey = key
	a.compare.diffPatch = ""
	a.compare.diffState, a.compare.diffMedia = nil, nil
	a.compare.diffLoading = true
	a.compare.diffError = ""

	session := a.session
	generation := a.generation
	token := a.compare.token
	options := a.compare.appliedOptions
	whole := a.diffWholeFile
	layout, wrap := a.diffLayout(), a.diffWrap
	ctx := a.repositoryWork.Context()
	conflictView := a.compare.conflicts.view
	conflictTree := ""
	if a.compare.mode == compareModeConflicts {
		conflictTree = a.compare.conflicts.check.Tree
	}
	go func() {
		defer a.recoverBackground()
		if conflictTree != "" {
			// A merge's conflict reads as its two sides, ours and theirs, with
			// the conflicting hunks marked, as the conflict pane shows them.
			if checker, ok := session.(mergeCheckSession); ok {
				if text, readErr := checker.MergeCheckFile(ctx, conflictTree, file.Path); readErr == nil {
					if sides := newConflictState(file.Path, text, 0); len(sides.regions) > 0 {
						ours, theirs := sides.sidesTexts()
						oursLines, theirsLines, baseLines := sides.sideLineRanges()
						left, right := oursLines, theirsLines
						switch conflictView {
						case conflictViewBaseOurs:
							ours, theirs = sides.baseText(), ours
							left, right = baseLines, oursLines
						case conflictViewBaseTheirs:
							ours = sides.baseText()
							left, right = baseLines, theirsLines
						}
						hunks := len(sides.regions)
						state := &editor.DiffState{BracketColors: true, ContextLines: 3, Inline: editor.DiffInlineWordAlt, NoCaretFind: true,
							Indicators: editor.DiffClassic, Layout: layout, Wrap: wrap,
							Old: editor.NewBuffer(ours), New: editor.NewBuffer(theirs), Connectors: diffConnectors.Load()}
						for _, r := range left {
							state.Flagged = append(state.Flagged, editor.DiffFlag{Side: editor.DiffOld, First: r[0], Last: r[1]})
						}
						for _, r := range right {
							state.Flagged = append(state.Flagged, editor.DiffFlag{Side: editor.DiffNew, First: r[0], Last: r[1]})
						}
						language := editor.LanguageFor(file.Path)
						state.Old.SetLanguage(language)
						state.New.SetLanguage(language)
						a.updateChanged(func() bool {
							if generation != a.generation || token != a.compare.token || a.compare.diffKey != key {
								return false
							}
							a.compare.diffLoading = false
							a.compare.diffState = state
							a.compare.conflicts.hunks = hunks
							return a.workspaceTab == sectionCompare
						})
						return
					}
				}
			}
		}
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			return requireHistorySession(session).CompareFileDiff(ctx, from, to, file, options)
		})
		var state *editor.DiffState
		if err == nil && (diff.Patch != "" || diff.OldText != "" || diff.NewText != "") {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
		}
		var media *mediaReview
		if err == nil && state == nil && isMediaPath(file.Path) {
			media, err = loadMediaReview(ctx, session, repository.MediaRequest{
				Source: repository.MediaCompare, From: from, To: to, CommitFile: file,
			})
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token || a.compare.diffKey != key {
				return false
			}
			a.compare.diffLoading = false
			if err != nil {
				a.compare.diffError = safeError(err)
				return a.workspaceTab == sectionCompare
			}
			a.showWholeFileResult(state, used, tooLarge)
			a.compare.diffPatch = diff.Patch
			a.compare.diffState, a.compare.diffMedia = state, media
			return a.workspaceTab == sectionCompare
		})
	}()
}

// comboEmpty says that nothing matches. Without it a combobox with no options
// does not open at all.
func comboEmpty(combo *ui.ComboboxParts, text string) {
	combo.Empty(func() {
		ui.Row().Style(s.Padding(7, 10)).Children(func() {
			ui.Text(text).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
}

// compareCandidates lists what an ambiguous ref can mean. Choosing one puts
// its full hash in the field that held the ref, and compares again.
func (a *app) compareCandidates() {
	failure := a.compare.ambiguous
	if failure == nil {
		return
	}
	ui.ScrollView().Label(tr("Choose a commit")).Style(s.Width(s.Percent(80)), s.MaxHeight(260), s.MinHeight(0)).Children(func() {
		for _, commit := range failure.Candidates {
			label := commit.ShortHash + " · " + commitSubject(commit)
			navButton(label).Style(s.SingleLine(true), s.NoShrink(true)).Tooltip(commit.Hash).OnClick(handler(func() {
				if strings.TrimSpace(a.compare.from) == failure.Expression {
					a.compare.from = commit.Hash
				}
				if strings.TrimSpace(a.compare.to) == failure.Expression {
					a.compare.to = commit.Hash
				}
				a.beginCompare()
			}))
		}
	})
}
