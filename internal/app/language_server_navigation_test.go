package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func locationJSON(uri string, line int) string {
	return fmt.Sprintf(`{"uri":%q,"range":{"start":{"line":%d,"character":0},"end":{"line":%d,"character":1}}}`, uri, line, line)
}

func TestImplementationJumpsToOneAndListsSeveral(t *testing.T) {
	answer := "null"
	h, _, document, root, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\n", "other.go": "package main\n\n\nvar x = 1\n"},
		languageServerAbilities{}, func(method string, _ any, result func(json.RawMessage, error)) {
			if method == "textDocument/implementation" {
				result(json.RawMessage(answer), nil)
			}
		})
	other := languageServerFileURI(filepath.Join(root, "other.go"))
	h.app.requestLanguageServerJump(document, languageImplementationJump)
	h.waitFor(t, "the notice", func() bool { return h.tester.HasText("No implementations found") })

	answer = "[" + locationJSON(other, 1) + "," + locationJSON(other, 3) + "," + locationJSON(other, 3) + "]"
	h.app.requestLanguageServerJump(document, languageImplementationJump)
	h.waitFor(t, "the list", func() bool { return h.tester.HasText("Implementations") && h.tester.HasText("other.go:4:1") })
	if n := len(h.app.code.languageReferences); n != 2 {
		t.Fatalf("listed %d places, want 2", n)
	}
	h.app.closeCodeLanguageDialog()

	answer = `[{"targetUri":"` + other + `","targetRange":{"start":{"line":3,"character":0},"end":{"line":3,"character":9}},"targetSelectionRange":{"start":{"line":3,"character":4},"end":{"line":3,"character":5}}}]`
	h.app.requestLanguageServerJump(document, languageImplementationJump)
	h.waitFor(t, "the jump", func() bool {
		to := h.app.activeCodeDocument()
		return to != nil && to.path == "other.go" && to.loaded && to.state.CursorPos().Line == 3 && to.state.CursorPos().Col == 4
	})
	if back := h.app.code.back; len(back) == 0 || back[len(back)-1].path != "main.go" {
		t.Fatalf("the jump cannot be undone: %+v", back)
	}
}

func TestWorkspaceSymbolsSearchOnceTypingPausesAndOpen(t *testing.T) {
	previous := scheduleWorkspaceSymbols
	t.Cleanup(func() { scheduleWorkspaceSymbols = previous })
	var pending []func()
	scheduleWorkspaceSymbols = func(_ time.Duration, run func()) { pending = append(pending, run) }
	var asked []string
	root := ""
	h, _, _, root, _ := openAbleGoDocument(t, map[string]string{"main.go": "package main\n", "other.go": "package main\n\nfunc Render() {}\n"},
		languageServerAbilities{}, func(method string, params any, result func(json.RawMessage, error)) {
			if method != workspaceSymbolMethod {
				return
			}
			asked = append(asked, params.(map[string]any)["query"].(string))
			result(json.RawMessage(`[{"name":"lib.PreRender","kind":12,"location":`+locationJSON("file:///lib/pre.go", 0)+`},
				{"name":"RenderAll","kind":12,"containerName":"main","location":`+locationJSON(languageServerFileURI(filepath.Join(root, "main.go")), 0)+`},
				{"name":"main.Render","kind":12,"containerName":"main","location":`+locationJSON(languageServerFileURI(filepath.Join(root, "other.go")), 2)+`}]`), nil)
		})
	h.app.openWorkspaceSymbols()
	h.refresh()
	h.tester.Type("rend")
	h.tester.Type("er")
	h.refresh()
	for _, run := range pending {
		run()
	}
	h.waitFor(t, "the symbols", func() bool { return h.tester.HasText("main.Render") })
	if !slices.Equal(asked, []string{"render"}) {
		t.Fatalf("asked %q, want one search", asked)
	}
	var names []string
	for _, symbol := range h.app.code.workspaceSymbols.shown {
		names = append(names, symbol.Name)
	}
	if want := []string{"main.Render", "RenderAll", "lib.PreRender"}; !slices.Equal(names, want) {
		t.Fatalf("order = %q, want %q", names, want)
	}
	h.tester.KeyPress(0, ui.KeyEnter)
	h.waitFor(t, "the symbol's file", func() bool {
		to := h.app.activeCodeDocument()
		return h.app.code.languageDialog == codeLanguageDialogNone && to != nil && to.path == "other.go" && to.loaded && to.state.CursorPos().Line == 2
	})
}

