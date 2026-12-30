package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// ableLanguageServerConnection is a fake server that said what it can do.
type ableLanguageServerConnection struct {
	*fakeLanguageServerConnection
	abilities languageServerAbilities
	patterns  []languageServerWatchPattern

	filesMu sync.Mutex
	files   []languageServerFileChange
}

func (s *ableLanguageServerConnection) Abilities() languageServerAbilities { return s.abilities }

func (s *ableLanguageServerConnection) WatchedFiles() []languageServerWatchPattern { return s.patterns }

func (s *ableLanguageServerConnection) DidChangeWatchedFiles(changes []languageServerFileChange) {
	s.filesMu.Lock()
	defer s.filesMu.Unlock()
	s.files = append(s.files, changes...)
}

func (s *ableLanguageServerConnection) told() []languageServerFileChange {
	s.filesMu.Lock()
	defer s.filesMu.Unlock()
	return slices.Clone(s.files)
}

// openAbleGoDocument opens main.go of a workspace on disk with a fake gopls.
func openAbleGoDocument(t *testing.T, files map[string]string, abilities languageServerAbilities,
	request func(string, any, func(json.RawMessage, error))) (*harness, *ableLanguageServerConnection, *codeDocument, string, func() languageServerLaunch) {
	t.Helper()
	connection := &ableLanguageServerConnection{fakeLanguageServerConnection: newFakeLanguageServerConnection(), abilities: abilities}
	connection.request = request
	var mu sync.Mutex
	var launched languageServerLaunch
	stubLanguageServerConnection(t, func(launch languageServerLaunch) (languageServerConnection, error) {
		mu.Lock()
		launched = launch
		mu.Unlock()
		return connection, nil
	})
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, files)
	h.app.settings.LanguageServers = nil
	openCodePageForTest(t, h, len(files))
	document := openRealCodeDocument(t, h, "main.go")
	h.waitFor(t, "the language server", func() bool { return h.app.lsp.goServer == connection })
	h.refresh()
	return h, connection, document, root, func() languageServerLaunch { mu.Lock(); defer mu.Unlock(); return launched }
}

func focusCodeEditor(t *testing.T, h *harness, document *codeDocument, offset int) {
	t.Helper()
	bounds, found := h.tester.Find("Code editor")
	if !found {
		t.Fatal("the code editor is not visible")
	}
	h.tester.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2})
	document.state.Select(offset, offset)
	h.refresh()
}

const importEditJSON = `"additionalTextEdits":[{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":0}},"newText":"import \"strings\"\n"}]`

func TestCompletionAddsItsImportAfterMoreTyping(t *testing.T) {
	h, _, document, _, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\nfunc main() { st }\n"}, languageServerAbilities{},
		func(method string, _ any, result func(json.RawMessage, error)) {
			if method == "textDocument/completion" {
				result(json.RawMessage(`{"items":[{"label":"strings","insertText":"strings",`+importEditJSON+`}]}`), nil)
			}
		})
	original := document.state.Buffer.String()
	focusCodeEditor(t, h, document, strings.Index(original, "st }")+2)
	document.state.Run(editor.ShowCompletions)
	h.waitFor(t, "the completion", func() bool { return h.tester.HasText("strings") })
	h.tester.Type("r")
	h.refresh()
	h.press(t, ui.KeyEnter)
	if got, want := document.state.Buffer.String(), "package main\nimport \"strings\"\nfunc main() { strings }\n"; got != want {
		t.Fatalf("accepted completion = %q, want %q", got, want)
	}
	document.state.Buffer.Undo()
	if got := document.state.Buffer.String(); got != "package main\nfunc main() { str }\n" {
		t.Fatalf("one undo left %q", got)
	}
}

