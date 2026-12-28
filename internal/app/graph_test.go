package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestUnrelatedUpdateKeepsGraphPaint(t *testing.T) {
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionGraph
	a.snapshot.Commits = []repository.Commit{{Hash: "head", Subject: "Commit subject"}}
	tt := ui.NewTester(func() {
		newUI()
		ui.List(a.snapshot.Commits, func(commit repository.Commit) string { return commit.Hash },
			func(commit repository.Commit, row ui.ListRow) { a.graphCommitRow(commit, row, true) }).
			Select(ui.NewSignal("")).
			Style(s.Width(400), s.Height(200))
	}, 480, 280)
	t.Cleanup(tt.Close)
	tt.Advance(time.Second)
	if !tt.HasText("Commit subject") {
		t.Fatal("the Graph row did not mount")
	}
	before := tt.Stats()

	redraw()
	tt.Frame()
	if painted := tt.Stats().Painted - before.Painted; painted != 0 {
		t.Fatalf("an unrelated update painted %d graph list elements", painted)
	}
	requireClean(t, tt)
}

// graphRowText draws a row as characters, for readable assertions: the dot,
// the verticals, and the corners where a line turns.
func graphRowText(row graphRow) string {
	n := max(row.width, 1)
	up := make([]bool, n)
	down := make([]bool, n)
	left := make([]bool, n)
	right := make([]bool, n)
	for _, pipe := range row.pipes {
		if pipe.to == "" {
			// A root commit: nothing runs below it.
			continue
		}
		if pipe.from == graphStartHash && pipe.fromPos == pipe.toPos {
			// Nothing runs above the graph's first commit.
			continue
		}
		switch pipe.kind {
		case graphPipeTerminates:
			up[pipe.fromPos] = true
		case graphPipeStarts:
			down[pipe.toPos] = true
		case graphPipeContinues:
			up[pipe.fromPos] = true
			down[pipe.toPos] = true
		}
		if pipe.fromPos < pipe.toPos {
			right[pipe.fromPos] = true
			left[pipe.toPos] = true
		} else if pipe.fromPos > pipe.toPos {
			left[pipe.fromPos] = true
			right[pipe.toPos] = true
		}
	}
	glyph := func(i int) rune {
		switch {
		case i == row.pos:
			if row.merge {
				return '◎'
			}
			return '●'
		case up[i] && down[i]:
			return '│'
		case up[i] && right[i]:
			return '╰'
		case up[i] && left[i]:
			return '╯'
		case down[i] && right[i]:
			return '╭'
		case down[i] && left[i]:
			return '╮'
		case left[i] && right[i]:
			return '─'
		case up[i]:
			return '╵'
		case down[i]:
			return '╷'
		}
		return ' '
	}
	out := make([]rune, n)
	for i := range out {
		out[i] = glyph(i)
	}
	return string(out)
}

func TestGraphLayoutDrawsLinearHistory(t *testing.T) {
	rows := graphLayout([]repository.Commit{
		{Hash: "c3", Parents: []string{"c2"}},
		{Hash: "c2", Parents: []string{"c1"}},
		{Hash: "c1"},
	})
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	for i, row := range rows {
		if row.pos != 0 {
			t.Errorf("row %d sits in lane %d, want 0", i, row.pos)
		}
		if got := graphRowText(row); got != "●" {
			t.Errorf("row %d draws %q, want %q", i, got, "●")
		}
	}
	if lanes := graphLaneCount(rows); lanes != 1 {
		t.Errorf("lanes = %d, want 1", lanes)
	}
}

func TestGraphLayoutForksAndMerges(t *testing.T) {
	rows := graphLayout([]repository.Commit{
		// A merge whose second parent is not on screen yet forks a lane.
		{Hash: "merge", Parents: []string{"a", "b"}},
		{Hash: "a", Parents: []string{"base"}},
		{Hash: "b", Parents: []string{"base"}},
		// Both lanes wait for base now, so it joins them back together.
		{Hash: "base"},
	})
	want := []string{"◎╮", "●│", "│●", "●╯"}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		if got := graphRowText(row); got != want[i] {
			t.Errorf("row %d draws %q, want %q", i, got, want[i])
		}
	}
	if lanes := graphLaneCount(rows); lanes != 2 {
		t.Errorf("lanes = %d, want 2", lanes)
	}
}

// A lane that ends closes up: the lines right of it move left on the next row
// instead of leaving the graph as wide as it once was.
func TestGraphLayoutCompactsFreedLanes(t *testing.T) {
	rows := graphLayout([]repository.Commit{
		{Hash: "merge", Parents: []string{"main", "side"}},
		{Hash: "side", Parents: []string{"base"}},
		{Hash: "main", Parents: []string{"base"}},
		{Hash: "base"},
	})
	for _, row := range rows {
		if row.width > 2 {
			t.Errorf("%q is %d lanes wide, want at most 2", graphRowText(row), row.width)
		}
	}
}

func TestGraphLayoutWithoutCommits(t *testing.T) {
	if rows := graphLayout(nil); len(rows) != 0 {
		t.Fatalf("got %d rows for no commits", len(rows))
	}
	if lanes := graphLaneCount(nil); lanes != 1 {
		t.Fatalf("lanes = %d without commits, want 1", lanes)
	}
}

