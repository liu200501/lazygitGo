package app

import (
	"reflect"
	"slices"

	"github.com/egoist/mygo/ui/editor"
)

// A file open in several columns has an editor view in each, on one buffer: an
// edit shows in all of them, and each keeps its own caret and scroll.
// document.state is the view of the focused column, or of the one that had the
// focus last, so what acts on "the document's editor" acts where the user is.
// The others are its mirrors.

// Full-file blame is each view's own: blameFull is that of document.state, and
// blameViews of the mirrors. The note beside the caret's line shows only in
// document.state.

// viewBlameFull reports whether view shows the whole file's blame.
func (d *codeDocument) viewBlameFull(view *editor.State) bool {
	if view == d.state {
		return d.blameFull
	}
	return d.blameViews[view]
}

// anyViewBlameFull reports whether some view does, so its gutter is wanted.
func (d *codeDocument) anyViewBlameFull() bool {
	wanted := false
	d.eachView(func(view *editor.State) { wanted = wanted || d.viewBlameFull(view) })
	return wanted
}

// codeColumnsHolding is the ids of the columns with a tab for path.
func (a *app) codeColumnsHolding(path string) []int {
	var ids []int
	for i := range a.code.columnCount() {
		if column := a.code.columnAt(i); slices.Contains(column.tabs, path) {
			ids = append(ids, column.id)
		}
	}
	return ids
}

// eachView runs fn with every view of the document.
func (d *codeDocument) eachView(fn func(*editor.State)) {
	if d.state == nil {
		return
	}
	fn(d.state)
	for _, view := range d.views {
		if view != d.state && view.Buffer == d.state.Buffer {
			fn(view)
		}
	}
}

// codeViewState is the editor state the column of id shows document in. A
// column of -1 is a view outside the Editor.
func (a *app) codeViewState(document *codeDocument, column int) *editor.State {
	if column < 0 || document.state == nil || len(document.views) == 0 {
		return document.state
	}
	view := document.views[column]
	if view != nil && view.Buffer == document.state.Buffer {
		return view
	}
	// The document's state was made anew, as by a reload: so are its mirrors.
	taken := false
	for other, shown := range document.views {
		taken = taken || other != column && shown == document.state
	}
	view = document.state
	if taken {
		view = mirrorCodeView(document)
	}
	document.views[column] = view
	if view != document.state {
		syncCodeDocumentInlays(document)
		setCodeLineAnnotations(document, document.lineAnnotations)
	}
	return view
}

// The callbacks that answer later show their answer in document.state, so only
// that view has them.
func dropCodeViewRequests(view *editor.State) {
	view.OnCompletion, view.OnHover, view.OnSignatureHelp = nil, nil, nil
	view.OnCodeActions, view.OnRename = nil, nil
}

// copyCodeViewSettings gives a view everything the app set on another, its
// buffer and the room for its own blame aside.
func copyCodeViewSettings(to, from *editor.State) {
	source, target := reflect.ValueOf(from).Elem(), reflect.ValueOf(to).Elem()
	for i := range source.NumField() {
		if field := source.Type().Field(i); field.IsExported() && field.Name != "Buffer" && field.Name != "LineAnnotationWidth" {
			target.Field(i).Set(source.Field(i))
		}
	}
}

func mirrorCodeView(document *codeDocument) *editor.State {
	view := &editor.State{BracketColors: true, Buffer: document.state.Buffer}
	copyCodeViewSettings(view, document.state)
	dropCodeViewRequests(view)
	view.SetDiagnostics(view.Buffer.Version(), document.state.Diagnostics())
	return view
}

// followCodeMirror keeps a mirror set up as the document's state is.
func followCodeMirror(document *codeDocument, view *editor.State) {
	if view == nil || view == document.state || document.state == nil || view.Buffer != document.state.Buffer {
		return
	}
	copyCodeViewSettings(view, document.state)
	dropCodeViewRequests(view)
	view.Refresh()
}

