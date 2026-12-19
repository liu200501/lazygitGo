package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A lone tab has no close button but keeps the height it has with one.
func TestDiffTabKeepsItsHeightWithoutACloseButton(t *testing.T) {
	height := func(tabs ...diffTab) float32 {
		a := newApp(nil)
		a.diffTabs.tabs = tabs
		tt := ui.NewTester(func() { a.diffTabStripBody(nil) }, 800, 200)
		defer tt.Close()
		tt.Frame()
		info, ok := tt.AccessNamed("Diff tab " + tabs[0].label)
		if !ok {
			t.Fatalf("no tab: %v", tt.Texts())
		}
		return info.Bounds.H
	}
	one := height(diffTab{label: "a.go"})
	two := height(diffTab{label: "a.go"}, diffTab{label: "b.go"})
	if one != two {
		t.Fatalf("a lone tab is %v high, one of two is %v", one, two)
	}
}
