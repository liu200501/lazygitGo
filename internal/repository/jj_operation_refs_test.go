package repository

import (
	"context"
	"strings"
	"testing"
)

func TestOperationSectionRefs(t *testing.T) {
	refs, ok := OperationSection{Title: "Changed remote bookmarks", Lines: []string{
		"a@b@origin:",
		"+ untracked pywoztln 54e3dd8b a@b@origin\tadd | b",
		"- tracked (absent)",
		"fight@origin:",
		"+ tracked (added) pywoztln 54e3dd8b x",
		"+ tracked (added) qywoztln 64e3dd8b y",
		"+ tracked (removed) rywoztln 74e3dd8b z",
		"- tracked rywoztln 74e3dd8b z",
	}}.Refs()
	if !ok || len(refs) != 2 {
		t.Fatalf("refs = %+v, %v", refs, ok)
	}
	if r := refs[0]; r.Name != "a@b" || r.Remote != "origin" || !r.Untracked || !r.WasTracked || len(r.Before) != 0 ||
		len(r.After) != 1 || r.After[0].Subject != "add | b" {
		t.Errorf("first = %+v", r)
	}
	if r := refs[1]; len(r.After) != 2 || len(r.Before) != 1 || r.Untracked {
		t.Errorf("conflict = %+v", r)
	}
	for _, section := range []OperationSection{
		{Title: "Changed working copy default@", Lines: []string{"+ a 54e3dd8b x"}},
		{Title: "Changed local tags", Lines: []string{"a line of another shape"}},
	} {
		if refs, ok := section.Refs(); ok {
			t.Errorf("%q read as %+v", section.Title, refs)
		}
	}
}

// jj lists no commits when trunk() names a bookmark that came later, as it does
// for every operation up to a clone's fetch.
func TestJJOperationChangesBeforeTheTrunk(t *testing.T) {
	dir := newJJRepository(t)
	runJJ(t, dir, "bookmark", "create", "mine", "-r", "@-")
	runJJ(t, dir, "config", "set", "--repo", `revset-aliases."trunk()"`, "later")
	runJJ(t, dir, "describe", "-m", "with | a bar")
	runJJ(t, dir, "bookmark", "create", "later", "-r", "@")
	session := openJJ(t, dir, true)
	entries, err := session.(ReflogSession).Reflog(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Subject, "describe") {
			continue
		}
		changes, err := session.(OperationChangesSession).OperationChanges(context.Background(), entry.OperationID())
		if err != nil {
			t.Fatal(err)
		}
		if len(changes.Commits) == 0 || changes.Commits[0].Subject != "with | a bar" {
			t.Errorf("commits = %+v, sections = %+v", changes.Commits, changes.Sections)
		}
		return
	}
	t.Fatal("no describe operation")
}
