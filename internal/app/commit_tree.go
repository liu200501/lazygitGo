package app

import (
	"bytes"
	"context"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// fileTreeAllScope is the tree of every file of a commit. Unlike the other
// scopes its folders start closed, and are read as they are opened.
const fileTreeAllScope = "commit-tree"

// commitTreeState is the tab of all files of a commit. The files are held only
// while the tab shows; what was open and chosen stays for the next commit.
type commitTreeState struct {
	hash string
	root string
	ctx  context.Context
	// inside is what each folder read holds, "" the root; asked are those being
	// read or read already.
	inside map[string][]repository.CommitTreeEntry
	asked  map[string]bool
	// open are the folders that were opened, by any commit.
	open    map[string]bool
	version int
	loading int
	err     string

	rows []fileTreeRow
	// folds are the folder rows as rows shows them, which is what a change on
	// screen is compared with: the rows themselves can be many thousands.
	folds    []commitTreeFold
	rowsFor  int
	list     listState
	selected int
	width    float32

	// path is the chosen file, shown the one state or note is of.
	path, shown string
	state       *editor.State
	note        string
	// caption goes beside the file's name: what else is to know of its text.
	caption string

	// filter is what the user typed. all are the files it is matched with, read
	// with the first letter, matches the best of them for matched, and
	// rowsFilter the one rows shows, "" for the tree.
	filter            string
	all               []string
	allAsked, allRead bool
	matches           []string
	matched, matching string
	rowsFilter        string
	matchSerial       int
	stopMatch         *atomic.Bool
	// reveal scrolls to the chosen file once the tree has it.
	reveal bool
	// serial tells the reads of this commit from those of the last one, and
	// fileSerial those of the chosen file.
	serial, fileSerial int
	stop, stopFile     context.CancelFunc
}

type commitTreeFold struct {
	path, key string
	folded    bool
}

// showCommitTree is the setting that offers the tab. A tab that goes leaves the
// changed files in its place.
func (a *app) showCommitTree(on bool) {
	a.settings.HideCommitTree = !on
	if !on {
		a.commitFilesTab = 0
		if a.commitDetailTab == commitTabFiles {
			a.commitDetailTab = commitTabChanges
		}
	}
}

// commitTreeAvailable says the tab is wanted and the open repository's session
// reads trees.
func (a *app) commitTreeAvailable() bool {
	if a.settings.HideCommitTree {
		return false
	}
	_, ok := a.session.(repository.CommitTreeSession)
	return ok
}

// dropCommitTree stops the reads and lets go of the files. Which folders are
// open is kept apart from the folds of the other trees meanwhile, as those are
// gone through at each of their changes.
func (a *app) dropCommitTree() {
	t := &a.commitTree
	for _, stop := range []context.CancelFunc{t.stop, t.stopFile} {
		if stop != nil {
			stop()
		}
	}
	for _, held := range t.inside {
		for _, entry := range held {
			if !entry.Folder {
				continue
			}
			key := fileTreeCollapseKey(fileTreeAllScope, entry.Path)
			if a.fileTreeCollapsed[key] {
				delete(t.open, entry.Path)
			}
			delete(a.fileTreeCollapsed, key)
		}
	}
	t.stop, t.stopFile = nil, nil
	t.serial++
	t.fileSerial++
	t.hash, t.inside, t.asked, t.rows, t.folds, t.rowsFor = "", nil, nil, nil, nil, 0
	t.err, t.loading, t.shown, t.state, t.note, t.caption = "", 0, "", nil, "", ""
	if t.stopMatch != nil {
		t.stopMatch.Store(true)
	}
	t.matchSerial++
	t.all, t.allAsked, t.allRead, t.stopMatch = nil, false, false, nil
	t.matches, t.matched, t.matching, t.rowsFilter = nil, "", "", ""
}

// syncCommitTree starts the reads the tab lacks for commit and lays out its
// rows. It is safe after every change, and reports whether it changed any.
func (a *app) syncCommitTree(commit repository.Commit) bool {
	t := &a.commitTree
	reader, ok := a.session.(repository.CommitTreeSession)
	if !ok {
		return false
	}
	changed := false
	if t.hash != commit.Hash || t.root != a.snapshot.Root {
		a.dropCommitTree()
		if t.root != a.snapshot.Root {
			t.open, t.path, t.selected, t.filter = nil, "", -1, ""
		}
		t.hash, t.root = commit.Hash, a.snapshot.Root
		t.inside, t.asked = map[string][]repository.CommitTreeEntry{}, map[string]bool{}
		var ctx context.Context
		ctx, t.stop = context.WithCancel(a.repositoryWork.Context())
		t.ctx = ctx
		changed = true
	}
	var missing []string
	if !t.asked[""] {
		missing = append(missing, "")
		for folder := range t.open {
			missing = append(missing, folder)
		}
	}
	refolded := false
	for _, fold := range t.folds {
		folded := a.fileTreeCollapsed[fold.key]
		refolded = refolded || folded != fold.folded
		if !folded && !t.asked[fold.path] {
			missing = append(missing, fold.path)
		}
	}
	if len(missing) > 0 {
		a.readCommitFolders(reader, commit.Hash, missing)
		changed = true
	}
	filter := strings.TrimSpace(t.filter)
	if filter != "" {
		a.matchCommitFiles(reader, commit.Hash, filter)
		if t.matched != filter {
			// The rows there are stay until the answer is in.
			filter = t.rowsFilter
		}
	}
	if filter != t.rowsFilter || filter == "" && (refolded || t.version != t.rowsFor) || filter != "" && t.rowsFor != -t.matchSerial {
		chosen := t.path
		if t.rowsFilter == "" && filter == "" && t.selected >= 0 && t.selected < len(t.rows) {
			chosen = t.rows[t.selected].path
		}
		if filter == "" {
			t.rows, t.folds = a.commitTreeRows()
			t.rowsFor = t.version
		} else {
			t.rows, t.folds, t.rowsFor = make([]fileTreeRow, len(t.matches)), nil, -t.matchSerial
			for i, match := range t.matches {
				t.rows[i] = fileTreeRow{path: match, name: path.Base(match)}
			}
			t.list.ScrollTo(0, 0)
		}
		t.rowsFilter = filter
		t.selected = slices.IndexFunc(t.rows, func(row fileTreeRow) bool { return row.path == chosen })
		if t.reveal && filter == "" && t.selected >= 0 {
			t.reveal = false
			t.list.ScrollIntoView(t.selected)
		}
		changed = true
	}
	if t.path != "" && t.shown != t.path && len(t.inside) > 0 {
		a.readCommitTreeFile(reader, commit.Hash, t.path)
		changed = true
	}
	return changed
}

// matchCommitFiles ranks the files of the commit for filter as fzf does, which
// Quick open does too. Neither the reading nor the matching holds the window up.
func (a *app) matchCommitFiles(reader repository.CommitTreeSession, hash, filter string) {
	t := &a.commitTree
	if !t.allAsked {
		t.allAsked = true
		serial, ctx := t.serial, t.ctx
		go func() {
			defer a.recoverBackground()
			all, err := reader.CommitTreePaths(ctx, hash)
			a.updateChanged(func() bool {
				if t.serial != serial {
					return false
				}
				t.all, t.allRead = all, err == nil
				if err != nil {
					t.err = safeError(err)
				}
				return true
			})
		}()
	}
	if !t.allRead || t.matched == filter || t.matching == filter {
		return
	}
	if t.stopMatch != nil {
		t.stopMatch.Store(true)
	}
	stop := new(atomic.Bool)
	t.matchSerial++
	t.stopMatch, t.matching = stop, filter
	serial, all := t.matchSerial, t.all
	go func() {
		defer a.recoverBackground()
		matches, done := filterCodePathsFzfCancelable(all, filter, stop)
		if !done {
			return
		}
		matches = slices.Clone(matches[:min(len(matches), codeFilterShownLimit)])
		a.updateChanged(func() bool {
			if t.matchSerial != serial {
				return false
			}
			t.matches, t.matched, t.matching = matches, filter, ""
			return true
		})
	}()
}

// setCommitTreeFilter is each change of the search. The tree that comes back
// after it is open at the file chosen meanwhile.
func (a *app) setCommitTreeFilter() {
	t := &a.commitTree
	if strings.TrimSpace(t.filter) != "" {
		return
	}
	if t.stopMatch != nil {
		t.stopMatch.Store(true)
	}
	t.matchSerial++
	t.matches, t.matched, t.matching = nil, "", ""
	if t.path == "" || t.rowsFilter == "" {
		return
	}
	if t.open == nil {
		t.open = map[string]bool{}
	}
	t.reveal = true
	for folder := path.Dir(t.path); folder != "."; folder = path.Dir(folder) {
		t.open[folder] = true
		delete(a.fileTreeCollapsed, fileTreeCollapseKey(fileTreeAllScope, folder))
	}
}

func (a *app) readCommitFolders(reader repository.CommitTreeSession, hash string, folders []string) {
	t := &a.commitTree
	if t.open == nil {
		t.open = map[string]bool{}
	}
	for _, folder := range folders {
		t.asked[folder] = true
		if folder != "" {
			t.open[folder] = true
		}
	}
	t.loading++
	t.err = ""
	serial, ctx := t.serial, t.ctx
	go func() {
		defer a.recoverBackground()
		entries, err := reader.CommitTree(ctx, hash, folders)
		inside := commitTreeInside(entries)
		a.updateChanged(func() bool {
			if t.serial != serial {
				return false
			}
			t.loading--
			if err != nil {
				t.err = safeError(err)
				return true
			}
			if a.fileTreeCollapsed == nil {
				a.fileTreeCollapsed = map[string]bool{}
			}
			for _, folder := range folders {
				t.inside[folder] = inside[folder]
				for _, entry := range inside[folder] {
					if entry.Folder && !t.open[entry.Path] {
						a.fileTreeCollapsed[fileTreeCollapseKey(fileTreeAllScope, entry.Path)] = true
					}
				}
			}
			t.version++
			return true
		})
	}()
}

// commitTreeInside sorts entries by the folder they are in, its folders first.
func commitTreeInside(entries []repository.CommitTreeEntry) map[string][]repository.CommitTreeEntry {
	type named struct {
		entry repository.CommitTreeEntry
		lower string
	}
	groups := map[string][]named{}
	for _, entry := range entries {
		folder := entry.Path[:max(strings.LastIndexByte(entry.Path, '/'), 0)]
		groups[folder] = append(groups[folder], named{entry, strings.ToLower(entry.Path)})
	}
	inside := make(map[string][]repository.CommitTreeEntry, len(groups))
	for folder, group := range groups {
		slices.SortStableFunc(group, func(x, y named) int {
			if x.entry.Folder != y.entry.Folder {
				if x.entry.Folder {
					return -1
				}
				return 1
			}
			return strings.Compare(x.lower, y.lower)
		})
		sorted := make([]repository.CommitTreeEntry, len(group))
		for i := range group {
			sorted[i] = group[i].entry
		}
		inside[folder] = sorted
	}
	return inside
}

// commitTreeRows are the rows of the folders that are read and open, and the
// folders among them.
func (a *app) commitTreeRows() ([]fileTreeRow, []commitTreeFold) {
	t := &a.commitTree
	rows := make([]fileTreeRow, 0, len(t.rows))
	var folds []commitTreeFold
	var add func(folder string, depth int)
	add = func(folder string, depth int) {
		for _, entry := range t.inside[folder] {
			row := fileTreeRow{path: entry.Path, name: path.Base(entry.Path), depth: depth}
			if !entry.Folder {
				rows = append(rows, row)
				continue
			}
			row.source = -1
			rows = append(rows, row)
			key := fileTreeCollapseKey(fileTreeAllScope, entry.Path)
			folded := a.fileTreeCollapsed[key]
			folds = append(folds, commitTreeFold{entry.Path, key, folded})
			if !folded {
				add(entry.Path, depth+1)
			}
		}
	}
	add("", 0)
	return rows, folds
}

func (a *app) readCommitTreeFile(reader repository.CommitTreeSession, hash, file string) {
	t := &a.commitTree
	if t.stopFile != nil {
		t.stopFile()
	}
	t.fileSerial++
	serial := t.fileSerial
	ctx, stop := context.WithCancel(t.ctx)
	// The last file's text goes at once: it must never be under this one's name.
	t.stopFile, t.shown, t.state, t.note, t.caption = stop, file, nil, "", ""
	go func() {
		defer a.recoverBackground()
		defer stop()
		read, err := reader.CommitTreeFile(ctx, hash, file)
		text, note, caption := commitTreeText(read)
		a.updateChanged(func() bool {
			if t.fileSerial != serial {
				return false
			}
			switch {
			case err != nil:
				t.note = safeError(err)
			case note != "":
				t.note = note
			default:
				t.state, t.caption = newCodeEditorState(file, text), caption
				a.applyCodeEditorPreferences(t.state)
				t.state.ReadOnly = true
			}
			return true
		})
	}()
}

// commitTreeText is the text of file, or a note of why it has none to show.
func commitTreeText(file repository.CommitTreeFile) (text []byte, note, caption string) {
	switch {
	case file.Missing:
		return nil, tr("This commit does not have the file."), ""
	case file.Submodule != "":
		return nil, trf("This is a submodule: another repository, at commit %s.", file.Submodule), ""
	case file.Absent:
		return nil, tr("The content of this file has not been downloaded, as in a partial clone."), ""
	case file.TooLarge:
		return nil, tr("This file is too large to show here."), ""
	case file.Link:
		return nil, trf("This is a symbolic link to %s.", string(file.Data)), ""
	}
	text, _ = textencoding.Decode(file.Data)
	switch {
	case bytes.IndexByte(text, 0) >= 0:
		return nil, tr("This file is binary, so its text is not shown."), ""
	case hasHugeLine(text):
		return nil, tr("This file is too large to show here."), ""
	case !utf8.Valid(text):
		caption = tr("Unknown encoding: some characters cannot be shown")
	}
	return text, "", caption
}

func (a *app) selectCommitTreeRow(row int) {
	t := &a.commitTree
	if row < 0 || row >= len(t.rows) {
		return
	}
	t.selected = row
	if t.rows[row].isDirectory() {
		return
	}
	t.path = t.rows[row].path
}

// commitTreeTab is every file of the chosen commit, with the chosen one beside
// them as the commit has it.
func (a *app) commitTreeTab(chosen func() (repository.Commit, bool)) {
	t := &a.commitTree
	sync := func() {
		if commit, ok := chosen(); ok && a.syncCommitTree(commit) {
			redraw()
		}
	}
	ui.Watch(uiRevision().Get, func(_, _ int) { sync() })
	ui.OnCleanup(safeEvent0(a.dropCommitTree))
	services := currentServices()
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		paneSplit(&t.width, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.PaddingEnd(commitDetailsPaneGap/2)).Children(func() {
				ui.Show(live(func() bool { return t.err != "" }), func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(live(func() string { return t.err })).Style(s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
						navButton(tr("Retry")).OnClick(handler(func() { t.hash = "" }))
					})
				})
				a.commitTreeSearch()
				type shape struct{ waiting, unmatched bool }
				ui.DynamicOn(live(func() shape {
					filter := strings.TrimSpace(t.filter)
					searching := filter != "" && t.matched != filter && t.err == ""
					return shape{len(t.rows) == 0 && (t.loading > 0 || searching), len(t.rows) == 0 && filter != "" && !searching}
				}), func(now shape) {
					switch {
					case now.waiting:
						loadingPane("Loading files", "Loading files…")
						return
					case now.unmatched:
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Text(tr("No files match this filter")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
						})
						return
					}
					guides := treeGuidesOf(func() []fileTreeRow { return t.rows })
					t.list.Selected, t.list.Chosen = &t.selected, a.selectCommitTreeRow
					t.list.Key = func(row int) any { return fileTreeKey(t.rows, row) }
					t.list.Label = func(row int) string { return fileTreeLabel(t.rows, row) }
					a.keyboardList(&t.list, func() []fileTreeRow { return t.rows },
						func(row fileTreeRow) fileTreeRow { return row },
						func(item fileTreeRow, row ui.ListRow) { a.commitTreeRow(item, row, guides, services) }).
						Style(s.Grow(1), s.MinHeight(0))
				})
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0), s.PaddingStart(commitDetailsPaneGap/2), s.Gap(6)).Children(func() {
				a.commitTreeFile()
			})
		})
	})
}

