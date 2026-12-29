package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestParseLanguageServerDocumentSymbolsFlattensHierarchy(t *testing.T) {
	raw := json.RawMessage(`[{"name":"Outer","range":{"start":{"line":0,"character":0},"end":{"line":5,"character":0}},"selectionRange":{"start":{"line":0,"character":5},"end":{"line":0,"character":10}},"children":[{"name":"Inner","range":{"start":{"line":1,"character":0},"end":{"line":2,"character":0}},"selectionRange":{"start":{"line":1,"character":5},"end":{"line":1,"character":10}}}]}]`)
	symbols := parseLanguageServerDocumentSymbols(raw)
	if len(symbols) != 2 || symbols[0].Name != "Outer" || symbols[0].Depth != 0 || symbols[1].Name != "Inner" || symbols[1].Depth != 1 {
		t.Fatalf("symbols = %+v", symbols)
	}
	if got := languageServerSymbolBreadcrumb(symbols, "outer\ninner\n\n\n\n", len("outer\nin")); got != "Outer  ›  Inner" {
		t.Fatalf("breadcrumb = %q", got)
	}
}

func TestParseLanguageServerInlayHintsSupportsUTF16AndLabelParts(t *testing.T) {
	raw := json.RawMessage(`[{"position":{"line":0,"character":3},"label":[{"value":": int"}],"paddingLeft":true}]`)
	got := parseLanguageServerInlayHints(raw, "a😀b")
	want := []editor.Inlay{{Offset: 5, Text: " : int", Suffix: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("inlays = %+v, want %+v", got, want)
	}
}

func TestParseLanguageServerSemanticTokens(t *testing.T) {
	// function at UTF-16 columns 1..3 on the first line, then a property on
	// the next line. The emoji proves offsets are converted to bytes.
	raw := json.RawMessage(`{"data":[0,1,2,12,0,1,0,1,9,0]}`)
	got := parseLanguageServerSemanticTokens(raw, "a😀b\nx", nil)
	want := []editor.SemanticToken{{Start: 1, End: 5, Kind: editor.TokenFunction}, {Start: 7, End: 8, Kind: editor.TokenProperty}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens = %+v, want %+v", got, want)
	}
}

func TestLanguageServerSemanticTokensUseNegotiatedLegend(t *testing.T) {
	initialized := json.RawMessage(`{"capabilities":{"semanticTokensProvider":{"legend":{"tokenTypes":["string","function"]}}}}`)
	tokenTypes := languageServerSemanticTokenLegend(initialized)
	if !reflect.DeepEqual(tokenTypes, []string{"string", "function"}) {
		t.Fatalf("legend = %v", tokenTypes)
	}
	raw := json.RawMessage(`{"data":[0,0,1,1,0]}`)
	got := parseLanguageServerSemanticTokens(raw, "x", tokenTypes)
	want := []editor.SemanticToken{{Start: 0, End: 1, Kind: editor.TokenFunction}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tokens = %+v, want %+v", got, want)
	}
}

type inlayHintTestConnection struct {
	*fakeLanguageServerConnection
}

func (inlayHintTestConnection) SupportsLanguageFeature(method string) bool {
	return method == "textDocument/inlayHint"
}

func TestLanguageServerInlayRefreshRequestsTheSameBufferAgain(t *testing.T) {
	a := newApp(fakeOpener{})
	a.updateChanged = func(fn func() bool) { fn() }
	a.workspaceTab = sectionCode
	a.settings.LanguageServers = map[string]languageServerSettings{"rust": {}}
	document := &codeDocument{
		path: "main.rs", loaded: true,
		state: &editor.State{Buffer: editor.NewBuffer("let x = 42;")},
	}
	a.code.documents = map[string]*codeDocument{document.path: document}
	a.code.active = document.path

	connection := inlayHintTestConnection{newFakeLanguageServerConnection()}
	var requests []func(json.RawMessage, error)
	connection.request = func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/inlayHint" {
			requests = append(requests, result)
		}
	}
	profile := mustLanguageServerProfile(t, "rust")
	server := &managedLanguageServer{profile: profile, connection: connection, sequence: 2, documents: make(map[string]uint64)}
	a.lsp.additional = map[string]*managedLanguageServer{"rust": server}
	a.syncLanguageDocumentFeatures(document)
	a.handleManagedLanguageServerNotification(server, 1, languageServerInlayHintRefresh, nil)
	a.syncLanguageDocumentFeatures(document)
	if len(requests) != 1 {
		t.Fatal("a stale refresh caused an extra request")
	}
	a.handleManagedLanguageServerNotification(server, 2, languageServerInlayHintRefresh, nil)
	a.syncLanguageDocumentFeatures(document)
	if len(requests) != 2 {
		t.Fatal("refresh did not re-request hints for the unchanged buffer")
	}
	requests[1](json.RawMessage(`[{"position":{"line":0,"character":5},"label":": i32"}]`), nil)
	requests[0](json.RawMessage(`[]`), nil)
	want := []editor.Inlay{{Offset: 5, Text: ": i32", Suffix: true}}
	if !reflect.DeepEqual(document.languageInlays, want) {
		t.Fatalf("an older response cleared the refreshed hints: %+v", document.languageInlays)
	}
}

