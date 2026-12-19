package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rewrite leaves alone what was staged, also where the file was edited again
// after staging it.
func TestRewritingHistoryKeepsStagedChanges(t *testing.T) {
	for _, journal := range []bool{false, true} {
		directory := t.TempDir()
		git := func(args ...string) string { t.Helper(); return gitOutput(t, directory, args...) }
		write := func(name, content string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("init", "-q")
		git("config", "user.name", "t")
		git("config", "user.email", "t@example.test")
		for _, name := range []string{"a", "b", "c", "gone"} {
			write(name, name+"\n")
			git("add", name)
			git("commit", "-qm", "add "+name)
		}
		write("a", "staged\n")
		git("add", "a")
		write("a", "edited later\n")
		write("new", "staged new\n")
		git("add", "new")
		write("new", "edited new\n")
		git("rm", "-q", "gone")
		write("b", "unstaged\n")
		status := git("status", "--porcelain")

		SetSafetyJournalEnabled(journal)
		t.Cleanup(func() { SetSafetyJournalEnabled(false) })
		session, err := Opener{}.Open(context.Background(), directory)
		if err != nil {
			t.Fatal(err)
		}
		commits, err := session.(*gitSession).RecentCommits(context.Background(), 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		check := func(what string) {
			t.Helper()
			if got := git("status", "--porcelain"); got != status {
				t.Fatalf("journal %v, %s: status\n%s\nwant\n%s", journal, what, got, status)
			}
			if a, n := git("show", ":a"), git("show", ":new"); a != "staged\n" && a != "staged" || n != "staged new\n" && n != "staged new" {
				t.Fatalf("journal %v, %s: staged a=%q new=%q", journal, what, a, n)
			}
		}
		// "add c" is below "add gone".
		if err := session.(HistorySession).RewordCommit(context.Background(), commits[1], "reworded", ""); err != nil {
			t.Fatal(err)
		}
		check("reword")
		history := session.(*gitSession)
		head := func() []Commit {
			t.Helper()
			commits, err := history.RecentCommits(context.Background(), 10, 0)
			if err != nil {
				t.Fatal(err)
			}
			return commits
		}
		// Empty commits above the history: rewriting them leaves the files alone.
		git("commit", "--allow-empty", "--only", "-qm", "empty one")
		git("commit", "--allow-empty", "--only", "-qm", "empty two")
		if err := history.DropCommit(context.Background(), head()[1]); err != nil {
			t.Fatal(err)
		}
		check("drop")
		git("commit", "--allow-empty", "--only", "-qm", "empty three")
		if err := history.CombineCommit(context.Background(), head()[0], CombineSquash); err != nil {
			t.Fatal(err)
		}
		check("squash")
		if err := history.EditCommit(context.Background(), head()[1]); err != nil {
			t.Fatal(err)
		}
		if err := history.ContinueOperation(context.Background()); err != nil {
			t.Fatal(err)
		}
		check("edit, continued")
		if err := history.EditCommit(context.Background(), head()[1]); err != nil {
			t.Fatal(err)
		}
		if err := history.AbortOperation(context.Background()); err != nil {
			t.Fatal(err)
		}
		check("edit, aborted")
	}
}

// Undoing a paused edit after it was continued keeps the work that was not
// committed, the staged part included.
func TestUndoingAContinuedEditKeepsUncommittedWork(t *testing.T) {
	SetSafetyJournalEnabled(true)
	t.Cleanup(func() { SetSafetyJournalEnabled(false) })
	for _, during := range []bool{false, true} {
		directory := t.TempDir()
		git := func(args ...string) string { t.Helper(); return gitOutput(t, directory, args...) }
		write := func(name, content string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("init", "-q")
		git("config", "user.name", "t")
		git("config", "user.email", "t@example.test")
		for _, name := range []string{"a", "b", "c"} {
			write(name, name+"\n")
			git("add", name)
			git("commit", "-qm", "add "+name)
		}
		write("a", "staged\n")
		git("add", "a")
		write("a", "edited later\n")
		write("b", "unstaged\n")
		session, err := Opener{}.Open(context.Background(), directory)
		if err != nil {
			t.Fatal(err)
		}
		history := session.(*gitSession)
		commits, err := history.RecentCommits(context.Background(), 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := history.EditCommit(context.Background(), commits[0]); err != nil {
			t.Fatal(err)
		}
		if during {
			write("d", "written while paused\n")
		}
		if err := history.ContinueOperation(context.Background()); err != nil {
			t.Fatal(err)
		}
		status := git("status", "--porcelain")
		undoLatest(t, history)
		if got := git("status", "--porcelain"); got != status {
			t.Fatalf("during %v: status\n%s\nwant\n%s", during, got, status)
		}
		if staged := git("show", ":a"); strings.TrimSpace(staged) != "staged" {
			t.Fatalf("during %v: staged a = %q", during, staged)
		}
		for name, want := range map[string]string{"a": "edited later\n", "b": "unstaged\n"} {
			if content, _ := os.ReadFile(filepath.Join(directory, name)); string(content) != want {
				t.Fatalf("during %v: %s = %q", during, name, content)
			}
		}
	}
}

// Undoing a rewrite that stopped on a conflict keeps what was uncommitted
// before it, and a file written while it was stopped.
func TestUndoingAResolvedRewriteKeepsUncommittedWork(t *testing.T) {
	SetSafetyJournalEnabled(true)
	t.Cleanup(func() { SetSafetyJournalEnabled(false) })
	directory := t.TempDir()
	git := func(args ...string) string { t.Helper(); return gitOutput(t, directory, args...) }
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		content, _ := os.ReadFile(filepath.Join(directory, name))
		return string(content)
	}
	git("init", "-q")
	git("config", "user.name", "t")
	git("config", "user.email", "t@example.test")
	write("keep", "keep\n")
	git("add", "keep")
	git("commit", "-qm", "base")
	for _, content := range []string{"one\n", "two\n", "three\n"} {
		write("f", content)
		git("add", "f")
		git("commit", "-qm", content)
	}
	write("keep", "staged\n")
	git("add", "keep")
	write("keep", "edited later\n")
	session, err := Opener{}.Open(context.Background(), directory)
	if err != nil {
		t.Fatal(err)
	}
	history := session.(*gitSession)
	commits, err := history.RecentCommits(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.DropCommit(context.Background(), commits[1]); err == nil {
		t.Fatal("dropping the middle change should conflict")
	}
	write("f", "three\n")
	git("add", "f")
	write("written-while-stopped", "new\n")
	if err := history.ContinueOperation(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Logf("after continue:\n%s", git("status", "--porcelain"))
	records, err := history.Operations(context.Background())
	if err != nil || len(records) == 0 {
		t.Fatal(err)
	}
	err = history.UndoOperation(context.Background(), records[0].ID)
	t.Logf("undo: %v\n%s", err, git("status", "--porcelain"))
	if staged := git("show", ":keep"); strings.TrimSpace(staged) != "staged" {
		t.Errorf("staged keep = %q", staged)
	}
	if got := read("keep"); got != "edited later\n" {
		t.Errorf("keep = %q", got)
	}
	if got := read("written-while-stopped"); got != "new\n" {
		t.Errorf("written-while-stopped = %q", got)
	}
}
