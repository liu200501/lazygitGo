package app

import (
	"os"
	"path/filepath"
	"testing"
)

// The card holds one folder read for it alone: the one before goes as another is
// shown, and stays while the card is closed.
func TestTerminalsCardKeepsOneFolder(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	s.opener = folderOpener{s.opener.(pathOpener)}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	cd := func(name string) string {
		t.Helper()
		dir := filepath.Join(filepath.Dir(a.snapshot.Root), name)
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		// A shell that does not report its folder is where it was started.
		a.term.sessions[0].startDir = dir
		a.term.sessions[0].pane.Send([]byte("cd \"" + dir + "\"\r"))
		wait("the shell in "+name, func() bool { return samePath(c.terminalFolder(), dir) })
		return dir
	}
	shows := func(dir string) func() bool {
		return func() bool { return c.app != nil && samePath(c.app.snapshot.Root, dir) }
	}
	one := cd("one")
	c.setOpen(true)
	wait("the first", shows(one))
	first := c.app
	for _, name := range []string{"two", "three"} {
		dir := cd(name)
		wait(name, shows(dir))
		if len(c.folders) != 1 || c.folders[0].app != c.app || c.tabOf(first) != nil {
			t.Fatalf("%d folders are read with %s on show", len(c.folders), name)
		}
	}
	last := c.app
	c.setOpen(false)
	wait("the card to close", func() bool { return c.app == nil })
	cd("four")
	if len(c.folders) != 1 || c.folders[0].app != last {
		t.Fatalf("a closed card did not keep its folder: %d are read", len(c.folders))
	}
}
