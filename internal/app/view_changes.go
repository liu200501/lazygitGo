package app

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// changeRow is one row of the Changes list: a section header, or one of the
// section's files.
type changeRow struct {
	// header is the section's title on a header row, "" on file/directory rows.
	header string
	// count is a header's number of files.
	count int
	// directory is a tree row's full path; depth indents files and folders.
	directory string
	// dirName is what a folded row shows: the folders it stands for, joined.
	dirName string
	depth   int
	file    repository.File
	// staged says the row is in the staged section.
	staged bool
	// merge says the row is in the merge-changes section; a conflicted file
	// is resolved there rather than staged or unstaged like an ordinary one.
	merge bool
}

func (r changeRow) isHeader() bool    { return r.header != "" }
func (r changeRow) isDirectory() bool { return r.directory != "" }
func (r changeRow) isFile() bool      { return !r.isHeader() && !r.isDirectory() }

func (r changeRow) fileTreeRow() fileTreeRow {
	item := fileTreeRow{path: r.file.Path, name: r.file.Path, depth: r.depth}
	if r.isDirectory() {
		item.source = -1
		item.path = r.directory
		item.name = changeLabel([]changeRow{r}, 0)
	}
	return item
}

// treeScope is where the row's section remembers its closed folders. Each
// section has its own: closing a folder under Staged Changes leaves the same
// folder under Changes as it was.
func (r changeRow) treeScope() string {
	switch {
	case r.merge:
		return fileTreeMergeScope
	case r.staged:
		return fileTreeStagedScope
	}
	return fileTreeChangesScope
}

func (r changeRow) sideKey() string {
	switch {
	case r.merge:
		return "merge"
	case r.staged:
		return "staged"
	}
	return "unstaged"
}

// diffFile is the file as its section reads it: the staged section shows the
// index's side of a file that is also changed in the working tree, and the
// changes section the working tree's side. A conflicted file is resolved from
// the working tree, which holds the merge Git wrote.
func (r changeRow) diffFile() repository.File {
	file := r.file
	switch {
	case r.merge:
		file.Staged, file.Unstaged = false, true
	case r.staged:
		file.Staged, file.Unstaged = true, false
	default:
		file.Staged, file.Unstaged = false, true
	}
	return file
}

// pathMatches reports whether path contains query, ignoring case: the exact
// file search this list offers. A fuzzy match turns a two-letter query into
// hundreds of rows, which is not what a file filter should do.
func pathMatches(query, path string) bool {
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(path), strings.ToLower(query))
}

// fileForChangeSide gives each row of a partially staged file the statistics
// of the diff that row opens. The snapshot also keeps their combined total for
// repository-wide operations; it is not the count of either individual side.
func fileForChangeSide(file repository.File, staged bool) repository.File {
	if !file.Staged || !file.Unstaged {
		return file
	}
	if staged {
		file.LinesAdded = file.StagedLinesAdded
		file.LinesDeleted = file.StagedLinesDeleted
	} else {
		file.LinesAdded = file.UnstagedLinesAdded
		file.LinesDeleted = file.UnstagedLinesDeleted
	}
	return file
}

// buildChangeRows lays out the Changes list: the merge changes, then the
// staged and changes sections, each with its header and, while open, its
// files. A conflicted file belongs to the merge changes alone: it is resolved,
// not staged or unstaged. The search filters every section, and ignoreUntracked
// leaves untracked files out of the changes.
func buildChangeRows(files []repository.File, search string, ignoreUntracked, mergeOpen, stagedOpen, changesOpen bool) []changeRow {
	query := strings.TrimSpace(search)
	merge := make([]changeRow, 0, len(files))
	staged := make([]changeRow, 0, len(files))
	changes := make([]changeRow, 0, len(files))
	for _, file := range files {
		if !pathMatches(query, file.Path) && !pathMatches(query, file.PreviousPath) {
			continue
		}
		// A jj conflict stays among the changes: jj has no merge section,
		// and its list is the only one a jj repository draws.
		if file.HasMergeConflicts {
			merge = append(merge, changeRow{file: file, merge: true})
			continue
		}
		if file.Staged {
			staged = append(staged, changeRow{file: fileForChangeSide(file, true), staged: true})
		}
		if file.Unstaged && !(ignoreUntracked && !file.Tracked) {
			changes = append(changes, changeRow{file: fileForChangeSide(file, false)})
		}
	}
	rows := make([]changeRow, 0, len(merge)+len(staged)+len(changes)+3)
	// The section is only there while something is conflicted: a repository
	// between merges has nothing to resolve and no reason to see it.
	if len(merge) > 0 {
		rows = append(rows, changeRow{header: "Merge Changes", count: len(merge), merge: true})
		if mergeOpen {
			rows = append(rows, merge...)
		}
	}
	rows = append(rows, changeRow{header: "Staged Changes", count: len(staged), staged: true})
	if stagedOpen {
		rows = append(rows, staged...)
	}
	rows = append(rows, changeRow{header: "Changes", count: len(changes)})
	if changesOpen {
		rows = append(rows, changes...)
	}
	return rows
}

// buildChangeTreeRows groups each section independently, folds included,
// while each file row retains its original staged or conflict side and source
// file.
func buildChangeTreeRows(files []repository.File, search string, ignoreUntracked, mergeOpen, stagedOpen, changesOpen bool, collapsed map[string]bool) []changeRow {
	flat := buildChangeRows(files, search, ignoreUntracked, true, true, true)
	rows := make([]changeRow, 0, len(flat))
	for start := 0; start < len(flat); {
		header := flat[start]
		rows = append(rows, header)
		end := start + 1
		for end < len(flat) && !flat[end].isHeader() {
			end++
		}
		open := changesOpen
		if header.merge {
			open = mergeOpen
		} else if header.staged {
			open = stagedOpen
		}
		if open && end > start+1 {
			section := flat[start+1 : end]
			paths := make([]string, len(section))
			for i, row := range section {
				paths[i] = row.file.Path
			}
			for _, item := range buildFileTreeRows(paths, true, collapsed, header.treeScope()) {
				if item.isDirectory() {
					rows = append(rows, changeRow{
						directory: item.path, dirName: item.name, depth: item.depth,
						staged: header.staged, merge: header.merge,
					})
					continue
				}
				change := section[item.source]
				change.depth = item.depth
				rows = append(rows, change)
			}
		}
		start = end
	}
	return rows
}

// changeRowsFrom filters the snapshot's files with the list's current search,
// untracked setting and folded sections.
func (a *app) changeRowsFrom(files []repository.File) []changeRow {
	// Building the rows walks every changed file (and, as a tree, groups them
	// by directory), which is the bulk of a repaint with thousands of files.
	// Idle frames reuse the rows until one of their inputs changes. The review
	// filter depends on state that is edited in place, so those frames build
	// afresh.
	cacheable := !a.review.filter
	var key changeRowsMemoKey
	if cacheable {
		key = changeRowsMemoKey{
			length: len(files), search: a.fileSearch, status: a.fileStatusFilter,
			ignoreUntracked: a.ignoreUntracked, tree: a.fileTreeMode,
			merge: a.mergeExpanded, staged: a.stagedExpanded, changes: a.changesExpanded,
		}
		if len(files) > 0 {
			key.first = &files[0]
		}
		if a.fileTreeMode {
			key.collapsed = collapsedSignature(a.fileTreeCollapsed)
		}
		if memo := a.changeRowsMemo; memo.valid && memo.key == key {
			return memo.rows
		}
	}
	rows := a.buildChangeRowsFrom(files)
	if cacheable {
		a.changeRowsMemo = changeRowsMemo{valid: true, key: key, rows: rows}
	} else {
		a.changeRowsMemo = changeRowsMemo{}
	}
	return rows
}

// changeRowsMemoKey names everything changeRowsFrom's rows are built from. The
// files are identified by their backing array: a refresh publishes a new one.
type changeRowsMemoKey struct {
	first           *repository.File
	length          int
	search          string
	status          changesStatusFilter
	ignoreUntracked bool
	tree            bool
	merge, staged   bool
	changes         bool
	collapsed       uint64
}

type changeRowsMemo struct {
	valid bool
	key   changeRowsMemoKey
	rows  []changeRow
}

func (a *app) buildChangeRowsFrom(files []repository.File) []changeRow {
	files = a.visibleReviewFiles(files)
	if a.fileTreeMode {
		return buildChangeTreeRows(files, a.fileSearch, a.ignoreUntracked, a.mergeExpanded, a.stagedExpanded, a.changesExpanded, a.fileTreeCollapsed)
	}
	return buildChangeRows(files, a.fileSearch, a.ignoreUntracked, a.mergeExpanded, a.stagedExpanded, a.changesExpanded)
}

// selectedChange is the file row the Changes list has chosen, false when the
// choice is a section header, a resolved placeholder or nothing.
func (a *app) selectedChange() (changeRow, bool) {
	if a.selectedFile < 0 || a.selectedFile >= len(a.changeRows) {
		return changeRow{}, false
	}
	change := a.changeRows[a.selectedFile]
	if !change.isFile() {
		return changeRow{}, false
	}
	return change, true
}

