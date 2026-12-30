package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// codeBookmark marks one line of a file. Line counts from 0. Text is the
// line's own text, kept so a bookmark can find its line again after the file
// changed outside the editor; offset is where the line starts in the open
// buffer, which edits move.
type codeBookmark struct {
	Line  int    `json:"line"`
	Label string `json:"label,omitempty"`
	Text  string `json:"text,omitempty"`
	// End marks the last line of a bookmarked selection; the first line is an
	// ordinary bookmark.
	End    bool `json:"end,omitempty"`
	offset int
}

// bookmarkStore keeps every workspace's bookmarks in one file of the user's
// data directory: workspace root, then file, then its bookmarks.
type bookmarkStore struct {
	path       string
	workspaces map[string]map[string][]codeBookmark
}

func loadBookmarkStore(path string) *bookmarkStore {
	store := &bookmarkStore{path: path, workspaces: map[string]map[string][]codeBookmark{}}
	if path == "" {
		return store
	}
	var file struct {
		Workspaces map[string]map[string][]codeBookmark `json:"workspaces"`
	}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &file) == nil && file.Workspaces != nil {
		store.workspaces = file.Workspaces
	}
	return store
}

func (b *bookmarkStore) get(root, file string) []codeBookmark {
	return slices.Clone(b.workspaces[root][file])
}

// set stores a file's bookmarks, dropping the entry when there are none, and
// writes the store. Failing to write loses only persistence, not the bookmarks.
func (b *bookmarkStore) set(root, file string, marks []codeBookmark) {
	if len(marks) == 0 {
		delete(b.workspaces[root], file)
		if len(b.workspaces[root]) == 0 {
			delete(b.workspaces, root)
		}
	} else {
		if b.workspaces[root] == nil {
			b.workspaces[root] = map[string][]codeBookmark{}
		}
		b.workspaces[root][file] = slices.Clone(marks)
	}
	b.save()
}

func (b *bookmarkStore) save() {
	if b.path == "" {
		return
	}
	data, err := json.MarshalIndent(map[string]any{"workspaces": b.workspaces}, "", "  ")
	if err != nil || os.MkdirAll(filepath.Dir(b.path), 0o755) != nil {
		return
	}
	temporary := b.path + ".tmp"
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, b.path)
	}
}

// moveBookmarkOffset carries the offset of a line's start through the changes
// of one edit, which are in order and in the coordinates of the text before it.
// Text added right at the offset pushes the line down with its content.
func moveBookmarkOffset(offset int, changes []editor.Change) int {
	moved := offset
	for _, change := range changes {
		switch {
		case offset >= change.OldEnd:
			moved = offset + change.NewEnd - change.OldEnd
		case offset > change.OldStart:
			return change.NewStart
		}
	}
	return moved
}

// relocateBookmark finds the line a bookmark belongs to when the text no
// longer matches: the nearest line with the same text, else the line it had.
func relocateBookmark(lines func(int) string, count int, mark codeBookmark) int {
	line, _ := findBookmarkLine(lines, count, mark)
	return line
}

// findBookmarkLine is relocateBookmark that also says whether the text was
// found: a file that was replaced has none of the lines its bookmarks marked.
func findBookmarkLine(lines func(int) string, count int, mark codeBookmark) (int, bool) {
	line := min(max(mark.Line, 0), max(count-1, 0))
	want := strings.TrimSpace(mark.Text)
	if want == "" || count == 0 || strings.TrimSpace(lines(line)) == want {
		return line, true
	}
	for distance := 1; distance < count; distance++ {
		for _, candidate := range []int{line - distance, line + distance} {
			if candidate >= 0 && candidate < count && strings.TrimSpace(lines(candidate)) == want {
				return candidate, true
			}
		}
	}
	return line, false
}

func (a *app) bookmarks() *bookmarkStore {
	if a.code.bookmarkStore == nil {
		path := ""
		if a.pathUserData != "" {
			path = filepath.Join(a.pathUserData, "bookmarks.json")
		}
		a.code.bookmarkStore = loadBookmarkStore(path)
	}
	return a.code.bookmarkStore
}

