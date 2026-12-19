package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// A picture pasted into the empty paragraph an Enter left below a heading puts
// the picture in the file, not the editor's empty paragraph, and keeps the
// <p></p> the file had.
func TestCodeMarkdownPastedPicturesLeaveNoEmptyParagraph(t *testing.T) {
	const start = "# Guide\n\n## sdwadwa\n\n## Next\n\nTail.\n\n<p></p>\n\nLast\n"
	h := menuTestApp(t)
	// The test window is short; taller lines push the pasted-into paragraph out
	// of view, which this test is not about.
	h.app.settings.MarkdownLineHeight = 1.5
	useRealCodeWorkspace(t, h, map[string]string{"docs/guide.md": start})
	document := openRealCodeDocument(t, h, "docs/guide.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.tester.Click("Edit Markdown preview")
	h.refresh()
	settle := func() {
		for range 30 {
			time.Sleep(20 * time.Millisecond)
			h.updates.flushPending()
			h.refresh()
		}
	}
	// the caret at the end of "## sdwadwa", then Enter: an empty paragraph
	rich := document.markdown.doc
	text := rich.Text().String()
	end := len([]rune(text[:strings.Index(text, "sdwadwa")])) + len("sdwadwa")
	rich.SetSelection(end, end)
	h.tester.Click("Markdown preview")
	rich.SetSelection(end, end)
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	settle()
	for i := 0; i < 2; i++ {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		img.Set(1, 1, color.RGBA{255, 0, 0, 255})
		var b bytes.Buffer
		png.Encode(&b, img)
		h.tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, b.Bytes()))))
		h.tester.Key(ui.Cmd, ui.KeyV)
		settle()
		if i == 0 {
			// The switch is on as the dialog opens: the next picture goes the
			// same way without asking.
			ask, ok := h.tester.AccessByRole(ui.RoleSwitch, "Don't ask again")
			if !ok || !ask.Checked {
				t.Fatalf("Don't ask again is not on: %q", h.texts())
			}
			h.tester.Click("Add")
			settle()
		}
	}
	got := document.state.Buffer.String()
	if n := strings.Count(got, "<p></p>"); n != 1 {
		t.Errorf("the file has %d empty paragraphs, want only the one it had:\n%s", n, got)
	}
	if want := "## sdwadwa\n\n![image-"; !strings.Contains(got, want) || strings.Count(got, "![image-") != 2 {
		t.Errorf("the two pictures are not below the heading:\n%s", got)
	}
	if !strings.Contains(got, "Tail.\n\n<p></p>\n\nLast\n") {
		t.Errorf("the file's own empty paragraph is gone:\n%s", got)
	}
}
