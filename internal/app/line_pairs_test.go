package app

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Picking one changed line among its neighbours moves that line alone, in its
// place, whether it is staged or taken back.
func TestPickingOneLineLeavesItsNeighbours(t *testing.T) {
	dir := t.TempDir()
	if out, err := gitRun(t, dir, "", "init", "-q"); err != nil {
		t.Fatal(out)
	}
	r := rand.New(rand.NewSource(11))
	file := filepath.Join(dir, "f.txt")
	read := func() string { text, _ := os.ReadFile(file); return string(text) }
	for round := range 60 {
		count := 2 + r.Intn(6)
		from, to := make([]string, count), make([]string, count)
		var changed []int
		for i := range from {
			from[i] = fmt.Sprintf("func c%d() int { return %d }", i, i)
			to[i] = from[i]
			if r.Intn(4) > 0 {
				to[i] = fmt.Sprintf("func c%d() int { return %d }", i, i+100)
				changed = append(changed, i)
			}
		}
		if len(changed) < 2 {
			continue
		}
		join := func(lines []string) string { return strings.Join(lines, "\n") + "\n" }
		os.WriteFile(file, []byte(join(from)), 0o644)
		gitRun(t, dir, "", "add", "f.txt")
		os.WriteFile(file, []byte(join(to)), 0o644)
		diff, _ := gitRun(t, dir, "", "diff", "--no-color", "--", "f.txt")
		line := changed[r.Intn(len(changed))]
		pick := editor.DiffLineRange{Side: editor.DiffNew, Start: line, End: line}

		for _, reverse := range []bool{false, true} {
			text, whole, err := partialPatch(diff, repository.File{Path: "f.txt"}, pick, reverse)
			if err != nil || whole {
				t.Fatalf("round %d: %v, whole %v", round, err, whole)
			}
			want := slices.Clone(from)
			want[line] = to[line]
			args, got := []string{"apply", "--cached", "--recount", "-"}, func() string {
				text, _ := gitRun(t, dir, "", "show", ":f.txt")
				return text
			}
			if reverse {
				want = slices.Clone(to)
				want[line] = from[line]
				args, got = []string{"apply", "--reverse", "--recount", "-"}, read
			}
			if out, err := gitRun(t, dir, text, args...); err != nil {
				t.Fatalf("round %d reverse %v: %s\n%s", round, reverse, out, text)
			}
			if got() != join(want) {
				t.Fatalf("round %d reverse %v line %d:\n%s\nwant\n%s\npatch\n%s", round, reverse, line, got(), join(want), text)
			}
		}
	}
}

// A block with more lines on one side pairs the lines that are alike, and the
// deletions that nothing replaces stay unless they are picked.
func TestPickedLineTakesOnlyTheLineItReplaces(t *testing.T) {
	const diff = "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1,4 +1,2 @@\n top\n-first thing\n-second thing\n-value := 1\n+value := 2\n"
	text, _, err := partialPatch(diff, repository.File{Path: "f"}, editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := " top\n first thing\n second thing\n-value := 1\n+value := 2\n"; !strings.HasSuffix(text, want) {
		t.Fatalf("patch:\n%s\nwant it to end with\n%s", text, want)
	}
}

// Reordering a block keeps the meaning of the patch, markers included.
func TestPairChangedLinesKeepsThePatch(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "", "init", "-q")
	r := rand.New(rand.NewSource(3))
	alphabet := []string{"a", "b", "- c", "+ d", `\ e`, "", "@@ -1 +1 @@", "dup", "dup"}
	file, checked := filepath.Join(dir, "f.txt"), 0
	for round := range 80 {
		from, to := randomText(r, alphabet), randomText(r, alphabet)
		if from == to || from == "" || to == "" {
			continue
		}
		os.WriteFile(file, []byte(from), 0o644)
		gitRun(t, dir, "", "add", "f.txt")
		os.WriteFile(file, []byte(to), 0o644)
		diff, _ := gitRun(t, dir, "", "diff", "--no-color", "--", "f.txt")
		if !strings.Contains(diff, "@@") {
			continue
		}
		if out, err := gitRun(t, dir, pairChangedLines(diff), "apply", "--cached", "--whitespace=nowarn", "-"); err != nil {
			t.Fatalf("round %d: %s\n%s", round, out, pairChangedLines(diff))
		}
		if got, _ := gitRun(t, dir, "", "show", ":f.txt"); got != to {
			t.Fatalf("round %d: %q, want %q", round, got, to)
		}
		checked++
	}
	if checked < 20 {
		t.Fatalf("only %d cases", checked)
	}
}
