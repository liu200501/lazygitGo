package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The confirmation dialogs promise a recovery copy for these actions while the
// safety journal is on, so Undo has to bring everything back.
func TestUndoRestoresWhatTheDialogsPromise(t *testing.T) {
	ctx := context.Background()

	t.Run("clean including ignored files", func(t *testing.T) {
		dir, session := richWorkspace(t)
		write := func(name, content string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(".git/info/exclude", "secret.env\n")
		write("secret.env", "token\n")
		if err := session.CleanWorktree(ctx, true, cleanList(t, session, true)); err != nil {
			t.Fatal(err)
		}
		undoLatest(t, session)
		got, err := os.ReadFile(filepath.Join(dir, "secret.env"))
		if err != nil || string(got) != "token\n" {
			t.Fatalf("ignored file after Undo = %q, %v", got, err)
		}
	})

	t.Run("stash drop and single saved file", func(t *testing.T) {
		dir, session := richWorkspace(t)
		if err := session.StashChanges(ctx, "kept", true); err != nil {
			t.Fatal(err)
		}
		list := func() string { return gitOutput(t, dir, "stash", "show", "--name-status", "-u", "stash@{0}") }
		before := list()

		files, err := session.StashFiles(ctx, 0)
		if err != nil || len(files) == 0 {
			t.Fatalf("stash files = %v, %v", files, err)
		}
		counted := 0
		for _, file := range files {
			counted += file.LinesAdded + file.LinesDeleted
		}
		if counted == 0 {
			t.Fatalf("stash files carry no line counts: %+v", files)
		}

		snapshot, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := session.DiscardStashFile(ctx, 0, files[0], snapshot.Stashes[0].Name); err != nil {
			t.Fatal(err)
		}
		if list() == before {
			t.Fatal("the saved file was not removed")
		}
		undoLatest(t, session)
		if after := list(); after != before {
			t.Fatalf("saved work after Undo:\n%s\nwant:\n%s", after, before)
		}

		if err := session.DropStash(ctx, 0); err != nil {
			t.Fatal(err)
		}
		undoLatest(t, session)
		if after := list(); strings.TrimSpace(after) != strings.TrimSpace(before) {
			t.Fatalf("dropped stash after Undo:\n%s\nwant:\n%s", after, before)
		}
	})
}
