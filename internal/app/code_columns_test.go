package app

import (
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func columnTabs(a *app) [][]string {
	var out [][]string
	for i := range a.code.columnCount() {
		out = append(out, slices.Clone(a.code.columnAt(i).tabs))
	}
	return out
}

func requireColumns(t *testing.T, h *harness, want ...[]string) {
	t.Helper()
	got := columnTabs(h.app)
	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
}

func columnsHarness(t *testing.T) *harness {
	t.Helper()
	h := menuTestApp(t)
	stubCodeWorkspace(t, map[string]string{"one.go": "package one\n", "two.go": "package two\n", "three.go": "package three\n"})
	openCodePageForTest(t, h, 3)
	for _, name := range []string{"one.go", "two.go"} {
		h.app.openPinnedCodeFile(name, 0)
		waitForCodeDocument(t, h, name)
	}
	h.refresh()
	return h
}

// twoColumns is one.go on the left and two.go alone on the right.
func twoColumns(t *testing.T) *harness {
	t.Helper()
	h := columnsHarness(t)
	h.app.moveCodeTabBeside("two.go", h.app.code.id, h.app.code.id, codeSideRight)
	h.refresh()
	requireColumns(t, h, []string{"one.go"}, []string{"two.go"})
	return h
}

func TestCodeOpeningFindsTheColumnHoldingTheFile(t *testing.T) {
	h := twoColumns(t)
	h.app.openCodeFile("one.go", 0)
	h.refresh()
	requireColumns(t, h, []string{"one.go"}, []string{"two.go"})
	if h.app.code.active != "one.go" || h.app.code.focus != 0 {
		t.Fatalf("focused %q in column %d", h.app.code.active, h.app.code.focus)
	}
	// A new file opens in the focused column.
	h.app.openPinnedCodeFile("three.go", 0)
	waitForCodeDocument(t, h, "three.go")
	h.refresh()
	requireColumns(t, h, []string{"one.go", "three.go"}, []string{"two.go"})
}

func TestCodeColumnClosesWithItsLastTab(t *testing.T) {
	h := twoColumns(t)
	h.app.closeCodeFile("two.go")
	h.refresh()
	requireColumns(t, h, []string{"one.go"})
	if h.app.code.active != "one.go" {
		t.Fatalf("active = %q", h.app.code.active)
	}
}

func TestCodeSplitShowsTheSameFileInBothColumns(t *testing.T) {
	h := columnsHarness(t)
	h.tester.Key(ui.Cmd, ui.KeyBackslash)
	h.refresh()
	h.refresh()
	requireColumns(t, h, []string{"one.go", "two.go"}, []string{"two.go"})
	document := h.app.code.documents["two.go"]
	left, right := document.views[h.app.code.columnAt(0).id], document.views[h.app.code.columnAt(1).id]
	if left == nil || right == nil || left == right || left.Buffer != right.Buffer {
		t.Fatalf("views = %p and %p", left, right)
	}
	if document.state != right || right.OnCompletion == nil || left.OnCompletion != nil {
		t.Fatal("the new column's view is not the document's state")
	}
	// Typing on one side shows on the other, and each keeps its own caret.
	first, _ := h.tester.Find("Editor column")
	click := func(part float32) {
		h.tester.ClickAt(ui.Point{X: first.X + (1270-first.X)*part, Y: first.Y + 300})
		h.refresh()
		h.refresh()
	}
	click(0.25)
	if document.state != left || left.OnCompletion == nil || right.OnCompletion != nil {
		t.Fatal("pressing the left column did not move the state there")
	}
	before := right.CursorPos()
	h.tester.Type("x")
	h.refresh()
	if !strings.Contains(left.Buffer.String(), "x") || right.Buffer.String() != left.Buffer.String() {
		t.Fatalf("buffers differ: %q and %q", left.Buffer.String(), right.Buffer.String())
	}
	if left.CursorPos() == right.CursorPos() && right.CursorPos() != before {
		t.Fatal("the other column's caret followed")
	}
	if os.Getenv("COLUMN_SHOT") != "" {
		f, _ := os.Create(os.Getenv("COLUMN_SHOT"))
		png.Encode(f, h.tester.Image())
		f.Close()
	}
	// Closing one side keeps the file and its unsaved text, without asking.
	h.app.closeCodeFile("two.go")
	h.refresh()
	requireColumns(t, h, []string{"one.go"}, []string{"two.go"})
}

func TestCodeClosingOneSideKeepsUnsavedText(t *testing.T) {
	for _, side := range []int{0, 1} {
		h := columnsHarness(t)
		h.app.closeCodeFile("one.go")
		h.app.splitCodeRight()
		h.refresh()
		requireColumns(t, h, []string{"two.go"}, []string{"two.go"})
		document := h.app.code.documents["two.go"]
		h.app.focusPane("code-editor")
		h.refresh()
		h.tester.Type("unsaved")
		h.refresh()
		h.app.focusCodeColumn(h.app.code.columnAt(side).id)
		h.app.closeCodeFile("two.go")
		h.refresh()
		requireColumns(t, h, []string{"two.go"})
		if h.app.confirm != nil {
			t.Fatal("closing one of two views asked to save")
		}
		if h.app.code.documents["two.go"] != document || document.views != nil ||
			!strings.Contains(document.state.Buffer.String(), "unsaved") || document.state.OnCompletion == nil {
			t.Fatalf("side %d lost the document: same=%v views=%d text=%q completion=%v", side, h.app.code.documents["two.go"] == document, len(document.views), document.state.Buffer.String(), document.state.OnCompletion != nil)
		}
		// The last view does ask.
		h.app.closeCodeFile("two.go")
		h.refresh()
		if h.app.confirm == nil {
			t.Fatal("closing the last view of unsaved text did not ask")
		}
		requireColumns(t, h, []string{"two.go"})
	}
}

func TestCodeSplitWithOneTabFromHeaderAndMenu(t *testing.T) {
	h := columnsHarness(t)
	h.app.closeCodeFile("two.go")
	h.refresh()
	if err := h.tester.Click("Split the editor right"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	requireColumns(t, h, []string{"one.go"}, []string{"one.go"})
	h.app.closeCodeFile("one.go")
	h.refresh()
	requireColumns(t, h, []string{"one.go"})
	tab, ok := h.tester.Find("Editor tab one.go")
	if !ok {
		t.Fatal("no tab")
	}
	h.tester.RightClickAt(ui.Point{X: tab.X + tab.W/2, Y: tab.Y + tab.H/2})
	h.refresh()
	if err := h.tester.Click("Split Right"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	requireColumns(t, h, []string{"one.go"}, []string{"one.go"})
	// Dragging one view onto the other column's leaves one.
	h.app.moveCodeTab("one.go", h.app.code.columnAt(1).id, h.app.code.columnAt(0).id, "")
	h.refresh()
	requireColumns(t, h, []string{"one.go"})
	if document := h.app.code.documents["one.go"]; document == nil || document.views != nil {
		t.Fatal("the merged file kept mirrors")
	}
}

func TestCodeClickFocusesItsColumnAndDragMovesTabs(t *testing.T) {
	h := columnsHarness(t)
	h.app.openPinnedCodeFile("three.go", 0)
	waitForCodeDocument(t, h, "three.go")
	h.app.moveCodeTabBeside("three.go", h.app.code.id, h.app.code.id, codeSideRight)
	h.refresh()
	requireColumns(t, h, []string{"one.go", "two.go"}, []string{"three.go"})
	if err := h.tester.Click("Editor tab one.go"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.code.focus != 0 || h.app.code.active != "one.go" {
		t.Fatalf("focused %q in column %d", h.app.code.active, h.app.code.focus)
	}
	rect := func(label string) ui.Rect {
		r, ok := h.tester.Find(label)
		if !ok {
			t.Fatalf("%q is not drawn", label)
		}
		return r
	}
	center := func(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }
	drag := func(label string, to ui.Point) {
		t.Helper()
		from := center(rect(label))
		h.tester.Drag(from, to)
		h.refresh()
		h.refresh()
	}
	// Onto a tab: before it.
	drag("Editor tab two.go", center(rect("Editor tab three.go")))
	requireColumns(t, h, []string{"one.go"}, []string{"two.go", "three.go"})
	if os.Getenv("COLUMN_SHOT") != "" {
		f, _ := os.Create(os.Getenv("COLUMN_SHOT"))
		png.Encode(f, h.tester.Image())
		f.Close()
	}
	// The last tab of a column leaving closes it.
	drag("Editor tab one.go", center(rect("Editor tab two.go")))
	requireColumns(t, h, []string{"one.go", "two.go", "three.go"})
	// The side of a column: a column of its own there.
	body := rect("Editor column")
	drag("Editor tab three.go", ui.Point{X: body.X + body.W - 20, Y: body.Y + body.H/2})
	requireColumns(t, h, []string{"one.go", "two.go"}, []string{"three.go"})
}

// Typing and saving must reach the column pressed in, never the one focused
// before.
func TestCodeSavingActsOnTheColumnTypedIn(t *testing.T) {
	h := menuTestApp(t)
	written := stubCodeWorkspace(t, map[string]string{"one.go": "package one\n", "two.go": "package two\n"})
	openCodePageForTest(t, h, 2)
	for _, name := range []string{"one.go", "two.go"} {
		h.app.openPinnedCodeFile(name, 0)
		waitForCodeDocument(t, h, name)
	}
	h.refresh()
	h.app.moveCodeTabBeside("two.go", h.app.code.id, h.app.code.id, codeSideRight)
	h.refresh()
	h.refresh()
	requireColumns(t, h, []string{"one.go"}, []string{"two.go"})
	for _, column := range []struct {
		file string
		x    float32
	}{{"one.go", 0.25}, {"two.go", 0.75}, {"one.go", 0.25}} {
		first, ok := h.tester.Find("Editor column")
		if !ok {
			t.Fatal("no editor column")
		}
		// The first column starts the editor area; the window ends it.
		at := first.X + (1270-first.X)*column.x
		h.tester.ClickAt(ui.Point{X: at, Y: first.Y + 300})
		h.refresh()
		if h.app.code.active != column.file {
			t.Fatalf("a press in %s left %s focused", column.file, h.app.code.active)
		}
		before := h.app.code.documents[column.file].state.Buffer.String()
		h.tester.Type("x")
		h.refresh()
		if got := h.app.code.documents[column.file].state.Buffer.String(); got == before {
			t.Fatalf("typing did not reach %s", column.file)
		}
		clear(written)
		h.tester.Key(ui.Cmd, ui.KeyS)
		h.waitFor(t, "the save of "+column.file, func() bool { return len(written) > 0 })
		if _, ok := written[column.file]; !ok || len(written) != 1 {
			t.Fatalf("saving %s wrote %v", column.file, written)
		}
	}
}

// However many columns there are, the language servers have one button, and its
// panel opens once.
func TestCodeColumnsShareOneLanguageServerButton(t *testing.T) {
	h := columnsHarness(t)
	h.app.splitCodeRight()
	h.app.splitCodeRight()
	h.refresh()
	count := func() int {
		n := 0
		for _, node := range h.tester.AccessAll() {
			if node.Name == "Language servers" || node.Name == "Configure language servers" {
				n++
			}
		}
		return n
	}
	if got := count(); got != 1 {
		t.Fatalf("%d language server buttons in three columns", got)
	}
}

func TestCodeSplitDownNestsUnderAColumn(t *testing.T) {
	h := columnsHarness(t)
	h.tester.Key(ui.Cmd, ui.KeyBackslash)
	h.refresh()
	h.tester.Key(ui.Cmd|ui.Alt, ui.KeyBackslash)
	h.refresh()
	h.refresh()
	requireColumns(t, h, []string{"one.go", "two.go"}, []string{"two.go"}, []string{"two.go"})
	columns := h.tester.AccessAll()
	var boxes []ui.Rect
	for _, node := range columns {
		if node.Name == "Editor column" {
			boxes = append(boxes, node.Bounds)
		}
	}
	if len(boxes) != 3 || boxes[1].X != boxes[2].X || boxes[2].Y <= boxes[1].Y || boxes[0].H <= boxes[1].H {
		t.Fatalf("columns at %v", boxes)
	}
	if os.Getenv("COLUMN_SHOT") != "" {
		f, _ := os.Create(os.Getenv("COLUMN_SHOT"))
		png.Encode(f, h.tester.Image())
		f.Close()
	}
	h.app.closeCodeFile("two.go")
	h.refresh()
	requireColumns(t, h, []string{"one.go", "two.go"}, []string{"two.go"})
	if h.app.code.layout == nil || h.app.code.layout.vertical {
		t.Fatalf("layout = %s", h.app.codeColumnsKey())
	}
}

func TestCodeDropZoneTakesTheNearestEdge(t *testing.T) {
	bounds := ui.Rect{X: 100, Y: 100, W: 400, H: 200}
	for _, test := range []struct {
		x, y float32
		want codeSide
	}{
		{300, 200, codeSideNone}, {110, 200, codeSideLeft}, {490, 200, codeSideRight},
		{300, 110, codeSideUp}, {300, 290, codeSideDown}, {110, 298, codeSideDown},
	} {
		if got := codeDropAt(bounds, ui.Point{X: test.x, Y: test.y}).side; got != test.want {
			t.Errorf("side at %v,%v = %d, want %d", test.x, test.y, got, test.want)
		}
	}
}

// Full-file blame is turned on for one column, not for the file in all of them.
func TestCodeColumnsHaveTheirOwnFullBlame(t *testing.T) {
	hash := strings.Repeat("a", 40)
	session := &codeBlameTestSession{lines: []repository.BlameLine{
		{Hash: hash, Author: "Ada", Subject: "First", Date: "2026-01-02", Text: "one"},
		{Hash: hash, Author: "Ada", Subject: "First", Date: "2026-01-02", Text: "two"},
	}}
	h, document := openCodeBlameTextDocument(t, session, "one\ntwo\n")
	h.waitFor(t, "blame", func() bool { return document.blameLoaded })
	h.app.splitCodeRight()
	h.refresh()
	h.refresh()
	views := func() (left, right *editor.State) {
		return document.views[h.app.code.columnAt(0).id], document.views[h.app.code.columnAt(1).id]
	}
	press := func(column int) {
		t.Helper()
		var buttons []ui.Rect
		for _, node := range h.tester.AccessAll() {
			if node.Name == "Git Blame" {
				buttons = append(buttons, node.Bounds)
			}
		}
		if len(buttons) != 2 {
			t.Fatalf("%d blame buttons", len(buttons))
		}
		b := buttons[column]
		h.tester.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		h.refresh()
		h.refresh()
	}
	check := func(when string, wantLeft, wantRight bool) {
		t.Helper()
		left, right := views()
		for _, view := range []struct {
			name  string
			state *editor.State
			want  bool
		}{{"left", left, wantLeft}, {"right", right, wantRight}} {
			shown := len(view.state.LineAnnotations()) > 0 && view.state.LineAnnotationWidth > 0
			hidden := len(view.state.LineAnnotations()) == 0 && view.state.LineAnnotationWidth == 0
			if view.want && !shown || !view.want && !hidden {
				t.Fatalf("%s: the %s column has %d annotations, width %v", when, view.name,
					len(view.state.LineAnnotations()), view.state.LineAnnotationWidth)
			}
		}
	}
	check("at first", false, false)
	press(0)
	check("left on", true, false)
	if os.Getenv("COLUMN_SHOT") != "" {
		f, _ := os.Create(os.Getenv("COLUMN_SHOT"))
		png.Encode(f, h.tester.Image())
		f.Close()
	}
	press(1)
	check("both on", true, true)
	press(0)
	check("right only", false, true)
	// Closing the other column leaves the blame as this one has it.
	h.app.focusCodeColumn(h.app.code.columnAt(0).id)
	h.app.closeCodeFile("notes.txt")
	h.refresh()
	if !document.blameFull || len(document.state.LineAnnotations()) == 0 {
		t.Fatal("the column that stayed lost its blame")
	}
}

// Each column has its own Markdown switches; a new column opens as the one it
// was split from.
func TestCodeColumnsSwitchMarkdownPreviewApart(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"notes.md": "# Title\n\nbody\n"})
	openRealCodeDocument(t, h, "notes.md")
	h.app.settings.MarkdownPreview, h.app.settings.MarkdownEditing = false, false
	left := h.app.code.id
	h.app.toggleCodeMarkdown(left)
	h.app.splitCodeRight()
	h.refresh()
	right := h.app.code.id
	if right == left || !h.app.codeMarkdownShown(right) {
		t.Fatal("the new column did not open as the one split")
	}
	h.app.toggleCodeMarkdown(right)
	if !h.app.codeMarkdownShown(left) || h.app.codeMarkdownShown(right) {
		t.Fatalf("shown: left %v, right %v", h.app.codeMarkdownShown(left), h.app.codeMarkdownShown(right))
	}
	h.app.toggleCodeMarkdown(right)
	h.app.setCodeMarkdownEditing(right, true)
	if h.app.codeMarkdownEditing(left) || !h.app.codeMarkdownEditing(right) {
		t.Fatalf("editing: left %v, right %v", h.app.codeMarkdownEditing(left), h.app.codeMarkdownEditing(right))
	}
	for range 4 {
		h.refresh()
	}
	// The left column is still source beside preview, the right one the editor.
	if _, ok := h.tester.AccessNamed("Markdown preview"); !ok {
		t.Fatal("no preview")
	}
	if !h.app.settings.MarkdownEditing || !h.app.settings.MarkdownPreview {
		t.Fatal("the last choice was not saved")
	}
}
