package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// featureLanguageServer is a fake server that says which requests it takes and
// notes those given up.
type featureLanguageServer struct {
	*fakeLanguageServerConnection
	features map[string]bool

	noted     sync.Mutex
	asked     map[string]int
	cancelled map[string]int
}

func newFeatureLanguageServer(features ...string) *featureLanguageServer {
	server := &featureLanguageServer{fakeLanguageServerConnection: newFakeLanguageServerConnection(),
		features: map[string]bool{}, asked: map[string]int{}, cancelled: map[string]int{}}
	for _, feature := range features {
		server.features[feature] = true
	}
	return server
}

func (s *featureLanguageServer) SupportsLanguageFeature(method string) bool {
	return s.features[method]
}

func (s *featureLanguageServer) RequestCancelable(method string, params any, result func(json.RawMessage, error)) func() {
	s.noted.Lock()
	s.asked[method]++
	s.noted.Unlock()
	s.Request(method, params, result)
	return func() {
		s.noted.Lock()
		s.cancelled[method]++
		s.noted.Unlock()
	}
}

func (s *featureLanguageServer) counts(method string) (asked, cancelled int) {
	s.noted.Lock()
	defer s.noted.Unlock()
	return s.asked[method], s.cancelled[method]
}

func (s *featureLanguageServer) lastText() string {
	events := s.snapshot()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].kind == "open" || events[i].kind == "change" {
			return events[i].text
		}
	}
	return ""
}

func openGoDocumentForTyping(t *testing.T, server *featureLanguageServer, text string, line, column int) (*harness, *codeDocument) {
	t.Helper()
	stubLanguageServerConnection(t, func(languageServerLaunch) (languageServerConnection, error) { return server, nil })
	stubCodeWorkspace(t, map[string]string{"main.go": text})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("main.go", 0)
	document := waitForCodeDocument(t, h, "main.go")
	h.waitFor(t, "the language server", func() bool { return h.app.lsp.goServer != nil })
	focusCodeEditorForTest(t, h, document)
	document.state.GoTo(editor.Pos{Line: line, Col: column})
	h.tester.Frame()
	return h, document
}

func focusCodeEditorForTest(t *testing.T, h *harness, document *codeDocument) {
	t.Helper()
	h.refresh()
	h.app.code.editors[h.app.code.id].Focus()
	h.tester.Frame()
	if !document.state.Focused() {
		t.Fatal("the editor did not take the keyboard")
	}
}

// restTyping lets the time pass that typing has to rest for, and runs what it
// started.
func restTyping(h *harness) {
	h.tester.Advance(languageTypingIdle + 50*time.Millisecond)
	h.tester.Frame()
	yieldToBackground()
	h.updates.flushPending()
	h.tester.Frame()
}

func TestLanguageServerGetsTheTextTypedOnOneLine(t *testing.T) {
	const tokens = "textDocument/semanticTokens/full"
	server := newFeatureLanguageServer(tokens)
	h, document := openGoDocumentForTyping(t, server, "package main\n\nfunc main() {\n\t\n}\n", 3, 1)
	for range 3 {
		h.tester.Type(";")
		restTyping(h)
		if got := server.lastText(); got != document.state.Buffer.String() {
			t.Fatalf("after typing on one line the server has %q, want %q", got, document.state.Buffer.String())
		}
	}

	restTyping(h)
	before, _ := server.counts(tokens)
	for range 5 {
		h.tester.Type(";")
		h.tester.Advance(languageTypingIdle / 4)
	}
	if asked, _ := server.counts(tokens); asked != before {
		t.Fatalf("typing asked for the tokens %d times before it rested", asked-before)
	}
	restTyping(h)
	if asked, _ := server.counts(tokens); asked != before+1 {
		t.Fatalf("the tokens were asked for %d times once typing rested, want once", asked-before)
	}
	// Nobody answered that request, and the next edit makes it useless.
	h.tester.Type(";")
	h.tester.Frame()
	if _, cancelled := server.counts(tokens); cancelled == 0 {
		t.Fatal("an edit did not give up the request about the older text")
	}
}

