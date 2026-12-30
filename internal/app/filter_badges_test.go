package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Every thing a filter asks for is its own badge, none cut short.
func TestFilterPartsAreSeparateAndNotShortened(t *testing.T) {
	long := strings.Repeat("a-very-long-author-name ", 4) + "<someone@example.com>"
	parts := commitFilterParts(repository.CommitFilter{Query: "fix", Author: long, Path: "src/deep/path/file.go", Branch: "feature/some-long-branch-name", NoMerges: true})
	for _, want := range []string{`"fix"`, long, "src/deep/path/file.go", "feature/some-long-branch-name"} {
		if !slices.Contains(parts, want) {
			t.Fatalf("missing %q in %q", want, parts)
		}
	}
	if len(parts) != 5 {
		t.Fatalf("parts = %q", parts)
	}
	f := branchListFilter{Name: "x", Author: "Bob", Scope: "local", Status: "behind"}
	if got := f.parts(); len(got) != 4 {
		t.Fatalf("branch parts = %q", got)
	}
	if got := (changeRequestFilterValues{Author: "ada", Label: "bug", Draft: 1}).parts(); len(got) != 3 || got[0] != "Author: ada" {
		t.Fatalf("change request parts = %q", got)
	}
}

func TestBranchFilterMatchesACoAuthor(t *testing.T) {
	tips := map[string]repository.BranchTip{
		"main": {Author: "Ada", Email: "ada@x", CoAuthors: []string{"Bob Builder <bob@example.com>"}, Subject: "s"},
	}
	for _, author := range []string{"Ada", "bob@example.com", "builder"} {
		if !(branchListFilter{Author: author}).tipMatches(tips, "main") {
			t.Fatalf("%q did not match", author)
		}
	}
	if (branchListFilter{Author: "Cy"}).tipMatches(tips, "main") {
		t.Fatal("a stranger matched")
	}
}