// detailChange is the change the detail pane shows. It is the selected file;
// while a folder is selected, because the user folded or opened one, it stays
// the last file shown, as long as that file is still changed. Folding a folder
// is not choosing another file, so the diff must not go away with it.
func (a *app) detailChange() (changeRow, bool) {
	if change, ok := a.selectedChange(); ok {
		a.detailPin = &change
		return change, true
	}
	pin := a.detailPin
	onFolder := a.selectedFile >= 0 && a.selectedFile < len(a.changeRows) && a.changeRows[a.selectedFile].isDirectory()
	if pin == nil || !onFolder && !(a.detailHidden && a.selectedFile < 0) {
		return changeRow{}, false
	}
	for _, file := range a.snapshot.Files {
		if file.Path == pin.file.Path {
			refreshed := *pin
			refreshed.file = file
			return refreshed, true
		}
	}
	a.detailPin = nil
	return changeRow{}, false
}

// enclosingChangeDirectory is the row of the folder that now holds a file the
// tree no longer lists because a folder above it was folded: the deepest
// folder of its own section whose path leads to the file. It is -1 when none.
func enclosingChangeDirectory(rows []changeRow, path string, staged bool) int {
	best, depth := -1, -1
	for i, row := range rows {
		if !row.isDirectory() || row.staged != staged {
			continue
		}
		if strings.HasPrefix(path, row.directory+"/") && len(row.directory) > depth {
			best, depth = i, len(row.directory)
		}
	}
	return best
}

// changeDirectoryIndex is the row of the folder chosen: the one in its own
// section, since two sections can list the same folder, falling back to another
// section's. It is -1 when none lists it.
func changeDirectoryIndex(rows []changeRow, chosen changeRow) int {
	other := -1
	for i, row := range rows {
		if !row.isDirectory() || row.directory != chosen.directory {
			continue
		}
		if row.sideKey() == chosen.sideKey() {
			return i
		}
		if other == -1 {
			other = i
		}
	}
	return other
}

// firstChangeFile is the row of the first file in rows, -1 when there is none.
func firstChangeFile(rows []changeRow) int {
	for i, row := range rows {
		if row.isFile() {
			return i
		}
	}
	return -1
}

// changeRowIndex is the row showing path on the staged side when staged is
// true, and on the changes side otherwise, falling back to the other side. It
// is -1 when neither shows the path.
func changeRowIndex(rows []changeRow, path string, staged bool) int {
	other := -1
	for i, row := range rows {
		if !row.isFile() || row.file.Path != path {
			continue
		}
		if row.staged == staged {
			return i
		}
		if other == -1 {
			other = i
		}
	}
	return other
}

// changeKey keys a row of one section list: a section header, or a file and
// the side of the working tree it shows. The local index is enough for the
// header, since a list shows one section's rows only.
func changeKey(rows []changeRow, row int) any {
	if row < 0 || row >= len(rows) {
		return row
	}
	change := rows[row]
	if change.isHeader() {
		return "section:" + change.header
	}
	if change.isDirectory() {
		return "directory\x00" + change.directory + "\x00" + change.sideKey()
	}
	// A file that is both staged and changed shows in both sections.
	return change.file.Path + "\x00" + change.sideKey()
}

func changeLabel(rows []changeRow, row int) string {
	if row < 0 || row >= len(rows) {
		return ""
	}
	change := rows[row]
	if change.isHeader() {
		return change.header
	}
	if change.isDirectory() {
		if change.dirName != "" {
			return change.dirName
		}
		parts := strings.Split(change.directory, "/")
		return parts[len(parts)-1]
	}
	return change.file.Path
}

// changeSections is the flat Changes rows cut by section, with the index of
// each section's first file: -1 for a section the list does not have, such as
// the merge changes while nothing is conflicted.
type changeSections struct {
	merge, staged, changes []changeRow
	mergeBase              int
	stagedBase             int
	changesBase            int
	// Header counts include matching files hidden by folds.
	mergeCount, stagedCount, changesCount int
}

// splitChangeRows cuts the flat Changes rows into their sections. The rows are
// built header-first, so a header starts a section and the rows after it
// belong to it until the next header.
func splitChangeRows(rows []changeRow) changeSections {
	sections := changeSections{mergeBase: -1, stagedBase: -1, changesBase: -1}
	current := -1
	for i, row := range rows {
		if row.isHeader() {
			switch {
			case row.merge:
				sections.mergeBase, current = i+1, 0
				sections.mergeCount = row.count
			case row.staged:
				sections.stagedBase, current = i+1, 1
				sections.stagedCount = row.count
			default:
				sections.changesBase, current = i+1, 2
				sections.changesCount = row.count
			}
			continue
		}
		switch current {
		case 0:
			sections.merge = append(sections.merge, row)
		case 1:
			sections.staged = append(sections.staged, row)
		case 2:
			sections.changes = append(sections.changes, row)
		}
	}
	return sections
}

// filesView is the Changes section, as VS Code's Source Control view: the
// commit message and its buttons, the file filter, then the staged and
// unstaged files. Each section is its own list, so its header stays at the top
// while its files scroll under it, and the two are set apart by a gap.
func (a *app) filesView() {
	window := ui.Current()
	ui.Watch(uiRevision().Get, func(_, _ int) {
		a.syncChangesPane()
		a.requestReviewedFiles()
		a.seedMergeMessage()
	})
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		a.changesHeader()
		ui.Show(live(func() bool { return !a.canMutateGitWorkspace() && len(a.snapshot.Warnings) > 0 }), func() {
			warning := live(func() string { return strings.Join(a.snapshot.Warnings, "\n") })
			ui.Text(warning).Style(s.TextColor(s.Palette.Warning), s.MaxHeight(68)).Tooltip(warning)
		})
		// A stale workspace blocks every change, so the way out is here too.
		ui.Show(live(func() bool { return a.jjMode() && a.snapshot.JJStale }), func() {
			ui.Row().Children(func() {
				compactTextButton(navButton(tr("Update stale working copy"))).
					Disabled(liveBool(func() bool { return a.actionBusy })).OnClick(handler(a.offerJJUpdateStale))
			})
		})
		ui.Show(live(a.canMutateGitWorkspace), func() {
			a.identityWarningView()
			a.commitBox()
		})
		ui.Show(live(a.jjMode), a.jjCommitBox)
		a.changesFilter()
		ui.Show(live(func() bool { return a.review.mode }), a.reviewFilterRow)
		ui.Show(live(func() bool { return a.snapshot.OperationState != nil }), a.operationContextView, func() {
			ui.Show(live(func() bool { return hasConflictedFiles(a.snapshot.Files) }), a.conflictBanner)
		})
		type layout struct {
			empty, filtered                 bool
			hasMerge, hasStaged, hasChanges bool
			mergeOpen, stagedOpen, workOpen bool
			// undo names the change the empty list offers to take back,
			// whose record can arrive after the list is empty.
			undo string
		}
		ui.DynamicOn(live(func() layout {
			rows := a.changeSectionsOf(a.changeRows)
			undo := ""
			if record, ok := a.latestUndoableRecord(); ok && len(a.snapshot.Files) == 0 {
				undo = fmt.Sprintf("%s\x00%d", record.Summary, record.FinishedAt)
			}
			return layout{
				undo:     undo,
				empty:    len(a.snapshot.Files) == 0,
				filtered: rows.mergeCount+rows.stagedCount+rows.changesCount == 0,
				hasMerge: rows.mergeBase >= 0, hasStaged: len(rows.staged) > 0, hasChanges: len(rows.changes) > 0,
				mergeOpen: a.mergeExpanded, stagedOpen: a.stagedExpanded, workOpen: a.changesExpanded,
			}
		}), func(state layout) {
			switch {
			case state.empty:
				a.changesEmptyPane(ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
					ui.Icon(checkCircleIcon).Style(s.FontSize(26), s.TextColor(s.Palette.Success))
					ui.Text(tr("Working tree clean")).Style(s.TextColor(s.Palette.TextMuted))
					if record, ok := a.latestUndoableRecord(); ok && record.FinishedAt != 0 {
						remaining := undoHintWindow - time.Since(time.Unix(record.FinishedAt, 0))
						if remaining > 0 {
							shown := ui.NewSignal(true)
							ui.OnCleanup(safeEvent0(window.After(remaining+100*time.Millisecond, safeEvent0(func() { shown.Set(false) }))))
							ui.Show(shown, func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									pillBadge(tr("Ctrl+Z")).Style(s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))
									ui.Text(trf("Undo %s", record.Summary)).Style(s.SingleLine(true),
										s.TextColor(s.Palette.TextMuted), smallText(1)).Tooltip(record.Summary)
								})
							})
						}
					}
				})
			case state.filtered:
				a.emptyChangesFilterResult()
			default:
				a.changeSectionsBody(a.changeSectionsOf(a.changeRows))
			}
		})
	})
}

