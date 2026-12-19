package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCommitMarkdownCarriesTheCommitsFacts(t *testing.T) {
	got := commitMarkdown(repository.Commit{
		Hash: "1eaf3cfb0000", Subject: "tools: keep arrays", AuthorName: "Ada",
		AuthorEmail: "ada@example.com", UnixTimestamp: 1_700_000_000, Marks: &repository.CommitMarks{Tags: []string{"v1.0"}},
	}, "Why it changed.\n\nCo-authored-by: Bob <bob@example.com>\n",
		[]repository.CommitFile{{Path: "new.go", PreviousPath: "old.go", Status: "R", LinesAdded: 3, LinesDeleted: 1}})
	for _, want := range []string{
		"# tools: keep arrays\n\n", "- **Commit:** `1eaf3cfb0000`\n",
		"- **Author:** Ada <ada@example.com>\n", "- **Co-authors:** Bob <bob@example.com>\n",
		"- **Date:** 2023-11-1", "- **Tags:** v1.0\n", "\nWhy it changed.\n",
		"## Changed files (1)\n\n- R `old.go` → `new.go` (+3 −1)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}