func TestCompletionResolvesItsImport(t *testing.T) {
	for _, late := range []bool{false, true} {
		var resolve func(json.RawMessage, error)
		h, _, document, _, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\nfunc main() { st }\n"},
			languageServerAbilities{resolveCompletion: true},
			func(method string, params any, result func(json.RawMessage, error)) {
				switch method {
				case "textDocument/completion":
					result(json.RawMessage(`[{"label":"strings","data":7}]`), nil)
				case "completionItem/resolve":
					if !strings.Contains(string(params.(json.RawMessage)), `"data":7`) {
						t.Errorf("resolve sent %s", params)
					}
					resolve = result
				}
			})
		focusCodeEditor(t, h, document, strings.Index(document.state.Buffer.String(), "st }")+2)
		document.state.Run(editor.ShowCompletions)
		h.waitFor(t, "the resolve request", func() bool { return resolve != nil })
		answer := func() { resolve(json.RawMessage(`{"label":"strings",`+importEditJSON+`}`), nil) }
		if !late {
			answer()
			h.waitFor(t, "the resolved edits", func() bool { return len(document.completions.items[0].Additional) == 1 })
		}
		h.press(t, ui.KeyEnter)
		if late {
			if got := document.state.Buffer.String(); got != "package main\nfunc main() { strings }\n" {
				t.Fatalf("before the answer = %q", got)
			}
			answer()
			h.waitFor(t, "the late import", func() bool { return document.completions == nil })
		}
		if got, want := document.state.Buffer.String(), "package main\nimport \"strings\"\nfunc main() { strings }\n"; got != want {
			t.Fatalf("late=%v: accepted completion = %q, want %q", late, got, want)
		}
	}
}

func TestTypingACompletionByHandAddsNoImport(t *testing.T) {
	buffer := editor.NewBuffer("a st b")
	list := &languageCompletions{buffer: buffer, version: buffer.Version(), start: 2, entries: []*languageCompletion{{insert: "str"}}}
	buffer.Edit(editor.Edit{Start: 4, End: 4, Text: "r"})
	if list.accepted(0) {
		t.Fatal("typing the rest of the word counted as choosing it")
	}
	buffer = editor.NewBuffer("a st b")
	list.buffer, list.version = buffer, buffer.Version()
	buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "xx"})
	buffer.Edit(editor.Edit{Start: 4, End: 6, Text: "str"})
	buffer.Edit(editor.Edit{Start: 0, End: 1, Text: ""})
	if !list.accepted(0) {
		t.Fatal("an inserted completion was not recognized among other edits")
	}
}

func TestCompletionIndexTellsAlikeNamesApart(t *testing.T) {
	items := []editor.Completion{{Label: "x"}, {Label: "use"}, {Label: "use"}, {Label: "useful"}}
	shown := []editor.Completion{items[1], items[2], items[3]}
	for i, want := range []int{1, 2, 3, -1} {
		if got := languageCompletionIndex(items, shown, i); got != want {
			t.Errorf("index %d = %d, want %d", i, got, want)
		}
	}
}

func TestIncompleteCompletionsAreAskedForAgain(t *testing.T) {
	asked := 0
	h, _, document, _, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\nfunc main() { s }\n"}, languageServerAbilities{},
		func(method string, _ any, result func(json.RawMessage, error)) {
			if method != "textDocument/completion" {
				return
			}
			if asked++; asked == 1 {
				result(json.RawMessage(`{"isIncomplete":true,"items":[{"label":"stop"}]}`), nil)
			} else {
				// As many as before: the list on screen has to change even so.
				result(json.RawMessage(`{"isIncomplete":true,"items":[{"label":"strconv"}]}`), nil)
			}
		})
	focusCodeEditor(t, h, document, strings.Index(document.state.Buffer.String(), "s }")+1)
	document.state.Run(editor.ShowCompletions)
	h.waitFor(t, "the first list", func() bool { return h.tester.HasText("stop") })
	h.tester.Type("t")
	h.waitFor(t, "the longer word's list", func() bool { return h.tester.HasText("strconv") && !h.tester.HasText("stop") })
	h.settle(t)
	if asked != 2 {
		t.Fatalf("asked %d times, want 2", asked)
	}
}

func rangedEdit(uri string, line int, text string) string {
	raw, _ := json.Marshal(map[string]any{"changes": map[string]any{uri: []any{map[string]any{
		"range": languageServerRange{Start: languageServerPosition{Line: line}, End: languageServerPosition{Line: line}}, "newText": text,
	}}}})
	return string(raw)
}