// syncChangesPane preserves the file or folder identity when filters, folds
// and snapshot updates change where it appears in the lists.
func (a *app) syncChangesPane() {
	chosen, hadChoice := a.selectedChange()
	if !hadChoice && a.detailHidden && a.detailPin != nil {
		// No row is chosen while the file's section is folded shut; opening it
		// again chooses the file once more.
		chosen, hadChoice = *a.detailPin, true
	}
	var folder changeRow
	if i := a.selectedFile; i >= 0 && i < len(a.changeRows) && a.changeRows[i].isDirectory() {
		folder = a.changeRows[i]
	}
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	hidden := false
	switch {
	case hadChoice:
		a.selectedFile = changeRowIndex(a.changeRows, chosen.file.Path, chosen.staged)
		if a.selectedFile < 0 {
			// A folder above it was folded. The folder stands for the file now,
			// and the detail pane keeps showing it (see detailChange).
			a.selectedFile = enclosingChangeDirectory(a.changeRows, chosen.file.Path, chosen.staged)
		}
		if a.selectedFile < 0 && a.stillChanged(chosen.file.Path) && a.filesHiddenByFold(chosen) {
			// Its whole section was folded shut. Folding is not choosing
			// another file, so the detail pane keeps the one it shows.
			hidden = true
		}
	case folder.isDirectory():
		a.selectedFile = changeDirectoryIndex(a.changeRows, folder)
	}
	a.detailHidden = hidden
	if !hidden && (a.selectedFile < 0 || a.selectedFile >= len(a.changeRows) || a.changeRows[a.selectedFile].isHeader()) {
		a.selectedFile = firstChangeFile(a.changeRows)
	}
	sections := a.changeSectionsOf(a.changeRows)
	a.mergeRows, a.stagedRows, a.changesRows = sections.merge, sections.staged, sections.changes
	a.mergeSelected = sectionSelection(a.selectedFile, sections.mergeBase, len(a.mergeRows))
	a.stagedSelected = sectionSelection(a.selectedFile, sections.stagedBase, len(a.stagedRows))
	a.changesSelected = sectionSelection(a.selectedFile, sections.changesBase, len(a.changesRows))
}

// undoHintWindow is how long after a change the empty list offers its Undo hint.
const undoHintWindow = time.Minute

// changeSectionsBody lays out the sections under the filter: the merge and
// staged lists above the changes, each with a line the user drags to give its
// side more room: one between the merge changes and the staged ones while a
// merge has conflicts, and one between them and the changes. A section with no
// file in it, or one folded shut, leaves the room to the changes: there is
// nothing above them to resize.
func (a *app) changeSectionsBody(sections changeSections) {
	if !a.canMutateGitWorkspace() {
		a.changesSectionView(true)
		return
	}
	mergeShown := len(sections.merge) > 0 && a.mergeExpanded
	stagedShown := len(sections.staged) > 0 && a.stagedExpanded
	// A sole expanded section is the workspace the user is actually using.
	// Give it all the room between the other sections' folded headers rather
	// than keeping empty split panes or capping its list at a handful of rows.
	sole := changeSectionChanges
	expanded := 0
	if mergeShown {
		sole, expanded = changeSectionMerge, expanded+1
	}
	if stagedShown {
		sole, expanded = changeSectionStaged, expanded+1
	} else if mergeShown && a.stagedExpanded {
		// An open but empty staged section still sits under the conflicts
		// with the line between them, so it counts as a second section.
		expanded++
	}
	if a.changesExpanded {
		sole, expanded = changeSectionChanges, expanded+1
	}
	host := ui.Column().Label(tr("Changes sections")).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(10))
	size := host.Size()
	window := ui.Current()
	host.Children(func() {
		if expanded == 1 {
			a.mergeSectionView(sections, sole == changeSectionMerge)
			a.stagedSectionView(sole == changeSectionStaged)
			a.changesSectionView(sole == changeSectionChanges)
			return
		}
		if !mergeShown && !stagedShown {
			a.mergeSectionView(sections, false)
			a.stagedSectionView(false)
			a.changesSectionView(a.changesExpanded)
			return
		}
		if !a.changesExpanded {
			// A folded Changes section leaves no empty pane at the bottom:
			// the conflicts, which are the work at hand, take the room first.
			if mergeShown && sections.mergeBase >= 0 {
				above := ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
				room := above.Size()
				above.Children(func() {
					a.mergeSectionSplit(sections, func() float32 { return room.Get().Height }, 12)
				})
			} else {
				a.mergeSectionView(sections, false)
				a.stagedSectionView(stagedShown)
			}
			a.changesSectionView(false)
			return
		}
		top := func() {
			if mergeShown && a.stagedExpanded {
				a.mergeSectionSplit(sections, live(func() float32 { return a.changesTopHeight }), 3)
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10)).Children(func() {
				a.mergeSectionView(sections, mergeShown)
				a.stagedSectionView(!mergeShown && stagedShown)
			})
		}
		var applied float32
		ui.Watch(live(func() float32 { return a.changesTopHeight }), func(value, _ float32) {
			if applied != 0 && value != applied {
				a.changesTopAuto = false
			}
		})
		// The automatic height follows the panel and the files: this body is
		// kept while only the number of files in a section changes.
		type fit struct {
			height                 float32
			merge, staged, changes int
		}
		ui.Watch(live(func() fit {
			return fit{size.Get().Height, len(a.mergeRows), len(a.stagedRows), len(a.changesRows)}
		}), func(now, _ fit) {
			theme := ui.Untrack(window.Theme)
			limit, known := changeTopLimit(theme, now.height, now.changes, a.listRowHeight())
			next := a.changesTopHeight
			if a.changesTopAuto {
				next = changeTopHeight(theme, a.changeSectionsOf(a.changeRows), a.mergeExpanded, a.stagedExpanded, a.listRowHeight())
			}
			if known {
				next = min(next, limit)
			}
			applied = next
			if a.changesTopHeight != next {
				a.changesTopHeight = next
				redraw()
			}
		})
		paneSplitVertical(&a.changesTopHeight, top, func() { a.changesSectionView(true) })
	})
}

// mergeSectionSplit puts the merge changes above the staged ones with a line
// between them, so each keeps its own height and scrolls on its own. The line
// is only there while a merge has conflicts to show.
//
// maxRows is how many conflicts the section shows before it scrolls: a folded
// Changes section leaves the room, so the conflicts take more of it.
func (a *app) mergeSectionSplit(sections changeSections, available func() float32, maxRows int) {
	window := ui.Current()
	// The staged section keeps its header and, while it is open, its first
	// row or the line shown in place of files: the line stops above them
	// whether it sits at its automatic height or where the user dragged it.
	stagedMin := changeSectionHeight(ui.Untrack(window.Theme), min(len(sections.staged), 1), 1, a.stagedExpanded, a.listRowHeight())
	var applied float32
	type room struct {
		available, height float32
		conflicts         int
	}
	ui.Watch(live(func() room { return room{available(), a.mergeHeight, len(a.mergeRows)} }), func(now, was room) {
		if applied != 0 && now.height != applied && now.height != was.height {
			a.mergeAuto = false
		}
		next := now.height
		if a.mergeAuto {
			next = changeSectionHeight(ui.Untrack(window.Theme), now.conflicts, maxRows, a.mergeExpanded, a.listRowHeight())
		}
		if now.available > 0 {
			next = min(next, max(changeHeaderHeight, now.available-changeDividerHeight-stagedMin))
		}
		applied = next
		if a.mergeHeight != next {
			a.mergeHeight = next
			redraw()
		}
	})
	paneSplitVertical(&a.mergeHeight, func() {
		a.mergeSectionView(sections, true)
	}, func() {
		a.stagedSectionView(true)
	})
}

// mergeSectionView is the merge changes section, when the branch has one: it
// is only there while files are conflicted.
func (a *app) mergeSectionView(sections changeSections, fill bool) {
	if sections.mergeBase >= 0 {
		a.changeSectionView("Merge Changes", conflictIcon, &a.mergeList, a.mergeExpanded, changeSectionMerge, fill)
	}
}

// stagedSectionView is the staged changes section, which always shows its
// header even with no file.
func (a *app) stagedSectionView(fill bool) {
	a.changeSectionView("Staged Changes", nil, &a.stagedList, a.stagedExpanded, changeSectionStaged, fill)
}

// changesSectionView is the changes section, which always shows its header
// even with no file.
func (a *app) changesSectionView(fill bool) {
	a.changeSectionView("Changes", nil, &a.fileList, a.changesExpanded, changeSectionChanges, fill)
}

// changeHeaderHeight is the room a section header takes: its title, badge and
// actions, with the padding around them.
const changeHeaderHeight float32 = 34

// changeSectionGap is the room between a section's header and its list, as
// the column that holds them lays it out.
const changeSectionGap float32 = 4

// changeSectionOf is the section a row is listed in.
func changeSectionOf(change changeRow) changeSection {
	switch {
	case change.merge:
		return changeSectionMerge
	case change.staged:
		return changeSectionStaged
	}
	return changeSectionChanges
}

// changeRowGap is the space between a section's rows, so the fill of the
// chosen row and of the hovered one next to it stay apart.
const changeRowGap = batchRowGap

// changeDividerHeight is the room a line between two of the changes sections
// takes: one DIP, as the split lays it out.
const changeDividerHeight float32 = 1

