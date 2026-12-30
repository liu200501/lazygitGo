package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func openGoDocumentWithLanguageServer(t *testing.T, files map[string]string,
	request func(string, any, func(json.RawMessage, error))) (*harness, *fakeLanguageServerConnection, *codeDocument) {
	t.Helper()
	connection := newFakeLanguageServerConnection()
	connection.request = request
	stubLanguageServerConnection(t, func(languageServerLaunch) (languageServerConnection, error) {
		return connection, nil
	})
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, len(files))
	h.app.openCodeFile("main.go", 0)
	document := waitForCodeDocument(t, h, "main.go")
	h.waitFor(t, "the language server", func() bool { return h.app.lsp.goServer == connection })
	return h, connection, document
}

func TestCustomOnlyExtensionInstallsEditorLanguageCallbacks(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.LanguageServers = map[string]languageServerSettings{
		"custom-example": {
			Disabled: true, Path: "example-ls",
			Custom: &customLanguageServerDefinition{
				Name: "Example", Extensions: map[string]string{".example": "example"},
			},
		},
	}
	document := &codeDocument{path: "main.example", state: &editor.State{Buffer: editor.NewBuffer("example\n")}}
	h.app.configureGoLanguageDocument(document)
	if document.state.OnHover == nil || document.state.OnDefinition == nil || document.state.OnCompletion == nil || document.state.RenderHover == nil {
		t.Fatal("a custom-only extension did not install the editor language callbacks")
	}
}

func TestLanguageServerUTF16PositionsRoundTrip(t *testing.T) {
	text := "first\nA😀界Z\n"
	for _, offset := range []int{0, 3, 6, 7, 11, 14, 15, len(text)} {
		position := languageServerPositionAt(text, offset)
		if got := languageServerOffsetAt(text, position); got != offset {
			t.Errorf("offset %d -> %+v -> %d", offset, position, got)
		}
	}
	if got := languageServerPositionAt(text, strings.Index(text, "界")); got.Line != 1 || got.Character != 3 {
		t.Fatalf("position before 界 = %+v, want line 1 UTF-16 character 3", got)
	}
}

func TestGoLanguageServerHoverAndCompletionsReachTheEditor(t *testing.T) {
	requests := make(chan string, 4)
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nfunc main() { fm }\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		requests <- method
		switch method {
		case "textDocument/hover":
			result(json.RawMessage(`{"contents":{"kind":"markdown","value":"func **main**()"},"range":{"start":{"line":0,"character":8},"end":{"line":0,"character":12}}}`), nil)
		case "textDocument/completion":
			result(json.RawMessage(`{"items":[{"label":"fmt","detail":"package fmt","kind":9,"insertText":"fmt"},{"label":"func","kind":15,"insertText":"func ${1:name}() {$0}","insertTextFormat":2}]}`), nil)
		}
	})

	document.state.Select(9, 9)
	if !document.state.Run(editor.ShowHover) {
		t.Fatal("the editor did not request hover information")
	}
	h.updates.waitForUpdate(t)
	h.refresh()
	if got := <-requests; got != "textDocument/hover" {
		t.Fatalf("hover sent %q", got)
	}
	if document.hoverState == nil || document.hoverState.Buffer.String() != "func **main**()" {
		t.Fatalf("hover response = %#v", document.hoverState)
	}

	offset := strings.Index(document.state.Buffer.String(), "fm") + 2
	document.state.Select(offset, offset)
	if !document.state.Run(editor.ShowCompletions) {
		t.Fatal("the editor did not request completions")
	}
	h.updates.waitForUpdate(t)
	h.refresh()
	if got := <-requests; got != "textDocument/completion" {
		t.Fatalf("completion sent %q", got)
	}
	if !h.tester.HasText("package fmt") {
		t.Fatalf("completion response is not visible: %q", h.texts())
	}
}

func TestLanguageServerHoverUnwrapsSingleCodeBlock(t *testing.T) {
	code := "(property) DnDContextType.abortControllerRef: React.MutableRefObject<AbortControllerMap<string>>"
	response, _ := json.Marshal(map[string]any{
		"contents": map[string]string{"kind": "markdown", "value": "```typescript\n" + code + "\n```"},
	})
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nvar abortControllerRef int\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			result(response, nil)
		}
	})
	offset := strings.Index(document.state.Buffer.String(), "abortControllerRef")
	document.state.Select(offset, offset)
	document.state.Run(editor.ShowHover)
	h.updates.waitForUpdate(t)
	h.refresh()
	if document.hoverState == nil {
		t.Fatal("the hover response was not adopted")
	}
	if got := document.hoverState.Buffer.String(); got != code {
		t.Fatalf("hover still contains its Markdown fence: %q", got)
	}
	if language := document.hoverState.Buffer.Language(); language == nil || language.Name != "TypeScript" {
		t.Fatalf("unwrapped hover language = %#v, want TypeScript", language)
	}
}

