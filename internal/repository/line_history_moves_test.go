package repository

import (
	"context"
	"testing"
)

var movedBlock = []string{
	"func total(values []int) (sum int) {",
	"	for _, value := range values {",
	"		sum += value // every value counts once",
	"	}",
	"	return sum",
	"}",
}

// Code moved within its file keeps the history it had before the move.
func TestLineHistoryFollowsCodeMovedWithinAFile(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	rest := numberedLines()
	write("m.go", append(append([]string{}, movedBlock...), rest...)...)
	git("add", ".")
	git("commit", "-m", "add total", "--date=2030-01-01T00:00:00Z")
	edited := append([]string{}, movedBlock...)
	edited[2] = "		sum += value // every value counts exactly once"
	write("m.go", append(append([]string{}, edited...), rest...)...)
	git("commit", "-am", "edit total", "--date=2030-01-02T00:00:00Z")
	write("m.go", append(append([]string{}, rest...), edited...)...)
	git("commit", "-am", "move total down", "--date=2030-01-03T00:00:00Z")
	wantLineSubjects(t, dir, "m.go", 21, 26, "", "move total down", "edit total", "add total")
}

// So does code moved from another file, through more than one move.
func TestLineHistoryFollowsCodeMovedBetweenFiles(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	write("a.go", append([]string{"package a", ""}, movedBlock...)...)
	write("b.go", "package a", "", "var keptInTheSecondFile = true")
	write("c.go", "package a", "", "var keptInTheThirdFile = true")
	git("add", ".")
	git("commit", "-m", "add total", "--date=2030-01-04T00:00:00Z")
	write("a.go", "package a")
	write("b.go", append([]string{"package a", "", "var keptInTheSecondFile = true", ""}, movedBlock...)...)
	git("commit", "-am", "move to b", "--date=2030-01-05T00:00:00Z")
	write("b.go", "package a", "", "var keptInTheSecondFile = true")
	write("c.go", append([]string{"package a", "", "var keptInTheThirdFile = true", ""}, movedBlock...)...)
	git("commit", "-am", "move to c", "--date=2030-01-06T00:00:00Z")
	wantLineSubjects(t, dir, "c.go", 5, 10, "", "move to c", "move to b", "add total")

	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := session.(LineHistorySession).LineHistory(context.Background(), "c.go", 5, 10, nil)
	if err != nil || len(changes) != 3 {
		t.Fatalf("changes: %+v, %v", changes, err)
	}
	// Git's own log stops at the move; what is older is marked.
	if changes[0].Source != LineLogged || changes[2].Source != LineFromBeforeMove || changes[2].From != "a.go" {
		t.Errorf("sources: %d, %d from %q", changes[0].Source, changes[2].Source, changes[2].From)
	}
}
