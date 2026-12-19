package app

import (
	"github.com/egoist/mygo/ui"
)

// A graph with more lanes than fit keeps them apart rather than squeezing them
// into one another: the column shows a window onto them, which follows the
// commit in hand and can be panned sideways.
type graphWindow struct {
	// pan is how far the lanes are slid to the left, and limit the widest the
	// column may be, both in DIPs; a zero limit, the list not measured yet, is
	// graphGutterMax.
	pan, limit float32
}

// graphWindowMin is the narrowest the column gets in a narrow list, and
// graphTextRoom what a wide one keeps for its commits' text: past that, the
// room is the lanes', so they pan only when they cannot all be shown.
const (
	graphWindowMin = 160
	graphTextRoom  = 440
)

func (w graphWindow) max() float32 {
	if w.limit <= 0 {
		return graphGutterMax
	}
	return w.limit
}

// content is the width of all the lanes, shown or not.
func graphContentWidth(lanes int) float32 {
	return float32(max(1, lanes))*graphPitch(lanes) + 2*graphLanePad
}

func (w graphWindow) width(lanes int) float32 { return min(graphContentWidth(lanes), w.max()) }

func (w graphWindow) maxPan(lanes int) float32 {
	return max(0, graphContentWidth(lanes)-w.width(lanes))
}

func (w graphWindow) clamped(lanes int) graphWindow {
	w.pan = max(0, min(w.pan, w.maxPan(lanes)))
	return w
}

// revealing is the window panned, if it has to be, to show lane pos with some
// of its neighbours.
func (w graphWindow) revealing(pos, lanes int) graphWindow {
	pitch := graphPitch(lanes)
	at := graphLanePad + (float32(pos)+0.5)*pitch
	width, margin := w.width(lanes), 2*pitch
	if at-w.pan < margin || at-w.pan > width-margin {
		w.pan = at - width/2
	}
	return w.clamped(lanes)
}

// graphWindowNow is the Graph's column as the list is now sized and panned.
func (a *app) graphWindowNow(lanes int) graphWindow {
	limit := float32(graphGutterMax)
	// Half of a narrow list, and all but the text's room of a wide one.
	if a.graphPaneSize != nil {
		if width := a.graphPaneSize.Get().Width; width > 0 {
			limit = max(graphWindowMin, width/2, width-graphTextRoom)
		}
	}
	return graphWindow{pan: a.graphPan, limit: limit}.clamped(lanes)
}

// graphFocus is what the column last moved to show.
type graphFocus struct {
	hash  string
	lanes int
	limit float32
}

// followGraphLane pans to the lane of the commit in hand, the highlighted one
// if there is one, when that commit or the room changes. A column panned by
// hand stays where it was put until then.
func (a *app) followGraphLane() {
	commits := a.visibleCommits()
	layout, lanes := a.graphLayoutFor(commits)
	hash := a.graphTraceHash()
	if i := a.selectedCommit; hash == "" && i >= 0 && i < len(commits) {
		hash = commits[i].Hash
	}
	window := a.graphWindowNow(lanes)
	focus := graphFocus{hash: hash, lanes: lanes, limit: window.max()}
	if focus == a.graphFocused {
		return
	}
	for i := range layout.len() {
		if commits[i].Hash == hash {
			a.graphFocused = focus
			if next := window.revealing(int(layout.dots[i].pos), lanes); next.pan != a.graphPan {
				a.graphPan = next.pan
				redraw()
			}
			return
		}
	}
}

// panGraph takes a sideways scroll over the lanes.
func (a *app) panGraph(ev ui.ScrollEvent, lanes int) bool {
	window := a.graphWindowNow(lanes)
	dx, dy := ev.DX, ev.DY
	if ev.Mods&ui.Shift != 0 && dx == 0 {
		dx = dy
		dy = 0
	}
	if window.maxPan(lanes) == 0 || max(dx, -dx) <= max(dy, -dy) || ev.X > graphRowPadX+window.width(lanes) {
		return false
	}
	window.pan += dx
	a.graphPan = window.clamped(lanes).pan
	redraw()
	return true
}