func TestLanguageServerHoverRemovesFencesFromMixedMarkdown(t *testing.T) {
	content := "```xml\n<class 'EMSBaseOperator'>\n```\n\n---\nEMS Base Operator\n\n```python\noperator.run()\n```"
	response, _ := json.Marshal(map[string]any{
		"contents": map[string]string{"kind": "markdown", "value": content},
	})
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nvar operator int\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			result(response, nil)
		}
	})
	offset := strings.Index(document.state.Buffer.String(), "operator")
	document.state.Select(offset, offset)
	document.state.Run(editor.ShowHover)
	h.updates.waitForUpdate(t)
	h.refresh()
	if document.hoverState == nil {
		t.Fatal("the mixed Markdown hover was not adopted")
	}
	got := document.hoverState.Buffer.String()
	if strings.Contains(got, "```") || !strings.Contains(got, "<class 'EMSBaseOperator'>") ||
		!strings.Contains(got, "EMS Base Operator") || !strings.Contains(got, "operator.run()") {
		t.Fatalf("mixed hover was not cleaned without dropping content: %q", got)
	}
}

func TestLanguageServerMarkedCodeKeepsItsLanguage(t *testing.T) {
	raw := json.RawMessage(`{"language":"go","value":"func helper() int"}`)
	if got := languageServerMarkupText(raw); got != "```go\nfunc helper() int\n```" {
		t.Fatalf("marked code = %q", got)
	}
}

func TestGoLanguageServerRejectsAStaleHover(t *testing.T) {
	var answer func(json.RawMessage, error)
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			answer = result
		}
	})
	document.state.Select(9, 9)
	document.state.Run(editor.ShowHover)
	if answer == nil {
		t.Fatal("hover request was not sent")
	}
	document.state.Insert("x")
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}
	answer(json.RawMessage(`{"contents":"stale hover"}`), nil)
	h.updates.waitForUpdate(t)
	h.refresh()
	if h.tester.HasText("stale hover") {
		t.Fatal("a response for the previous buffer version became visible")
	}
	if repaint {
		t.Fatal("a stale language-server response repainted the window")
	}
}

func TestGoLanguageServerHiddenHoverDoesNotRetainPopup(t *testing.T) {
	var answer func(json.RawMessage, error)
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			answer = result
		}
	})
	document.state.Select(9, 9)
	document.state.Run(editor.ShowHover)
	if answer == nil {
		t.Fatal("hover request was not sent")
	}
	h.app.workspaceTab = sectionChanges
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}

	answer(json.RawMessage(`{"contents":"hidden Go hover"}`), nil)
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a hover response for a hidden workspace repainted the window")
	}
	if document.hoverState != nil {
		t.Fatal("a hidden workspace retained language-server hover state")
	}
	h.app.workspaceTab = sectionCode
	h.refresh()
	if h.tester.HasText("hidden Go hover") {
		t.Fatal("the hidden hover appeared after revisiting the document")
	}
}

func TestGoLanguageServerBackgroundDocumentCompletionDoesNotRetainPopup(t *testing.T) {
	var answer func(json.RawMessage, error)
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go":  "package main\nvar value = 1\n",
		"other.go": "package other\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/completion" {
			answer = result
		}
	})
	offset := strings.Index(document.state.Buffer.String(), "value") + len("value")
	document.state.Select(offset, offset)
	document.state.Run(editor.ShowCompletions)
	if answer == nil {
		t.Fatal("completion request was not sent")
	}

	// Keep both documents open while the response belongs to the background one.
	h.app.code.preview = ""
	h.app.openPinnedCodeFile("other.go", 0)
	waitForCodeDocument(t, h, "other.go")
	// Blame reads call updateChanged from their own goroutines. Let every queued
	// result consume the original function before replacing it for this test.
	for _, document := range h.app.code.documents {
		document := document
		if document.blameLoading {
			h.waitFor(t, "the background blame read", func() bool { return !document.blameLoading })
		}
	}
	h.settle(t)
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}
	answer(json.RawMessage(`{"items":[{"label":"valueDetails","detail":"background Go completion","kind":9,"insertText":"valueDetails"}]}`), nil)
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a completion response for a background document repainted the window")
	}
	h.app.openPinnedCodeFile("main.go", 0)
	h.refresh()
	if h.tester.HasText("background Go completion") {
		t.Fatal("the background completion appeared after revisiting its document")
	}
}