func bookmarkLineText(document *codeDocument, line int) string {
	if line < 0 || line >= document.state.Buffer.LineCount() {
		return ""
	}
	return strings.TrimSpace(document.state.Buffer.Line(line))
}

// syncCodeBookmarks keeps a document's bookmarks on their lines: it reads them
// when the file has loaded, follows the edits since it last looked, and shows
// them in the gutter.
func (a *app) syncCodeBookmarks(document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil || document.loading || !document.loaded {
		return
	}
	state, buffer := document.state, document.state.Buffer
	state.GutterMarkColumn = true
	state.GutterMarkHint = editor.GutterMark{Color: style.Palette.Accent.Alpha(0.35), Icon: editor.GutterBookmark}
	state.OnGutterMarkClick = safeEvent(func(line int) { a.toggleCodeBookmark(document, line) })

	version := buffer.Version()
	switch {
	case !document.bookmarksReady:
		snapshot := buffer.Snapshot()
		saved := a.bookmarks().get(a.snapshot.Root, document.path)
		kept := saved[:0]
		for _, mark := range saved {
			line, found := findBookmarkLine(buffer.Line, buffer.LineCount(), mark)
			if !found {
				// The file was replaced: nothing of the marked line is left.
				continue
			}
			mark.Line, mark.offset = line, snapshot.LineStart(line)
			kept = append(kept, mark)
		}
		document.bookmarks, document.bookmarksReady, document.bookmarkVersion = normalizeBookmarks(kept), true, version
		if len(kept) != len(saved) {
			a.bookmarks().set(a.snapshot.Root, document.path, document.bookmarks)
		}
	case document.bookmarkVersion != version:
		changes, _, ok := buffer.ChangesSince(document.bookmarkVersion)
		before := bookmarkLines(document.bookmarks)
		for i := range document.bookmarks {
			mark := &document.bookmarks[i]
			if ok {
				for _, edit := range changes {
					mark.offset = moveBookmarkOffset(mark.offset, edit)
				}
				mark.Line = buffer.Pos(min(mark.offset, buffer.Len())).Line
			} else {
				mark.Line = relocateBookmark(buffer.Line, buffer.LineCount(), *mark)
			}
			mark.offset = buffer.Snapshot().LineStart(mark.Line)
			mark.Text = bookmarkLineText(document, mark.Line)
		}
		document.bookmarks = normalizeBookmarks(document.bookmarks)
		document.bookmarkVersion = version
		if !slices.Equal(before, bookmarkLines(document.bookmarks)) {
			a.bookmarks().set(a.snapshot.Root, document.path, document.bookmarks)
		}
	}
	a.applyCodeGutterMarks(document)
}

func bookmarkLines(marks []codeBookmark) []int {
	lines := make([]int, len(marks))
	for i, mark := range marks {
		lines[i] = mark.Line
	}
	return lines
}

// normalizeBookmarks sorts by line and keeps one bookmark for each, the first
// with a label if several landed on the same line.
func normalizeBookmarks(marks []codeBookmark) []codeBookmark {
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].Line < marks[j].Line })
	out := marks[:0]
	for _, mark := range marks {
		if n := len(out); n > 0 && out[n-1].Line == mark.Line {
			if out[n-1].Label == "" {
				out[n-1].Label = mark.Label
			}
			out[n-1].End = out[n-1].End && mark.End
			continue
		}
		out = append(out, mark)
	}
	return out
}

// applyCodeGutterMarks shows the diagnostics' icons and the bookmarks together.
func (a *app) applyCodeGutterMarks(document *codeDocument) {
	if document == nil || document.state == nil {
		return
	}
	marks := slices.Clone(document.lensMarks)
	for _, mark := range document.bookmarks {
		tip := mark.Label
		if tip == "" {
			tip = mark.Text
		}
		color, kind := style.Palette.Accent, tr("Bookmark")
		if mark.End {
			color, kind = style.Palette.Success, tr("Bookmark end")
		}
		marks = append(marks, editor.GutterMark{
			Line: mark.Line, Color: color, Icon: editor.GutterBookmark, Tooltip: kind + ": " + tip,
		})
	}
	document.state.GutterMarks = marks
}