func TestCodeActionRunsItsCommandAndMakesTheEditItAsksFor(t *testing.T) {
	var finish func(json.RawMessage, error)
	var h *harness
	h, _, document, root, launch := openAbleGoDocument(t, map[string]string{"main.go": "package main\n"},
		languageServerAbilities{codeActions: true, commands: map[string]bool{"test.fix": true}},
		func(method string, params any, result func(json.RawMessage, error)) {
			switch method {
			case "textDocument/codeAction":
				result(json.RawMessage(`[{"title":"Bare","command":"test.fix","arguments":[1]},{"title":"Client","command":"editor.only"}]`), nil)
			case "workspace/executeCommand":
				if string(params.(json.RawMessage)) != `{"command":"test.fix","arguments":[1]}` {
					t.Errorf("executeCommand sent %s", params)
				}
				finish = result
			}
		})
	uri := languageServerFileURI(filepath.Join(root, "main.go"))
	type answer struct {
		applied bool
		reason  string
	}
	answers := make(chan answer, 1)
	apply := func(edit string) answer {
		t.Helper()
		launch().ApplyEdit(json.RawMessage(`{"edit":`+edit+`}`), func(applied bool, reason string) { answers <- answer{applied, reason} })
		var got answer
		h.waitFor(t, "the answer to applyEdit", func() bool {
			select {
			case got = <-answers:
				return true
			default:
				return false
			}
		})
		return got
	}
	if got := apply(rangedEdit(uri, 1, "var a int\n")); got.applied {
		t.Fatal("an edit no command asked for was applied")
	}
	h.app.requestLanguageCodeActions(document)
	h.waitFor(t, "the actions", func() bool { return len(h.app.code.languageActions) == 2 })
	h.app.applyLanguageCodeAction(h.app.code.languageActions[1])
	if h.app.code.languageError == "" || finish != nil {
		t.Fatal("a command the server does not run was not refused")
	}
	h.app.applyLanguageCodeAction(h.app.code.languageActions[0])
	if finish == nil || h.app.code.languageDialog != codeLanguageDialogNone {
		t.Fatal("the command was not run")
	}
	if got := apply(rangedEdit(uri, 1, "var a int\n")); !got.applied {
		t.Fatalf("the command's edit was refused: %s", got.reason)
	}
	if got := apply(rangedEdit(uri, 2, "var b int\n")); !got.applied {
		t.Fatalf("the command's second edit was refused: %s", got.reason)
	}
	if got := document.state.Buffer.String(); got != "package main\nvar a int\nvar b int\n" {
		t.Fatalf("after the command = %q", got)
	}
	opened := ""
	h.app.openExternalURL = func(address string) { opened = address }
	launch().ShowDocument(json.RawMessage(`{"uri":"http://localhost:1/doc","external":true}`), func(bool) {})
	h.waitFor(t, "the page", func() bool { return opened == "http://localhost:1/doc" })
	document.state.Buffer.Edit(editor.Edit{Text: "// typed\n"})
	if got := apply(rangedEdit(uri, 1, "var c int\n")); got.applied {
		t.Fatal("an edit for older text was applied")
	}
	finish(nil, errors.New("tool failed"))
	h.waitFor(t, "the failure notice", func() bool {
		return slices.ContainsFunc(h.app.pendingToasts, func(t appToast) bool { return strings.Contains(t.description, "tool failed") }) || h.tester.HasText("tool failed")
	})
}

func TestCodeActionIsResolvedBeforeItIsApplied(t *testing.T) {
	var uri string
	h, _, document, root, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\n"},
		languageServerAbilities{codeActions: true, resolveCodeAction: true},
		func(method string, params any, result func(json.RawMessage, error)) {
			switch method {
			case "textDocument/codeAction":
				result(json.RawMessage(`[{"title":"Lazy","kind":"quickfix","data":{"id":3}}]`), nil)
			case "codeAction/resolve":
				if !strings.Contains(string(params.(json.RawMessage)), `"id":3`) {
					t.Errorf("resolve sent %s", params)
				}
				result(json.RawMessage(`{"title":"Lazy","edit":`+rangedEdit(uri, 1, "var a int\n")+`}`), nil)
			}
		})
	uri = languageServerFileURI(filepath.Join(root, "main.go"))
	h.app.requestLanguageCodeActions(document)
	h.waitFor(t, "the action", func() bool { return len(h.app.code.languageActions) == 1 })
	h.app.applyLanguageCodeAction(h.app.code.languageActions[0])
	h.waitFor(t, "the resolved edit", func() bool { return document.state.Buffer.String() == "package main\nvar a int\n" })
}