// The graph's column fits its lanes: one lane is never narrower than a lane,
// and even a graph with more branches than the bound allows stays compact
// instead of pushing the commit's text off the row.
func TestGraphGutterFitsItsLanes(t *testing.T) {
	if got, want := graphGutterWidth(1), float32(graphLanePitch+2*graphLanePad); got != want {
		t.Errorf("one lane: gutter = %v, want %v", got, want)
	}
	if got, want := graphGutterWidth(0), float32(graphLanePitch+2*graphLanePad); got != want {
		t.Errorf("no lanes: gutter = %v, want one lane's %v", got, want)
	}
	if got, want := graphGutterWidth(10), float32(10*graphLanePitch+2*graphLanePad); got != want {
		t.Errorf("ten lanes: gutter = %v, want %v", got, want)
	}
	if got := graphGutterWidth(40); got != graphGutterMax {
		t.Errorf("forty lanes: gutter = %v, want the bound %v", got, graphGutterMax)
	}
	if got, want := graphPitch(10), float32(graphLanePitch); got != want {
		t.Errorf("ten lanes: pitch = %v, want %v", got, want)
	}
	// Past what fits, the lanes keep their distance and the column shows a
	// window of them.
	if got, want := graphPitch(40), float32(graphMinPitch); got != want {
		t.Errorf("forty lanes: pitch = %v, want the floor %v", got, want)
	}
	window := graphWindow{}.revealing(39, 40)
	if window.pan != window.maxPan(40) || window.pan <= 0 {
		t.Errorf("the last lane was revealed at pan %v of %v", window.pan, window.maxPan(40))
	}
	// A wide list shows every lane it has the room for.
	if wide := (graphWindow{limit: 1000}); wide.width(40) != graphContentWidth(40) || wide.maxPan(40) != 0 {
		t.Errorf("a wide list shows %v of %v", wide.width(40), graphContentWidth(40))
	}
	// A lane out of view still has its dot, held at that edge.
	if x, beyond := graphDotX(39, 40, graphWindow{}); !beyond || x > graphRowPadX+graphGutterMax {
		t.Errorf("the dot of a lane past the column is at %v, beyond %v", x, beyond)
	}
	if x, beyond := graphDotX(0, 40, window); !beyond || x < graphRowPadX {
		t.Errorf("the dot of a lane before the column is at %v, beyond %v", x, beyond)
	}
	if _, beyond := graphDotX(39, 40, window); beyond {
		t.Error("a revealed lane's dot is still held at the edge")
	}
	if back := window.revealing(0, 40); back.pan != 0 {
		t.Errorf("the first lane was revealed at pan %v", back.pan)
	}
	if narrow := (graphWindow{limit: 200}); narrow.width(40) != 200 || graphRowInset(40, 40, narrow) != 200 {
		t.Errorf("a narrow list's column is %v wide", narrow.width(40))
	}
}

// A row's text starts beside the lanes that row uses: a commit on one lane
// keeps its text near that lane, while a row that fans out into several lanes
// makes room for all of them.
func TestGraphRowInsetFollowsTheRow(t *testing.T) {
	if got, want := graphRowInset(1, 1, graphWindow{}), float32(graphLanePad+graphLanePitch); got != want {
		t.Errorf("one lane of one: inset = %v, want %v", got, want)
	}
	narrow, wide := graphRowInset(1, 8, graphWindow{}), graphRowInset(8, 8, graphWindow{})
	if !(narrow < wide) {
		t.Errorf("one lane's inset %v is not left of eight lanes' %v", narrow, wide)
	}
	if got, want := wide, float32(graphLanePad+8*graphLanePitch); got != want {
		t.Errorf("eight lanes of eight: inset = %v, want %v", got, want)
	}
	// The busiest row still fits its lanes, and no row is inset past what the
	// bound allows.
	if got, want := wide, float32(graphGutterMax); got > want {
		t.Errorf("eight lanes' inset %v exceeds the bound %v", got, want)
	}
	if got := graphRowInset(40, 40, graphWindow{}); got > float32(graphGutterMax) {
		t.Errorf("forty lanes' inset %v exceeds the bound %v", got, graphGutterMax)
	}
}

// Where the lanes go on past the column's edges the lines fade, but nothing
// covers what a see-through panel lets show between them.
func TestGraphFadeLeavesTheBackdrop(t *testing.T) {
	const lanes, width, height = 40, 600, 40
	a := newApp(fakeOpener{})
	backdrop := s.RGB(200, 30, 60)
	window := graphWindow{pan: 100, limit: 300}
	if window.pan >= window.maxPan(lanes) {
		t.Fatal("the lanes do not go on past the right edge")
	}
	draw := func(pipes []graphPipe) *ui.Tester {
		tt := ui.NewTesterWith(func() {
			ui.Box().Style(s.Width(width), s.Height(height)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, backdrop, 0)
				a.drawGraphRow(p, r, graphRow{hash: "head", pipes: pipes, pos: 12}, lanes, false, false, false, p.Theme(), nil, window)
			})
		}, width, height, ui.TesterOptions{Dark: true})
		t.Cleanup(tt.Close)
		return tt
	}
	covered := func(tt *ui.Tester) (n int) {
		img := tt.Image()
		scale := img.Bounds().Dx() / width
		for x := range img.Bounds().Dx() {
			if c := img.RGBAAt(x, 4*scale); c.R != backdrop.R || c.G != backdrop.G || c.B != backdrop.B {
				n++
			}
		}
		return n / scale
	}
	if n := covered(draw(nil)); n != 0 {
		t.Errorf("a row with no lines covers %d of its backdrop", n)
	}
	var pipes []graphPipe
	for lane := range lanes {
		pipes = append(pipes, graphPipe{fromPos: lane, toPos: lane, from: "a", to: "b", kind: graphPipeContinues, color: lane})
	}
	if n := covered(draw(pipes)); n == 0 {
		t.Error("the lanes are not drawn")
	}
}
