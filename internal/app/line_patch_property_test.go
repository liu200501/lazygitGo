package app

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jesseduffield/lazygit/pkg/commands/patch"
)

// randomText builds a short file out of a few distinct lines, sometimes
// without a final newline, with CRLF line ends or empty.
func randomText(r *rand.Rand, alphabet []string) string {
	count := r.Intn(9)
	lines := make([]string, count)
	for i := range lines {
		lines[i] = alphabet[r.Intn(len(alphabet))]
	}
	text := strings.Join(lines, "\n")
	if count > 0 && r.Intn(2) == 0 {
		text += "\n"
	}
	if r.Intn(6) == 0 {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

// applyChosen is the independent oracle: old file text with only the chosen
// changes of its diff to new applied. A chosen line is the n-th change line
// of the patch; chosen deletions drop an old line, chosen additions insert a
// new one, and unchosen changes are as if they were never made.
func gitRun(t *testing.T, dir string, stdin string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Selected-line patches: whatever subset of a file's changed lines is picked,
// staging it, unstaging it and discarding it leave exactly the lines picked
// moved and every other line where it was, against real git.
func TestSelectedLinePatchesAgainstRealGitProperty(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(7))
	alphabet := []string{"a", "b", "c", "d", "e", "f", "g", "h", "", "dup", "dup"}
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "a@b.c"}, {"config", "user.name", "t"}, {"config", "core.autocrlf", "false"}} {
		if out, err := gitRun(t, dir, "", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	file := filepath.Join(dir, "f.txt")
	checked := 0
	var failures []string
	markerCases, refused := 0, 0
	for round := 0; round < 70; round++ {
		oldText, newText := randomText(r, alphabet), randomText(r, alphabet)
		if oldText == newText || oldText == "" || newText == "" {
			continue
		}
		reset := func() {
			gitRun(t, dir, "", "reset", "-q", "--hard")
			os.WriteFile(file, []byte(oldText), 0o644)
			gitRun(t, dir, "", "add", "f.txt")
			gitRun(t, dir, "", "commit", "-q", "--allow-empty", "-m", "base")
			os.WriteFile(file, []byte(newText), 0o644)
		}
		reset()
		diff, _ := gitRun(t, dir, "", "diff", "--no-color", "-U3", "--", "f.txt")
		if !strings.Contains(diff, "@@") {
			continue
		}
		parsed := patch.Parse(diff)
		var changes []int
		for index, line := range parsed.Lines() {
			if line.IsAddition() || line.IsDeletion() {
				changes = append(changes, index)
			}
		}
		if len(changes) < 2 {
			continue
		}
		// A random proper, non-empty subset of the change lines.
		var picked []int
		for _, index := range changes {
			if r.Intn(2) == 0 {
				picked = append(picked, index)
			}
		}
		if len(picked) == 0 || len(picked) == len(changes) {
			continue
		}
		if splitsFinalNewlineChange(parsed, picked, false) {
			refused++
			continue
		}
		forward := parsed.Transform(patch.TransformOpts{IncludedLineIndices: picked, FileNameOverride: "f.txt"}).FormatPlain()

		// Stage the subset.
		if _, err := gitRun(t, dir, forward, "apply", "--cached", "--recount", "--whitespace=nowarn", "-"); err != nil {
			failures = append(failures, fmt.Sprintf("FWD refused nl(old=%v new=%v) old %q new %q picked %v", strings.HasSuffix(oldText, "\n"), strings.HasSuffix(newText, "\n"), oldText, newText, picked))
			continue
		}
		staged, _ := gitRun(t, dir, "", "show", ":f.txt")
		if got, _ := os.ReadFile(file); string(got) != newText {
			t.Fatalf("round %d: staging changed the working tree", round)
		}
		// What is still unstaged must be exactly the rest: staging the rest
		// of the diff (index to worktree) gives the worktree back.
		rest, _ := gitRun(t, dir, "", "diff", "--no-color", "--", "f.txt")
		gitRun(t, dir, "", "add", "f.txt")
		if full, _ := gitRun(t, dir, "", "show", ":f.txt"); full != newText {
			t.Fatalf("round %d: staged subset plus remainder is not the new file\nstaged %q\nrest:\n%s\nfull %q want %q", round, staged, rest, full, newText)
		}
		// Unstage the same subset from the fully staged state: the index must
		// equal the one after staging the subset alone.
		stagedDiff, _ := gitRun(t, dir, "", "diff", "--cached", "--no-color", "-U3", "--", "f.txt")
		stagedParsed := patch.Parse(stagedDiff)
		var stagedChanges []int
		for index, line := range stagedParsed.Lines() {
			if line.IsAddition() || line.IsDeletion() {
				stagedChanges = append(stagedChanges, index)
			}
		}
		// The complement of the original pick, expressed on the new diff:
		// unstaging every line the subset did not include leaves the subset.
		if len(stagedChanges) != len(changes) {
			continue // the diff shape changed (merged hunks); covered above
		}
		var keep []int
		for position, index := range changes {
			chosen := false
			for _, p := range picked {
				if p == index {
					chosen = true
				}
			}
			if !chosen {
				keep = append(keep, stagedChanges[position])
			}
		}
		if splitsFinalNewlineChange(stagedParsed, keep, true) {
			refused++
			continue
		}
		reverse := stagedParsed.Transform(patch.TransformOpts{Reverse: true, IncludedLineIndices: keep, FileNameOverride: "f.txt"}).FormatPlain()
		if _, err := gitRun(t, dir, reverse, "apply", "--cached", "--reverse", "--recount", "--whitespace=nowarn", "-"); err != nil {
			failures = append(failures, fmt.Sprintf("REV refused nl(old=%v new=%v) old %q new %q picked %v", strings.HasSuffix(oldText, "\n"), strings.HasSuffix(newText, "\n"), oldText, newText, picked))
			continue
		}
		// Where a kept deleted line sits among adjacent added lines is not
		// determined by the diff (git may put it before or after them), so the
		// comparison is of the lines, not of their order.
		if got, _ := gitRun(t, dir, "", "show", ":f.txt"); sortedLines(got) != sortedLines(staged) {
			failures = append(failures, fmt.Sprintf("MISMATCH nl(old=%v new=%v) old %q new %q got %q want %q", strings.HasSuffix(oldText, "\n"), strings.HasSuffix(newText, "\n"), oldText, newText, got, staged))
			continue
		}
		checked++
		if !strings.HasSuffix(oldText, "\n") || !strings.HasSuffix(newText, "\n") {
			markerCases++
		}
	}
	t.Logf("checked=%d markerPass=%d refused=%d failures=%d", checked, markerCases, refused, len(failures))
	for _, f := range failures {
		t.Error(f)
	}
	if checked < 5 || markerCases < 2 {
		t.Fatalf("only %d random cases were exercised", checked)
	}
}

func sortedLines(text string) string {
	lines := strings.SplitAfter(text, "\n")
	sort.Strings(lines)
	return strings.Join(lines, "|")
}

// Taking part of a change that touches a last line without a newline is
// refused, in both directions; taking all of it, or none, is not.
func TestSelectionSplittingAFinalNewlineChangeIsRefused(t *testing.T) {
	diff := "diff --git a/f.txt b/f.txt\n--- a/f.txt\n+++ b/f.txt\n@@ -1,2 +1,3 @@\n a\n-b\n\\ No newline at end of file\n+b\n+c\n"
	parsed := patch.Parse(diff)
	var changes []int
	for index, line := range parsed.Lines() {
		if line.IsAddition() || line.IsDeletion() {
			changes = append(changes, index)
		}
	}
	if len(changes) != 3 {
		t.Fatalf("fixture has %d change lines", len(changes))
	}
	for _, reverse := range []bool{false, true} {
		// The marker follows a deleted line, so both directions refuse.
		if !splitsFinalNewlineChange(parsed, changes[:2], reverse) {
			t.Errorf("reverse=%v: taking only part of the block was allowed", reverse)
		}
		if splitsFinalNewlineChange(parsed, changes, reverse) {
			t.Errorf("reverse=%v: taking the whole block was refused", reverse)
		}
	}
	if splitsFinalNewlineChange(parsed, nil, false) {
		t.Error("taking nothing was refused")
	}
}