// changeChangesMinHeight is the least room the Changes section keeps in the
// panel: its header and the placeholder when it has no file, or its first two
// files when it has some. The sections above it stop growing there, so the
// changes always have a list of their own to scroll rather than being
// squeezed out by a long merge or staged list.
func changeChangesMinHeight(theme *ui.Theme, files int, row float32) float32 {
	if files == 0 {
		// The empty line is a text with padding around it; the text's height
		// follows the theme's font size.
		return changeHeaderHeight + changeSectionGap + theme.Rem(1.4) + 8
	}
	return changeHeaderHeight + 2*row + changeRowGap + 6
}

// changeTopLimit is the tallest the merge and staged sections may be above
// the changes in a panel of the given height, and whether the height is known
// yet: the first frame has no panel to measure.
func changeTopLimit(theme *ui.Theme, panel float32, changes int, row float32) (float32, bool) {
	if panel <= 0 {
		return 0, false
	}
	limit := panel - changeChangesMinHeight(theme, changes, row) - changeDividerHeight
	if limit < 0 {
		limit = 0
	}
	return limit, true
}

// changeSectionHeight is the room one section above the changes asks for: its
// header, the gap under it, and its files up to capRows of them, or the line
// it shows in place of files when it has none and is open.
func changeSectionHeight(theme *ui.Theme, files, capRows int, open bool, row float32) float32 {
	if !open {
		return changeHeaderHeight
	}
	height := changeHeaderHeight + changeSectionGap
	if files == 0 {
		// The empty line is a text with padding around it; the text's height
		// follows the theme's font size.
		return height + theme.Rem(1.4) + 8
	}
	shown := float32(min(files, capRows))
	return height + shown*row + max(shown-1, 0)*changeRowGap
}

// changeTopHeight is the room the merge and staged sections take when the
// line has not been dragged: their headers, the line between them, and their
// files, capped as the sections showed before they could be resized. The
// heights add up to whole rows, so no section is sized to less than the rows
// it draws.
func changeTopHeight(theme *ui.Theme, sections changeSections, mergeOpen, stagedOpen bool, row float32) float32 {
	// With no change left to share the panel, the staged files take the room
	// the (empty) changes section would only fill with a placeholder; the
	// caller's limit still keeps the changes header in view.
	stagedCap := 5
	if len(sections.changes) == 0 {
		stagedCap = len(sections.staged)
	}
	height := changeSectionHeight(theme, len(sections.staged), stagedCap, stagedOpen, row)
	if len(sections.merge) > 0 {
		height += changeDividerHeight + changeSectionHeight(theme, len(sections.merge), 3, mergeOpen, row)
	}
	return height
}

// changeSection is which part of the Changes list a section shows, which
// decides its height and the actions its header offers.
type changeSection int

const (
	changeSectionMerge changeSection = iota
	changeSectionStaged
	changeSectionChanges
)

// sectionSelection is the chosen file's index within a section starting at
// base and holding count files, or -1 when the choice is outside it.
func sectionSelection(selected, base, count int) int {
	if base < 0 || selected < base || selected >= base+count {
		return -1
	}
	return selected - base
}

// changeSectionView is one collapsible section of the Changes panel: a header
// that never scrolls, then its files in a list of their own. A section that
// fills takes the room its pane gives it, and its list scrolls under its
// header; one that does not takes the height of its rows, up to a limit.
func (a *app) changeSectionView(title string, icon *ui.SVG, state *listState, expanded bool, section changeSection, fill bool) {
	current := func() ([]changeRow, int, int) { return a.changeSectionRows(state) }
	items := func() []changeRow {
		rows, _, _ := current()
		return rows
	}
	state.Chosen = func(index int) {
		rows, base, _ := current()
		if index < 0 || index >= len(rows) {
			return
		}
		a.selectedFile = base + index
		a.syncChangesPane()
	}
	column := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(changeSectionGap))
	if fill {
		column.Style(s.Grow(1), s.MinHeight(0))
	}
	column.Children(func() {
		a.changeHeaderRow(title, icon, func() int { _, _, count := current(); return count }, expanded, section)
		if !expanded {
			return
		}
		ui.Show(live(func() bool { return len(items()) != 0 }), func() {
			list := a.keyboardList(state, items, func(change changeRow) changeRow { return change }, func(change changeRow, row ui.ListRow) {
				a.changeFileRow(row, change, state, func() treeGuideLayout {
					rows, _, _ := current()
					if len(rows) == 0 {
						return nil
					}
					return a.changeGuides(section, rows)
				})
			}).RowHeight(a.listRowHeight())
			ui.Watch(live(a.listRowHeight), func(height, _ float32) { list.RowHeight(height) })
			list.Style(restyled(func(*ui.Theme) s.Attr {
				return s.Of(s.Gap(changeRowGap))
			}))
			if fill {
				list.Style(s.Grow(1), s.MinHeight(0))
			} else {
				limit := 5
				if section == changeSectionMerge {
					limit = 3
				}
				list.Style(s.Dynamic(func() s.Attr {
					trackUI()
					shown := float32(min(len(items()), limit))
					return s.Height(shown*a.listRowHeight() + max(shown-1, 0)*changeRowGap)
				}))
			}
		}, func() {
			empty := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center))
			if fill {
				empty.Style(s.Grow(1))
			}
			empty.Children(func() {
				ui.Text(tr("No files here")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(4, 8))
			})
		})
	})
}

// changeSectionsOf is splitChangeRows for the rows the frame is drawing. The
// cut copies every row, so while the rows are the cached slice it is kept: the
// sections then keep their backing arrays, which changeGuides relies on too.
func (a *app) changeSectionsOf(rows []changeRow) changeSections {
	memo := &a.changeSectionsMemo
	if len(rows) > 0 && memo.first == &rows[0] && memo.length == len(rows) {
		return memo.sections
	}
	sections := splitChangeRows(rows)
	if len(rows) > 0 {
		*memo = changeSectionsMemo{first: &rows[0], length: len(rows), sections: sections}
	}
	return sections
}

type changeSectionsMemo struct {
	first    *changeRow
	length   int
	sections changeSections
}

// changeGuides is the tree guide layout of one section's rows. The rows are
// the cached slice of changeRowsFrom, so their backing array says whether they
// are the ones the layout was last built for.
func (a *app) changeGuides(section changeSection, rows []changeRow) treeGuideLayout {
	memo := &a.changeGuidesMemo[section]
	if memo.first == &rows[0] && memo.length == len(rows) {
		return memo.guides
	}
	treeRows := make([]fileTreeRow, len(rows))
	for index, change := range rows {
		treeRows[index] = change.fileTreeRow()
	}
	*memo = changeGuidesMemo{first: &rows[0], length: len(rows), guides: treeGuideGroups(treeRows)}
	return memo.guides
}

type changeGuidesMemo struct {
	first  *changeRow
	length int
	guides treeGuideLayout
}

// conflictBanner explains an interrupted operation that left conflicts, so
// the resolution actions are findable before Continue can run.
func (a *app) conflictBanner() {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(s.Palette.Danger.Alpha(0.12)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.5)), cockpitRadius(0)).Label(tr("Operation context")).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(8, 10)).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Danger))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(live(func() string {
					count := conflictedFileCount(a.snapshot.Files)
					return trf("%d file%s with conflicts", count, plural(count))
				})).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
				ui.Text(live(a.operationGuidance)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true)).
					Tooltip(tr("Continue stays disabled until every conflict is staged"))
			})
			ui.Show(live(func() bool { return a.snapshot.Operation != "" }), func() {
				pillBadge(live(func() string { return strings.ToUpper(a.snapshot.Operation) }))
			})
		})
		ui.Show(live(func() bool { return a.snapshot.Operation != "" }), a.operationControls)
	})
}

func plural(n int) string {
	return pluralS(n)
}

// changesHeader is the panel's title row: the count of changed files, then
// the actions of the whole section as flat icons that show their face on
// hover, as VS Code's Source Control view shows them.
func (a *app) changesHeader() {
	busy := live(func() bool { return a.actionBusy || a.session == nil })
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		ui.Icon(changesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		ui.Text(tr("Changes")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
		ui.Show(live(func() bool { return len(a.snapshot.Files) > 0 }), func() {
			count := func() int { return len(a.snapshot.Files) }
			pillBadge(live(func() string {
				if shown := a.shownChangeFiles(); a.changesNarrowed() && shown != count() {
					return fmt.Sprintf("%d / %d", shown, count())
				}
				return fmt.Sprint(count())
			})).Tooltip(live(func() string {
				if shown := a.shownChangeFiles(); a.changesNarrowed() && shown != count() {
					return trf("%d of %d changed files match the search or filters", shown, count())
				}
				return trf("%d changed files", count())
			}))
		})
		a.fileMutationIndicator()
		a.changesHeaderActions(busy)
	})
}

