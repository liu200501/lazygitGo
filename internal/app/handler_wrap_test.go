package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A callback that only changes state is not drawn unless something redraws:
// a menu item that opens a confirmation then seems to do nothing. handler does
// the redraw, so every function written in place goes through it.
func TestClickCallbacksRedraw(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for number, line := range strings.Split(string(source), "\n") {
			if strings.Contains(line, ".OnClick(func(") || strings.Contains(line, ".OnSubmit(func(") {
				t.Errorf("%s:%d: wrap the callback in handler(...)", name, number+1)
			}
		}
	}
}
