package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A command line launch of a worktree that already has a tab shows that tab.
func TestSecondInstanceShowsTheOpenWorktreeTab(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main, linked := filepath.Join(root, "main"), filepath.Join(root, "linked")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-C", main, "init", "-q", "--initial-branch=main"},
		{"-C", main, "-c", "user.name=T", "-c", "user.email=t@x", "commit", "-q", "--allow-empty", "-m", "first"},
		{"-C", main, "worktree", "add", "-q", "-b", "topic", linked},
	} {
		if out, err := gitRun(t, ".", "", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	s, tt, updated := newLiveShell(t, repository.Opener{})
	_ = tt
	s.openTab(linked)
	for range 40 {
		if a := s.activeApp(); a != nil && a.state == stateReady {
			break
		}
		updated.waitForUpdate(t)
	}
	before := len(s.tabs)
	for name, args := range map[string][]string{
		"the folder": {linked},
		"dot":        {"."},
		"slash":      {linked + "/"},
	} {
		s.openSecondInstance(args, linked)
		if len(s.tabs) != before {
			t.Fatalf("%s: tabs %d -> %d (%s)", name, before, len(s.tabs), s.tabTitles())
		}
	}
	// Launched from inside the worktree, as a terminal in a subfolder would.
	sub := filepath.Join(linked, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	s.openSecondInstance([]string{"."}, sub)
	if len(s.tabs) != before {
		t.Fatalf("a subfolder opened a second tab: %s", s.tabTitles())
	}
}
