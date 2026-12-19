package app

import (
	"runtime"
	"sync"
	"weak"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// unrevealedDiffs holds the diffs whose change has yet to be brought into view.
var unrevealedDiffs sync.Map // weak.Pointer[editor.DiffState] to *diffReveal

type diffReveal struct {
	changes         []int // the viewer's new-side line of each change
	frames, settled int
}

const (
	// revealFrames bounds how long a diff is followed while its wrapped lines
	// are measured, and revealSettled is how many frames in a row the change
	// must stay in view to count as there.
	revealFrames  = 30
	revealSettled = 3
)

// noteUnrevealedDiff takes the patch whose lines are counted as the viewer
// counts them. Asking the viewer for its changes instead would make it report
// them as changing while the page is drawn.
func noteUnrevealedDiff(state *editor.DiffState, shown editor.FilePatch) {
	var changes []int
	line := 0
	for _, hunk := range shown.Hunks {
		inChange := false
		for _, text := range hunk.Lines {
			if text == "" || text[0] == '\\' {
				continue
			}
			changed := text[0] != ' '
			if changed && !inChange {
				changes = append(changes, line)
			}
			inChange = changed
			if text[0] != '-' {
				line++
			}
		}
	}
	key := weak.Make(state)
	unrevealedDiffs.Store(key, &diffReveal{changes: changes})
	runtime.AddCleanup(state, func(key weak.Pointer[editor.DiffState]) { unrevealedDiffs.Delete(key) }, key)
}

// leaveDiffScrolled keeps a diff where something else has put it.
func leaveDiffScrolled(state *editor.DiffState) { unrevealedDiffs.Delete(weak.Make(state)) }

// revealChange brings the change a new diff opens on into view: the caret's,
// which is the first unless the page chose another. One scroll is not enough:
// wrapped lines are measured after the first layout and move it away.
func revealChange(state *editor.DiffState, element ui.Element) {
	value, ok := unrevealedDiffs.Load(weak.Make(state))
	if !ok || state.ViewportHeight() <= 0 {
		return
	}
	reveal := value.(*diffReveal)
	changes := reveal.changes
	if len(changes) == 0 || reveal.frames >= revealFrames || reveal.settled >= revealSettled {
		leaveDiffScrolled(state)
		return
	}
	reveal.frames++
	current, _ := state.CurrentHunk()
	line := changes[min(max(current, 0), len(changes)-1)]
	height, before := state.ViewportHeight(), state.ScrollY()
	top := state.LineTop(editor.DiffNew, line)
	if at := top - before; at < 0 || at > height/2 {
		state.SetScrollY(top - height/3)
	}
	// A change near the end cannot be scrolled higher: not moving is enough.
	if state.ScrollY() == before {
		reveal.settled++
	} else {
		reveal.settled = 0
	}
	element.Repaint()
}
