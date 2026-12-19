package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

func TestLineReference(t *testing.T) {
	for _, c := range []struct {
		first, last int
		want        string
	}{
		{0, 0, "src/my app.go"},
		{12, 12, "src/my app.go:12"},
		{12, 20, "src/my app.go:12-20"},
	} {
		if got := lineReference("src/my app.go", c.first, c.last); got != c.want {
			t.Errorf("lineReference(%d, %d) = %q, want %q", c.first, c.last, got, c.want)
		}
	}
}

// The editor's selection is what gets named; a selection ending at the start of
// a line does not take that line.
func TestCopyDocumentLineReference(t *testing.T) {
	h, _ := changesTestApp(t, nil)
	state := &editor.State{Buffer: editor.NewBuffer("one\ntwo\nthree\nfour\n")}
	state.Select(4, 14)
	h.app.copyDocumentLineReference(uiServices{}, &codeDocument{path: "a.go", state: state})
	h.refresh()
	if !h.tester.HasText("a.go:2-3") {
		t.Fatalf("copied the wrong lines: %q", h.texts())
	}
}