func TestCodeActionsSendDiagnosticsAsTheServerDid(t *testing.T) {
	sent := make(chan languageServerCodeActionParams, 1)
	h, _, document, root, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\nvar x = y\n"}, languageServerAbilities{codeActions: true},
		func(method string, params any, _ func(json.RawMessage, error)) {
			if method == "textDocument/codeAction" {
				sent <- params.(languageServerCodeActionParams)
			}
		})
	uri := languageServerFileURI(filepath.Join(root, "main.go"))
	h.app.handleLanguageServerDiagnostics(goLanguageServerID, json.RawMessage(`{"uri":"`+uri+`","diagnostics":[
		{"range":{"start":{"line":1,"character":8},"end":{"line":1,"character":9}},"severity":1,"message":"undefined: y","code":2304,"data":{"fix":true}}]}`),
		func() bool { return true })
	h.waitFor(t, "the diagnostic", func() bool { return len(document.state.Diagnostics()) == 1 })
	document.state.Buffer.Edit(editor.Edit{Text: "// a\n"})
	offset := strings.Index(document.state.Buffer.String(), "= y") + 2
	document.state.Select(offset, offset)
	h.app.requestLanguageCodeActions(document)
	params := <-sent
	if len(params.Context.Diagnostics) != 1 {
		t.Fatalf("sent %d diagnostics", len(params.Context.Diagnostics))
	}
	got := string(params.Context.Diagnostics[0])
	if !strings.Contains(got, `"code":2304`) || !strings.Contains(got, `"fix":true`) || !strings.Contains(got, `"line":2`) {
		t.Fatalf("diagnostic = %s", got)
	}
}

func TestSaveFormatsAndOrganizesOnlyWhenAsked(t *testing.T) {
	var uri string
	failFormat := false
	h, _, document, root, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\n"},
		languageServerAbilities{codeActions: true, codeActionKinds: []string{"quickfix", "source.organizeImports"}},
		func(method string, params any, result func(json.RawMessage, error)) {
			switch method {
			case "textDocument/codeAction":
				if only := params.(languageServerCodeActionParams).Context.Only; !slices.Equal(only, []string{organizeImportsKind}) {
					t.Errorf("only = %q", only)
				}
				result(json.RawMessage(`[{"title":"Organize","kind":"source.organizeImports","edit":`+rangedEdit(uri, 1, "import \"os\"\n")+`}]`), nil)
			case "textDocument/formatting":
				if failFormat {
					result(nil, errors.New("does not parse"))
					return
				}
				result(json.RawMessage(`[{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"newText":"// formatted\n"}]`), nil)
			}
		})
	uri = languageServerFileURI(filepath.Join(root, "main.go"))
	onDisk := func() string {
		data, _ := os.ReadFile(filepath.Join(root, "main.go"))
		return string(data)
	}
	change := func(text string) {
		document.state.Buffer.Edit(editor.Edit{Start: document.state.Buffer.Len(), End: document.state.Buffer.Len(), Text: text})
	}
	change("var a int\n")
	h.app.saveCodeDocumentByUser(document)
	h.settle(t)
	if got := onDisk(); got != "package main\nvar a int\n" {
		t.Fatalf("with both switches off a save wrote %q", got)
	}
	h.app.settings.EditorFormatOnSave, h.app.settings.EditorOrganizeImportsOnSave = true, true
	change("var b int\n")
	h.app.settings.AutoSaveDelay = 1
	h.app.autoSaveCodeDocument(document, document.state.Buffer.Version())
	h.settle(t)
	if got := onDisk(); got != "package main\nvar a int\nvar b int\n" {
		t.Fatalf("auto-save wrote %q", got)
	}
	change("var c int\n")
	h.app.saveCodeDocumentByUser(document)
	want := "// formatted\npackage main\nimport \"os\"\nvar a int\nvar b int\nvar c int\n"
	h.waitFor(t, "the tidied save", func() bool { return onDisk() == want })
	if codeDocumentModified(document) {
		t.Fatal("the tidied file was left unsaved")
	}
	h.app.settings.EditorOrganizeImportsOnSave = false
	failFormat = true
	change("var (\n")
	h.app.saveCodeDocumentByUser(document)
	h.settle(t)
	if got := onDisk(); got != want+"var (\n" {
		t.Fatalf("a file that does not format was saved as %q", got)
	}
	for _, toast := range h.app.pendingToasts {
		if strings.Contains(toast.description, "does not parse") {
			t.Fatal("a save complained that the file does not format")
		}
	}
}