// changesHeaderActions are the buttons of the Changes title row. Its "⋯" menu
// is always there, and takes in the buttons a narrow list has no room for.
func (a *app) changesHeaderActions(busy func() bool) {
	stashBusy := func() bool { return a.actionBusy || len(a.snapshot.Files) == 0 }
	patch := buttonAction("Apply patch", "Preview and apply a patch or diff file (Ctrl+I)", importIcon, 15, 5, 5, busy, a.beginPatchImport)
	patch.show, patch.menu = a.canMutateGitWorkspace, nil // the menu has it already
	stash := buttonAction("Stash changes", "Stash the working tree", stashIcon, 15, 5, 2, stashBusy, a.openStashForm)
	stash.show = a.canMutateGitWorkspace
	headerActions([]headerAction{
		refreshAction(a.repositoryRefresh("Refresh changes", "Read the changes again (F5)"), 1),
		{
			rank: 4,
			button: func() {
				ui.DynamicOn(live(func() bool { return a.fileTreeMode }), func(tree bool) {
					label, tip := "Show files as tree", "Group files by directory"
					if tree {
						label, tip = "Show files as a flat list", "Show every full file path"
					}
					flatToggleIconButton(label, tip, folderIcon, 15, 5, func() bool { return tree },
						func() { a.fileTreeMode = !tree })
				})
			},
			menu: menuToggle("Show files as tree", func() { a.fileTreeMode = !a.fileTreeMode }),
			on:   func() bool { return a.fileTreeMode },
			icon: folderIcon,
		},
		{rank: 6, button: a.safetyJournalHeaderButton, menu: func(m *ui.Menu) *ui.MenuItem {
			return m.Submenu(tr("Safety journal"), a.safetyJournalMenu)
		}, icon: softResetIcon},
		{
			rank: 3,
			button: func() {
				flatToggleIconButton("Review mode", "Show review progress and mark files reviewed", markReviewedIcon, 15, 5,
					live(func() bool { return a.review.mode }), a.toggleReviewMode)
			},
			menu: menuToggle("Review mode", a.toggleReviewMode),
			on:   func() bool { return a.review.mode },
			icon: markReviewedIcon,
		},
		patch,
		stash,
	}, a.changesMoreMenu, func() { paneCollapseButton(&a.filePaneCollapsed, "Collapse file list") })
}

func (a *app) changesMoreMenu(menu *ui.Menu) {
	if a.canMutateGitWorkspace() {
		menu.Item(tr("Undo the latest eligible Git operation")).Shortcut(ui.Ctrl, ui.KeyZ).
			Disabled(a.actionBusy || a.session == nil).OnClick(handler(a.confirmUndo))
		menu.Separator()
		menu.Submenu(tr("Commit"), a.changesCommitMenu)
		menu.Submenu(tr("Stash"), a.changesStashMenu)
		menu.Submenu(tr("Patches and downloads"), a.changesPatchMenu)
		menu.Item(tr(rememberResolutionsLabel + "…")).Disabled(a.actionBusy || a.session == nil).
			OnClick(handler(a.openRememberResolutions))
		menu.Separator()
		menu.Submenu(tr("Clean up and discard"), a.changesDiscardMenu)
		menu.Separator()
	}
	menu.Submenu(tr("Sections and files"), a.changesViewMenu)
}

func (a *app) changesCommitMenu(menu *ui.Menu) {
	stashUnavailable := a.actionBusy || !hasStagedFiles(a.snapshot.Files)
	menu.Item(tr("Commit with a description")).Disabled(stashUnavailable).
		OnClick(handler(func() { a.openCommitForm(false) }))
	menu.Item(tr("Commit (amend last)")).Disabled(!a.canCommit()).OnClick(handler(func() {
		a.beginAmendLastCommit()
	}))
	menu.Item(tr("Commit without hooks")).Tooltip(tr("Commit the staged changes without running the pre-commit and commit-msg hooks")).
		Disabled(!a.canCommit()).OnClick(handler(a.beginCommitWithoutHooks))
	menu.Separator()
	menu.Item(tr("Absorb staged changes")).Tooltip(tr("Put each staged change into the commit that last touched those lines, after a preview")).
		Disabled(stashUnavailable).OnClick(handler(a.openAbsorb))
	menu.Item(tr(commitSplitLabel)).Tooltip(tr(commitSplitDetail)).
		Disabled(!a.canSplitCommit()).OnClick(handler(a.openCommitSplit))
}

func (a *app) changesStashMenu(menu *ui.Menu) {
	stashUnavailable := a.actionBusy || !hasStagedFiles(a.snapshot.Files)
	menu.Item(tr("Stash unstaged changes")).Tooltip(tr("Stash the unstaged changes of tracked files, leaving the staged ones in the index")).
		Disabled(stashUnavailable || !hasUnstagedFiles(a.snapshot.Files)).OnClick(handler(a.stashUnstagedChanges))
	menu.Item(tr("Stash staged changes")).Tooltip(tr("Stash the staged files, leaving the rest in the tree")).
		Disabled(stashUnavailable).OnClick(handler(a.stashStagedChanges))
	menu.Item(tr("Stash and keep staged changes")).Tooltip(tr("Stash the changes but leave the staged ones in the index and the working tree")).
		Disabled(stashUnavailable).OnClick(handler(a.stashKeepingStaged))
}

func (a *app) changesPatchMenu(menu *ui.Menu) {
	busy := a.actionBusy || a.session == nil
	menu.Item(tr("Apply patch")).Disabled(busy).OnClick(handler(a.beginPatchImport))
	menu.Item(tr("Apply mailbox patch")).Disabled(busy).OnClick(handler(a.beginMailboxPatchImport))
	a.downloadMenu(menu)
}

// changesDiscardMenu holds everything that throws work away, apart from the
// entries used every day.
func (a *app) changesDiscardMenu(menu *ui.Menu) {
	busy := a.actionBusy || a.session == nil
	menu.Item(tr("Discard unstaged changes")).Disabled(busy).OnClick(handler(a.confirmDiscardUnstaged))
	menu.Item(tr("Remove untracked files")).Disabled(busy).OnClick(handler(func() { a.confirmCleanWorktree(false) }))
	menu.Item(tr("Remove untracked and ignored files")).Disabled(busy).OnClick(handler(func() { a.confirmCleanWorktree(true) }))
	menu.Separator()
	// For files another user owns, such as ones a container created.
	noSudo := !a.sudoMenuAvailable()
	menu.Item(tr("Remove untracked files (sudo)")).Tooltip(tr("Remove untracked files that belong to another user, asking for your password")).
		Disabled(noSudo).OnClick(handler(func() { a.openSudoRun([]string{"clean", "-fd"}) }))
	menu.Item(tr("Remove untracked and ignored files (sudo)")).Tooltip(tr("Remove untracked and ignored files that belong to another user, asking for your password")).
		Disabled(noSudo).OnClick(handler(func() { a.openSudoRun([]string{"clean", "-fdx"}) }))
	menu.Item(tr("Discard unstaged changes (sudo)")).Tooltip(tr("Discard unstaged changes in files that belong to another user, asking for your password")).
		Disabled(noSudo).OnClick(handler(func() { a.openSudoRun([]string{"restore", "--", "."}) }))
	menu.Item(tr("Hard reset to HEAD (sudo)")).Tooltip(tr("Reset the tracked files to HEAD, including files that belong to another user, asking for your password")).
		Disabled(noSudo).OnClick(handler(func() { a.openSudoRun([]string{"reset", "--hard", "HEAD"}) }))
}

func (a *app) changesViewMenu(menu *ui.Menu) {
	menu.Item(tr("Expand all sections")).OnClick(handler(func() {
		a.mergeExpanded, a.stagedExpanded, a.changesExpanded = true, true, true
	}))
	menu.Item(tr("Collapse all sections")).OnClick(handler(func() {
		a.mergeExpanded, a.stagedExpanded, a.changesExpanded = false, false, false
	}))
	menu.Separator()
	a.fileTreeMenuItems(menu, changeFilePaths(a.snapshot.Files), fileTreeMergeScope, fileTreeStagedScope, fileTreeChangesScope)
}

// commitBox keeps the commit message and action on one line. The destination
// branch stays in the input tooltip instead of spending a second row on text.
func (a *app) commitBox() {
	ui.Row().Style(s.Align(s.Center), s.Padding(8), s.Gap(8), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(2),
		s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4), s.Padding(0, 4, 0, 10),
			s.Height(34), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			cockpitRadius(0), s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
			input := ui.TextInputBase(bind(&a.commitSummary)).Placeholder(tr("Commit message"))
			input.OnKey(safeEventBool(a.commitKeyFromText))
			recordedField(input.Element).Label(tr("Commit message")).Tooltip(live(func() string {
				branch := a.snapshot.Branch
				if branch == "" {
					branch = "HEAD"
				}
				return trf("Commits on '%s'", branch)
			})).Style(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.Height(30))
			flatIconButton("Write a longer commit message", "Open the commit form with a description", expandIcon, 14, 5,
				live(func() bool { return a.actionBusy }), func() { a.openCommitForm(false) })
		})
		navPrimaryButton(tr("Commit")).Style(s.NoShrink(true)).Disabled(live(func() bool { return !a.canCommit() })).
			Tooltip(live(func() string {
				if a.commitBlockedByOperation() {
					return trf("A %s is in progress. Use Continue above: it makes the commit for you.", a.snapshot.Operation)
				}
				return tr("Commit the staged changes")
			})).OnClick(handler(a.beginCommit))
	})
}

