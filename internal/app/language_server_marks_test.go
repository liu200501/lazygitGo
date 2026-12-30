package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func markRange(line, start, end int) map[string]any {
	return map[string]any{"start": map[string]int{"line": line, "character": start}, "end": map[string]int{"line": line, "character": end}}
}

func TestSymbolAtTheCaretIsHighlighted(t *testing.T) {
	server := newFeatureLanguageServer(languageHighlightMethod)
	server.request = func(method string, _ any, result func(json.RawMessage, error)) {
		if method == languageHighlightMethod {
			raw, _ := json.Marshal([]any{
				map[string]any{"range": markRange(2, 4, 5), "kind": 3}, map[string]any{"range": markRange(3, 4, 5), "kind": 2},
			})
			result(raw, nil)
		}
	}
	h, document := openGoDocumentForTyping(t, server, "package main\n\nvar x = 1\nvar y = x\n", 2, 4)
	restTyping(h)
	marks := document.state.TextBackgrounds
	if len(marks) != 2 || marks[0].Color == marks[1].Color || !document.state.NoWordOccurrences {
		t.Fatalf("highlights = %+v", marks)
	}
	asked, _ := server.counts(languageHighlightMethod)
	document.state.GoTo(editor.Pos{Line: 2, Col: 5})
	h.tester.Frame()
	restTyping(h)
	if again, _ := server.counts(languageHighlightMethod); again != asked || len(document.state.TextBackgrounds) != 2 {
		t.Fatal("moving within the symbol asked again")
	}
	h.tester.Type("z")
	h.tester.Frame()
	if len(document.state.TextBackgrounds) != 0 || document.state.NoWordOccurrences {
		t.Fatal("the highlights of the older text were left")
	}
}

// tagServer links the names on the first and last line of a text.
func openLinkedTags(t *testing.T) (*harness, *codeDocument) {
	t.Helper()
	server := newFeatureLanguageServer(languageLinkedMethod)
	server.request = func(method string, _ any, result func(json.RawMessage, error)) {
		if method == languageLinkedMethod {
			raw, _ := json.Marshal(map[string]any{"ranges": []any{markRange(0, 1, 4), markRange(2, 2, 5)}})
			result(raw, nil)
		}
	}
	h, document := openGoDocumentForTyping(t, server, "<div>\n  a\n</div>\n", 0, 4)
	restTyping(h)
	if len(document.linked.ranges) != 2 {
		t.Fatalf("linked = %+v", document.linked)
	}
	return h, document
}

func TestTagNamesChangeTogether(t *testing.T) {
	h, document := openLinkedTags(t)
	text := func(want string) {
		t.Helper()
		h.tester.Frame()
		if got := document.state.Buffer.String(); got != want {
			t.Fatalf("text = %q, want %q", got, want)
		}
	}
	h.tester.Type("s")
	text("<divs>\n  a\n</divs>\n")
	h.tester.Type("x")
	text("<divsx>\n  a\n</divsx>\n")
	if got := document.state.CursorPos(); got.Line != 0 || got.Col != 6 {
		t.Fatalf("the caret moved to %+v", got)
	}
	// A space starts the attributes of this tag alone.
	h.tester.Type(" ")
	h.tester.Type("i")
	text("<divsx i>\n  a\n</divsx>\n")
	for document.state.Buffer.Undo() {
		h.tester.Frame()
	}
	text("<div>\n  a\n</div>\n")
	for document.state.Buffer.Redo() {
		h.tester.Frame()
	}
	text("<divsx i>\n  a\n</divsx>\n")
}

func TestTagNamesOfTheEndChangeTheStart(t *testing.T) {
	h, document := openLinkedTags(t)
	document.state.GoTo(editor.Pos{Line: 2, Col: 3})
	h.tester.Type("e")
	h.tester.Type("f")
	h.tester.Frame()
	if got := document.state.Buffer.String(); got != "<defiv>\n  a\n</defiv>\n" {
		t.Fatalf("text = %q", got)
	}
	if got := document.state.CursorPos(); got.Line != 2 || got.Col != 5 {
		t.Fatalf("the caret moved to %+v", got)
	}
}

func TestTagNamesAreLeftWhenTurnedOff(t *testing.T) {
	h, document := openLinkedTags(t)
	h.app.settings.EditorLinkedEditingOff = true
	h.tester.Type("s")
	h.tester.Frame()
	if got := document.state.Buffer.String(); got != "<divs>\n  a\n</div>\n" {
		t.Fatalf("text = %q", got)
	}
}
