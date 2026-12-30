package app

import "github.com/egoist/mygo/ui"

// findDiffPane is the largest element named Diff: the pane itself, not the
// title of the file list above it, which reads the same.
func findDiffPane(tt *ui.Tester) (ui.Rect, bool) {
	var best ui.Rect
	found := false
	for _, n := range tt.AccessAll() {
		if n.Name == "Diff" && n.Bounds.W*n.Bounds.H > best.W*best.H {
			best, found = n.Bounds, true
		}
	}
	return best, found
}