func TestGoLanguageServerEmptyHoverDoesNotRepaint(t *testing.T) {
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			result(json.RawMessage(`{"contents":""}`), nil)
		}
	})
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}
	document.state.Select(9, 9)
	document.state.Run(editor.ShowHover)
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("an empty language-server response repainted the window")
	}
}

func additionalLanguageServerPopupTestApp(t *testing.T) (*harness, *codeDocument, *codeDocument, *fakeLanguageServerConnection) {
	t.Helper()
	h := menuTestApp(t)
	document := &codeDocument{path: "main.tsx", state: &editor.State{Buffer: editor.NewBuffer("const value = 1\n")}}
	other := &codeDocument{path: "other.tsx", state: &editor.State{Buffer: editor.NewBuffer("const other = 2\n")}}
	h.app.workspaceTab = sectionCode
	h.app.code.documents = map[string]*codeDocument{
		document.path: document,
		other.path:    other,
	}
	h.app.code.tabs = []string{document.path, other.path}
	h.app.code.active = document.path
	h.app.code.files = []string{document.path, other.path}
	h.app.code.filesLoaded = true

	connection := newFakeLanguageServerConnection()
	profile, _ := languageServerProfileByID("typescript")
	h.app.settings.LanguageServers = map[string]languageServerSettings{profile.ID: {}}
	server := &managedLanguageServer{
		profile: profile, connection: connection, documents: make(map[string]uint64),
	}
	h.app.lsp.additional = map[string]*managedLanguageServer{profile.ID: server}
	h.refresh()
	return h, document, other, connection
}

func TestAdditionalLanguageServerHiddenHoverDoesNotRetainPopup(t *testing.T) {
	h, document, _, connection := additionalLanguageServerPopupTestApp(t)
	var answer func(json.RawMessage, error)
	connection.request = func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			answer = result
		}
	}
	h.app.requestAdditionalLanguageHover(document, editor.HoverRequest{Offset: 6})
	if answer == nil {
		t.Fatal("the additional language-server hover request was not sent")
	}
	h.app.workspaceTab = sectionChanges
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}

	answer(json.RawMessage(`{"contents":"hidden managed hover"}`), nil)
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a managed hover response for a hidden workspace repainted the window")
	}
	if document.hoverState != nil {
		t.Fatal("a hidden workspace retained managed language-server hover state")
	}
	h.app.workspaceTab = sectionCode
	h.refresh()
	if h.tester.HasText("hidden managed hover") {
		t.Fatal("the hidden managed hover appeared after revisiting the document")
	}
}

func TestAdditionalLanguageServerBackgroundDocumentCompletionDoesNotRetainPopup(t *testing.T) {
	h, document, other, connection := additionalLanguageServerPopupTestApp(t)
	var answer func(json.RawMessage, error)
	connection.request = func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/completion" {
			answer = result
		}
	}
	offset := strings.Index(document.state.Buffer.String(), "value") + len("value")
	document.state.Select(offset, offset)
	h.app.requestAdditionalLanguageCompletions(document, editor.CompletionRequest{Offset: offset, Prefix: "value"}, nil)
	if answer == nil {
		t.Fatal("the additional language-server completion request was not sent")
	}
	h.app.code.active = other.path
	h.app.code.activeTab = 1
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}

	answer(json.RawMessage(`{"items":[{"label":"valueDetails","detail":"background managed completion","kind":9,"insertText":"valueDetails"}]}`), nil)
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a managed completion response for a background document repainted the window")
	}
	h.app.code.active = document.path
	h.app.code.activeTab = 0
	h.refresh()
	if h.tester.HasText("background managed completion") {
		t.Fatal("the background managed completion appeared after revisiting its document")
	}
}