func TestSignatureHelpFollowsTheArguments(t *testing.T) {
	const method = "textDocument/signatureHelp"
	server := newFeatureLanguageServer(method)
	active := 0
	server.request = func(asked string, _ any, result func(json.RawMessage, error)) {
		if asked == method {
			active = strings.Count(server.lastText(), ",")
			raw, _ := json.Marshal(map[string]any{"activeParameter": active, "signatures": []any{map[string]any{
				"label": "add(left int, right int) int", "parameters": []any{map[string]any{"label": "left int"}, map[string]any{"label": []int{14, 23}}},
			}}})
			result(raw, nil)
		}
	}
	h, document := openGoDocumentForTyping(t, server, "package main\n\nfunc main() {\n\tadd\n}\n", 3, 4)
	h.tester.Type("(")
	restTyping(h)
	shown := document.signature
	if !shown.shown || shown.value.label[shown.value.start:shown.value.end] != "left int" {
		t.Fatalf("signature after the parenthesis = %+v", shown)
	}
	if !h.tester.HasText("add(left int, right int) int") {
		t.Fatalf("the signature is not on screen: %q", h.texts())
	}
	h.tester.Type("1")
	restTyping(h)
	if !document.signature.shown {
		t.Fatal("typing an argument closed the signature")
	}
	h.tester.Type(",")
	restTyping(h)
	shown = document.signature
	if !shown.shown || shown.value.label[shown.value.start:shown.value.end] != "right int" {
		t.Fatalf("signature after the comma = %+v", shown)
	}
	document.state.GoTo(editor.Pos{Line: 0, Col: 0})
	h.tester.Frame()
	h.tester.Frame()
	if document.signature.shown || h.tester.HasText("add(left int, right int) int") {
		t.Fatal("the signature stayed as the caret left the call")
	}
}

func TestParseLanguageServerSignatureHelp(t *testing.T) {
	raw := json.RawMessage(`{"activeSignature":1,"signatures":[{"label":"first()"},{"label":"x(😀 int, x int)","activeParameter":1,
		"parameters":[{"label":[2,8]},{"label":"x int","documentation":"the x"}],"documentation":{"kind":"markdown","value":"**docs**"}}]}`)
	got, ok := parseLanguageServerSignatureHelp(raw)
	if !ok || got.label[got.start:got.end] != "x int" || got.index != 1 || got.count != 2 || got.documentation != "the x\n\n**docs**" {
		t.Fatalf("signature = %+v, %v", got, ok)
	}
	if start, end := languageSignatureParameter("x(😀 int)", json.RawMessage(`[2,8]`)); "x(😀 int)"[start:end] != "😀 int" {
		t.Fatalf("parameter by UTF-16 offsets = %d-%d", start, end)
	}
	for _, raw := range []string{`null`, `{"signatures":[]}`, `{"signatures":[{"label":""}]}`} {
		if _, ok := parseLanguageServerSignatureHelp(json.RawMessage(raw)); ok {
			t.Errorf("%s gave a signature", raw)
		}
	}
}

func TestLanguageCallAt(t *testing.T) {
	for _, test := range []struct {
		text     string
		argument int
		ok       bool
	}{
		{"f(", 0, true},
		{"f(a, ", 1, true},
		{"f(g(1, 2), ", 1, true},
		{"f([1, 2], {a: 1, b: 2}, ", 2, true},
		{`f("a, (b", `, 1, true},
		{"f(a)", 0, false},
		{"f(func() {\n\tx, ", 0, false},
		{"plain", 0, false},
	} {
		_, argument, ok := languageCallAt(editor.NewBuffer(test.text), len(test.text))
		if ok != test.ok || ok && argument != test.argument {
			t.Errorf("%q: argument %d, %v; want %d, %v", test.text, argument, ok, test.argument, test.ok)
		}
	}
}

// openTypeScriptWithTwoServers opens main.tsx read by two fake servers.
func openTypeScriptWithTwoServers(t *testing.T, text string, first, second func(string, any, func(json.RawMessage, error))) (*harness, *codeDocument) {
	t.Helper()
	h, document, _, _ := additionalLanguageServerPopupTestApp(t)
	document.state.Buffer.Reset(text)
	settings := map[string]languageServerSettings{}
	h.app.lsp.additional = map[string]*managedLanguageServer{}
	for _, server := range []struct {
		id      string
		request func(string, any, func(json.RawMessage, error))
	}{{"custom-first", first}, {"custom-second", second}} {
		settings[server.id] = languageServerSettings{Path: "none", Custom: &customLanguageServerDefinition{Name: server.id, Extensions: map[string]string{".tsx": "tsx"}}}
		profile, ok := customLanguageServerProfile(server.id, settings[server.id])
		if !ok {
			t.Fatal("the server's profile is not valid")
		}
		connection := &ableLanguageServerConnection{fakeLanguageServerConnection: newFakeLanguageServerConnection(), abilities: languageServerAbilities{resolveCompletion: true}}
		connection.request = server.request
		h.app.lsp.additional[server.id] = &managedLanguageServer{profile: profile, connection: connection, documents: map[string]uint64{}}
	}
	settings["typescript"] = languageServerSettings{Disabled: true}
	h.app.settings.LanguageServers = settings
	document.loaded = true
	h.app.configureGoLanguageDocument(document)
	h.refresh()
	if got := len(h.app.documentLanguageServers(document)); got != 2 {
		t.Fatalf("%d servers read the file, want 2", got)
	}
	focusCodeEditor(t, h, document, len(text))
	return h, document
}

