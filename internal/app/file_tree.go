package app

import (
	"hash/fnv"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"unsafe"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	fileTreeChangesScope = "changes"
	fileTreeStagedScope  = "changes-staged"
	fileTreeMergeScope   = "changes-merge"
	fileTreeCommitScope  = "commit"
	fileTreeBranchScope  = "branch-commit"
	fileTreeStashScope   = "stash"
	fileTreeCompareScope = "compare"
	fileTreeRequestScope = "request"
)

func changeFilePaths(files []repository.File) []string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	return paths
}

func commitFilePaths(files []repository.CommitFile) []string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	return paths
}

// fileTreeRow is either a file's source row or a directory. source is -1 for
// a directory, which keeps file-only actions from ever treating it as a file.
type fileTreeRow struct {
	source int
	path   string
	name   string
	depth  int
}

func (r fileTreeRow) isDirectory() bool { return r.source < 0 }

func fileTreeCollapseKey(scope, path string) string { return scope + "\x00" + path }

// buildFileTreeRows keeps flat mode in repository order. Tree mode sorts by
// path, inserts each visible directory once, and retains every file's source
// index so collapsing or reordering rows cannot change an action's target.
func buildFileTreeRows(paths []string, tree bool, collapsed map[string]bool, scope string) []fileTreeRow {
	return buildFileTreeRowsCompact(paths, nil, tree, collapsed, scope, !singleFolderFoldingOff.Load())
}

// singleFolderFoldingOff turns off showing a chain of folders that each hold
// only one folder as a single row. The chains fold unless the user says not to.
var singleFolderFoldingOff atomic.Bool

// buildFileTreeRowsWithDirectories also admits explicitly known empty
// directories. Git does not index those, but they still belong in the Editor.
func buildFileTreeRowsWithDirectories(paths, directories []string, tree bool, collapsed map[string]bool, scope string) []fileTreeRow {
	return buildFileTreeRowsCompact(paths, directories, tree, collapsed, scope, false)
}