func TestCallHierarchyUnfoldsAndChangesDirection(t *testing.T) {
	item := func(name, uri string, line int) string {
		return fmt.Sprintf(`{"name":%q,"kind":12,"uri":%q,"selectionRange":{"start":{"line":%d,"character":0},"end":{"line":%d,"character":1}},"data":%q}`, name, uri, line, line, name)
	}
	uri := ""
	h, _, document, root, _ := openAbleGoDocument(t, map[string]string{"main.go": strings.Repeat("// line\n", 40)}, languageServerAbilities{},
		func(method string, params any, result func(json.RawMessage, error)) {
			sites := `"fromRanges":[{"start":{"line":30,"character":0},"end":{"line":30,"character":1}},{"start":{"line":31,"character":0},"end":{"line":31,"character":1}}]`
			name := func() string {
				var value struct{ Data string }
				_ = json.Unmarshal(params.(map[string]any)["item"].(json.RawMessage), &value)
				return value.Data
			}
			switch method {
			case languageCallsMethod:
				result(json.RawMessage("["+item("work", uri, 5)+"]"), nil)
			case "callHierarchy/incomingCalls":
				if name() == "work" {
					result(json.RawMessage(`[{"from":`+item("caller", uri, 9)+`,`+sites+`}]`), nil)
				} else {
					result(json.RawMessage(`[]`), nil)
				}
			case "callHierarchy/outgoingCalls":
				result(json.RawMessage(`[{"to":`+item("callee", uri, 20)+`,`+sites+`}]`), nil)
			}
		})
	uri = languageServerFileURI(filepath.Join(root, "main.go"))
	h.app.openLanguageCalls(document)
	h.waitFor(t, "the caller", func() bool { return h.tester.HasText("caller ×2") && h.tester.HasText("main.go:31:1") })
	h.tester.KeyPress(0, ui.KeyDown)
	h.refresh()
	h.tester.KeyPress(0, ui.KeyRight)
	h.waitFor(t, "the caller's own callers", func() bool {
		rows := h.app.code.languageCalls.visible()
		return len(rows) == 2 && rows[1].loaded && h.app.code.languageCalls.selected == 1
	})
	if err := h.tester.Click("Calls made"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the callee", func() bool { return h.tester.HasText("callee ×2") && !h.tester.HasText("caller ×2") })
	h.app.openLanguageReference(h.app.code.languageCalls.visible()[1].place)
	h.waitFor(t, "the callee's definition", func() bool { return document.state.CursorPos().Line == 20 })
}

func TestRealNavigation(t *testing.T) {
	goFiles := map[string]string{
		"go.mod":   "module example.com/m\n\ngo 1.24\n",
		"main.go":  "package main\n\nfunc main() {\n\tvar s Shape = Square{}\n\tprintln(s.Area())\n}\n",
		"shape.go": "package main\n\ntype Shape interface{ Area() int }\n\ntype Square struct{}\n\nfunc (Square) Area() int { return side() }\n\nfunc side() int { return 1 }\n",
	}
	rustFiles := map[string]string{
		"Cargo.toml":   "[package]\nname = \"m\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/main.rs":  "mod shape;\nuse shape::Shape;\nfn main() {\n    let s = shape::Square;\n    println!(\"{}\", s.area());\n}\n",
		"src/shape.rs": "pub trait Shape { fn area(&self) -> i32; }\npub struct Square;\nimpl Shape for Square { fn area(&self) -> i32 { side() } }\nfn side() -> i32 { 1 }\n",
	}
	tsFiles := map[string]string{
		"tsconfig.json": "{}",
		"main.ts":       "import { Shape, Square } from './shape'\nconst s: Shape = new Square()\ns.area()\n",
		"shape.ts":      "export interface Shape { area(): number }\nexport class Square implements Shape { area() { return side() } }\nfunction side() { return 1 }\n",
	}
	for _, test := range []struct {
		id, open, at, implemented, symbol, symbolFile, caller string
		line                                                  int
		files                                                 map[string]string
	}{
		{"go", "main.go", "Area()", "shape.go", "side", "shape.go", "Area", 6, goFiles},
		{"rust", "src/main.rs", "area()", "src/shape.rs", "side", "src/shape.rs", "area", 2, rustFiles},
		{"typescript", "main.ts", "area()", "shape.ts", "side", "shape.ts", "area", 1, tsFiles},
	} {
		t.Run(test.id, func(t *testing.T) {
			h, document, _, wait := openWithRealServer(t, test.id, test.open, test.files)
			at := strings.Index(document.state.Buffer.String(), test.at)
			active := func() *codeDocument { return h.app.activeCodeDocument() }
			// The server may still be reading the workspace: ask until it knows.
			var asked time.Time
			wait("the implementation", func() bool {
				if to := active(); to.path == test.implemented {
					return to.loaded && to.state.CursorPos().Line == test.line
				}
				if time.Since(asked) > 2*time.Second {
					asked = time.Now()
					document.state.Select(at, at)
					h.app.requestLanguageServerJump(document, languageImplementationJump)
				}
				return false
			})
			h.app.openWorkspaceSymbols()
			h.app.setWorkspaceSymbolQuery(test.symbol)
			symbols := &h.app.code.workspaceSymbols
			wait("the symbol", func() bool {
				if symbols.pending > 0 {
					return false
				}
				if len(symbols.shown) == 0 && time.Since(asked) > time.Second {
					asked = time.Now()
					h.app.setWorkspaceSymbolQuery("")
					h.app.setWorkspaceSymbolQuery(test.symbol)
				}
				return len(symbols.shown) > 0
			})
			if found := symbols.shown[0]; workspaceSymbolLastName(strings.TrimSuffix(found.Name, "()")) != test.symbol || !strings.HasPrefix(found.label, test.symbolFile+":") {
				t.Fatalf("first symbol = %+v", found)
			}
			h.app.openWorkspaceSymbol(symbols.shown[0])
			wait("the symbol's line", func() bool { return strings.Contains(currentLineForTest(active()), test.symbol+"(") })
			shape := active()
			name := strings.LastIndex(shape.state.Buffer.String(), test.symbol+"(")
			shape.state.Select(name, name)
			h.app.openLanguageCalls(shape)
			asked = time.Now()
			calls := &h.app.code.languageCalls
			wait("the caller", func() bool {
				if h.app.code.languageError != "" && time.Since(asked) > time.Second {
					// Its analysis changed while it was working out the answer.
					asked = time.Now()
					h.app.code.languageError = ""
					h.app.openLanguageCalls(shape)
				}
				rows := calls.visible()
				return len(rows) == 2 && strings.Contains(strings.ToLower(rows[1].item.Name), strings.ToLower(test.caller))
			})
		})
	}
}

func currentLineForTest(document *codeDocument) string {
	if document == nil || !document.loaded {
		return ""
	}
	lines := strings.Split(document.state.Buffer.String(), "\n")
	return lines[min(document.state.CursorPos().Line, len(lines)-1)]
}
