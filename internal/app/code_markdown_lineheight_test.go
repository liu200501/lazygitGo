package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
)

// The preview's toolbar sets the height of its lines, which the settings keep.
func TestMarkdownPreviewLineHeight(t *testing.T) {
	h := menuTestApp(t)
	// The preview's toolbar drops its line height buttons when the editor is
	// squeezed, so give it the room a narrower file list leaves.
	h.app.code.paneWidth = 300
	useRealCodeWorkspace(t, h, map[string]string{"a.md": "one\n\ntwo\n"})
	openRealCodeDocument(t, h, "a.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.refresh()
	for _, step := range []struct {
		option string
		want   float32
	}{{"↕ 2.0", 2.0}, {"↕ 1.8", 1.8}} {
		chooseMarkdownOption(t, h, "Line height", step.option)
		if got := h.app.settings.MarkdownLineHeight; got != step.want {
			t.Fatalf("line height %v, want %v", got, step.want)
		}
	}
}

func chooseMarkdownOption(t *testing.T, h *harness, label, option string) {
	t.Helper()
	for _, name := range []string{label, option} {
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
}

// So is the size of its text, which follows the theme again at the theme's size.
func TestMarkdownPreviewFontSize(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"a.md": "one\n\ntwo\n"})
	openRealCodeDocument(t, h, "a.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.refresh()
	chooseMarkdownOption(t, h, "Font size", "Aa 20")
	if got := h.app.settings.MarkdownFontSize; got != 20 {
		t.Fatalf("font size %v", got)
	}
	// The theme's text is 13 points on macOS and 14 elsewhere.
	chooseMarkdownOption(t, h, "Font size", fmt.Sprintf("Aa %d", int(ui.LightTheme().FontSize)+1))
	if got := h.app.settings.MarkdownFontSize; got != 0 {
		t.Fatalf("reset to %v", got)
	}
}