// adoptCodeView makes view the document's state.
func adoptCodeView(document *codeDocument, view *editor.State) {
	previous := document.state
	if view == nil || previous == nil || view == previous || view.Buffer != previous.Buffer {
		return
	}
	copyCodeViewSettings(view, previous)
	dropCodeViewRequests(previous)
	full := document.blameViews[view]
	delete(document.blameViews, view)
	if document.blameFull {
		if document.blameViews == nil {
			document.blameViews = map[*editor.State]bool{}
		}
		document.blameViews[previous] = true
	}
	document.blameFull = full
	document.state = view
	// The caret's line is now this view's.
	document.blameInlays, document.blameOffsets, document.blameAnnotationSet = nil, nil, false
	syncCodeDocumentInlays(document)
	previous.Refresh()
	view.Refresh()
}

// adoptFocusedCodeView follows the focus: the file on screen in the focused
// column has its state there.
func (a *app) adoptFocusedCodeView() {
	if document := a.activeCodeDocument(); document != nil {
		adoptCodeView(document, document.views[a.code.id])
	}
}

// trimCodeViews drops the views of columns that no longer hold the file.
func (a *app) trimCodeViews(path string) {
	document := a.code.documents[path]
	if document == nil {
		return
	}
	holding := a.codeColumnsHolding(path)
	for column := range document.markdownViews {
		if !slices.Contains(holding, column) {
			delete(document.markdownViews, column)
			delete(document.markdownPlaces, column)
		}
	}
	if len(document.views) == 0 {
		return
	}
	var kept *editor.State
	for column, view := range document.views {
		if !slices.Contains(holding, column) {
			delete(document.views, column)
		} else if kept == nil || view == document.state {
			kept = view
		}
	}
	// The column of the document's state left: one that stayed takes over.
	adoptCodeView(document, kept)
	if len(holding) < 2 {
		document.views = nil
	}
}

// duplicateCodeView opens a view of path for the column to, beside the one the
// column from has.
func (a *app) duplicateCodeView(path string, from, to int) {
	// The new column opens as the one it comes from shows Markdown.
	if shown, ok := a.code.markdownShown[from]; ok {
		a.code.markdownShown[to] = shown
	}
	if editing, ok := a.code.markdownEditing[from]; ok {
		a.code.markdownEditing[to] = editing
	}
	document := a.code.documents[path]
	if document == nil || document.state == nil {
		return
	}
	if place, ok := document.markdownPlaces[from]; ok {
		document.markdownPlaces[to] = place
	}
	if document.views == nil {
		document.views = map[int]*editor.State{from: document.state}
	}
	view := mirrorCodeView(document)
	document.views[to] = view
	syncCodeDocumentInlays(document)
	setCodeLineAnnotations(document, document.lineAnnotations)
	// It starts where the other one is.
	source := a.codeViewState(document, from)
	view.GoTo(source.CursorPos())
}

// moveCodeView takes a column's view of path along as its tab moves.
func (a *app) moveCodeView(path string, from, to int) {
	document := a.code.documents[path]
	if document == nil {
		return
	}
	if place, ok := document.markdownPlaces[from]; ok {
		document.markdownPlaces[to] = place
	}
	if len(document.views) == 0 {
		return
	}
	if _, there := document.views[to]; !there && document.views[from] != nil {
		document.views[to] = document.views[from]
		delete(document.views, from)
	}
}

// setCodeLineAnnotations gives the blame gutter to the views that show it.
func setCodeLineAnnotations(document *codeDocument, annotations []editor.LineAnnotation) {
	document.lineAnnotations = annotations
	width := document.blameGutterWidth
	if width <= 0 {
		width = codeBlameGutterWidth
	}
	document.eachView(func(view *editor.State) {
		if annotations != nil && document.viewBlameFull(view) {
			view.LineAnnotationWidth = width
			view.SetLineAnnotations(annotations)
		} else {
			view.LineAnnotationWidth = 0
			view.SetLineAnnotations(nil)
		}
	})
}
