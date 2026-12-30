package repository

import (
	"context"
	"testing"
)

func TestBranchTipsCarryCoAuthors(t *testing.T) {
	session, _, _, git, write := pushFixture(t)
	write("a.txt", "a\n")
	git("add", "-A")
	git("commit", "-qm", "feat: a\n\nBody.\n\nCo-authored-by: Bob Builder <bob@example.com>\nCo-authored-by: Cy <cy@example.com>")
	tips, err := session.BranchTips(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tip, ok := tips["main"]
	if !ok || tip.Subject != "feat: a" || tip.Author != "Test" {
		t.Fatalf("tip = %+v", tip)
	}
	if len(tip.CoAuthors) != 2 || tip.CoAuthors[0] != "Bob Builder <bob@example.com>" || tip.CoAuthors[1] != "Cy <cy@example.com>" {
		t.Fatalf("co-authors = %q", tip.CoAuthors)
	}
	// A tip without trailers has none, and its subject is untouched.
	if other := tips["origin/main"]; other.Subject != "base" || len(other.CoAuthors) != 0 {
		t.Fatalf("origin/main = %+v", other)
	}
}