func TestServersHearOfFilesChangedOutside(t *testing.T) {
	h, connection, _, root, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\n", "go.mod": "module m\n", "b.go": "package main\n", "x.txt": "x"},
		languageServerAbilities{}, nil)
	connection.patterns = parseLanguageServerWatchPatterns(json.RawMessage(`{"watchers":[{"globPattern":"**/*.{go,mod}"}]}`))
	h.app.languageServerPatternsChanged(connection)
	h.waitFor(t, "the first look", func() bool { w := h.app.lsp.watches[connection]; return w != nil && w.ready && !w.running })
	if got := connection.told(); len(got) != 0 {
		t.Fatalf("the first look reported %v", got)
	}
	writeCodeTestFile(t, root, "go.mod", "module m\n\ngo 1.27\n")
	writeCodeTestFile(t, root, "c.go", "package main\n")
	writeCodeTestFile(t, root, "x.txt", "changed")
	if err := os.Remove(filepath.Join(root, "b.go")); err != nil {
		t.Fatal(err)
	}
	h.app.requestCodeFiles()
	h.waitFor(t, "the changes", func() bool { return len(connection.told()) >= 3 })
	uri := func(name string) string { return languageServerFileURI(filepath.Join(root, name)) }
	want := []languageServerFileChange{{uri("b.go"), languageServerFileDeleted}, {uri("c.go"), languageServerFileCreated}, {uri("go.mod"), languageServerFileChanged}}
	if got := connection.told(); !slices.Equal(got, want) {
		t.Fatalf("told %v, want %v", got, want)
	}
	document := openRealCodeDocument(t, h, "go.mod")
	document.state.Buffer.Edit(editor.Edit{Text: "// saved here\n"})
	h.app.saveCodeDocument(document)
	h.waitFor(t, "the file saved here", func() bool { return len(connection.told()) == 4 })
}

func TestLanguageServerWatchPatterns(t *testing.T) {
	patterns := parseLanguageServerWatchPatterns(json.RawMessage(`{"watchers":[
		{"globPattern":"*.toml","kind":4},
		{"globPattern":{"baseUri":"file:///w/sub","pattern":"**/*.rs"}},
		{"globPattern":{"baseUri":{"uri":"file:///w/f","name":"f"},"pattern":"a.txt"}},
		{"globPattern":"/w/abs/**"}]}`))
	for _, test := range []struct {
		name  string
		kinds int
		want  bool
	}{
		{"a.toml", 4, true}, {"a.toml", 3, false}, {"d/a.toml", 7, false}, {"sub/x/y.rs", 1, true}, {"y.rs", 7, false},
		{"f/a.txt", 2, true}, {"abs/q/r", 2, true}, {"other", 7, false},
	} {
		if got := languageServerWatchWants(patterns, test.name, "/w/"+test.name, test.kinds); got != test.want {
			t.Errorf("%s (%d) = %v", test.name, test.kinds, got)
		}
	}
}

// The tests below run the real servers. A machine without them skips.

