package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// runGitIn runs git in dir, for the round-trip test against a real repository.
func runGitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// twoHunkPatch changes one line in each of two hunks, so a test can select a
// line of one and check the other is left alone.
const twoHunkPatch = `diff --git a/app.go b/app.go
index 1111111..2222222 100644
--- a/app.go
+++ b/app.go
@@ -1,4 +1,4 @@
 one
-two
+TWO
 three
-four
+FOUR
@@ -10,3 +10,4 @@
 ten
+ten and a half
 eleven
`

// Selecting an added line of a hunk builds a patch of that hunk alone: the
// other hunk's change stays out of it.
func TestPartialPatchKeepsOnlyTheSelectedHunk(t *testing.T) {
	// New-side lines: 0 one, 1 TWO, 2 three, 3 FOUR, 4 ten,
	// 5 ten and a half, 6 eleven.
	patchText, _, err := partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffNew, Start: 5, End: 5}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--- a/app.go", "+++ b/app.go", "@@ -10,2 +10,3 @@", "+ten and a half", " ten", " eleven"} {
		if !strings.Contains(patchText, want) {
			t.Errorf("the partial patch is missing %q:\n%s", want, patchText)
		}
	}
	for _, unwanted := range []string{"TWO", "FOUR"} {
		if strings.Contains(patchText, unwanted) {
			t.Errorf("the partial patch kept the other hunk's %q:\n%s", unwanted, patchText)
		}
	}
}

// Selecting an added line of a changed line brings the deletion it replaces
// with it, so the index gets the new line in place of the old rather than
// beside it.
func TestPartialPatchReplacesTheChangedLine(t *testing.T) {
	patchText, _, err := partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"@@ -1,4 +1,4 @@", "-two", "+TWO", " one", " three", " four"} {
		if !strings.Contains(patchText, want) {
			t.Errorf("the partial patch is missing %q:\n%s", want, patchText)
		}
	}
	if strings.Contains(patchText, "FOUR") {
		t.Errorf("the partial patch took the other change's addition:\n%s", patchText)
	}
}

// Selecting a deleted line alone stages the deletion: the line goes away and
// the change that replaces it does not come along.
func TestPartialPatchStagesASelectedDeletion(t *testing.T) {
	patchText, _, err := partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffOld, Start: 1, End: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"@@ -1,4 +1,3 @@", "-two"} {
		if !strings.Contains(patchText, want) {
			t.Errorf("the partial patch is missing %q:\n%s", want, patchText)
		}
	}
	if strings.Contains(patchText, "+TWO") {
		t.Errorf("the partial patch staged the addition too:\n%s", patchText)
	}
}

// A selection of context lines holds no change, so there is nothing to stage.
func TestPartialPatchIgnoresContextLines(t *testing.T) {
	patchText, _, err := partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 0}, false)
	if err != nil {
		t.Fatal(err)
	}
	if patchText != "" {
		t.Fatalf("a selection of context built a patch:\n%s", patchText)
	}
}

// Unstaging builds the patch backwards, so the same selection names the same
// change on the staged side.
func TestPartialPatchBuildsTheStagedSideBackwards(t *testing.T) {
	patchText, _, err := partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-two", "+TWO"} {
		if !strings.Contains(patchText, want) {
			t.Errorf("the reverse patch is missing %q:\n%s", want, patchText)
		}
	}
	if strings.Contains(patchText, "+FOUR") {
		t.Errorf("the reverse patch took the other change:\n%s", patchText)
	}
}