func TestAdditionalLanguageServerEmptyHoverDoesNotRepaint(t *testing.T) {
	h := menuTestApp(t)
	document := &codeDocument{path: "main.tsx", state: &editor.State{Buffer: editor.NewBuffer("const value = 1\n")}}
	h.app.code.documents = map[string]*codeDocument{document.path: document}
	connection := newFakeLanguageServerConnection()
	var answer func(json.RawMessage, error)
	connection.request = func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			answer = result
		}
	}
	profile, _ := languageServerProfileByID("typescript")
	h.app.settings.LanguageServers = map[string]languageServerSettings{profile.ID: {}}
	server := &managedLanguageServer{
		profile: profile, connection: connection, documents: make(map[string]uint64),
	}
	h.app.lsp.additional = map[string]*managedLanguageServer{profile.ID: server}
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}

	h.app.requestAdditionalLanguageHover(document, editor.HoverRequest{Offset: 6})
	if answer == nil {
		t.Fatal("the additional language-server request was not sent")
	}
	answer(json.RawMessage(`{"contents":""}`), nil)
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("an empty additional language-server response repainted the window")
	}
}

func TestGoLanguageServerDefinitionJumpsAndNavigatesBack(t *testing.T) {
	var requestedPosition languageServerPosition
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go":   "package main\nfunc main() { Thing() }\n",
		"target.go": "package target\nvar 😀Thing = 1\n",
	}, func(method string, params any, result func(json.RawMessage, error)) {
		if method != "textDocument/definition" {
			return
		}
		data, _ := json.Marshal(params)
		var position languageServerTextPosition
		_ = json.Unmarshal(data, &position)
		requestedPosition = position.Position
		result(json.RawMessage(`{"uri":"file:///work/project/target.go","range":{"start":{"line":1,"character":6},"end":{"line":1,"character":11}}}`), nil)
	})

	h.refresh()
	for _, label := range []string{"Navigate back", "Navigate forward"} {
		if _, found := h.tester.AccessByRole(ui.RoleButton, label); found {
			t.Fatalf("%s is visible before the document has navigation history", label)
		}
	}

	offset := strings.Index(document.state.Buffer.String(), "Thing")
	document.state.Select(offset, offset)
	if !document.state.Run(editor.GoToDefinition) {
		t.Fatal("F12 definition action was not handled")
	}
	h.updates.waitForUpdate(t)
	target := waitForCodeDocument(t, h, "target.go")
	if requestedPosition.Line != 1 || requestedPosition.Character != 14 {
		t.Fatalf("definition request position = %+v", requestedPosition)
	}
	if got := target.state.CursorPos(); got.Line != 1 || got.Col != 8 {
		t.Fatalf("UTF-16 definition target opened at %+v, want line 1 byte column 8", got)
	}
	if len(h.app.code.back) != 1 {
		t.Fatalf("definition jump left history %#v", h.app.code.back)
	}
	h.refresh()
	back, backVisible := h.tester.AccessByRole(ui.RoleButton, "Navigate back")
	forward, forwardVisible := h.tester.AccessByRole(ui.RoleButton, "Navigate forward")
	outline, outlineVisible := h.tester.AccessByRole(ui.RoleButton, "Outline")
	if !backVisible || !forwardVisible || !outlineVisible {
		t.Fatal("definition jump did not reveal navigation beside Outline")
	}
	if back.Bounds.X+back.Bounds.W > forward.Bounds.X || forward.Bounds.X+forward.Bounds.W > outline.Bounds.X {
		t.Fatalf("navigation is not ordered Back, Forward, Outline: back=%+v forward=%+v outline=%+v", back.Bounds, forward.Bounds, outline.Bounds)
	}
	h.app.navigateCodeHistory(true)
	waitForCodeDocument(t, h, "main.go")
	if h.app.code.active != "main.go" || len(h.app.code.forward) != 1 {
		t.Fatalf("Back navigation active=%q forward=%#v", h.app.code.active, h.app.code.forward)
	}
	h.refresh()
	if err := h.tester.Click("Navigate forward"); err != nil {
		t.Fatalf("click Forward beside Outline: %v", err)
	}
	h.refresh()
	waitForCodeDocument(t, h, "target.go")
	if h.app.code.active != "target.go" {
		t.Fatalf("Forward navigation active=%q, want target.go", h.app.code.active)
	}
}

