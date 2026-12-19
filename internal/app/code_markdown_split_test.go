package app

import (
	"fmt"
	"strings"
	"testing"
)

// Splitting the Editor makes every column's view anew; a Markdown preview
// stays where it was read to.
func TestSplittingKeepsMarkdownPreviewPosition(t *testing.T) {
	var text strings.Builder
	for i := range 300 {
		fmt.Fprintf(&text, "paragraph %03d\n\n", i)
	}
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"long.md": text.String()})
	document := openRealCodeDocument(t, h, "long.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.tester.Click("Edit Markdown preview")
	h.refresh()
	h.refresh()
	at := func(column int) int {
		t.Helper()
		place, ok := document.markdownPlaces[column]
		if !ok {
			t.Fatalf("column %d has no place: %v", column, document.markdownPlaces)
		}
		return place.Start
	}
	first := h.app.code.id
	bounds, ok := h.tester.Find("Markdown preview")
	if !ok {
		t.Fatal("no preview")
	}
	h.tester.Scroll(bounds.Center(), 0, 2000)
	h.refresh()
	h.refresh()
	start := at(first)
	if start == 0 {
		t.Fatal("the preview did not scroll")
	}
	columns := []int{first}
	for range 2 {
		h.app.splitCodeRight()
		for range 4 {
			h.refresh()
		}
		columns = append(columns, h.app.code.id)
		for _, column := range columns {
			if got := at(column); got != start {
				t.Fatalf("%d columns: column %d reads from %d, want %d", len(columns), column, got, start)
			}
		}
	}
}