func openWithRealServer(t *testing.T, id, name string, files map[string]string) (*harness, *codeDocument, string, func(string, func() bool)) {
	t.Helper()
	if extra := os.Getenv("LAZYGITGO_REAL_LSP_PATH"); extra != "" {
		t.Setenv("PATH", extra+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	profile, _ := languageServerProfileByID(id)
	program, err := languageServerLookPath(profile.Program)
	if err != nil {
		t.Skipf("%s is not installed", profile.Program)
	}
	if id == "rust" {
		// rustup puts a rust-analyzer on the PATH that only fails until the
		// component is added.
		if said, err := exec.Command(program, "--version").CombinedOutput(); err != nil {
			t.Skipf("%s is not installed: %s", profile.Program, said)
		}
	}
	useInstalledLanguageServers(t)
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, files)
	settings := languageServerSettings{Path: program}
	if older, err := languageServerLookPath("typescript-language-server"); id == "typescript" && err == nil {
		// The server of TypeScript before 7, whose tsc speaks no protocol.
		settings = languageServerSettings{Path: older, Arguments: []string{"--stdio"}}
	}
	h.app.settings.LanguageServers = map[string]languageServerSettings{id: settings}
	h.app.settings.AutoSaveDelay = 0
	openCodePageForTest(t, h, len(files))
	document := openRealCodeDocument(t, h, name)
	wait := func(what string, done func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
			h.settle(t)
			if done() {
				return
			}
		}
		var said []string
		for _, status := range h.app.codeLanguageServerStatuses() {
			said = append(said, fmt.Sprintf("%+v", status))
		}
		for _, action := range h.app.code.languageActions {
			said = append(said, "action "+action.Title)
		}
		if list := document.completions; list != nil {
			said = append(said, fmt.Sprintf("completions: selected %d of %d, incomplete %v", list.selected, len(list.items), list.incomplete()))
			for i := range min(len(list.items), 2) {
				said = append(said, fmt.Sprintf("  %s +%d %s", list.items[i].Label, len(list.items[i].Additional), list.entries[i].raw))
			}
		}
		t.Fatalf("timed out waiting for %s; error %q\n%s\n%s", what, h.app.code.languageError, strings.Join(said, "\n"), document.state.Buffer.String())
	}
	t.Cleanup(func() {
		connections := h.app.languageServerConnections()
		h.app.lsp.resetRepository()
		for _, connection := range connections {
			waitForLanguageServerClose(connection)
		}
	})
	wait("the server", func() bool { return len(h.app.documentLanguageServers(document)) == 1 })
	return h, document, root, wait
}

// acceptRealCompletion completes the word before the caret with label.
func acceptRealCompletion(t *testing.T, h *harness, document *codeDocument, wait func(string, func() bool), after, label, want string) {
	t.Helper()
	offset := strings.Index(document.state.Buffer.String(), after) + len(after)
	focusCodeEditor(t, h, document, offset)
	next := time.Time{}
	wait(label+" with its import", func() bool {
		if time.Now().After(next) {
			next = time.Now().Add(2 * time.Second)
			document.state.Run(editor.ShowCompletions)
		}
		list := document.completions
		return list != nil && list.selected >= 0 && strings.HasPrefix(list.items[list.selected].Label, label) && len(list.items[list.selected].Additional) > 0
	})
	h.press(t, ui.KeyEnter)
	if got := document.state.Buffer.String(); !strings.Contains(got, want) {
		t.Fatalf("completed text lacks %q:\n%s", want, got)
	}
}

