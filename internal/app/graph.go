package app

import (
	"cmp"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// graphStartHash marks the pipe that comes from above the first commit: it
// has no commit of its own, so there is no line above the graph's first row.
const graphStartHash = "START"

// graphPipeKind is how a pipe runs through one row of the graph.
type graphPipeKind uint8

const (
	// graphPipeTerminates rises from the row's top edge to the commit's line.
	graphPipeTerminates graphPipeKind = iota
	// graphPipeStarts falls from the commit's line to the row's bottom edge.
	graphPipeStarts
	// graphPipeContinues runs from the top edge to the bottom edge, moving
	// left or right where it crosses the commit's line.
	graphPipeContinues
)

// graphPipe is one line of the commit graph through one row. It runs from
// fromPos at the top edge, along the row's centre line, to toPos at the bottom
// edge, according to its kind. colour follows the branch from the commit that
// opened it, so a line keeps its colour down its whole length.
type graphPipe struct {
	fromPos int
	toPos   int
	from    string
	to      string
	kind    graphPipeKind
	color   int
}

// graphRow is the graph beside one commit: the pipes to paint, the lane the
// commit's dot sits in, and how wide the graph is in this row.
type graphRow struct {
	// hash is the commit whose dot the row draws.
	hash  string
	pipes []graphPipe
	pos   int
	merge bool
	color int
	width int
}

// graphLayoutData is the graph beside a list of commits. Git's way of drawing
// it is followed: a commit takes the lane waiting for it, or a new lane at the
// right, and lanes that free up are filled from the left by the lines still
// running, so the graph stays as narrow as it can.
//
// Keeping every row's pipes would cost a line per lane per commit, hundreds of
// thousands of them on a long, busy history, for the few dozen rows on screen.
// It keeps the lanes entering every graphBlockRows-th row instead, and makes
// the rows of a block from them when one is asked for.
type graphLayoutData struct {
	// entering[k] is what enters row k*graphBlockRows.
	entering [][]graphPipe
	// dots is every row's dot, for what reads rows far from the screen.
	dots  []graphDot
	lanes int
	// blocks are the last made, the newest first.
	blocks []graphBlock
}

type graphDot struct{ pos, color uint16 }

type graphBlock struct {
	index int
	rows  []graphRow
}

const (
	graphBlockRows = 128
	// graphBlocksKept covers the rows on screen, which may straddle two
	// blocks, and the next ones either way.
	graphBlocksKept = 6
)

// newGraphLayout lays out commits, which must arrive newest first in
// topological order, as Git's history does, so a parent is always seen after
// its children.
func newGraphLayout(commits []repository.Commit) *graphLayoutData {
	g := &graphLayoutData{dots: make([]graphDot, len(commits)), lanes: 1}
	if len(commits) == 0 {
		return g
	}
	pipes := []graphPipe{{
		from: graphStartHash,
		to:   commits[0].Hash,
		kind: graphPipeStarts,
	}}
	for i, commit := range commits {
		if i%graphBlockRows == 0 {
			g.entering = append(g.entering, slices.Clone(pipes))
		}
		pipes = graphNextPipes(pipes, commit)
		row := graphRowOf(pipes)
		g.dots[i] = graphDot{pos: uint16(row.pos), color: uint16(row.color)}
		g.lanes = max(g.lanes, row.width)
	}
	return g
}

func (g *graphLayoutData) len() int { return len(g.dots) }

// row is the graph beside commits[i], commits being those laid out.
func (g *graphLayoutData) row(commits []repository.Commit, i int) *graphRow {
	index := i / graphBlockRows
	at := slices.IndexFunc(g.blocks, func(b graphBlock) bool { return b.index == index })
	if at < 0 {
		start := index * graphBlockRows
		rows := make([]graphRow, min(graphBlockRows, len(commits)-start))
		pipes := g.entering[index]
		for n := range rows {
			commit := commits[start+n]
			pipes = graphNextPipes(pipes, commit)
			rows[n] = graphRowOf(pipes)
			rows[n].hash = commit.Hash
		}
		if len(g.blocks) == graphBlocksKept {
			g.blocks = g.blocks[:graphBlocksKept-1]
		}
		g.blocks = slices.Insert(g.blocks, 0, graphBlock{index: index, rows: rows})
		at = 0
	}
	return &g.blocks[at].rows[i%graphBlockRows]
}

// graphNextPipes runs the lanes through commit's row and returns the pipes
// that leave it towards the commits below.
func graphNextPipes(prev []graphPipe, commit repository.Commit) []graphPipe {
	// A pipe that terminated in the row above, or a root commit's pipe into
	// nothing, says nothing about this row.
	current := make([]graphPipe, 0, len(prev))
	for _, pipe := range prev {
		if pipe.kind == graphPipeTerminates || pipe.to == "" {
			continue
		}
		current = append(current, pipe)
	}

	maxPos := -1
	for _, pipe := range current {
		maxPos = max(maxPos, pipe.toPos)
	}
	// A commit no line was waiting for takes a new lane at the far right;
	// one a line was waiting for takes that line's lane and colour.
	pos, color := maxPos+1, maxPos+1
	for _, pipe := range current {
		if pipe.to == commit.Hash {
			pos, color = pipe.toPos, pipe.color
			break
		}
	}

	// taken spots are those a line ends on, traversed ones those a line runs
	// through. A new pipe may not end on a spot a continuing pipe already
	// runs through, or it would read as that pipe's. No spot lies further
	// right than every line so far and every new parent together.
	size := maxPos + len(commit.Parents) + 3
	spots := make([]bool, 3*size)
	taken, traversed, continuing := spots[:size], spots[size:2*size], spots[2*size:]
	for _, pipe := range current {
		if pipe.to != commit.Hash {
			continuing[pipe.toPos] = true
		}
	}
	// Spots are only ever filled within a row, so each search for a free one
	// goes on from where the last stopped. Starting over each time cost the
	// square of the lanes, seconds on a long, busy history.
	nextContinuing, nextNew := 0, 0
	freeForContinuing := func() int {
		for traversed[nextContinuing] {
			nextContinuing++
		}
		return nextContinuing
	}
	freeForNew := func() int {
		for taken[nextNew] || continuing[nextNew] {
			nextNew++
		}
		return nextNew
	}
	traverse := func(from, to int) {
		left, right := from, to
		if left > right {
			left, right = right, left
		}
		for i := left; i <= right; i++ {
			traversed[i] = true
		}
		taken[to] = true
	}

	parent := ""
	if len(commit.Parents) > 0 {
		parent = commit.Parents[0]
	}
	pipes := make([]graphPipe, 0, len(current)+len(commit.Parents))
	pipes = append(pipes, graphPipe{
		fromPos: pos,
		toPos:   pos,
		from:    commit.Hash,
		to:      parent,
		kind:    graphPipeStarts,
		color:   color,
	})
	// The line to the first parent goes straight down the dot's lane. No other
	// parent may share it, or the next row would keep only one of the two.
	if parent != "" {
		taken[pos] = true
	}

	// Lines waiting for this commit end here, joined to its dot; lines on a
	// lane left of the dot continue on that lane.
	for _, pipe := range current {
		switch {
		case pipe.to == commit.Hash:
			pipes = append(pipes, graphPipe{
				fromPos: pipe.toPos,
				toPos:   pos,
				from:    pipe.from,
				to:      pipe.to,
				kind:    graphPipeTerminates,
				color:   pipe.color,
			})
			traverse(pipe.toPos, pos)
		case pipe.toPos < pos:
			to := freeForContinuing()
			pipes = append(pipes, graphPipe{
				fromPos: pipe.toPos,
				toPos:   to,
				from:    pipe.from,
				to:      pipe.to,
				kind:    graphPipeContinues,
				color:   pipe.color,
			})
			traverse(pipe.toPos, to)
		}
	}

	// Every parent past the first opens a lane of its own.
	for i, parent := range commit.Parents {
		if i == 0 {
			continue
		}
		to := freeForNew()
		pipes = append(pipes, graphPipe{
			fromPos: pos,
			toPos:   to,
			from:    commit.Hash,
			to:      parent,
			kind:    graphPipeStarts,
			color:   to,
		})
		taken[to] = true
	}

	// Lines right of the dot move left into the free lanes, so the graph
	// closes up as branches end instead of keeping the width it once had.
	for _, pipe := range current {
		if pipe.to == commit.Hash || pipe.toPos <= pos {
			continue
		}
		last := pipe.toPos
		for i := pipe.toPos; i > pos; i-- {
			if taken[i] || traversed[i] {
				break
			}
			last = i
		}
		pipes = append(pipes, graphPipe{
			fromPos: pipe.toPos,
			toPos:   last,
			from:    pipe.from,
			to:      pipe.to,
			kind:    graphPipeContinues,
			color:   pipe.color,
		})
		traverse(pipe.toPos, last)
	}

	// Left to right, so a line ending on a lane paints before one passing
	// through it.
	slices.SortFunc(pipes, func(a, b graphPipe) int {
		if a.toPos != b.toPos {
			return cmp.Compare(a.toPos, b.toPos)
		}
		return cmp.Compare(a.kind, b.kind)
	})
	return pipes
}

// graphRowOf reads the row's dot and width from its pipes.
func graphRowOf(pipes []graphPipe) graphRow {
	row := graphRow{width: 1}
	starts := 0
	for _, pipe := range pipes {
		switch pipe.kind {
		case graphPipeStarts:
			if starts == 0 {
				row.color = pipe.color
			}
			starts++
			row.pos = pipe.fromPos
		case graphPipeTerminates:
			row.pos = pipe.toPos
		}
		row.width = max(row.width, pipe.fromPos+1, pipe.toPos+1)
	}
	row.merge = starts > 1
	row.pipes = pipes
	return row
}

// graphLayoutCacheState memoizes one graph layout keyed by the visible
// commit list, so an idle frame recomputes nothing.
type graphLayoutCacheState struct {
	set      bool
	snapshot uint64
	narrows  bool
	query    string
	author   string
	branch   string
	internal bool
	limit    int
	length   int
	first    string
	last     string
	layout   *graphLayoutData
}

// graphLayoutFor returns the visible list's layout and the widest lane,
// recomputing only when the list, the filter or the repository changed.
func (a *app) graphLayoutFor(commits []repository.Commit) (*graphLayoutData, int) {
	narrows := a.graphFilter.narrows()
	applied := a.graphFilter.applied
	first, last := "", ""
	if len(commits) > 0 {
		first, last = commits[0].Hash, commits[len(commits)-1].Hash
	}
	if cached := &a.graphLayoutCache; cached.set && cached.snapshot == a.snapshotSeq &&
		cached.narrows == narrows && cached.query == applied.Query &&
		cached.author == applied.Author && cached.branch == applied.Branch &&
		cached.internal == applied.IncludeInternalRefs &&
		cached.limit == applied.Limit && cached.length == len(commits) &&
		cached.first == first && cached.last == last {
		return cached.layout, cached.layout.lanes
	}
	layout := newGraphLayout(commits)
	a.graphLayoutCache = graphLayoutCacheState{
		set: true, snapshot: a.snapshotSeq, narrows: narrows,
		query: applied.Query, author: applied.Author, branch: applied.Branch,
		internal: applied.IncludeInternalRefs, limit: applied.Limit,
		length: len(commits), first: first, last: last, layout: layout,
	}
	return layout, layout.lanes
}

// The graph's geometry: lanes sit graphLanePitch apart, far enough that the
// halo around one lane leaves the next alone, and the gutter is never wider
// than graphGutterMax, so a graph with more branches than that compresses its
// lanes instead of pushing the commit's text off the row.
const (
	graphLanePitch = 18
	graphMinPitch  = 14
	// graphRowPadX mirrors a graph row's horizontal padding: the lanes start
	// where the row's content does.
	graphRowPadX   = 6
	graphLanePad   = 10
	graphGutterMax = 420
)

// graphGutterWidth is the width the lanes take, in DIPs: room for every lane,
// bounded so a very busy graph shows a window of its lanes (graphWindow)
// instead of widening without limit.
func graphGutterWidth(lanes int) float32 {
	return graphWindow{}.width(lanes)
}

// graphPitch is the distance between neighbouring lanes, in DIPs: the pitch
// above, or a little less where that alone would not fit, but never so little
// that they run together. Every row shares it, so a lane keeps its column down
// the whole list.
func graphPitch(lanes int) float32 {
	lanes = max(1, lanes)
	fits := float32(graphGutterMax-2*graphLanePad) / float32(lanes)
	return max(graphMinPitch, min(graphLanePitch, fits))
}

// graphRowInset is where one row's text starts, in DIPs from the row's
// content edge: just past the lanes that row actually uses. A row with a
// single lane puts its commit's text beside that lane instead of at the
// widest row's column, which would leave the row's own graph marooned in an
// empty gutter.
func graphRowInset(rowLanes, lanes int, window graphWindow) float32 {
	right := graphLanePad + float32(max(1, rowLanes))*graphPitch(lanes) - window.pan
	return max(graphLanePad, min(right, window.width(lanes)))
}

// drawGraphRow paints the row's lanes over the list row r, in the style of
// VS Code's commit graph: two-pixel lines over a wider halo of the row's own
// background, wide cubic transitions between lanes, and a disc ringed by the
// background. Lines run from the row's top edge to its bottom edge, so
// consecutive rows connect, and the horizontal runs meet at the commit's dot
// on the row's centre.
func drawGraphRow(p *ui.Painter, r ui.Rect, row graphRow, lanes int, selected, hovered bool, theme *ui.Theme, traced *graphTraced, window graphWindow) {
	// bend is how much of the row a lane transition
	// takes: VS Code sweeps 80% of it, so a branch leaves its lane in a
	// long S rather than a short elbow.
	const bend = 0.8
	lanes = max(1, lanes)
	pitch := graphPitch(lanes)
	if pitch <= 0 {
		return
	}
	window = window.clamped(lanes)
	originX := r.X + graphRowPadX + graphLanePad - window.pan
	laneX := func(lane int) float32 {
		return originX + (float32(lane)+0.5)*pitch
	}
	top, bottom := r.Y, r.Y+r.H
	midY := r.Y + r.H/2
	// A lane keeps its own color on the chosen row, as on any other: the
	// highlight is the row's background, and the lanes stay where the eye
	// follows them.
	lineWidth := float32(2)
	colorOf := func(pipe graphPipe) s.Color {
		return graphLaneColor(pipe.color)
	}
	// The lanes are drawn over the row's background, so clearing a wider
	// stroke of it under each line separates crossing lanes and keeps the
	// commit's disc from touching the lines that join it, as the graph in
	// VS Code does.
	bg := theme.Background
	switch {
	case selected:
		bg = theme.Accent
	case hovered:
		bg = theme.SurfaceHover
	}
	dim := theme.TextMuted.Alpha(graphTraceDim)
	column := ui.Rect{X: r.X + graphRowPadX, Y: r.Y, W: window.width(lanes), H: r.H}
	p.Clip(column, 0, func() {
		// What is not followed is greyed and drawn first, so a followed line that
		// crosses it stays whole.
		litPipe := func(pipe graphPipe) bool { return traced.edge(pipe.from, pipe.to) }
		pipes := row.pipes
		if traced != nil {
			pipes = slices.Clone(pipes)
			slices.SortStableFunc(pipes, func(a, b graphPipe) int {
				switch {
				case litPipe(a) == litPipe(b):
					return 0
				case litPipe(b):
					return -1
				}
				return 1
			})
		}
		path := &ui.Path{}
		for _, pipe := range pipes {
			if pipe.from == graphStartHash && pipe.fromPos == pipe.toPos {
				continue
			}
			if pipe.kind == graphPipeStarts && pipe.to == "" {
				// A root commit: nothing runs below it.
				continue
			}
			lane := laneX(pipe.fromPos)
			to := laneX(pipe.toPos)
			// Transitions bend through most of the row, so a branch sweeps into
			// its lane rather than cornering on the commit's line.
			// Butt caps, as SVG's default and as VS Code draws its graph: a
			// round cap reaches half a stroke past the row's edge, so the wide
			// shadow under one row's line paints over the line the row above it
			// drew. Reset restores the round cap, so set it for each pipe.
			path.Reset().Cap(ui.ButtCap)
			switch pipe.kind {
			case graphPipeTerminates:
				path.MoveTo(lane, top)
				if pipe.fromPos == pipe.toPos {
					path.LineTo(to, midY)
					break
				}
				d := (midY - top) * bend
				path.CubeTo(lane, top+d, to, midY-d, to, midY)
			case graphPipeStarts:
				if pipe.fromPos == pipe.toPos {
					path.MoveTo(lane, midY).LineTo(to, bottom)
					break
				}
				d := (bottom - midY) * bend
				path.MoveTo(lane, midY).CubeTo(lane, midY+d, to, bottom-d, to, bottom)
			case graphPipeContinues:
				if pipe.fromPos == pipe.toPos {
					path.MoveTo(lane, top).LineTo(to, bottom)
					break
				}
				d := (bottom - top) * bend
				path.MoveTo(lane, top).CubeTo(lane, top+d, to, bottom-d, to, bottom)
			}
			p.StrokePath(path, 4, bg.Alpha(0.75))
			color := colorOf(pipe)
			if !litPipe(pipe) {
				color = dim
			}
			p.StrokePath(path, lineWidth, color)
		}
		// The lines fade out where the column goes on beyond its edge.
		const step, steps = 3, 6
		for i := range steps {
			alpha := 1 - float32(i)/steps
			if window.pan > 0 {
				p.Fill(ui.Rect{X: column.X + float32(i)*step, Y: r.Y, W: step, H: r.H}, bg.Alpha(alpha), 0)
			}
			if window.pan < window.maxPan(lanes) {
				p.Fill(ui.Rect{X: column.X + column.W - float32(i+1)*step, Y: r.Y, W: step, H: r.H}, bg.Alpha(alpha), 0)
			}
		}
	})
	// The dot sits on top of the lines it joins, ringed by the background so
	// a lane passing behind it does not touch the disc. Every commit has one:
	// a commit whose lane is beyond the column shows a hollow one at that
	// edge, pointing the way to it.
	radius := min(4.5, max(3, pitch*0.28))
	x, beyond := graphDotX(row.pos, lanes, window)
	centerX, centerY := r.X+x, midY
	color := graphLaneColor(row.color)
	if !traced.commit(row.hash) {
		color = dim
	}
	disc := ui.Rect{X: centerX - radius, Y: centerY - radius, W: 2 * radius, H: 2 * radius}
	if beyond {
		p.Fill(disc, bg, radius)
		p.Border(disc, color, 2, radius)
		return
	}
	p.Fill(disc, color, radius)
	p.Border(disc, bg.Alpha(0.75), 1, radius)
}

// graphLaneColor is the colour of a lane: a fixed cycle of mid-tone hues, so
// a lane reads the same in both themes and crossing lines stay tellable
// apart on either background.
func graphLaneColor(lane int) s.Color {
	palette := [...]s.Color{
		s.Hex("#4f7cf7"), // blue
		s.Hex("#d9822b"), // orange
		s.Hex("#8b5cf6"), // violet
		s.Hex("#2f9e6e"), // green
		s.Hex("#d9468a"), // pink
		s.Hex("#0f9bb0"), // teal
		s.Hex("#dc4c4c"), // red
		s.Hex("#8a7b2a"), // olive
	}
	return palette[paletteIndex(lane, len(palette))]
}

// paletteIndex wraps a lane number onto a palette of n colours. A lane is never
// meant to be negative, but wrapping the negative side too keeps a stray
// value drawing in a palette colour instead of panicking.
func paletteIndex(lane, n int) int {
	if n <= 0 {
		return 0
	}
	lane %= n
	if lane < 0 {
		lane += n
	}
	return lane
}

// graphDotX is where a row draws the dot of lane pos, from the row's left
// edge: on its lane, or held at the column's edge with beyond set where the
// lane is slid out of view.
func graphDotX(pos, lanes int, window graphWindow) (x float32, beyond bool) {
	window = window.clamped(lanes)
	at := graphRowPadX + graphLanePad + (float32(pos)+0.5)*graphPitch(max(1, lanes)) - window.pan
	const inside = 6
	left, right := float32(graphRowPadX+inside), graphRowPadX+window.width(lanes)-inside
	held := max(left, min(at, right))
	return held, held != at
}

// graphDotHit reports whether a point of a row, in the row's own box, is on
// its commit's dot: a generous square about it, the dot being small.
func graphDotHit(x, y, height float32, row graphRow, lanes int, window graphWindow) bool {
	center, _ := graphDotX(row.pos, lanes, window)
	reach := max(8, graphPitch(max(1, lanes))/2)
	return x >= center-reach && x <= center+reach && y >= height/2-10 && y <= height/2+10
}