// commitKeyFromText commits from the message field. The page's keys are off while
// a field takes text, which would leave this one dead just where it is wanted.
func (a *app) commitKeyFromText(event ui.KeyEvent) bool {
	if a.settings.DisableShortcuts || event.Mods&(ui.Ctrl|ui.Alt|ui.Cmd) == 0 {
		return false // a plain key types
	}
	const id = "git/Changes/Commit the staged changes"
	for _, b := range a.keysOf(id) {
		if b.mods != event.Mods || b.key != event.Key {
			continue
		}
		if !event.Repeat {
			definition := shortcutDefinition{id: id, chord: boundKeyLabel(b), label: tr("Commit the staged changes")}
			handler(func() { a.invokeShortcut(definition, shortcutCallback(a.beginCommit)) })()
		}
		return true
	}
	return false
}

// canCommit reports whether there is a message and staged files to commit.
func (a *app) canCommit() bool {
	if !a.canMutateGitWorkspace() {
		return false
	}
	// A merge with conflicts left cannot be committed, whatever else is staged:
	// Git refuses, so the button says so up front.
	if a.mergeInProgress() && hasConflictedFiles(a.snapshot.Files) {
		return false
	}
	return !a.actionBusy && !a.commitBlockedByOperation() && strings.TrimSpace(a.commitSummary) != "" &&
		(hasStagedFiles(a.snapshot.Files) || a.mergeCommitReady())
}

// changesFilter is the quick file search and the untracked files toggle.
func (a *app) changesFilter() {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			field := searchField(bind(&a.fileSearch))
			field.Placeholder(tr("Search files"))
			a.sectionSearch[sectionChanges] = recordedField(field.Element).Label(tr("Search files")).Style(s.Grow(1), s.MinWidth(0))
			a.searchNavigationButtons(live(func() bool { return strings.TrimSpace(a.fileSearch) != "" }))
			a.changesFilterPopover()
		})
		filterBadgeRow(a.changesFilterParts, func() {
			clearFilterButton("Clear every filter and show all files", a.clearChangesFileFilters)
		})
	})
}

// reviewFilterRow holds review progress and traversal outside the crowded
// panel header. Its filter is content-current, not a second staging filter.
func (a *app) reviewFilterRow() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(live(func() string {
			reviewed, total := a.reviewProgress()
			return trf("%d/%d reviewed", reviewed, total)
		})).Style(smallText(1), s.TextColor(s.Palette.TextMuted)).
			Tooltip(tr(reviewLocalStatusMessage) + " " + tr("Changed content automatically becomes unreviewed"))
		ui.Spacer()
		flatIconButton("Next unreviewed", "Go to the next unreviewed file (Shift+R)", chevronDownIcon, 14, 4,
			live(func() bool { return !a.hasUnreviewedFiles() }), a.selectNextUnreviewed)
	})
}

// changeHeaderRoomyWidth is the width a section header needs to show the count of
// the chosen files beside the batch menu.
const changeHeaderRoomyWidth = float32(320)

// changeHeaderRow keeps the section chevron, title, file count and actions
// visible while the list scrolls.
func (a *app) changeHeaderRow(title string, icon *ui.SVG, count func() int, open bool, section changeSection) {
	arrow, label := chevronDownIcon, trf("Collapse %s", tr(title))
	if !open {
		arrow, label = chevronRightIcon, trf("Expand %s", tr(title))
	}
	header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.NoShrink(true),
		s.Align(s.Center), s.Background(s.Palette.Surface), cockpitRadius(0))
	header.Children(func() {
		navButtonBase().Label(label).Tooltip(label).Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center),
			s.Padding(5, 8)).OnClick(handler(func() {
			switch section {
			case changeSectionMerge:
				a.mergeExpanded = !a.mergeExpanded
			case changeSectionStaged:
				a.stagedExpanded = !a.stagedExpanded
			default:
				a.changesExpanded = !a.changesExpanded
			}
		})).Children(func() {
			ui.Icon(arrow).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			// Only Merge Changes has an icon: a warning that stands out.
			if icon != nil {
				ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.Danger))
			}
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
			// The count of files sits by the title, and makes way for the count
			// of checked ones.
			ui.Show(live(func() bool {
				return section == changeSectionMerge || !a.changeBatchOf(section == changeSectionStaged).mode
			}), func() {
				pillBadge(live(func() string { return fmt.Sprint(count()) })).Style(s.NoShrink(true))
			})
			ui.Spacer()
		})
		if section == changeSectionMerge {
			return
		}
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(5, 8, 5, 0)).Children(func() {
			staged := section == changeSectionStaged
			size := header.Size()
			ui.DynamicOn(func() bool {
				width := size.Get().Width
				return width <= 0 || width >= changeHeaderRoomyWidth
			}, func(roomy bool) { a.changeSelectionControls(staged, roomy) })
			// The section's own actions make way for the batch's.
			ui.Show(live(func() bool { return !a.changeBatchOf(staged).mode }), func() {
				if staged {
					a.stagedChangesActions()
				} else {
					a.workingTreeChangesActions(count)
				}
			})
		})
	})
}

func (a *app) stagedChangesActions() {
	a.flatActionButton("Stash staged changes", "Stash the staged files, leaving the rest in the tree", stashIcon, 14, 4,
		live(func() bool { return a.actionBusy || !hasStagedFiles(a.snapshot.Files) }), a.stashStagedChanges)
	type presentation struct{ narrowed, recovery bool }
	ui.DynamicOn(live(func() presentation {
		_, narrowed := a.shownSectionFiles(true)
		return presentation{narrowed, a.hasRestorableFileRecovery()}
	}), func(view presentation) {
		label, tip := "Unstage all changes", "Unstage every file"
		if view.narrowed {
			label, tip = "Unstage matching changes", "Unstage the files this filter shows"
		}
		if view.recovery {
			tip = "Restore resolved conflicts individually before unstaging all files"
		}
		a.flatActionButton(label, tip, unstageIcon, 14, 4,
			live(func() bool { return a.actionBusy || !hasStagedFiles(a.snapshot.Files) || view.recovery }), a.unstageAllShown)
	})
}

// discardAllButton discards every change, or those a filter shows.
func (a *app) discardAllButton(count func() int) {
	ui.DynamicOn(live(a.changesNarrowed), func(narrowed bool) {
		label, tip := "Discard all changes", "Discard every change"
		if narrowed {
			label, tip = "Discard matching changes", "Discard the files this filter shows"
		}
		a.flatActionButton(label, tip, undoIcon, 14, 4,
			live(func() bool { return a.actionBusy || count() == 0 }), a.confirmDiscardAllChanges)
	})
}