func TestRealGopls(t *testing.T) {
	h, document, root, wait := openWithRealServer(t, "go", "main.go", map[string]string{
		"go.mod":  "module example.com/m\n\ngo 1.24\n",
		"main.go": "package main\n\nfunc main() {\n\tstrings.ToUppe\n\tprintln(other)\n}\n",
	})
	acceptRealCompletion(t, h, document, wait, "ToUppe", "ToUpper", `import "strings"`)
	t.Logf("completed:\n%s", document.state.Buffer.String())

	// A file written outside mends what main.go lacks.
	missing := func() bool {
		return slices.ContainsFunc(document.state.Diagnostics(), func(d editor.Diagnostic) bool { return strings.Contains(d.Message, "undefined: other") })
	}
	wait("the missing name", missing)
	wait("the first look at the files", func() bool { w := h.app.lsp.watches[h.app.lsp.goServer]; return w != nil && w.ready && !w.running })
	writeCodeTestFile(t, root, "other.go", "package main\n\nconst other = 1\n")
	h.app.requestCodeFiles()
	wait("the name in the new file", func() bool { return !missing() })

	h.app.settings.EditorFormatOnSave, h.app.settings.EditorOrganizeImportsOnSave = true, true
	document.state.Buffer.Set("package main\nimport \"os\"\nfunc main() {\nfmt.Println(other)\n}\n")
	h.app.saveCodeDocumentByUser(document)
	want := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(other)\n}\n"
	wait("the tidied file", func() bool {
		data, _ := os.ReadFile(filepath.Join(root, "main.go"))
		return string(data) == want
	})

	// An action whose edit gopls gives only when asked.
	argument := strings.Index(want, "(other)") + 1
	document.state.Select(argument, argument+len("other"))
	h.app.requestLanguageCodeActions(document)
	at := -1
	wait("Extract constant", func() bool {
		at = slices.IndexFunc(h.app.code.languageActions, func(action languageServerCodeAction) bool { return action.Title == "Extract constant" })
		return at >= 0
	})
	browse := slices.IndexFunc(h.app.code.languageActions, func(action languageServerCodeAction) bool {
		return strings.HasPrefix(action.Title, "Browse documentation")
	})
	extract := h.app.code.languageActions[at]
	if browse >= 0 {
		opened := ""
		h.app.openExternalURL = func(address string) { opened = address }
		h.app.applyLanguageCodeAction(h.app.code.languageActions[browse])
		wait("the documentation page", func() bool { return strings.HasPrefix(opened, "http://") })
	}
	h.app.applyLanguageCodeAction(extract)
	wait("the extracted constant", func() bool { return strings.Contains(document.state.Buffer.String(), "= other") })
}

func TestRealTypeScript(t *testing.T) {
	h, document, root, wait := openWithRealServer(t, "typescript", "main.ts", map[string]string{
		"tsconfig.json": `{"compilerOptions":{"module":"esnext","moduleResolution":"bundler","strict":true}}`,
		"lib.ts":        "export function greetPerson(name: string) { return name }\nexport const unused = 1\n",
		"main.ts":       "greetPers\n",
	})
	acceptRealCompletion(t, h, document, wait, "greetPers", "greetPerson", `import { greetPerson } from "./lib"`)
	h.app.settings.EditorOrganizeImportsOnSave = true
	// Both are used: organizing takes out an import that is not.
	document.state.Buffer.Set("import { unused, greetPerson } from \"./lib\"\ngreetPerson(\"a\" + unused)\n")
	h.app.saveCodeDocumentByUser(document)
	wait("the organized imports", func() bool {
		data, _ := os.ReadFile(filepath.Join(root, "main.ts"))
		return strings.HasPrefix(string(data), "import { greetPerson, unused } from")
	})
	// A quick fix found by its diagnostic's code.
	document.state.Buffer.Set("greetPerson(\"a\")\n")
	wait("the missing name", func() bool { return len(document.state.Diagnostics()) > 0 })
	document.state.Select(2, 2)
	h.app.requestLanguageCodeActions(document)
	at := -1
	wait("the import fix", func() bool {
		at = slices.IndexFunc(h.app.code.languageActions, func(action languageServerCodeAction) bool { return strings.Contains(action.Title, "import from") })
		return at >= 0
	})
	h.app.applyLanguageCodeAction(h.app.code.languageActions[at])
	wait("the fixed import", func() bool { return strings.HasPrefix(document.state.Buffer.String(), "import { greetPerson }") })
}

func TestRealRustAnalyzer(t *testing.T) {
	h, document, _, wait := openWithRealServer(t, "rust", "src/main.rs", map[string]string{
		"Cargo.toml":  "[package]\nname = \"m\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/main.rs": "fn main() {\n    let m = HashMa\n}\n",
	})
	acceptRealCompletion(t, h, document, wait, "HashMa", "HashMap", "use std::collections::HashMap;")
}
