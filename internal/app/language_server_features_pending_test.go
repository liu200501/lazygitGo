package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestGoLanguageServerHoverScrollsAndHighlightsCode(t *testing.T) {
	code := strings.Repeat("var result int\n", 80)
	response, _ := json.Marshal(map[string]any{
		"contents": map[string]string{"kind": "markdown", "value": "```go\n" + code + "```"},
	})
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nvar result int\n",
	}, func(method string, _ any, result func(json.RawMessage, error)) {
		if method == "textDocument/hover" {
			result(response, nil)
		}
	})

	offset := strings.Index(document.state.Buffer.String(), "result")
	document.state.Select(offset, offset)
	if !document.state.Run(editor.ShowHover) {
		t.Fatal("the editor did not request the long hover")
	}
	h.updates.waitForUpdate(t)
	h.refresh()
	h.refresh()
	if document.hoverState == nil || document.hoverState.Buffer.Language() == nil ||
		document.hoverState.Buffer.Language().Name != "Go" {
		t.Fatal("the unwrapped hover code is not using the Go syntax highlighter")
	}
	if strings.Contains(document.hoverState.Buffer.String(), "```") {
		t.Fatalf("the long hover still contains Markdown fences: %.80q", document.hoverState.Buffer.String())
	}
	if document.hoverScroll.MaxY() <= 0 {
		t.Fatalf("long hover is not scrollable: max Y = %v", document.hoverScroll.MaxY())
	}
	bounds, found := h.tester.Find("Hover details")
	if !found {
		t.Fatal("the hover details editor is not visible")
	}
	// The editor is as tall as its text: its top is what the card shows.
	h.tester.Scroll(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + 10}, 0, 120)
	h.refresh()
	if document.hoverScroll.Y() <= 0 {
		t.Fatalf("the hover ignored scrolling: Y = %v", document.hoverScroll.Y())
	}
}
