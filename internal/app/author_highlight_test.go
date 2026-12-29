package app

import (
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestHighlightingAnAuthorFromTheMenu(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.pathUserData = t.TempDir()
	before, _ := h.tester.Find("Initial commit")
	shared := map[string]string{"grace@example.com": "Teal"}
	h.app.settings.AuthorHighlights = shared
	commit := h.app.snapshot.Commits[len(h.app.snapshot.Commits)-1]
	h.rightClick(t, "Initial commit")
	if !clickDrawnItem(h.tester, "Highlight author") || !clickDrawnItem(h.tester, "Orange") {
		t.Fatalf("the menu offers no color for the author: %q", h.texts())
	}
	h.settle(t)
	if color, on := h.app.authorHighlight(commit); !on || color != accentChoices["Orange"] {
		t.Fatalf("the author has %v, %v", color, on)
	}
	if len(shared) != 1 || len(h.app.settings.AuthorHighlights) != 2 {
		t.Fatal("the choice wrote into the map the other pages hold, or lost another author")
	}
	if saved := loadAppSettings(h.app.dataDir()); saved.AuthorHighlights[authorHighlightKey(commit)] != "Orange" {
		t.Fatalf("the choice was not kept: %v", saved.AuthorHighlights)
	}
	if after, _ := h.tester.Find("Initial commit"); after != before {
		t.Fatalf("the highlight moved the row from %v to %v", before, after)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "author-highlight-roomy", h.tester)
		h.app.settings.HistoryRowsCompact, h.app.settings.GraphRowsCompact = true, true
		h.refresh()
		saveScreenshot(t, dir, "author-highlight-compact", h.tester)
		h.openSection(t, sectionGraph)
		saveScreenshot(t, dir, "author-highlight-graph", h.tester)
	}
	h.app.setAuthorHighlight(commit, "")
	if _, on := h.app.authorHighlight(commit); on {
		t.Fatal("the highlight stayed")
	}
}

func TestAnAuthorIsTheSamePersonByEmail(t *testing.T) {
	a := authorHighlightKey(repository.Commit{AuthorName: "Ada", AuthorEmail: "Ada@Example.com "})
	b := authorHighlightKey(repository.Commit{AuthorName: "Ada L.", AuthorEmail: "ada@example.com"})
	if a != b || authorHighlightKey(repository.Commit{AuthorName: "Ada"}) != "ada" {
		t.Fatalf("keys %q and %q", a, b)
	}
}