// toggleCodeBookmark sets or removes the bookmark of a line.
func (a *app) toggleCodeBookmark(document *codeDocument, line int) {
	if document == nil || document.state == nil || !document.bookmarksReady || line < 0 || line >= document.state.Buffer.LineCount() {
		return
	}
	if i := slices.IndexFunc(document.bookmarks, func(mark codeBookmark) bool { return mark.Line == line }); i >= 0 {
		document.bookmarks = slices.Delete(document.bookmarks, i, i+1)
	} else {
		document.bookmarks = normalizeBookmarks(append(document.bookmarks, codeBookmark{
			Line: line, Text: bookmarkLineText(document, line), offset: document.state.Buffer.Snapshot().LineStart(line),
		}))
	}
	a.bookmarks().set(a.snapshot.Root, document.path, document.bookmarks)
	a.applyCodeGutterMarks(document)
	document.state.Refresh()
	a.refreshBookmarkedFiles()
	redraw()
}

// toggleCodeBookmarkAtCaret is the shortcut's bookmark: the line the caret is on.
func (a *app) toggleCodeBookmarkAtCaret() {
	if document := a.activeCodeDocument(); document != nil && document.state != nil {
		a.toggleCodeBookmark(document, document.state.CursorPos().Line)
	}
}

// jumpToCodeBookmark moves the caret to the next or previous bookmark of the
// file, wrapping at its ends.
func (a *app) jumpToCodeBookmark(forward bool) {
	document := a.activeCodeDocument()
	if document == nil || document.state == nil || len(document.bookmarks) == 0 {
		return
	}
	current := document.state.CursorPos().Line
	target := document.bookmarks[0].Line
	if !forward {
		target = document.bookmarks[len(document.bookmarks)-1].Line
	}
	for _, mark := range document.bookmarks {
		if forward && mark.Line > current {
			target = mark.Line
			break
		}
		if !forward && mark.Line < current {
			target = mark.Line
		}
	}
	document.state.GoTo(editor.Pos{Line: target})
	document.state.ScrollTo(target)
	redraw()
}

// codeEditorActionShortcuts runs the keys of the app's own actions, which the
// Settings page can change: they are read as the key arrives.
func (a *app) codeEditorActionShortcuts(pane ui.Element) {
	pane.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		if a.settings.DisableShortcuts {
			return false
		}
		resolution := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings)
		for _, item := range append([]editorNavigationAction{
			{editorShortcutBookmarkToggleID, a.toggleCodeBookmarkAtCaret},
			{editorShortcutBookmarkNextID, func() { a.jumpToCodeBookmark(true) }},
			{editorShortcutBookmarkPreviousID, func() { a.jumpToCodeBookmark(false) }},
		}, a.editorNavigationActions()...) {
			for _, binding := range resolution.byID[item.id] {
				if event.Mods == binding.Mods && event.Key == binding.Key {
					item.run()
					return true
				}
			}
		}
		return false
	}))
}