func TestGoLanguageServerPublishesDiagnostics(t *testing.T) {
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nvar 😀bad = missing\n",
	}, nil)
	version := document.state.Buffer.Version()
	params, _ := json.Marshal(map[string]any{
		"uri":     "file:///work/project/main.go",
		"version": version,
		"diagnostics": []any{map[string]any{
			"range": map[string]any{
				"start": map[string]int{"line": 1, "character": 6},
				"end":   map[string]int{"line": 1, "character": 9},
			},
			"severity": 1, "message": "undefined: bad", "source": "compiler",
		}},
	})
	h.app.handleGoLanguageServerNotification(h.app.lsp.goSeq, "textDocument/publishDiagnostics", params)
	h.updates.waitForUpdate(t)
	h.refresh()
	diagnostics := document.state.Diagnostics()
	if len(diagnostics) != 1 || diagnostics[0].Start != strings.Index(document.state.Buffer.String(), "bad") ||
		diagnostics[0].Message != "undefined: bad" || diagnostics[0].Severity != editor.SeverityError {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}

	for _, stale := range []bool{false, true} {
		repaint := true
		h.app.updateChanged = func(fn func() bool) {
			h.app.update(func() { repaint = fn() })
		}
		sequence := h.app.lsp.goSeq
		if stale {
			sequence--
		}
		h.app.handleGoLanguageServerNotification(sequence, "textDocument/publishDiagnostics", params)
		h.updates.waitForUpdate(t)
		if repaint {
			t.Fatalf("duplicate diagnostics (stale=%v) repainted the window", stale)
		}
	}

	repaint := false
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}
	cleared, _ := json.Marshal(map[string]any{
		"uri": "file:///work/project/main.go", "version": version, "diagnostics": []any{},
	})
	h.app.handleGoLanguageServerNotification(h.app.lsp.goSeq, "textDocument/publishDiagnostics", cleared)
	h.updates.waitForUpdate(t)
	if !repaint || len(document.state.Diagnostics()) != 0 {
		t.Fatalf("clearing diagnostics repaint = %v, diagnostics = %#v", repaint, document.state.Diagnostics())
	}

	// Diagnostics remain current while another workspace is visible, but must
	// not repaint a window that does not render this editor.
	h.app.workspaceTab = sectionChanges
	repaint = true
	h.app.handleGoLanguageServerNotification(h.app.lsp.goSeq, "textDocument/publishDiagnostics", params)
	h.updates.waitForUpdate(t)
	if repaint || len(document.state.Diagnostics()) != 1 {
		t.Fatalf("hidden diagnostics repaint = %v, diagnostics = %#v", repaint, document.state.Diagnostics())
	}

	h.app.workspaceTab = sectionCode
	h.app.code.active = ""
	document.languageDiagnostics[goLanguageServerID] = nil
	document.state.SetDiagnostics(version, nil)
	repaint = true
	h.app.handleGoLanguageServerNotification(h.app.lsp.goSeq, "textDocument/publishDiagnostics", params)
	h.updates.waitForUpdate(t)
	if repaint || len(document.state.Diagnostics()) != 1 {
		t.Fatalf("background-document diagnostics repaint = %v, diagnostics = %#v", repaint, document.state.Diagnostics())
	}
}

func TestGoLanguageServerReportsWorkspaceErrors(t *testing.T) {
	h, _, _ := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\n",
	}, nil)
	params, _ := json.Marshal(map[string]any{
		"type":    4,
		"message": "go.mod:3: invalid go version '1.27.3': must match format 1.23",
	})
	h.app.handleGoLanguageServerNotification(h.app.lsp.goSeq, "window/showMessage", params)
	h.updates.waitForUpdate(t)
	h.refresh()
	if !strings.Contains(h.app.lsp.goError, "Update gopls") {
		t.Fatalf("workspace error = %q", h.app.lsp.goError)
	}
	if h.tester.HasText("gopls issue") || !h.tester.HasText("gopls cannot analyze this workspace") {
		t.Fatalf("workspace error notification changed: %q", h.texts())
	}
	// The error toast occupies the same top-right corner as the status icon.
	// Dismiss it before hovering the control, as a user would.
	if err := h.tester.Click("Dismiss notification"); err != nil {
		t.Fatal(err)
	}
	button, ok := h.tester.Find("Language servers")
	if !ok {
		t.Fatal("the workspace error has no language-server status icon")
	}
	h.tester.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	h.refresh()
	if !h.tester.HasText("Go (gopls)") || !h.tester.HasText("Error") {
		t.Fatalf("the status panel does not identify the failed server: %q", h.texts())
	}
	row, ok := h.tester.Find("Language servers: Go (gopls)")
	if !ok {
		t.Fatal("the failed server row is missing")
	}
	h.tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	h.tester.Advance(700 * time.Millisecond)
	h.refresh()
	if !h.tester.HasText("Update gopls") {
		t.Fatalf("the status panel does not expose the workspace error detail: %q", h.texts())
	}
}

