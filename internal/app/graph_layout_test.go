package app

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// graphLayout is every row of the graph, made in one pass: what the rows made
// block by block must equal.
func graphLayout(commits []repository.Commit) []graphRow {
	if len(commits) == 0 {
		return nil
	}
	pipes := []graphPipe{{from: graphStartHash, to: commits[0].Hash, kind: graphPipeStarts}}
	rows := make([]graphRow, 0, len(commits))
	for _, commit := range commits {
		pipes = graphNextPipes(pipes, commit)
		row := graphRowOf(pipes)
		row.hash = commit.Hash
		rows = append(rows, row)
	}
	return rows
}

func graphLaneCount(rows []graphRow) int {
	width := 1
	for _, row := range rows {
		width = max(width, row.width)
	}
	return width
}

// Rows asked for in any order, and again after their block was dropped, are
// those of the whole graph.
func TestGraphRowsMadeByBlockMatchTheWholeGraph(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	commits := make([]repository.Commit, graphBlockRows*7+31)
	for i := range commits {
		commits[i].Hash = fmt.Sprintf("c%05d", i)
		for range 1 + random.IntN(8)/7 {
			if parent := i + 1 + random.IntN(12); parent < len(commits) {
				commits[i].Parents = append(commits[i].Parents, fmt.Sprintf("c%05d", parent))
			}
		}
	}
	want := graphLayout(commits)
	layout := newGraphLayout(commits)
	if layout.len() != len(want) || layout.lanes != graphLaneCount(want) {
		t.Fatalf("got %d rows in %d lanes, want %d in %d", layout.len(), layout.lanes, len(want), graphLaneCount(want))
	}
	order := append(random.Perm(len(commits))[:600], 0, graphBlockRows-1, graphBlockRows, len(commits)-1)
	for _, i := range order {
		if got := *layout.row(commits, i); !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("row %d = %+v, want %+v", i, got, want[i])
		}
		if dot := layout.dots[i]; int(dot.pos) != want[i].pos || int(dot.color) != want[i].color {
			t.Fatalf("dot %d = %+v, want %d %d", i, dot, want[i].pos, want[i].color)
		}
	}
	if len(layout.blocks) > graphBlocksKept {
		t.Fatalf("%d blocks kept", len(layout.blocks))
	}
}
