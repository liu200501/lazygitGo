package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// How a file a search has found reads, wherever files are searched: a deep
// path keeps where it starts and what is next to the file. The whole path is
// the row's tooltip.

// shortFilePath is name in two parts: of a path five or more names long only
// the first, and the last two folders with the file, are kept.
func shortFilePath(name string) (start, end string) {
	parts := strings.Split(name, "/")
	if len(parts) < 5 {
		return "", name
	}
	return parts[0] + "/…/", strings.Join(parts[len(parts)-3:], "/")
}

// shortFilePathRanges is shortFilePath as one string, with the matched ranges
// of name moved to where those letters now are. Matches in the folders left
// out are dropped.
func shortFilePathRanges(name string, ranges []textRange) (string, []textRange) {
	start, end := shortFilePath(name)
	if start == "" {
		return name, ranges
	}
	// What is kept: the first folder and its slash, then the end.
	head := strings.IndexByte(name, '/') + 1
	tail := len(name) - len(end)
	var moved []textRange
	for _, r := range ranges {
		if r.Start < head {
			moved = append(moved, textRange{Start: r.Start, End: min(r.End, head)})
		}
		if r.End > tail {
			shift := len(start) - tail
			moved = append(moved, textRange{Start: max(r.Start, tail) + shift, End: r.End + shift})
		}
	}
	return start + end, moved
}

// foundPathLabel fills the rest of a row with the path. In a narrow pane the
// start gives way before the folders next to the file.
func foundPathLabel(name string, color s.Attr) {
	start, end := shortFilePath(name)
	ui.Row().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		if start != "" {
			ui.Text(start).Style(s.Shrink(1000), s.MinWidth(0), s.SingleLine(true), color)
		}
		ui.Text(end).Style(s.Shrink(1), s.MinWidth(0), s.SingleLine(true), color)
	})
}