// buildFileTreeRowsCompact is the tree builder. With compact set, a folder whose
// only content is one folder is drawn on the same row as that folder
// ("js/react_apps/hooks"), as editors do, so a deep chain costs one row and one
// level of indent. The row stands for the deepest folder of the chain: its path
// is that folder's, so folding it, selecting it and acting on it all name the
// folder that holds the files.
func buildFileTreeRowsCompact(paths, directories []string, tree bool, collapsed map[string]bool, scope string, compact bool) []fileTreeRow {
	rows := make([]fileTreeRow, 0, len(paths)+len(directories))
	if !tree {
		for _, directory := range directories {
			if directory != "" {
				rows = append(rows, fileTreeRow{source: -1, path: directory, name: directory})
			}
		}
		for source, path := range paths {
			rows = append(rows, fileTreeRow{source: source, path: path, name: path})
		}
		return rows
	}

	type entry struct {
		path      string
		parts     []string
		source    int
		directory bool
	}
	ordered := make([]entry, 0, len(paths)+len(directories))
	for source, path := range paths {
		ordered = append(ordered, entry{path: path, parts: strings.Split(path, "/"), source: source})
	}
	for _, directory := range directories {
		ordered = append(ordered, entry{path: directory, parts: strings.Split(directory, "/"), source: -1, directory: true})
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := ordered[i], ordered[j]
		if left.path == right.path {
			return left.directory && !right.directory
		}
		// Compare the first differing component at its actual tree level. A
		// component with descendants is a directory even when the entry itself
		// is a file, so sibling folders sort before sibling files at every depth.
		for depth := 0; depth < min(len(left.parts), len(right.parts)); depth++ {
			if left.parts[depth] == right.parts[depth] {
				continue
			}
			leftDirectory := left.directory || depth < len(left.parts)-1
			rightDirectory := right.directory || depth < len(right.parts)-1
			if leftDirectory != rightDirectory {
				return leftDirectory
			}
			return left.parts[depth] < right.parts[depth]
		}
		return len(left.parts) < len(right.parts)
	})
	// children[dir] is what dir holds directly: name -> whether it is a folder.
	// A folder folds into its child when that is its only content and a folder.
	var children map[string]map[string]bool
	if compact {
		children = make(map[string]map[string]bool)
		for _, entry := range ordered {
			directoryDepth := len(entry.parts) - 1
			if entry.directory {
				directoryDepth = len(entry.parts)
			}
			for depth := 0; depth < len(entry.parts); depth++ {
				parent := dirPrefix(entry.path, entry.parts, depth)
				if children[parent] == nil {
					children[parent] = make(map[string]bool)
				}
				children[parent][entry.parts[depth]] = children[parent][entry.parts[depth]] || depth < directoryDepth
			}
		}
	}
	// foldsInto returns the only folder directory holds, or "" when it holds
	// anything else.
	foldsInto := func(directory string) string {
		if len(children[directory]) != 1 {
			return ""
		}
		for name, isDirectory := range children[directory] {
			if isDirectory {
				return name
			}
		}
		return ""
	}
	seenDirectories := make(map[string]bool)
	for _, entry := range ordered {
		path := entry.path
		source := entry.source
		parts := entry.parts
		hidden := false
		visibleDepth := 0
		directoryDepth := len(parts) - 1
		if entry.directory {
			directoryDepth = len(parts)
		}
		for depth := 0; depth < directoryDepth; depth++ {
			directory := dirPrefix(path, parts, depth+1)
			if compact && depth > 0 && foldsInto(dirPrefix(path, parts, depth)) != "" {
				// Part of the row of the folder above it.
				continue
			}
			rowPath, name := directory, parts[depth]
			if compact {
				for {
					next := foldsInto(rowPath)
					if next == "" {
						break
					}
					rowPath, name = rowPath+"/"+next, name+"/"+next
				}
			}
			if !seenDirectories[rowPath] {
				seenDirectories[rowPath] = true
				if !hidden {
					rows = append(rows, fileTreeRow{
						source: -1, path: rowPath, name: name, depth: visibleDepth,
					})
				}
			}
			visibleDepth++
			if collapsed[fileTreeCollapseKey(scope, rowPath)] {
				hidden = true
			}
		}
		if !entry.directory && !hidden {
			depth := len(parts) - 1
			if compact {
				depth = visibleDepth
			}
			rows = append(rows, fileTreeRow{
				source: source, path: path, name: parts[len(parts)-1], depth: depth,
			})
		}
	}
	return rows
}

func firstFileTreeFile(rows []fileTreeRow) int {
	for row, item := range rows {
		if !item.isDirectory() {
			return row
		}
	}
	return -1
}

func fileTreeDirectoryIndex(rows []fileTreeRow, path string) int {
	if path == "" {
		return -1
	}
	for row, item := range rows {
		if item.isDirectory() && item.path == path {
			return row
		}
	}
	return -1
}

func selectedFileTreeDirectory(rows []fileTreeRow, row int) string {
	if row < 0 || row >= len(rows) || !rows[row].isDirectory() {
		return ""
	}
	return rows[row].path
}

func selectFileTreeRow(rows []fileTreeRow, row int, selectedRow, selectedSource *int) {
	*selectedRow, *selectedSource = -1, -1
	if row < 0 || row >= len(rows) {
		return
	}
	*selectedRow, *selectedSource = row, rows[row].source
}

// foldOnly is what a click on a folder chooses in a list that only shows
// files: nothing. The keyboard still walks over folders.
func foldOnly() {}

// noContextMenu keeps a right click on element from opening its list's menu,
// which is about the chosen file, not what was clicked.
func noContextMenu(element ui.Element) { element.PopoverMenu(safeEvent(func(*ui.Menu) {})) }

// chooseFileTreeRow is a choice in a list whose pane shows the chosen file: a
// folder is only highlighted, and the file shown stays.
func chooseFileTreeRow(rows []fileTreeRow, row int, selectedRow, selectedSource *int) {
	if row >= 0 && row < len(rows) && rows[row].isDirectory() {
		*selectedRow = row
		return
	}
	selectFileTreeRow(rows, row, selectedRow, selectedSource)
}

