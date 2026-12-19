package app

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// assertLinesUnbroken checks that the line from every commit to each of its
// parents runs through every row between them.
func assertLinesUnbroken(t *testing.T, commits []repository.Commit) {
	t.Helper()
	rows := graphLayout(commits)
	at := commitIndex(commits)
	for child, commit := range commits {
		for _, parent := range commit.Parents {
			end, listed := at[parent]
			if !listed {
				end = len(commits) - 1
			}
			for row := child; row <= end; row++ {
				found := false
				for _, pipe := range rows[row].pipes {
					if pipe.from == commit.Hash && pipe.to == parent {
						found = true
					}
				}
				if !found {
					t.Fatalf("the line %s to %s is missing from the row of %s", commit.Hash, parent, commits[row].Hash)
				}
			}
		}
	}
}

// A merge that no line leads to used to give its second parent its own lane,
// which lost the line to its first parent on the next row.
func TestGraphMergeTipKeepsItsFirstParentLine(t *testing.T) {
	assertLinesUnbroken(t, []repository.Commit{
		{Hash: "other", Parents: []string{"base"}},
		{Hash: "merge", Parents: []string{"first", "second"}},
		{Hash: "second", Parents: []string{"base"}},
		{Hash: "first", Parents: []string{"base"}},
		{Hash: "base"},
	})
}

func TestGraphLinesAreUnbrokenInAnyHistory(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for history := 0; history < 500; history++ {
		commits := make([]repository.Commit, 40)
		for i := range commits {
			commits[i].Hash = fmt.Sprintf("%d.%d", history, i)
		}
		// Parents are always listed after their children.
		for i := range commits[:len(commits)-1] {
			parents := 1 + random.IntN(3)/2
			for len(commits[i].Parents) < parents {
				parent := commits[i+1+random.IntN(min(8, len(commits)-i-1))].Hash
				if len(commits[i].Parents) == 1 && commits[i].Parents[0] == parent {
					break
				}
				commits[i].Parents = append(commits[i].Parents, parent)
			}
		}
		assertLinesUnbroken(t, commits)
	}
}