// bookmarkedFilePaths are the files of this workspace that have bookmarks and
// still exist, sorted. A file that is gone keeps its bookmarks in the store, so
// they are back if the file is, but it is left out of every list.
func (a *app) bookmarkedFilePaths() []string {
	root := a.snapshot.Root
	if root == "" {
		return nil
	}
	var existing map[string]bool
	if a.code.filesLoaded {
		existing = make(map[string]bool, len(a.code.files))
		for _, path := range a.code.files {
			existing[path] = true
		}
	}
	var paths []string
	for path, marks := range a.bookmarks().workspaces[root] {
		if len(marks) > 0 && (existing == nil || existing[path]) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths
}

// followBookmarkRenames moves a file's bookmarks to the name Git reports it was
// renamed to, when the new name has none of its own.
func (a *app) followBookmarkRenames() {
	root := a.snapshot.Root
	if root == "" {
		return
	}
	store := a.bookmarks()
	for _, file := range a.snapshot.Files {
		if file.PreviousPath == "" || file.Path == file.PreviousPath {
			continue
		}
		old := store.get(root, file.PreviousPath)
		if len(old) == 0 || len(store.get(root, file.Path)) > 0 {
			continue
		}
		store.set(root, file.Path, old)
		store.set(root, file.PreviousPath, nil)
		if document := a.code.documents[file.PreviousPath]; document != nil {
			document.bookmarks, document.bookmarksReady = nil, false
		}
	}
}

// selectionBookmarkLines are the first and last line a selection covers. A
// selection that ends at the start of a line does not reach into it.
func selectionBookmarkLines(snapshot editor.Snapshot, selection editor.Selection) (first, last int) {
	first = snapshot.LineOf(selection.Start())
	end := selection.End()
	last = snapshot.LineOf(end)
	if end > selection.Start() && end == snapshot.LineStart(last) && last > first {
		last--
	}
	return first, last
}

// bookmarkSelection bookmarks the first line of the selection and, in another
// color, its last line; when both are already bookmarked it removes them.
func (a *app) bookmarkSelection(document *codeDocument, first, last int) {
	if document == nil || document.state == nil || !document.bookmarksReady || first < 0 || last >= document.state.Buffer.LineCount() || first >= last {
		return
	}
	has := func(line int) bool {
		return slices.ContainsFunc(document.bookmarks, func(mark codeBookmark) bool { return mark.Line == line })
	}
	if has(first) && has(last) {
		document.bookmarks = slices.DeleteFunc(document.bookmarks, func(mark codeBookmark) bool { return mark.Line == first || mark.Line == last })
	} else {
		snapshot := document.state.Buffer.Snapshot()
		for _, line := range []int{first, last} {
			if !has(line) {
				document.bookmarks = append(document.bookmarks, codeBookmark{
					Line: line, Text: bookmarkLineText(document, line), End: line == last, offset: snapshot.LineStart(line),
				})
			}
		}
		document.bookmarks = normalizeBookmarks(document.bookmarks)
	}
	a.bookmarks().set(a.snapshot.Root, document.path, document.bookmarks)
	a.applyCodeGutterMarks(document)
	document.state.Refresh()
	a.refreshBookmarkedFiles()
	redraw()
}

// codeBookmarkMenu is the context menu's bookmark entry: for the line the
// caret is on, or for the first and last line of a selection over several.
func (a *app) codeBookmarkMenu(menu *ui.Menu, document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil || !document.bookmarksReady {
		return
	}
	selection := document.state.Selection()
	first, last := selectionBookmarkLines(document.state.Buffer.Snapshot(), selection)
	if !selection.Empty() && first < last {
		set := slices.ContainsFunc(document.bookmarks, func(mark codeBookmark) bool { return mark.Line == first }) &&
			slices.ContainsFunc(document.bookmarks, func(mark codeBookmark) bool { return mark.Line == last })
		label := tr("Bookmark Selection (start and end)")
		if set {
			label = tr("Remove Selection Bookmarks")
		}
		menu.Item(label).OnClick(a.on(func() { a.bookmarkSelection(document, first, last) }))
		return
	}
	line := document.state.CursorPos().Line
	label := tr("Bookmark This Line")
	if slices.ContainsFunc(document.bookmarks, func(mark codeBookmark) bool { return mark.Line == line }) {
		label = tr("Remove Bookmark")
	}
	menu.Item(label).Shortcut(ui.Ctrl|ui.Alt, ui.KeyK).OnClick(a.on(func() { a.toggleCodeBookmark(document, line) }))
}

// refreshBookmarkedFiles quietly redraws the explorer's list when it shows
// the bookmarked files, so a file whose last bookmark was just removed (or
// whose first was just set) leaves or joins it at once.
func (a *app) refreshBookmarkedFiles() {
	if a.code.explorer.scope != scopeBookmarked {
		return
	}
	a.syncExplorerScope()
	if a.code.treeDirty {
		a.syncCodeTree()
	}
}

// bookmarkCount is how many bookmarks a file of this workspace has.
func (a *app) bookmarkCount(path string) int {
	if a.snapshot.Root == "" {
		return 0
	}
	return len(a.bookmarks().get(a.snapshot.Root, path))
}