// keepFileTreeRow follows the file shown and the folder highlighted onto rows
// built again after a fold or a filter. A file a fold hides stays shown, with
// no row highlighted; one the filter leaves out, which shows
// says, gives way to the first file listed. directory is the folder that was
// highlighted, "" when a file was.
func keepFileTreeRow(rows []fileTreeRow, paths []string, shows func(int) bool, directory string, selectedRow, selectedSource *int) {
	source := *selectedSource
	listed := source >= 0 && source < len(paths) && shows(source)
	if source >= 0 && !listed {
		*selectedRow, *selectedSource = -1, -1
		syncFileTreeRow(rows, selectedRow, selectedSource)
		return
	}
	if directory != "" {
		if at := fileTreeDirectoryIndex(rows, directory); at >= 0 {
			*selectedRow = at
			return
		}
		*selectedRow = -1
	}
	if listed && !slices.ContainsFunc(rows, func(item fileTreeRow) bool { return item.source == source }) {
		*selectedRow = -1
		return
	}
	syncFileTreeRow(rows, selectedRow, selectedSource)
}

// syncFileTreeRow follows source-file selection after a reload or mode swap.
// A directory selection remains a directory; an absent or newly loaded file
// falls back to the first visible file, never to a directory action target.
func syncFileTreeRow(rows []fileTreeRow, selectedRow, selectedSource *int) {
	if *selectedSource >= 0 {
		for row, item := range rows {
			if item.source == *selectedSource {
				*selectedRow = row
				return
			}
		}
	}
	if *selectedSource < 0 && *selectedRow >= 0 && *selectedRow < len(rows) && rows[*selectedRow].isDirectory() {
		return
	}
	selectFileTreeRow(rows, firstFileTreeFile(rows), selectedRow, selectedSource)
}

func normalizeFileTreeRow(rows []fileTreeRow, selectedRow, selectedSource *int) {
	// No row is highlighted while a fold hides the file shown.
	if len(rows) > 0 && (*selectedRow >= len(rows) || *selectedRow < 0 && *selectedSource < 0) {
		selectFileTreeRow(rows, firstFileTreeFile(rows), selectedRow, selectedSource)
	}
}

// filePathsMemoKey keys the path slice built from one commit/stash files
// slice; the files slices the detail panes hold are replaced wholesale on
// reload, never edited in place, so the slice identity keys the memo.
type filePathsMemoKey struct {
	first  *repository.CommitFile
	length int
}

// pathsForFiles returns the paths of a commit's files, memoized by the files
// slice identity and its length.
func (a *app) pathsForFiles(files []repository.CommitFile) []string {
	var first *repository.CommitFile
	if len(files) > 0 {
		first = &files[0]
	}
	key := filePathsMemoKey{first: first, length: len(files)}
	if cached, ok := a.filePathsMemo[key]; ok {
		return cached
	}
	paths := commitFilePaths(files)
	if a.filePathsMemo == nil || len(a.filePathsMemo) >= 32 {
		a.filePathsMemo = make(map[filePathsMemoKey][]string)
	}
	a.filePathsMemo[key] = paths
	return paths
}

