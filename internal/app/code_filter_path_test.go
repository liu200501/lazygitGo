package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestShortFilePathKeepsTheNearestFolders(t *testing.T) {
	for name, want := range map[string]string{
		"file.json":           "file.json",
		"a/b/c/file.json":     "a/b/c/file.json",
		"a/b/c/d/file.json":   "a/…/c/d/file.json",
		"a/b/c/d/e/f/g.proto": "a/…/e/f/g.proto",
	} {
		start, end := shortFilePath(name)
		if got := start + end; got != want {
			t.Errorf("%s shows as %s, want %s", name, got, want)
		}
	}
}

// A search result shows the folders next to the file, and the whole path on
// hover.
func TestFileSearchResultShowsItsPathOnHover(t *testing.T) {
	const name = "top/one/two/connectors/AD/playbook.json"
	stubCodeWorkspace(t, map[string]string{name: "{}\n"})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.code.filter = "playbook"
	shows := func(text string) bool {
		for range 200 {
			if h.tester.HasText(text) {
				return true
			}
			time.Sleep(10 * time.Millisecond)
			h.updates.flushPending()
			h.refresh()
		}
		return false
	}
	if !shows("top/…/") || !h.tester.HasText("connectors/AD/playbook.json") {
		t.Fatalf("result: %q", h.texts())
	}
	if err := h.tester.Hover("Open " + name); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(time.Second)
	if _, shown := h.tester.AccessByRole(ui.RoleTooltip, ""); !shown || !shows(name) {
		t.Fatalf("no tooltip: %q", h.texts())
	}
}

func TestShortFilePathMovesTheMatchedLetters(t *testing.T) {
	const name = "top/one/two/three/playbook.json"
	marked := func(text string, ranges []textRange) (out []string) {
		for _, r := range ranges {
			out = append(out, text[r.Start:r.End])
		}
		return out
	}
	// In the first folder, in a folder left out, and in the file's name.
	short, ranges := shortFilePathRanges(name, []textRange{{0, 2}, {4, 7}, {18, 22}})
	if short != "top/…/two/three/playbook.json" || !slices.Equal(marked(short, ranges), []string{"to", "play"}) {
		t.Fatalf("%q marks %q", short, marked(short, ranges))
	}
}