func TestRealRustAnalyzerEditorInlayHints(t *testing.T) {
	if os.Getenv("LAZYGITGO_TEST_REAL_RUST_ANALYZER") != "1" {
		t.Skip("set LAZYGITGO_TEST_REAL_RUST_ANALYZER=1 to exercise rust-analyzer")
	}
	program, err := exec.LookPath("rust-analyzer")
	if err != nil {
		t.Skip("rust-analyzer is not installed")
	}
	useInstalledLanguageServers(t)
	const intro = "exercises/04_traits/00_intro.rs"
	const detailed = "exercises/04_traits/details.rs"
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"Cargo.toml": "[workspace]\nexclude = [\"exercises\"]\n",
		"exercises/Cargo.toml": "[workspace]\n[package]\nname = \"exercise\"\nversion = \"0.1.0\"\nedition = \"2021\"\n" +
			"[[test]]\nname = \"intro\"\npath = \"04_traits/00_intro.rs\"\n" +
			"[[test]]\nname = \"details\"\npath = \"04_traits/details.rs\"\n",
		intro: "fn intro() -> &'static str {\n    \"Ready\"\n}\n\n#[cfg(test)]\nmod tests {\n" +
			"    use crate::intro;\n    #[test]\n    fn test_intro() {\n        assert_eq!(intro(), \"Ready\");\n    }\n}\n",
		detailed: "fn label(value: &str) -> &str { value }\n\n#[cfg(test)]\nmod tests {\n" +
			"    use crate::label;\n    #[test]\n    fn exercise() {\n        let value = label(\"traits\");\n        assert_eq!(value, \"traits\");\n    }\n}\n",
	})
	h.app.snapshot.Root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	h.app.settings.LanguageServers["rust"] = languageServerSettings{Path: program}
	t.Cleanup(h.app.stopAdditionalLanguageServers)
	document := openRealCodeDocument(t, h, intro)
	hasLabel := func(want string) bool {
		return slices.ContainsFunc(document.languageInlays, func(inlay editor.Inlay) bool {
			return strings.Contains(inlay.Text, want)
		})
	}
	h.waitFor(t, "closing-brace hints in the short intro", func() bool { return hasLabel("mod tests") })
	document = openRealCodeDocument(t, h, detailed)
	h.waitFor(t, "inferred types, elided lifetimes and closing-brace hints without edits", func() bool {
		return hasLabel(": &str") && hasLabel("'") && hasLabel("mod tests")
	})
}

func TestParseLanguageServerInlayHintsLeadsArgumentsWithParameterNames(t *testing.T) {
	raw := json.RawMessage(`[{"position":{"line":0,"character":2},"label":"name:","kind":2},{"position":{"line":0,"character":1},"label":": int","kind":1}]`)
	got := parseLanguageServerInlayHints(raw, "f(x)")
	if len(got) != 2 || got[0].Suffix || !got[1].Suffix {
		t.Fatalf("inlays = %+v", got)
	}
}