// collapsedSignature names a collapsed-directories map for the rows memo:
// the map is edited in place, so its contents are fingerprinted in key order.
func collapsedSignature(collapsed map[string]bool) uint64 {
	if len(collapsed) == 0 {
		return 0
	}
	keys := make([]string, 0, len(collapsed))
	for key := range collapsed {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	h := fnv.New64a()
	for _, key := range keys {
		_, _ = h.Write([]byte(key))
		if collapsed[key] {
			_, _ = h.Write([]byte{1})
		} else {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte{0})
	}
	return h.Sum64()
}

type fileTreeRowsMemoKeyType struct {
	scope     string
	first     *repository.CommitFile
	length    int
	mode      bool
	collapsed uint64
}

// fileTreeRowsFor memoizes the visible tree rows per (scope, files identity,
// layout mode, collapsed signature); idle frames reuse them verbatim.
func (a *app) fileTreeRowsFor(scope string, files []repository.CommitFile, paths []string) []fileTreeRow {
	collapsed := collapsedSignature(a.fileTreeCollapsed)
	var first *repository.CommitFile
	if len(files) > 0 {
		first = &files[0]
	}
	key := fileTreeRowsMemoKeyType{scope: scope, first: first, length: len(files), mode: a.fileTreeMode, collapsed: collapsed}
	if cached, ok := a.fileTreeRowsMemo[key]; ok {
		return cached
	}
	rows := a.fileTreeRows(scope, paths)
	if a.fileTreeRowsMemo == nil || len(a.fileTreeRowsMemo) >= 32 {
		a.fileTreeRowsMemo = make(map[fileTreeRowsMemoKeyType][]fileTreeRow)
	}
	a.fileTreeRowsMemo[key] = rows
	return rows
}

func (a *app) syncFileTreeRows(scope string, files []repository.CommitFile, previous []fileTreeRow, selectedRow, selectedSource *int) []fileTreeRow {
	paths := a.pathsForFiles(files)
	directory := selectedFileTreeDirectory(previous, *selectedRow)
	rows := a.fileTreeRowsFor(scope, files, paths)
	keepFileTreeRow(rows, paths, func(int) bool { return true }, directory, selectedRow, selectedSource)
	return rows
}

func fileTreeKey(rows []fileTreeRow, row int) any {
	if row < 0 || row >= len(rows) {
		return row
	}
	item := rows[row]
	if item.isDirectory() {
		return "directory\x00" + item.path
	}
	return "file\x00" + item.path
}

func fileTreeLabel(rows []fileTreeRow, row int) string {
	if row < 0 || row >= len(rows) {
		return ""
	}
	return rows[row].name
}

func fileTreeDirectories(paths []string) []string {
	seen := make(map[string]bool)
	var directories []string
	for _, path := range paths {
		// Each folder is a prefix of the path: a substring, nothing to build.
		for end := 0; end < len(path); {
			slash := strings.IndexByte(path[end:], '/')
			if slash < 0 {
				break
			}
			end += slash
			directory := path[:end]
			if !seen[directory] {
				seen[directory] = true
				directories = append(directories, directory)
			}
			end++
		}
	}
	return directories
}

// dirPrefix is the first n components of path, which is parts joined by "/",
// taken as a substring of it rather than joined again.
func dirPrefix(path string, parts []string, n int) string {
	if n <= 0 {
		return ""
	}
	length := n - 1
	for _, part := range parts[:n] {
		length += len(part)
	}
	return path[:length]
}

func (a *app) fileTreeRows(scope string, paths []string) []fileTreeRow {
	return buildFileTreeRows(paths, a.fileTreeMode, a.fileTreeCollapsed, scope)
}

func (a *app) toggleFileTreeDirectory(scope, path string) {
	if a.fileTreeCollapsed == nil {
		a.fileTreeCollapsed = make(map[string]bool)
	}
	key := fileTreeCollapseKey(scope, path)
	a.fileTreeCollapsed[key] = !a.fileTreeCollapsed[key]
}

func (a *app) setAllFileTreeDirectories(scope string, paths []string, collapse bool) {
	if a.fileTreeCollapsed == nil {
		a.fileTreeCollapsed = make(map[string]bool)
	}
	for _, directory := range fileTreeDirectories(paths) {
		a.fileTreeCollapsed[fileTreeCollapseKey(scope, directory)] = collapse
	}
}

// fileTreeButtons offers flat/tree grouping and bulk folds in most file panes.
// Commit details and Compare use fileTreeModeButton alone, keeping their
// per-directory fold arrows without the two bulk-fold controls.
func (a *app) fileTreeButtons(scope string, paths func() []string) {
	a.fileTreeModeButton()
	ui.Show(live(func() bool { return a.fileTreeMode }), func() {
		iconButton("Expand all directories", "Show files in every directory", chevronDownIcon, nil, func() {
			a.setAllFileTreeDirectories(scope, paths(), false)
		})
		iconButton("Collapse all directories", "Show only top-level files and directories", chevronUpIcon, nil, func() {
			a.setAllFileTreeDirectories(scope, paths(), true)
		})
	})
}

func (a *app) fileTreeModeButton() ui.Element {
	button := compactIconButton(navButton("")).
		Label(live(func() string {
			if a.fileTreeMode {
				return tr("Show files as a flat list")
			}
			return tr("Show files as tree")
		})).
		Tooltip(live(func() string {
			if a.fileTreeMode {
				return tr("Show every full file path")
			}
			return tr("Group files by directory")
		})).
		Checked(liveBool(func() bool { return a.fileTreeMode }))
	button.Style(s.Dynamic(func() s.Attr {
		trackUI()
		if a.fileTreeMode {
			return s.Background(s.Palette.Accent.Alpha(0.14))
		}
		return s.Of()
	}))
	button.Children(func() {
		ui.DynamicOn(live(func() bool { return a.fileTreeMode }), func(on bool) {
			color := s.Palette.Text
			if on {
				color = s.Palette.Accent
			}
			ui.Icon(folderIcon).Style(s.FontSize(14), s.TextColor(color))
		})
	})
	button.OnClick(handler(func() { a.fileTreeMode = !a.fileTreeMode }))
	return button
}

// fileTreeModeAction is that button in a title row that can run short of room.
func (a *app) fileTreeModeAction(rank int) headerAction {
	return headerAction{
		rank: rank, icon: folderIcon, on: func() bool { return a.fileTreeMode },
		button: func() { a.fileTreeModeButton() },
		menu:   menuToggle("Show files as tree", func() { a.fileTreeMode = !a.fileTreeMode }),
	}
}

func (a *app) fileTreeMenuItems(m *ui.Menu, paths []string, scopes ...string) {
	label := "Show files as tree"
	if a.fileTreeMode {
		label = "Show files as a flat list"
	}
	m.Item(tr(label)).OnClick(handler(func() {
		a.fileTreeMode = !a.fileTreeMode
	}))
	if !a.fileTreeMode {
		return
	}
	m.Item(tr("Expand all directories")).OnClick(handler(func() {
		for _, scope := range scopes {
			a.setAllFileTreeDirectories(scope, paths, false)
		}
	}))
	m.Item(tr("Collapse all directories")).OnClick(handler(func() {
		for _, scope := range scopes {
			a.setAllFileTreeDirectories(scope, paths, true)
		}
	}))
}

func (a *app) fileTreeDirectoryRow(scope string, item fileTreeRow, selected bool, selectRow func()) ui.Element {
	return a.tintedDirectoryRow(scope, item, func() bool { return selected }, nil, selectRow).Tooltip(item.path)
}

// tintedDirectoryRow is fileTreeDirectoryRow with the folder's name in tint and
// a dot at its end. A selected row paints both in its own text color, since the
// accent behind it would swallow the tint. selected is read live: a list keeps a
// row built while the selection moves on, and the selection's text color left
// behind on an unchosen row is invisible.
func (a *app) tintedDirectoryRow(scope string, item fileTreeRow, selected func() bool, tint *s.Color, selectRow func()) ui.Element {
	collapsed := live(func() bool { return a.fileTreeCollapsed[fileTreeCollapseKey(scope, item.path)] })
	row := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Gap(7), s.Align(s.Center),
		s.Padding(6, 8, 6, float32(8+treeIndentStep*item.depth)))
	row.Label(func() string {
		if collapsed() {
			return tr("Expand directory") + " " + item.path
		}
		return tr("Collapse directory") + " " + item.path
	}).OnClick(handler(func() {
		selectRow()
		a.toggleFileTreeDirectory(scope, item.path)
	}))
	row.Children(func() {
		chosenOr := func(color s.Color) s.Attr {
			return s.Dynamic(func() s.Attr {
				if selected() {
					return s.TextColor(s.Palette.AccentText)
				}
				return s.TextColor(color)
			})
		}
		ui.DynamicOn(collapsed, func(folded bool) {
			treeDisclosure(folded, s.Palette.TextMuted).Style(chosenOr(s.Palette.TextMuted))
		})
		ui.Icon(folderIcon).Style(s.FontSize(13), chosenOr(s.Palette.Accent))
		name := ui.Text(item.name).Style(s.Grow(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		if tint != nil {
			name.Style(s.Dynamic(func() s.Attr {
				if selected() {
					return s.Attr{}
				}
				return s.TextColor(*tint)
			}))
			ui.Box().Style(s.Width(7), s.Height(7), s.Radius(chromeRadius(4)), s.NoShrink(true), s.Dynamic(func() s.Attr {
				if selected() {
					return s.Background(s.Palette.AccentText)
				}
				return s.Background(*tint)
			}))
		}
	})
	return row
}

const treeIndentStep = 12

var (
	treeDisclosureOpen   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m2.5 4.25 4 4 4-4"/></svg>`))
	treeDisclosureClosed = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m4.25 2 4 4-4 4"/></svg>`))
)

// treeDisclosure is a directory's fold chevron, drawn rather than typed so
// that the open one's point sits on the guide line below it: the line covers the
// DIP after the middle of the 12 DIP cell, so the point is half a DIP right of it.
func treeDisclosure(collapsed bool, color s.Color) ui.Element {
	icon := treeDisclosureOpen
	if collapsed {
		icon = treeDisclosureClosed
	}
	return ui.Icon(icon).Style(s.FontSize(12), s.TextColor(color), s.NoShrink(true))
}

// treeGuideOffset is where a directory's vertical guide runs: the middle of
// its 12 DIP arrow cell, which starts at the row's 8 DIP padding. The line
// is 1 DIP wide, so a whole DIP keeps it sharp on a 1x display.
const treeGuideOffset float32 = 8 + 6

// treeGuideGroup is the branch of one expanded parent in the actual row
// order. parent and end are inclusive row indexes: end is its last visible
// descendant after folds are applied, not a depth-derived guess.
type treeGuideGroup struct {
	parent, end int
	depth       int
}

// treeGuideLayout keys each real branch by its parent directory's full path.
type treeGuideLayout map[string]treeGuideGroup

// treeGuideGroups extracts the visible tree's skeleton once, before a List
// virtualizes its rows. A parent without visible descendants has no branch.
func treeGuideGroups(rows []fileTreeRow) treeGuideLayout {
	type openGroup struct {
		path  string
		group treeGuideGroup
	}
	groups := make(treeGuideLayout)
	var open []openGroup
	closeGroup := func(group openGroup, end int) {
		if end > group.group.parent {
			group.group.end = end
			groups[group.path] = group.group
		}
	}
	for index, item := range rows {
		depth := max(item.depth, 0)
		for len(open) > 0 && depth <= open[len(open)-1].group.depth {
			last := len(open) - 1
			closeGroup(open[last], index-1)
			open = open[:last]
		}
		if item.isDirectory() && item.path != "" {
			open = append(open, openGroup{
				path:  item.path,
				group: treeGuideGroup{parent: index, depth: depth},
			})
		}
	}
	for len(open) > 0 {
		last := len(open) - 1
		closeGroup(open[last], len(rows)-1)
		open = open[:last]
	}
	return groups
}

// treeGuideSource gives the layout of a tree's rows as they are now. Every
// built row asks it each frame, so it must keep the layout until the rows
// change (treeGuidesOf).
type treeGuideSource func() treeGuideLayout

// treeGuidesOf lays out the rows of rows, again only when they are others.
func treeGuidesOf(rows func() []fileTreeRow) treeGuideSource {
	var layout treeGuideLayout
	var first *fileTreeRow
	length := 0
	return func() treeGuideLayout {
		now := rows()
		var head *fileTreeRow
		if len(now) > 0 {
			head = &now[0]
		}
		if layout == nil || head != first || len(now) != length {
			layout, first, length = treeGuideGroups(now), head, len(now)
		}
		return layout
	}
}

// treeGuideSegment is in one row's coordinates. X values are DIPs; Y values
// are fractions of that row's height. Adjacent rows therefore meet at exactly
// the same absolute Y even when their heights differ.
type treeGuideSegment struct {
	X1, Y1, X2, Y2 float32
}

// segments clips the parent's branch intervals to a row that is actually
// built. It also adds the child's horizontal elbow. Root rows never acquire
// an incoming guide; their outgoing rail exists only with visible children.
func (groups treeGuideLayout) segments(item fileTreeRow, row int) []treeGuideSegment {
	if len(groups) == 0 || row < 0 || item.depth < 0 {
		return nil
	}
	depth := min(item.depth, 128)
	var segments []treeGuideSegment
	parts := strings.Split(item.path, "/")
	// A parent is any shorter path that heads a branch. Its level is its depth,
	// not its number of path parts: a folded row stands for several parts.
	for end := 1; end < len(parts); end++ {
		group, ok := groups[strings.Join(parts[:end], "/")]
		if !ok || group.depth >= depth || row <= group.parent || row > group.end {
			continue
		}
		level := group.depth
		x := treeGuideOffset + float32(treeIndentStep*level)
		y2 := float32(1)
		if group.end == row {
			y2 = 0.5
		}
		segments = append(segments, treeGuideSegment{X1: x, X2: x, Y2: y2})
		if level == depth-1 {
			// Start beside the vertical's one DIP, sharing an edge rather than
			// blending the elbow's pixel twice when this is the last child.
			segments = append(segments, treeGuideSegment{
				X1: x + 1, Y1: 0.5, X2: x + treeIndentStep/2, Y2: 0.5,
			})
		}
	}
	if item.isDirectory() {
		if group, ok := groups[item.path]; ok && group.parent == row && group.depth == depth {
			x := treeGuideOffset + float32(treeIndentStep*depth)
			segments = append(segments, treeGuideSegment{X1: x, Y1: 0.5, X2: x, Y2: 1})
		}
	}
	return segments
}

// decorate paints only this row's portion of the shared parent branches.
// There is one uniform-alpha stroke at any pixel, and an off-screen parent
// is unnecessary: every built descendant carries the same extracted branch.
// It takes the layout from a source, as a row outlives a fold that changes it.
func (guides treeGuideSource) decorate(element ui.Element, item fileTreeRow, row ui.ListRow) ui.Element {
	return guides.decorateUnless(element, item, row, nil)
}

// decorateUnless is decorate that draws no guides while *hidden is true. A
// dragged row sets it, so the copy that follows the pointer is the row alone,
// not the branch lines of the tree it was taken from.
func (guides treeGuideSource) decorateUnless(element ui.Element, item fileTreeRow, row ui.ListRow, hidden *bool) ui.Element {
	return guides.draw(element, item, row, hidden, nil)
}

// decorateSpaced is decorate for a list that may put space between its rows:
// gap says how much there is above each, and the branches cross it.
func (guides treeGuideSource) decorateSpaced(element ui.Element, item fileTreeRow, row ui.ListRow, gap func() float32) ui.Element {
	return guides.draw(element, item, row, nil, gap)
}

func (guides treeGuideSource) draw(element ui.Element, item fileTreeRow, row ui.ListRow, hidden *bool, gap func() float32) ui.Element {
	var above float32
	if gap != nil {
		ui.Watch(func() float32 { trackUI(); return gap() }, func(space, _ float32) {
			above = space
			element.Repaint()
		})
	}
	var segments []treeGuideSegment
	var color s.Color
	window := ui.Current()
	// Where the row is and which layout it is in: either changing moves its
	// lines. A layout made again is another map.
	type place struct {
		index  int
		layout unsafe.Pointer
	}
	ui.Watch(func() place {
		trackUI()
		return place{row.Index(), reflect.ValueOf(guides()).UnsafePointer()}
	}, func(at, _ place) {
		segments = guides().segments(item, at.index)
		element.Repaint()
	})
	type appearance struct {
		theme    *ui.Theme
		selected bool
	}
	ui.Watch(func() appearance { return appearance{window.Theme(), row.Selected()} }, func(current, _ appearance) {
		color = treeGuideColor(current.theme, current.selected)
		element.Repaint()
	})
	return element.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		if hidden != nil && *hidden {
			return
		}
		for _, line := range segments {
			if line.X1 == line.X2 {
				height := (line.Y2 - line.Y1) * r.H
				if line.Y1 == 0 && line.Y2 == 0.5 {
					height++
				}
				y := r.Y + line.Y1*r.H
				if line.Y1 == 0 {
					// Only upwards, so no stretch is painted twice.
					y, height = y-above, height+above
				}
				p.Fill(ui.Rect{X: r.X + line.X1, Y: y, W: 1, H: height}, color, 0)
			} else {
				p.Fill(ui.Rect{X: r.X + line.X1, Y: r.Y + line.Y1*r.H, W: line.X2 - line.X1, H: 1}, color, 0)
			}
		}
	}))
}

func treeGuideColor(theme *ui.Theme, selected bool) s.Color {
	if theme == nil {
		theme = ui.DarkTheme()
	}
	if selected {
		return theme.AccentText.Alpha(0.62)
	}
	return theme.TextMuted.Alpha(0.34)
}