func (a *app) workingTreeChangesActions(count func() int) {
	if a.jjMode() {
		flatIconButton("New change on top", "New change on top", plusIcon, 14, 4, func() bool { return a.actionBusy || a.jjDraft.head != "" }, func() {
			a.offerJJAction("New change on top", "@ "+shortJJHead(a.snapshot), repository.JJAction{Kind: repository.JJNew, Target: a.snapshot.HeadHash})
		})
		a.discardAllButton(count)
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	// Discard comes first and Stage all last, so the common action is the one
	// at the edge, out of the way of the destructive one.
	a.discardAllButton(count)
	ui.DynamicOn(live(func() bool {
		_, narrowed := a.shownSectionFiles(false)
		return narrowed
	}), func(narrowed bool) {
		label, tip := "Stage all changes", "Stage every change"
		if narrowed {
			label, tip = "Stage matching changes", "Stage the files this filter shows"
		}
		a.flatActionButton(label, tip, stageIcon, 14, 4,
			live(func() bool { return a.actionBusy || !hasUnstagedFiles(a.snapshot.Files) }), a.stageAllShown)
	})
}

// changeFileRow is one changed file: its path, the icons that stage, unstage
// or discard it, and its status at the row's end. A conflicted file offers a
// side instead, and staging it marks it resolved. A click on the row opens its
// diff.
func (a *app) changeFileRow(row ui.ListRow, change changeRow, state *listState, guides treeGuideSource) {
	item := change.fileTreeRow()
	choose := func() { state.chooseRow(row.Index()) }
	services := currentServices()
	if change.isDirectory() {
		ui.DynamicOn(row.Selected, func(selected bool) {
			directory := a.fileTreeDirectoryRow(change.treeScope(), item, selected, func() {
				choose()
				a.resetFileDiff()
			})
			// As low as the file rows, which the list gives one height.
			directory.Style(s.Dynamic(func() s.Attr {
				trackUI()
				return s.Height(a.listRowHeight())
			}), s.Padding(0, 8, 0, float32(8+treeIndentStep*item.depth)))
			guides.decorateSpaced(directory, item, row, func() float32 { return changeRowGap })
			directory.ObserveInput(a.rightClickChooses(handler(func() {
				choose()
				a.resetFileDiff()
			})))
		})
		// A folder has a menu of its own: without one the click falls to the
		// list, which opens the menu of whatever file was chosen before.
		row.Element().PopoverMenu(safeEvent(func(menu *ui.Menu) {
			a.changeDirectoryMenu(menu, change.treeScope(), item.path, services)
		}))
		return
	}
	file := change.file
	window := ui.Current()
	element := ui.Row().Label(file.Path).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Dynamic(func() s.Attr {
		trackUI()
		return s.MinHeight(a.listRowHeight())
	}),
		themed(func(theme *ui.Theme) s.Attr {
			return s.Padding(1, 8+scrollbarGutter(theme), 1, float32(8+16*change.depth))
		}))
	guides.decorateSpaced(element, item, row, func() float32 { return changeRowGap })
	tintChecked(row, func() bool {
		batch := a.changeBatchOf(change.staged)
		return changeCheckable(change) && batch.mode && batch.paths[file.Path]
	})
	hover := ui.NewSignal(false)
	element.OnHover(safeEvent(func(in bool) { hover.Set(in) }))
	element.Children(func() {
		a.changeSelectionCheckbox(change)
		fileTypeMark(file.Path, 13, row.Selected)
		secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			// A renamed file shows where it came from beside its name, on the
			// same line: the list gives every row one height, so a second line
			// would be cut off.
			ui.DynamicOn(live(func() bool { return a.fileTreeMode }), func(tree bool) {
				directory := path.Dir(file.Path)
				beside := ""
				switch {
				case file.PreviousPath != "":
					beside = trf("from %s", file.PreviousPath)
				case !tree && directory != ".":
					beside = directory
				}
				if beside == "" {
					ui.Text(displayPathFor(tree, file.Path)).Style(s.SingleLine(true)).Tooltip(file.Path)
					return
				}
				name := displayPathFor(tree, file.Path)
				if !tree {
					name = path.Base(file.Path)
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					ui.Text(name).Style(s.SingleLine(true), s.NoShrink(true)).Tooltip(file.Path)
					ui.Text(beside).Style(secondary, s.SingleLine(true), smallText(1)).Tooltip(beside)
				})
			})
		})
		a.changeFileReviewControls(row, file)
		reveal := func() bool { return hover.Get() || row.Selected() }
		if file.HasMergeConflicts {
			ui.Show(reveal, func() {
				listRowActions(func() {
					listRowButton(trf("Use current %s", file.Path), a.conflictWord("Resolve with the current side"), useCurrentIcon,
						row.Selected, false, func() { a.resolveConflictFile(file, true) })
					listRowButton(trf("Use incoming %s", file.Path), a.conflictWord("Resolve with the incoming side"), useIncomingIcon,
						row.Selected, false, func() { a.resolveConflictFile(file, false) })
					listRowButton(trf("Mark resolved %s", file.Path), "Mark resolved by staging the file as it is", commitIcon,
						row.Selected, false, func() { a.beginStageFile(file, true) })
				})
			}, func() {
				pillBadge(tr("Conflict")).Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
			})
		} else if file.JJConflict {
			pillBadge(tr("Conflict")).Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
		} else {
			size := element.Size()
			ui.Show(live(func() bool {
				width := size.Get().Width
				return !a.snapshot.FileStatsDeferred && (width == 0 || width >= changeRowStatsMinWidth)
			}), func() {
				ui.DynamicOn(row.Selected, func(selected bool) {
					ui.DynamicOn(live(func() [2]int {
						trackUI()
						added, deleted := a.lineCounts(file)
						return [2]int{added, deleted}
					}), func(counts [2]int) {
						fileDiffStatCounts(file.Path, counts[0], counts[1], selected)
					})
				})
			})
			ui.Show(reveal, func() { listRowActions(func() { a.changeFileRowButtons(row, change) }) })
		}
		statusSlot(changeStatusLetter(change), s.Dynamic(func() s.Attr {
			if row.Selected() {
				// Keeps its kind's colour on the chosen row, in a shade that reads
				// on the highlight, as the +/- counts beside it do.
				return statusOnHighlight(file)
			}
			return s.TextColor(statusColor(window.Theme(), file))
		}))
	})
	element.OnClick(handler(func() {
		choose()
		state.Focus()
		if changeCheckable(change) && a.changeBatchOf(change.staged).mode && !a.actionBusy {
			a.toggleChangeForBatch(change.staged, file.Path)
		}
	}))
	a.keepDiffTabOnDoubleClick(element, file.Path, a.rightClickChooses(handler(choose)))
	if card := a.onCard; card != nil {
		onMiddleClick(nil, func() { choose(); card.shell.openCardTab() }, element)
	}
	row.Element().PopoverMenu(safeEvent(func(menu *ui.Menu) {
		_, base, _ := a.changeSectionRows(state)
		a.fileRowMenu(menu, base+row.Index(), services)
	}))
}

func (a *app) changeDirectoryMenu(m *ui.Menu, scope, directory string, services uiServices) {
	toggle := tr("Collapse directory")
	if a.fileTreeCollapsed[fileTreeCollapseKey(scope, directory)] {
		toggle = tr("Expand directory")
	}
	m.Item(toggle).OnClick(handler(func() { a.toggleFileTreeDirectory(scope, directory) }))
	m.Separator()
	row := changeRow{directory: directory, staged: scope == fileTreeStagedScope, merge: scope == fileTreeMergeScope}
	if files := a.directoryFiles(row); len(files) > 0 && a.canMutateGitWorkspace() {
		stage := !row.staged
		label := tr("Unstage folder")
		if stage {
			label = tr("Stage folder")
		}
		m.Item(label).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).
			OnClick(handler(func() { a.beginBatchStage(files, stage) }))
		if stage {
			m.Item(tr("Discard folder")).Shortcut(a.menuKey("Changes", 0, ui.KeyD)).Disabled(a.actionBusy).
				OnClick(handler(func() { a.confirmBatchDiscard(files) }))
		}
		m.Separator()
	}
	if files := a.directoryFiles(row); len(files) > 0 && a.jjMode() {
		m.Item(tr("Discard folder")).Disabled(a.actionBusy).OnClick(handler(func() { a.offerJJDiscard(files) }))
		m.Separator()
	}
	a.copyPathItems(m, services, directory)
}

func (a *app) changeSectionRows(state *listState) ([]changeRow, int, int) {
	sections := a.changeSectionsOf(a.changeRows)
	switch state {
	case &a.mergeList:
		return sections.merge, sections.mergeBase, sections.mergeCount
	case &a.stagedList:
		return sections.staged, sections.stagedBase, sections.stagedCount
	default:
		return sections.changes, sections.changesBase, sections.changesCount
	}
}

func (a *app) changeFileReviewControls(row ui.ListRow, file repository.File) {
	type review struct{ mode, reviewed, selected bool }
	ui.DynamicOn(live(func() review {
		return review{a.review.mode, a.review.files[file.Path], row.Selected()}
	}), func(state review) {
		if !state.mode {
			return
		}
		if state.selected {
			label, icon := trf("Mark reviewed %s", file.Path), markReviewedIcon
			if state.reviewed {
				label, icon = trf("Mark unreviewed %s", file.Path), markUnreviewedIcon
			}
			listRowButton(label, reviewActionTooltip(), icon, row.Selected, false, func() {
				a.setFileReviewed(file, !a.review.files[file.Path])
			})
		} else if state.reviewed {
			pillBadge(tr("Reviewed")).Style(s.Background(s.Palette.Success), s.TextColor(s.Palette.Background)).
				Tooltip(tr(reviewLocalStatusMessage))
		}
	})
}