// The whole route, against a real repository: the patch the pane builds from
// a selection stages just that change, and the patch it builds from the
// staged diff takes it back out again.
func TestPartialPatchRoundTripsThroughTheIndex(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "lines.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "lines.txt")
	runGitIn(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nFOUR\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	session, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	file := repository.File{Path: "lines.txt", Tracked: true, Unstaged: true, Status: " M"}
	diff, err := requireWorkingTreeDiffSession(session).Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	patchText, _, err := partialPatch(diff.Patch, file,
		editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := requireChangesSession(session).ApplyCachedPatch(ctx, patchText, false); err != nil {
		t.Fatal(err)
	}
	staged := runGitIn(t, dir, "diff", "--cached", "--", "lines.txt")
	if !strings.Contains(staged, "-two") || !strings.Contains(staged, "+TWO") {
		t.Fatalf("the index misses the selected change: %q", staged)
	}
	if strings.Contains(staged, "FOUR") {
		t.Fatalf("the index took the other change: %q", staged)
	}

	stagedFile := repository.File{Path: "lines.txt", Tracked: true, Staged: true, Status: "M "}
	// Both changes are in the index, so taking one back out is a partial
	// patch of the staged side rather than the file's whole diff.
	runGitIn(t, dir, "add", "lines.txt")
	stagedDiff, err := requireWorkingTreeDiffSession(session).Diff(ctx, stagedFile, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	reverse, wholeFile, err := partialPatch(stagedDiff.Patch, stagedFile,
		editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	if wholeFile {
		t.Fatal("a selection of one change covers the whole file's diff")
	}
	if err := requireChangesSession(session).ApplyCachedPatch(ctx, reverse, true); err != nil {
		t.Fatal(err)
	}
	staged = runGitIn(t, dir, "diff", "--cached", "--", "lines.txt")
	if strings.Contains(staged, "TWO") {
		t.Fatalf("the reverse left the unstaged change staged: %q", staged)
	}
	if !strings.Contains(staged, "+FOUR") {
		t.Fatalf("the reverse took the other change with it: %q", staged)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "one\nTWO\nthree\nFOUR\n" {
		t.Fatalf("the working tree changed: %q %v", content, err)
	}
}

// One range can include adjacent edits and an edit in another hunk. Both
// directions must move exactly those three changes without taking the later,
// unselected edit or changing the working tree.
func TestPartialPatchRoundTripsMultipleLinesAcrossHunks(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "lines.txt")
	original := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\ntwelve\nthirteen\nfourteen\nfifteen\nsixteen\nseventeen\neighteen\nnineteen\ntwenty\n"
	working := "one\nTWO\nTHREE\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\nTWELVE\nthirteen\nfourteen\nfifteen\nsixteen\nseventeen\neighteen\nnineteen\nTWENTY\n"
	stagedContent := "one\nTWO\nTHREE\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\nTWELVE\nthirteen\nfourteen\nfifteen\nsixteen\nseventeen\neighteen\nnineteen\ntwenty\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "lines.txt")
	runGitIn(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte(working), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	session, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	file := repository.File{Path: "lines.txt", Tracked: true, Unstaged: true, Status: " M"}
	diff, err := requireWorkingTreeDiffSession(session).Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(diff.Patch, "\n@@ "); got != 3 {
		t.Fatalf("the fixture has %d hunk headers, want three:\n%s", got, diff.Patch)
	}
	// New lines 2 through 12 cover TWO and THREE together, unchanged lines,
	// and TWELVE in the next hunk. TWENTY remains outside the selection.
	selection := editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 11}
	patchText, wholeFile, err := partialPatch(diff.Patch, file, selection, false)
	if err != nil {
		t.Fatal(err)
	}
	if wholeFile {
		t.Fatal("three of the file's four changes were taken for the whole file")
	}
	if err := requireChangesSession(session).ApplyCachedPatch(ctx, patchText, false); err != nil {
		t.Fatal(err)
	}
	if got := runGitIn(t, dir, "show", ":lines.txt"); got != stagedContent {
		t.Fatalf("staged content:\n%s\nwant exactly the three selected changes:\n%s", got, stagedContent)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != working {
		t.Fatalf("staging changed the working tree: %q %v", content, err)
	}

	// Stage the remaining edit too, so unstaging the same range must leave
	// TWENTY in the index rather than becoming a whole-file unstage.
	runGitIn(t, dir, "add", "lines.txt")
	stagedFile := repository.File{Path: "lines.txt", Tracked: true, Staged: true, Status: "M "}
	stagedDiff, err := requireWorkingTreeDiffSession(session).Diff(ctx, stagedFile, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	reverse, wholeFile, err := partialPatch(stagedDiff.Patch, stagedFile, selection, true)
	if err != nil {
		t.Fatal(err)
	}
	if wholeFile {
		t.Fatal("taking the selected changes back was incorrectly treated as a whole-file unstage")
	}
	if err := requireChangesSession(session).ApplyCachedPatch(ctx, reverse, true); err != nil {
		t.Fatal(err)
	}
	remainingStagedContent := strings.Replace(original, "twenty\n", "TWENTY\n", 1)
	if got := runGitIn(t, dir, "show", ":lines.txt"); got != remainingStagedContent {
		t.Fatalf("unstaging did not leave only the unselected edit in the index:\n%s", got)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != working {
		t.Fatalf("unstaging changed the working tree: %q %v", content, err)
	}
}

// Two independent clicks can save changes from different hunks without taking
// the edit between them. Git removes just those lines and restores them later.
func TestPartialPatchStashesDisjointLinesAcrossHunks(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "lines.txt")
	original := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\ntwelve\nthirteen\nfourteen\nfifteen\nsixteen\nseventeen\neighteen\nnineteen\ntwenty\n"
	working := "one\nTWO\nthree\nFOUR\nfive\nsix\nseven\neight\nnine\nten\neleven\ntwelve\nthirteen\nfourteen\nfifteen\nsixteen\nsixteen and a half\nseventeen\neighteen\nnineteen\ntwenty\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "lines.txt")
	runGitIn(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte(working), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	session, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	file := repository.File{Path: "lines.txt", Tracked: true, Unstaged: true, Status: " M"}
	diff, err := requireWorkingTreeDiffSession(session).Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	// New-side rows 1 and 10 are TWO and sixteen-and-a-half. FOUR is between
	// their file positions but outside both independently selected ranges.
	patchText, wholeFile, err := partialPatchSelections(diff.Patch, file, []editor.DiffLineRange{
		{Side: editor.DiffNew, Start: 1, End: 1},
		{Side: editor.DiffNew, Start: 10, End: 10},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if wholeFile {
		t.Fatal("two of the file's three changes were taken for the whole file")
	}
	if strings.Contains(patchText, "+FOUR") {
		t.Fatalf("the disjoint selection took its gap:\n%s", patchText)
	}
	removalPatch, _, err := partialPatchSelections(diff.Patch, file, []editor.DiffLineRange{
		{Side: editor.DiffNew, Start: 1, End: 1},
		{Side: editor.DiffNew, Start: 10, End: 10},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := requireStashSession(session).StashPatch(ctx, "two independent changes", file.Path, patchText, removalPatch); err != nil {
		t.Fatalf("stash disjoint patch: %v\npatch:\n%s", err, patchText)
	}
	remaining := strings.Replace(working, "TWO", "two", 1)
	remaining = strings.Replace(remaining, "sixteen and a half\n", "", 1)
	if content, err := os.ReadFile(path); err != nil || string(content) != remaining {
		t.Fatalf("stash removed more than the two selections:\n%s\nwant:\n%s (%v)", content, remaining, err)
	}
	if cached := runGitIn(t, dir, "diff", "--cached"); cached != "" {
		t.Fatalf("selected-line stash touched the index:\n%s", cached)
	}

	// A native stash will not overwrite the unselected dirty edit. Reset that
	// path before proving that applying the stash restores both saved changes.
	runGitIn(t, dir, "restore", "--worktree", "lines.txt")
	if err := requireStashSession(session).ApplyStash(ctx, 0, false); err != nil {
		t.Fatal(err)
	}
	restored := strings.Replace(original, "two\n", "TWO\n", 1)
	restored = strings.Replace(restored, "sixteen\n", "sixteen\nsixteen and a half\n", 1)
	if content, err := os.ReadFile(path); err != nil || string(content) != restored {
		t.Fatalf("restored selected lines:\n%s\nwant:\n%s (%v)", content, restored, err)
	}
}

func TestPartialPatchStashesLineNextToStagedChanges(t *testing.T) {
	for _, tc := range []struct {
		name, unselected string
	}{
		{name: "only unstaged line"},
		{name: "one of two unstaged lines", unselected: "keep\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			const name = "lines.txt"
			const staged = "first\nSTAGED\nthird\n"
			const picked = "picked" // Exercise an addition without a final newline.
			path := filepath.Join(dir, name)
			write := func(content string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			runGitIn(t, dir, "init", "--initial-branch=main")
			runGitIn(t, dir, "config", "user.name", "Desktop Test")
			runGitIn(t, dir, "config", "user.email", "desktop@example.com")
			write("first\nsecond\nthird\n")
			runGitIn(t, dir, "add", name)
			runGitIn(t, dir, "commit", "-m", "initial")
			write(staged)
			runGitIn(t, dir, "add", name)
			write(staged + tc.unselected + picked)
			session, err := (repository.Opener{}).Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			file := repository.File{Path: name, Tracked: true, Unstaged: true}
			diff, err := requireWorkingTreeDiffSession(session).Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
			if err != nil {
				t.Fatal(err)
			}
			line := 3 + strings.Count(tc.unselected, "\n")
			selection := editor.DiffLineRange{Side: editor.DiffNew, Start: line, End: line}
			patchText, whole, err := partialPatch(diff.Patch, file, selection, false)
			if err != nil || whole != (tc.unselected == "") {
				t.Fatalf("selection = %q, whole = %v, err = %v", patchText, whole, err)
			}
			removalPatch, _, err := partialPatch(diff.Patch, file, selection, true)
			if err != nil {
				t.Fatal(err)
			}
			if whole {
				patchText, removalPatch = diff.Patch, diff.Patch
			}
			if err := requireStashSession(session).StashPatch(ctx, "pick one line", name, patchText, removalPatch); err != nil {
				t.Fatal(err)
			}
			if content, err := os.ReadFile(path); err != nil || string(content) != staged+tc.unselected {
				t.Fatalf("remaining content = %q (%v)", content, err)
			}
			if got := runGitIn(t, dir, "show", ":"+name); got != staged {
				t.Fatalf("index content = %q", got)
			}
			saved := runGitIn(t, dir, "stash", "show", "-p")
			if !strings.Contains(saved, "+"+picked+"\n\\ No newline at end of file") || strings.Contains(saved, "+STAGED") || strings.Contains(saved, "+keep") {
				t.Fatalf("stash patch included the wrong changes:\n%s", saved)
			}
			// Git may refuse to apply a native stash on top of dirty work on the same path.
			runGitIn(t, dir, "restore", "--worktree", name)
			if err := requireStashSession(session).ApplyStash(ctx, 0, false); err != nil {
				t.Fatal(err)
			}
			if content, err := os.ReadFile(path); err != nil || string(content) != staged+picked {
				t.Fatalf("restored content = %q (%v)", content, err)
			}
			if got := runGitIn(t, dir, "show", ":"+name); got != staged {
				t.Fatalf("index content after restore = %q", got)
			}
		})
	}
}

// Selecting every change of the file is selecting the file, and the caller
// stages it whole rather than building a patch of it: the diff of a file
// wholly added or removed describes the file, not a change within it.
func TestPartialPatchReportsAWholeFileSelection(t *testing.T) {
	// New-side lines 0 to 6 are every line of the two hunks.
	_, wholeFile, err := partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffNew, Start: 0, End: 6}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !wholeFile {
		t.Fatal("a selection of every change is not recognised as the whole file")
	}

	_, wholeFile, err = partialPatch(twoHunkPatch, repository.File{Path: "app.go"},
		editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	if wholeFile {
		t.Fatal("a selection of one change was taken for the whole file")
	}
}

// A file git does not know yet is shown as the patch that adds it, and a
// selection of its lines builds the patch that adds only those.
func TestPartialPatchStagesLinesOfANewFile(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("first\nsecond\nthird\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	session, err := (repository.Opener{}).Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	file := repository.File{Path: "new.txt", Unstaged: true, Status: "??"}
	diff, err := requireWorkingTreeDiffSession(session).Diff(ctx, file, repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	if diff.Kind != "Untracked" || !strings.Contains(diff.Patch, "+second") {
		t.Fatalf("unexpected untracked diff %#v", diff)
	}
	if !diffSupportsLineStaging(file, diff.Kind) {
		t.Fatal("a new file does not offer line staging")
	}

	patchText, wholeFile, err := partialPatch(diff.Patch, file,
		editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	if wholeFile {
		t.Fatal("one line of a new file covers its whole diff")
	}
	for _, want := range []string{"--- a/new.txt", "+++ b/new.txt", "+second"} {
		if !strings.Contains(patchText, want) {
			t.Errorf("the partial patch is missing %q:\n%s", want, patchText)
		}
	}
	if strings.Contains(patchText, "+first") || strings.Contains(patchText, "+third") {
		t.Errorf("the partial patch took the other lines:\n%s", patchText)
	}
	if err := requireChangesSession(session).ApplyCachedPatch(ctx, patchText, false); err != nil {
		t.Fatal(err)
	}
	staged := runGitIn(t, dir, "diff", "--cached", "--", "new.txt")
	if !strings.Contains(staged, "+second") || !strings.Contains(staged, "new file mode") {
		t.Fatalf("the index misses the selected line: %q", staged)
	}
	if strings.Contains(staged, "+first") || strings.Contains(staged, "+third") {
		t.Fatalf("the index took the other lines: %q", staged)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "new.txt")); err != nil ||
		string(content) != "first\nsecond\nthird\n" {
		t.Fatalf("the working tree changed: %q %v", content, err)
	}
}