func TestGoLanguageServerOpensExternalDefinitionsReadOnly(t *testing.T) {
	external := filepath.Join(t.TempDir(), "fmt", "print.go")
	if err := os.MkdirAll(filepath.Dir(external), 0o755); err != nil {
		t.Fatal(err)
	}
	const externalText = "package fmt\nfunc Println() {}\n"
	if err := os.WriteFile(external, []byte(externalText), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := languageServerFileURI(external)
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nfunc main() { Println() }\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/definition" {
			response, _ := json.Marshal(languageServerLocation{
				URI: uri, Range: languageServerRange{Start: languageServerPosition{Line: 1, Character: 5}},
			})
			result(response, nil)
		}
	})
	originalRead := readWorkingFile
	readWorkingFile = func(name string) ([]byte, error) {
		if filepath.Clean(name) == filepath.Clean(external) {
			return os.ReadFile(name)
		}
		return originalRead(name)
	}

	offset := strings.Index(document.state.Buffer.String(), "Println")
	document.state.Select(offset, offset)
	document.state.Run(editor.GoToDefinition)
	h.updates.waitForUpdate(t)
	target := waitForCodeDocument(t, h, filepath.Clean(external))
	if !target.readOnly || target.diskPath != filepath.Clean(external) || target.state.Buffer.String() != externalText {
		t.Fatalf("external definition = readOnly %v, disk %q, text %q", target.readOnly, target.diskPath, target.state.Buffer.String())
	}
	if got := target.state.CursorPos(); got.Line != 1 || got.Col != 5 {
		t.Fatalf("external definition cursor = %+v", got)
	}
}