// commitTreeSearch filters the files by name. Enter opens the best match, and
// Down goes on into the list.
func (a *app) commitTreeSearch() {
	t := &a.commitTree
	field := searchField(bind(&t.filter)).Placeholder(tr("Search files"))
	field.OnChange(handler(a.setCommitTreeFilter))
	first := func() {
		if len(t.rows) > 0 && t.rowsFilter != "" && t.rowsFilter == strings.TrimSpace(t.filter) {
			a.selectCommitTreeRow(0)
			t.list.Choose(0)
		}
	}
	field.OnSubmit(handler(first))
	field.OnShortcut(0, ui.KeyDown, handler(func() {
		if len(t.rows) > 0 {
			first()
			t.list.Focus()
		}
	}))
	recordedField(field.Element).Label(tr("Search the files at this commit")).Style(s.Width(s.Fill), s.NoShrink(true), s.Margin(0, 0, 4, 0))
}

func (a *app) commitTreeRow(item fileTreeRow, row ui.ListRow, guides treeGuideSource, services uiServices) {
	if item.isDirectory() {
		ui.DynamicOn(row.Selected, func(selected bool) {
			directory := a.fileTreeDirectoryRow(fileTreeAllScope, item, selected, foldOnly)
			noContextMenu(directory)
			guides.decorate(directory, item, row)
		})
		return
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 8, 6, float32(8+treeIndentStep*item.depth)))
	guides.decorate(element, item, row).Children(func() {
		fileTypeMark(item.path, 13, row.Selected)
		folder := path.Dir(item.path)
		if item.depth > 0 || folder == "." {
			ui.Text(item.name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(item.path)
			return
		}
		// A match of the search stands alone, so it says where it is.
		ui.Text(item.name).Style(s.NoShrink(true), s.SingleLine(true)).Tooltip(item.path)
		ui.Text(folder).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), smallText(1), restyled(func(t *ui.Theme) s.Attr {
			if row.Selected() {
				return s.TextColor(t.AccentText)
			}
			return s.TextColor(t.TextMuted)
		}))
	})
	element.ObserveInput(a.rightClickChooses(handler(func() { a.commitTree.list.chooseRow(row.Index()) })))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) { a.commitTreeFileMenu(m, item.path, services) }))
}

func (a *app) commitTreeFileMenu(m *ui.Menu, file string, services uiServices) {
	a.openInEditorItems(m, file)
	m.Separator()
	m.Item(tr("Find file histories")).OnClick(handler(func() { a.openFileHistory(file) }))
	m.Separator()
	a.copyPathItems(m, services, file)
}

func (a *app) commitTreeFile() {
	t := &a.commitTree
	type shown struct {
		path, note, caption string
		state               *editor.State
	}
	ui.DynamicOn(live(func() shown {
		if t.shown != t.path {
			return shown{path: t.path}
		}
		return shown{t.path, t.note, t.caption, t.state}
	}), func(now shown) {
		center := ui.Column().Style
		switch {
		case now.path == "":
			center(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("Select a file to see it as this commit has it.")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		case now.note != "":
			center(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(12)).Children(func() {
				ui.Text(now.note).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		case now.state == nil:
			loadingPane("Loading files", "Loading files…")
			return
		}
		ui.Text(now.path).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted), smallText(1)).Tooltip(now.path)
		if now.caption != "" {
			ui.Text(now.caption).Style(s.TextColor(s.Palette.Warning), smallText(1))
		}
		editor.View(now.state).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	})
}
