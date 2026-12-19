package repository

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// A summary that asks for context lines gets the whole patch with it.
func TestDiffSummariesDoNotAskForThePatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	writePatchImportFile(t, dir, "a.txt", []byte("one\ntwo\n"))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "switch", "-q", "-c", "side")
	writePatchImportFile(t, dir, "a.txt", []byte("one\nTWO\nthree\n"))
	runGit(t, dir, "commit", "-am", "side")
	s := workingTreePatchSession(t, dir)

	options := DiffOptions{ContextLines: 3, IgnoreWhitespace: true}
	for _, mode := range []string{"--numstat", "--name-status", ""} {
		compare, err := s.compareArgs("main", "side", mode, options)
		if err != nil {
			t.Fatal(err)
		}
		review, err := s.agentReviewDiffArgs("main", mode, options)
		if err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{compare, review} {
			patch := slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "--unified") })
			if patch != (mode == "") || !slices.Contains(args, "--ignore-all-space") {
				t.Errorf("%q: %q", mode, args)
			}
		}
	}
	files, err := s.CompareFiles(context.Background(), "main", "side", DiffOptions{ContextLines: 3})
	if err != nil || len(files) != 1 || files[0].LinesAdded != 2 || files[0].LinesDeleted != 1 {
		t.Fatalf("files = %+v, %v", files, err)
	}
}