func (a *app) changeFileRowButtons(row ui.ListRow, change changeRow) {
	if a.jjMode() {
		listRowButton(trf("Discard %s", change.file.Path), "Discard changes", undoIcon, row.Selected, true, func() { a.confirmDiscardChange(change) })
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	file := change.file
	if change.staged {
		if recovery, ok := a.latestFileRecovery(file.Path, true); ok {
			listRowButton(trf("Restore unresolved %s", file.Path),
				"Restore the original conflict markers and index stages 1/2/3", softResetIcon,
				row.Selected, false, func() { a.confirmRestoreFileRecovery(recovery) })
		}
		listRowButton(trf("Unstage %s", file.Path), "Unstage this file", unstageIcon, row.Selected, false, func() { a.beginStageFile(file, false) })
		return
	}
	// Discard first, stage last: the safe, usual action stays at the row's edge.
	listRowButton(trf("Discard %s", file.Path), "Discard changes", undoIcon, row.Selected, true, func() { a.confirmDiscardChange(change) })
	listRowButton(trf("Stage %s", file.Path), "Stage this file", stageIcon, row.Selected, false, func() { a.beginStageFile(file, true) })
}

// displayPathFor is the path a file row shows: the file's name in tree mode,
// where its folders are rows of their own.
func displayPathFor(tree bool, path string) string {
	if !tree {
		return path
	}
	parts := strings.Split(path, "/")
	return parts[len(parts)-1]
}

// changeStatusLetter is the one letter a change wears at the row's end. The
// section already says whether the change is staged, so the side's letter of
// Git's two-character code is enough; a file Git does not track yet reads as
// U and a conflict as !, as VS Code does.
func changeStatusLetter(change changeRow) string {
	file := change.file
	if file.HasMergeConflicts || file.JJConflict {
		return "!"
	}
	status := file.Status
	letter := byte(0)
	switch {
	case change.staged && status != "":
		letter = status[0]
	case !change.staged && len(status) > 1:
		letter = status[1]
	case status != "":
		letter = status[0]
	}
	switch letter {
	case '?':
		return "U"
	case ' ':
		letter = 0
	}
	if letter == 0 {
		switch {
		case file.Added:
			return "A"
		case file.Deleted:
			return "D"
		}
		return "M"
	}
	return string(letter)
}

// resolveConflictFile replaces a conflicted file with one side and stages it,
// which is how Git records that the conflict is resolved.
func (a *app) resolveConflictFile(file repository.File, current bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	side := tr(a.conflictWord("Use incoming"))
	if current {
		side = tr(a.conflictWord("Use current"))
	}
	detail, confirmLabel := "This replaces the entire conflicted file with the chosen side and stages it. Manual resolutions in the file may be lost.", "Continue"
	// Choosing the side that has no version of the file deletes it, which the
	// name of the side does not say.
	if sides := newConflictSides(file, ""); current && !sides.current || !current && !sides.incoming {
		detail = "This side has no version of the file, so choosing it deletes the file from your working tree and stages the deletion."
		confirmLabel = "Delete the file"
	}
	a.askConfirm(confirmRequest{title: "Resolve conflict", message: file.Path + "\n" + side, detail: detail, confirmLabel: confirmLabel, destructive: true, run: func() {
		a.beginRepositoryAction(file.Path, func(ctx context.Context, session repository.Session) error {
			return runFileRecoveryMutation(ctx, session, file.Path, func() error {
				return requireChangesSession(session).ResolveConflict(ctx, file, current)
			})
		}, nil)
	}})
}

// beginStageFile stages or unstages one file, whichever row asked for it.
func (a *app) beginStageFile(file repository.File, stage bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	if stage && a.unsavedFile(file.Path) {
		a.beforeStaging([]repository.File{file}, func() { a.stageFile(file, true) })
		return
	}
	a.stageFile(file, stage)
}

func (a *app) stageFile(file repository.File, stage bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	// Unstaging a resolved conflict is an ordinary unstage: the file goes back to
	// the Changes list with its resolved content. Getting the original conflict
	// back is the separate Restore unresolved action.
	var mutationSerial uint64
	if stage && file.HasMergeConflicts {
		mutationSerial = a.beginFileMutation()
	}
	generation := a.generation
	a.beginRepositoryAction(file.Path, func(ctx context.Context, session repository.Session) error {
		if stage {
			if file.HasMergeConflicts {
				return runFileRecoveryMutation(ctx, session, file.Path, func() error {
					return requireChangesSession(session).Stage(ctx, file)
				}, func() {
					a.acceptFileMutation(mutationSerial, generation)
				})
			}
			return requireChangesSession(session).Stage(ctx, file)
		}
		return requireChangesSession(session).Unstage(ctx, file)
	}, func() {
		if stage {
			a.notifyStaged([]repository.File{file}, func() { a.notifyUndoable(trf("Staged %s", file.Path)) })
		} else {
			a.notifyUndoable(trf("Unstaged %s", file.Path))
		}
	})
}

// rowIconButtonHeight is how tall rowIconButton draws: its icon and padding.
func rowIconButtonHeight(theme *ui.Theme) float32 {
	return rowActionIconSize(theme) + 2*rowIconButtonPadding
}

const rowIconButtonPadding = 2

// changeRowStatsMinWidth is how wide a Changes row must be to keep its +/-
// counts while the pointer is elsewhere.
const changeRowStatsMinWidth = float32(300)

// changesNarrowed reports whether the file search or a filter is on.
func (a *app) changesNarrowed() bool {
	return strings.TrimSpace(a.fileSearch) != "" || a.changesFileFiltersActive()
}

// shownChangeFiles is how many different files the Changes list shows now.
func (a *app) shownChangeFiles() int {
	seen := map[string]bool{}
	for _, row := range a.changeRows {
		if row.isFile() {
			seen[row.file.Path] = true
		}
	}
	return len(seen)
}

// jjCommitBox describes the working-copy commit or finishes it. jj has no
// staging area: the commit is the working copy, so there is nothing to select.
func (a *app) jjCommitBox() {
	ui.Show(live(a.jjDraftMoved), func() {
		ui.Text(tr("The working copy changed. Review your draft before applying it.")).Style(s.TextColor(s.Palette.Warning))
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			navButton(tr("Use draft for current change")).OnClick(handler(func() { a.jjDraft.head = a.snapshot.HeadHash }))
			navButton(tr("Reset")).OnClick(handler(func() { a.jjDraft = jjDraft{} }))
		})
	})
	// One line, as in Git's box: the title, with the full form behind the icon.
	ui.Row().Style(s.Align(s.Center), s.Padding(8), s.Gap(8), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(2),
		s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(4), s.Padding(0, 4, 0, 10),
			s.Height(34), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			cockpitRadius(0), s.FocusWithin(s.BorderColor(s.Palette.Accent))).Children(func() {
			input := ui.TextInputBase(bindFunc(a.jjTitle, a.editJJTitle)).Placeholder(tr("Description"))
			input.OnKey(safeEventBool(a.commitKeyFromText))
			input.Disabled(liveBool(func() bool { return a.actionBusy }))
			recordedField(input.Element).Label(tr("Description")).
				Tooltip(tr("Description of the working-copy commit")).
				Style(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.Height(30))
			flatIconButton("Write a longer commit message", "Open the commit form with a description", expandIcon, 14, 5,
				live(func() bool { return a.actionBusy }), func() { a.openCommitForm(false) })
		})
		navButton(tr("Describe")).Style(s.NoShrink(true)).Disabled(live(func() bool { return !a.canJJWrite() })).
			Tooltip(tr("Set the description of the working-copy commit")).OnClick(handler(func() { a.jjWrite(false) }))
		navPrimaryButton(tr("Commit")).Style(s.NoShrink(true)).Disabled(live(func() bool { return !a.canJJWrite() })).
			Tooltip(tr("Finish the working-copy commit with this description and start a new one")).
			OnClick(handler(func() { a.jjWrite(true) }))
	})
}

// jj keeps one description; its first line is the title and the rest, past the
// blank line between them, the details.
func (a *app) jjTitle() string {
	title, _, _ := strings.Cut(a.jjMessage(), "\n")
	return title
}

func (a *app) jjBody() string {
	_, body, _ := strings.Cut(a.jjMessage(), "\n")
	return strings.TrimPrefix(body, "\n")
}

func (a *app) editJJTitle(title string) { a.editJJParts(title, a.jjBody()) }

func (a *app) editJJBody(body string) { a.editJJParts(a.jjTitle(), body) }

func (a *app) editJJParts(title, body string) {
	if body != "" {
		title += "\n\n" + body
	}
	a.editJJMessage(title)
}

// commitTitle is the summary line being written, Git's or jj's.
func (a *app) commitTitle() string {
	if a.jjMode() {
		return a.jjTitle()
	}
	return a.commitSummary
}

// commitFromForm is the form's primary action: Git's commit, or finishing the
// jj working-copy commit.
func (a *app) commitFromForm() {
	if !a.jjMode() {
		a.beginCommit()
		return
	}
	if a.canJJWrite() {
		a.showCommitForm = false
		a.jjWrite(true)
		return
	}
	a.sayWhyNoCommit()
}

func (a *app) canCommitForm() bool {
	if a.jjMode() {
		return a.canJJWrite()
	}
	return a.canCommit()
}

// A draft belongs to the immutable version first edited. Quiet refreshes may
// replace the snapshot while the editor is open.
type jjDraft struct{ head, message string }

func (a *app) jjMessage() string {
	if a.jjDraft.head != "" {
		return a.jjDraft.message
	}
	return a.snapshot.JJDescription
}

func (a *app) editJJMessage(message string) {
	if a.jjDraft.head == "" {
		a.jjDraft.head = a.snapshot.HeadHash
	}
	a.jjDraft.message = message
}

func (a *app) jjDraftMoved() bool {
	return a.jjDraft.head != "" && a.jjDraft.head != a.snapshot.HeadHash
}

// canJJWrite reports whether the description box can act.
func (a *app) canJJWrite() bool {
	return !a.actionBusy && a.jjMode() && a.snapshot.HeadHash != "" && !a.jjDraftMoved() && strings.TrimSpace(a.jjMessage()) != ""
}

// jjWrite describes the working-copy commit, or finishes it with the same
// description and starts a new one.
func (a *app) jjWrite(finish bool) {
	if !a.canJJWrite() {
		return
	}
	view := a.snapshot
	description := strings.TrimSpace(a.jjMessage())
	summary, _, _ := strings.Cut(description, "\n")
	message := trf("Described %s", summary)
	if finish {
		message = trf("Committed %s", summary)
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
		writer, ok := session.(repository.JJWriteSession)
		if !ok {
			return repository.ErrJJReadOnly
		}
		if finish {
			return writer.JJCommit(view.ReadContext(ctx), description)
		}
		return writer.JJDescribe(view.ReadContext(ctx), description)
	}, func() {
		a.jjDraft = jjDraft{}
		a.showJJWarnings()
	})
}

// filesHiddenByFold says the chosen file is not listed only because its section
// is folded shut: the section holds files, and none of its rows show.
func (a *app) filesHiddenByFold(chosen changeRow) bool {
	switch {
	case chosen.merge:
		return !a.mergeExpanded
	case chosen.staged:
		return !a.stagedExpanded
	}
	return !a.changesExpanded
}
