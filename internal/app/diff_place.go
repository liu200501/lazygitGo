package app

import (
	"math"
	"runtime"
	"slices"
	"sort"
	"sync"
	"weak"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// partialDiffLines holds, for a diff showing a patch without its files, the
// line of the new file that each of the viewer's lines is. Other diffs count
// their lines as the file does.
var partialDiffLines sync.Map // weak.Pointer[editor.DiffState] to []int

func notePartialDiffLines(state *editor.DiffState, file editor.FilePatch) {
	var lines []int
	for _, hunk := range file.Hunks {
		next := max(hunk.NewStart-1, 0)
		for _, text := range hunk.Lines {
			if text != "" && (text[0] == ' ' || text[0] == '+') {
				lines = append(lines, next)
				next++
			}
		}
	}
	key := weak.Make(state)
	partialDiffLines.Store(key, lines)
	runtime.AddCleanup(state, func(key weak.Pointer[editor.DiffState]) { partialDiffLines.Delete(key) }, key)
}

// diffPlace is where a reader is in a diff, kept while the same file's diff is
// read again another way.
type diffPlace struct {
	from *editor.DiffState
	file string  // the one shown when the place was taken
	line int     // of the new file, from 0
	text string  // that line, to know the file by
	at   float64 // how far below the top of the view it showed

	// The diff read again is followed while its wrapped lines are measured,
	// which move the line after the first layout.
	to      *editor.DiffState
	set     float64 // where the view was put last
	frames  int
	settled int
}

// readingPlace returns the line to hold: the change nearest the middle of the
// view, which both ways of reading the file show, or with no change in view the
// line at its middle.
func readingPlace(state *editor.DiffState) *diffPlace {
	if state == nil || state.ViewportHeight() <= 0 || state.New.LineCount() == 0 {
		return nil
	}
	count, top, height := state.New.LineCount(), state.ScrollY(), state.ViewportHeight()
	lineTop := func(i int) float64 { return state.LineTop(editor.DiffNew, i) }
	index, nearest := -1, math.Inf(1)
	for _, change := range state.Hunks() {
		i := min(change.NewStart, count-1)
		if at := lineTop(i) - top; at >= 0 && at < height && math.Abs(at-height/2) < nearest {
			index, nearest = i, math.Abs(at-height/2)
		}
	}
	if index < 0 {
		index = min(sort.Search(count, func(i int) bool { return lineTop(i) >= top+height/2 }), count-1)
	}
	place := &diffPlace{from: state, line: index, text: state.New.Line(index), at: lineTop(index) - top}
	if lines, ok := partialDiffLines.Load(weak.Make(state)); ok {
		if shown := lines.([]int); index < len(shown) {
			place.line = shown[index]
		}
	}
	return place
}

// diffFileShown names the file whose diff the page shows.
func (a *app) diffFileShown() string {
	if a.workspaceTab == sectionPullRequests {
		return a.changeRequests.expandedFile
	}
	if source, ok := a.diffFileSource(); ok {
		label, _ := source.currentLabel()
		return label
	}
	return ""
}

// keepReadingPlace notes where the reader is in the diff of the page on screen,
// which is about to be let go. It does not hold on to the diff.
func (a *app) keepReadingPlace() {
	if a.workspaceTab == sectionPullRequests {
		return // its diff stays
	}
	shown, ok := a.activeDiff()
	if !ok || shown.state == nil || shown.state.ScrollY() <= 0 {
		return
	}
	place := readingPlace(shown.state)
	if place == nil {
		return
	}
	place.from, place.file = nil, a.diffFileShown()
	if a.leftPlaces == nil {
		a.leftPlaces = map[int]*diffPlace{}
	}
	a.leftPlaces[a.workspaceTab] = place
}

// restoreReadingPlace scrolls a diff just laid out to where its reader was in
// the one it replaces. A line it leaves out gives way to the next it shows.
func (a *app) restoreReadingPlace(state *editor.DiffState, element ui.Element) {
	if left := a.leftPlaces[a.workspaceTab]; left != nil && state.ViewportHeight() > 0 {
		delete(a.leftPlaces, a.workspaceTab)
		a.diffPlace = left
	}
	place := a.diffPlace
	if place == nil || state == place.from || state.ViewportHeight() <= 0 {
		return
	}
	if place.to != nil && place.to != state {
		return
	}
	if place.to == nil {
		if place.file != a.diffFileShown() {
			a.diffPlace = nil
			return
		}
		place.to = state
	} else if state.ScrollY() != place.set {
		// The reader scrolled: the place is theirs now.
		a.diffPlace = nil
		return
	}
	index, exact := place.line, true
	if lines, ok := partialDiffLines.Load(weak.Make(state)); ok {
		index, exact = slices.BinarySearch(lines.([]int), place.line)
	}
	index = min(index, state.New.LineCount()-1)
	if index < 0 || exact && state.New.Line(index) != place.text {
		a.diffPlace = nil
		return
	}
	leaveDiffScrolled(state)
	if place.frames >= revealFrames || place.settled >= revealSettled {
		a.diffPlace = nil
		return
	}
	place.frames++
	before := state.ScrollY()
	state.SetScrollY(state.LineTop(editor.DiffNew, index) - place.at)
	place.set = state.ScrollY()
	// A line near the end cannot be scrolled higher: not moving is enough.
	if place.set == before {
		place.settled++
	} else {
		place.settled = 0
	}
	element.Repaint()
}
