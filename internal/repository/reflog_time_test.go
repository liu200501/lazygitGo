package repository

import (
	"context"
	"testing"
	"time"
)

// A reflog entry is as old as the move that made it, not as the commit it
// points at: checking out an old commit just now must not read "22h ago".
func TestReflogEntriesCarryTheTimeTheReflogRecordedThem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.email", "a@example.com")
	runGit(t, dir, "config", "user.name", "A")
	commit := func(date string) {
		runGit(t, dir, "commit", "--allow-empty", "-m", "old", "--date", date)
	}
	commit("2020-01-01T00:00:00Z")
	runGit(t, dir, "checkout", "-b", "other")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := session.(*gitSession).recentReflog(0)
	if err != nil || len(entries) == 0 {
		t.Fatalf("reflog = %v, %v", entries, err)
	}
	if entries[0].AuthorName != "A" || entries[0].AuthorEmail != "a@example.com" {
		t.Errorf("author = %q <%s>, want A <a@example.com>", entries[0].AuthorName, entries[0].AuthorEmail)
	}
	if age := time.Since(time.Unix(entries[0].UnixTimestamp, 0)); age > time.Hour {
		t.Fatalf("the newest reflog entry is %v old; it was made just now", age)
	}
}