func TestCompletionsOfEveryServerAreMerged(t *testing.T) {
	var late func(json.RawMessage, error)
	var resolved []string
	server := func(name string, list func(func(json.RawMessage, error))) func(string, any, func(json.RawMessage, error)) {
		return func(method string, params any, result func(json.RawMessage, error)) {
			switch method {
			case "textDocument/completion":
				list(result)
			case "completionItem/resolve":
				var item struct{ Label string }
				_ = json.Unmarshal(params.(json.RawMessage), &item)
				resolved = append(resolved, name+" "+item.Label)
				result(json.RawMessage(`{"label":"x","detail":"from `+name+`","documentation":{"kind":"markdown","value":"about `+item.Label+`"}}`), nil)
			}
		}
	}
	h, document := openTypeScriptWithTwoServers(t, "cl",
		server("first", func(result func(json.RawMessage, error)) { late = result }),
		server("second", func(result func(json.RawMessage, error)) {
			result(json.RawMessage(`[{"label":"className"},{"label":"clear"}]`), nil)
		}))
	document.state.Run(editor.ShowCompletions)
	h.waitFor(t, "the quick server's list", func() bool { return h.tester.HasText("clear") })
	late(json.RawMessage(`[{"label":"class"},{"label":"className"}]`), nil)
	h.waitFor(t, "both servers' list", func() bool { return len(document.completions.items) == 3 && h.tester.HasText("clear") })
	var labels []string
	for _, item := range document.completions.items {
		labels = append(labels, item.Label)
	}
	if got := strings.Join(labels, " "); got != "class className clear" {
		t.Fatalf("merged list = %q", got)
	}
	h.waitFor(t, "the description of the one chosen", func() bool { return h.tester.HasText("about class") })
	// It was described by its own server in the first list, and is not asked
	// about again in the merged one.
	h.press(t, ui.KeyDown)
	h.waitFor(t, "the next one's description", func() bool { return h.tester.HasText("about clear") })
	if got := strings.Join(resolved, ", "); got != "second clear, first class" {
		t.Fatalf("resolved %q", resolved)
	}
}

func TestLateServerDoesNotReopenCompletions(t *testing.T) {
	var late func(json.RawMessage, error)
	h, document := openTypeScriptWithTwoServers(t, "cl",
		func(method string, _ any, result func(json.RawMessage, error)) {
			if method == "textDocument/completion" {
				late = result
			}
		},
		func(method string, _ any, result func(json.RawMessage, error)) {
			if method == "textDocument/completion" {
				result(json.RawMessage(`[{"label":"clear"}]`), nil)
			}
		})
	document.state.Run(editor.ShowCompletions)
	h.waitFor(t, "the list", func() bool { return h.tester.HasText("clear") })
	h.press(t, ui.KeyEscape)
	late(json.RawMessage(`[{"label":"class"}]`), nil)
	h.settle(t)
	if h.tester.HasText("class") {
		t.Fatal("a slow server's answer opened the list the user closed")
	}
}

func TestRenameAsksTheServerThatCan(t *testing.T) {
	h, document, _, _ := additionalLanguageServerPopupTestApp(t)
	linter, able := newFeatureLanguageServer(), newFeatureLanguageServer("textDocument/rename")
	h.app.settings.LanguageServers = map[string]languageServerSettings{"typescript": {Disabled: true}}
	h.app.lsp.additional = map[string]*managedLanguageServer{}
	for id, connection := range map[string]languageServerConnection{"custom-a": linter, "custom-b": able} {
		settings := languageServerSettings{Path: "none", Custom: &customLanguageServerDefinition{Name: id, Extensions: map[string]string{".tsx": "tsx"}}}
		profile, _ := customLanguageServerProfile(id, settings)
		h.app.settings.LanguageServers[id] = settings
		h.app.lsp.additional[id] = &managedLanguageServer{profile: profile, connection: connection, documents: map[string]uint64{}}
	}
	h.app.languageServerActionRequest(document, &document.languageRenameSeq, "textDocument/rename", nil, func(json.RawMessage, error) bool { return false })
	if asked, _ := able.counts("textDocument/rename"); asked != 1 {
		t.Fatalf("the server that renames was asked %d times", asked)
	}
	if asked, _ := linter.counts("textDocument/rename"); asked != 0 {
		t.Fatal("the linter was asked to rename")
	}
}