func TestRealGoplsHoverAndDefinition(t *testing.T) {
	if os.Getenv("LAZYGITGO_TEST_REAL_GOPLS") != "1" {
		t.Skip("set LAZYGITGO_TEST_REAL_GOPLS=1 to exercise the installed gopls")
	}
	gopls := realGoplsPath(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/hovercheck\n\ngo 1.27.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const source = "package main\n\nfunc helper(value int) int { return value + 1 }\nfunc main() { result := helper(1); _ = result }\n"
	name := filepath.Join(root, "main.go")
	if err := os.WriteFile(name, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	connection, err := connectStdioLanguageServer(languageServerLaunch{Program: gopls, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	uri := languageServerFileURI(name)
	connection.DidOpen(uri, "go", source, 1)

	request := func(method string, position languageServerPosition) json.RawMessage {
		t.Helper()
		answer := make(chan languageServerResponse, 1)
		connection.Request(method, languageServerTextPosition{
			TextDocument: languageServerTextDocument{URI: uri}, Position: position,
		}, func(raw json.RawMessage, err error) { answer <- languageServerResponse{result: raw, err: err} })
		select {
		case response := <-answer:
			if response.err != nil {
				t.Fatalf("%s: %v", method, response.err)
			}
			return response.result
		case <-time.After(15 * time.Second):
			t.Fatalf("%s timed out", method)
			return nil
		}
	}

	hoverOffset := strings.LastIndex(source, "result")
	hoverRaw := request("textDocument/hover", languageServerPositionAt(source, hoverOffset))
	hover, _, ok := parseLanguageServerHover(hoverRaw)
	if !ok || !strings.Contains(hover, "result") {
		t.Fatalf("real gopls hover = %s", hoverRaw)
	}
	definitionOffset := strings.Index(source, "helper(1)")
	definitionRaw := request("textDocument/definition", languageServerPositionAt(source, definitionOffset))
	location, ok := firstLanguageServerLocation(definitionRaw)
	if !ok || location.URI != uri || location.Range.Start.Line != 2 {
		t.Fatalf("real gopls definition = %s", definitionRaw)
	}
}

func TestRealGoplsEditorHoverAndDefinition(t *testing.T) {
	if os.Getenv("LAZYGITGO_TEST_REAL_GOPLS") != "1" {
		t.Skip("set LAZYGITGO_TEST_REAL_GOPLS=1 to exercise the installed gopls")
	}
	gopls := realGoplsPath(t)
	useInstalledLanguageServers(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/editorcheck\n\ngo 1.27.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const source = "package main\n\nfunc helper(value int) int { return value + 1 }\nfunc main() { result := helper(1); _ = result }\n"
	name := filepath.Join(root, "main.go")
	if err := os.WriteFile(name, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	originalList, originalRead, originalWrite := listCodeFiles, readWorkingFile, writeWorkingFile
	t.Cleanup(func() { listCodeFiles, readWorkingFile, writeWorkingFile = originalList, originalRead, originalWrite })
	listCodeFiles = func(string) ([]string, error) { return []string{"main.go"}, nil }
	readWorkingFile = os.ReadFile
	writeWorkingFile = func(path string, data []byte) error { return os.WriteFile(path, data, 0o644) }

	h := menuTestApp(t)
	h.app.snapshot.Root = root
	h.app.path = root
	h.app.settings.LanguageServers = map[string]languageServerSettings{"go": {Path: gopls}}
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("main.go", 0)
	document := waitForCodeDocument(t, h, "main.go")
	h.waitFor(t, "real gopls to open the editor document", func() bool {
		_, opened := h.app.lsp.goDocs["main.go"]
		return h.app.lsp.goServer != nil && opened
	})
	t.Cleanup(func() {
		if h.app.lsp.goServer != nil {
			h.app.lsp.goServer.Close()
		}
	})

	hoverOffset := strings.LastIndex(source, "result")
	document.state.Select(hoverOffset, hoverOffset)
	if !document.state.Run(editor.ShowHover) {
		t.Fatal("the real editor did not dispatch hover")
	}
	h.waitFor(t, "real hover content", func() bool {
		return document.hoverState != nil && strings.Contains(document.hoverState.Buffer.String(), "var result int")
	})

	definitionOffset := strings.Index(source, "helper(1)")
	document.state.Select(definitionOffset, definitionOffset)
	if !document.state.Run(editor.GoToDefinition) {
		t.Fatal("the real editor did not dispatch go to definition")
	}
	h.waitFor(t, "real definition jump", func() bool {
		position := document.state.CursorPos()
		return position.Line == 2 && position.Col == 5
	})
}

func realGoplsPath(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("LAZYGITGO_TEST_GOPLS_PATH"); path != "" {
		return path
	}
	path, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("gopls is not installed")
	}
	return path
}

// The hover's code follows the theme's code colors, as the editor does.
func TestHoverCodeUsesTheSyntaxTheme(t *testing.T) {
	theme := &editor.Theme{}
	document := &codeDocument{state: &editor.State{Buffer: editor.NewBuffer("x")}, hoverScroll: ui.NewScrollState()}
	showLanguageServerHover(document, 0, 1, "```python\nx: int\n```\n---\nA value.", theme)
	if document.hoverState == nil || document.hoverState.Theme != theme {
		t.Fatalf("the hover state does not use the syntax theme: %#v", document.hoverState)
	}
	if len(document.hoverBlocks) != 3 {
		t.Fatalf("hover pieces = %d, want code, divider and prose", len(document.hoverBlocks))
	}
	for _, block := range document.hoverBlocks {
		if !block.divider && block.state.Theme != theme {
			t.Fatal("a hover piece lost the syntax theme")
		}
	}
}

// A file that no language server reads still has the repository's items in
// its context menu: the reference to its lines, their history and the search.
func TestFileWithoutALanguageServerGetsTheRepositoryMenu(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"COPYING": "In addition, other licenses may apply.\nPlease see the rules.\n"})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("COPYING", 0)
	document := waitForCodeDocument(t, h, "COPYING")
	if document.state.ContextMenu == nil {
		t.Fatal("a file without a language server has no repository items in its context menu")
	}
	bounds, found := h.tester.Find("Code editor")
	if !found {
		t.Fatal("the code editor is not visible")
	}
	h.tester.RightClickAt(ui.Point{X: bounds.X + 80, Y: bounds.Y + 10})
	h.refresh()
	menu := h.tester.Menu()
	if !slices.Contains(menu, copyLineReferenceLabel) {
		t.Errorf("the menu of COPYING has no %q: %q", copyLineReferenceLabel, menu)
	}
	if slices.Contains(menu, "Format Document") {
		t.Errorf("the menu of COPYING offers language server items: %q", menu)
	}
	h.tester.CloseMenu()
}