func TestStdioRequestTellsTheServerItWasGivenUp(t *testing.T) {
	server := &stdioLanguageServer{
		pending: map[int64]chan languageServerResponse{}, outgoing: make(chan languageServerWrite, 4), closed: make(chan struct{}),
	}
	answered := make(chan error, 1)
	cancel := server.RequestCancelable("textDocument/hover", nil, func(_ json.RawMessage, err error) { answered <- err })
	next := func() string {
		t.Helper()
		select {
		case write := <-server.outgoing:
			return string(write.data)
		case <-time.After(5 * time.Second):
			t.Fatal("nothing was sent to the server")
			return ""
		}
	}
	if sent := next(); !strings.Contains(sent, `"textDocument/hover"`) {
		t.Fatalf("sent %q", sent)
	}
	cancel()
	cancel()
	if sent := next(); !strings.Contains(sent, `"$/cancelRequest"`) || !strings.Contains(sent, `"params":{"id":1}`) {
		t.Fatalf("giving up sent %q", sent)
	}
	select {
	case err := <-answered:
		if !errors.Is(err, errLanguageServerRequestCancelled) {
			t.Fatalf("the request ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not end")
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.pending) != 0 {
		t.Fatal("the request given up is still waited for")
	}
}

func openPlainDocumentForWords(t *testing.T, path, text string) (*harness, *codeDocument) {
	t.Helper()
	stubCodeWorkspace(t, map[string]string{path: text, "other.lua": "local neighbour = 1\n"})
	h := menuTestApp(t)
	h.app.settings.LanguageServers = map[string]languageServerSettings{"lua": {Disabled: true}}
	openCodePageForTest(t, h, 2)
	h.app.openPinnedCodeFile("other.lua", 0)
	waitForCodeDocument(t, h, "other.lua")
	h.app.openPinnedCodeFile(path, 0)
	document := waitForCodeDocument(t, h, path)
	if len(h.app.documentLanguageServers(document)) != 0 {
		t.Fatal("a language server reads the file")
	}
	focusCodeEditor(t, h, document, document.state.Buffer.Len())
	return h, document
}

func TestWordsCompleteAFileWithoutLanguageServer(t *testing.T) {
	h, document := openPlainDocumentForWords(t, "main.lua", "local needle, nearby = 1, 2\nprint(needle)\n")
	h.tester.Type("n")
	h.refresh()
	if document.completions != nil {
		t.Fatal("one letter opened the list")
	}
	h.tester.Type("e")
	h.waitFor(t, "the words", func() bool { return h.tester.HasText("nearby") })
	if !h.tester.HasText("neighbour") {
		t.Fatalf("a word of the other open file is missing: %q", h.texts())
	}
	h.tester.Type("ed")
	h.refresh()
	h.press(t, ui.KeyEnter)
	if got := document.state.Buffer.String(); !strings.HasSuffix(got, "\nneedle") {
		t.Fatalf("after the completion = %q", got)
	}

	document.completions = nil
	h.app.settings.EditorWordCompletionOff = true
	h.tester.Type(" ne")
	h.refresh()
	if document.completions != nil {
		t.Fatal("words complete though they are turned off")
	}
}

func TestWordsDoNotOpenInProse(t *testing.T) {
	h, document := openPlainDocumentForWords(t, "notes.md", "needle nearby\n")
	h.tester.Type("ne")
	h.refresh()
	if document.completions != nil {
		t.Fatal("the list opened while writing prose")
	}
	document.state.Run(editor.ShowCompletions)
	h.waitFor(t, "the words asked for", func() bool { return h.tester.HasText("needle") })
}

func TestCompletionWords(t *testing.T) {
	got := completionWords("Value value2 va 12value _value überall VALUE", "va")
	if want := []string{"Value", "value2", "VALUE"}; !slices.Equal(got, want) {
		t.Fatalf("words = %q, want %q", got, want)
	}
	if got := completionWords("überall übung", "üb"); len(got) != 2 {
		t.Fatalf("words = %q", got)
	}
}
