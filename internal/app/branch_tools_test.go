package app

import (
	"context"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// branchToolsSession answers the Branches page's tools.
type branchToolsTestSession struct {
	repository.Session
	health repository.BranchHealth
	notes  map[string]string
}

func (s branchToolsTestSession) UpdateAllBranches(context.Context) (repository.BranchUpdates, error) {
	return repository.BranchUpdates{Updated: []string{"main"}}, nil
}
func (s branchToolsTestSession) BranchNotes(context.Context) (map[string]string, error) {
	return s.notes, nil
}
func (s branchToolsTestSession) SetBranchNote(context.Context, string, string) error { return nil }
func (s branchToolsTestSession) BranchHealth(context.Context) (repository.BranchHealth, error) {
	return s.health, nil
}

func branchToolsHarness(t *testing.T) *harness {
	t.Helper()
	h := branchPageHarness(t)
	health := repository.BranchHealth{Default: "origin/main", Branches: []repository.BranchHealthEntry{
		{Name: "main", Current: true, Merged: true},
		{Name: "demo/one", Merged: true, LastCommit: 2, Behind: 3},
		{Name: "demo/two", LastCommit: 1, Ahead: 1},
		{Name: "solo"},
	}}
	h.app.session = branchToolsTestSession{Session: h.app.session, health: health, notes: map[string]string{"main": "the trunk"}}
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "demo/one"}, {Name: "solo"}, {Name: "demo/two"}}
	h.app.snapshot.Branch = "main"
	h.app.snapshotSeq++
	h.app.selectBranchRow(0)
	h.refresh()
	h.settle(t)
	return h
}

func (h *harness) localRows() []string {
	rows := []string{}
	for row := range h.app.branchLists().locals {
		rows = append(rows, h.app.branchList.Label(row))
	}
	return rows
}

func TestBranchesGroupAndPin(t *testing.T) {
	h := branchToolsHarness(t)
	h.app.settings.GroupBranches = true
	h.app.rearrangeBranches()
	h.refresh()
	want := []string{"main", "demo/", "demo/one", "demo/two", "solo"}
	if got := h.localRows(); !slices.Equal(got, want) {
		t.Fatalf("grouped rows = %q", got)
	}
	// Folding away the chosen branch leaves the page on it.
	h.app.selectBranchRow(2)
	if err := h.tester.Click("demo/"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if got := h.localRows(); !slices.Equal(got, []string{"main", "demo/", "solo"}) {
		t.Fatalf("folded rows = %q", got)
	}
	if h.app.snapshot.Branches[h.app.selectedBranch].Name != "demo/one" {
		t.Errorf("folding changed the chosen branch to %d", h.app.selectedBranch)
	}
	if h.app.branchLists().shown != 4 {
		t.Errorf("the heading counts %d branches", h.app.branchLists().shown)
	}
	// A search lists matches flat.
	h.app.branchSearch = "demo"
	h.refresh()
	if got := h.localRows(); !slices.Equal(got, []string{"demo/one", "demo/two"}) {
		t.Fatalf("searched rows = %q", got)
	}
	h.app.branchSearch = ""
	h.app.togglePinnedBranch("solo")
	h.refresh()
	if got := h.localRows(); !slices.Equal(got, []string{"solo", "main", "demo/"}) {
		t.Fatalf("rows with a pin = %q", got)
	}
}

func TestBranchToolsMenuAndDialogs(t *testing.T) {
	h := branchToolsHarness(t)
	h.waitFor(t, "the branch note", func() bool { return h.tester.HasText("the trunk") })
	if err := h.tester.Click("Branch tools"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for _, item := range []string{"Update all branches", "Group by prefix", "Mark merge conflicts"} {
		if !h.tester.HasText(item) {
			t.Errorf("the menu lacks %q", item)
		}
	}
	h.press(t, ui.KeyEscape)
	h.app.openBranchNote("main")
	h.refresh()
	if !h.tester.HasText("Branch note") || h.app.branchTools.noteText != "the trunk" {
		t.Errorf("note form text = %q", h.app.branchTools.noteText)
	}
}

func TestBranchNamePrefixReplacesAnother(t *testing.T) {
	offered := []string{"feature/", "fix/"}
	if got := withBranchPrefix("feature/login", "fix/", offered); got != "fix/login" {
		t.Errorf("got %q", got)
	}
	if got := withBranchPrefix("login", "fix/", offered); got != "fix/login" {
		t.Errorf("got %q", got)
	}
}

func TestCommitDescriptionOpensInADialog(t *testing.T) {
	h := branchPageHarness(t)
	h.waitFor(t, "the commit message", func() bool { _, ok := h.tester.Find("Expand description"); return ok })
	if err := h.tester.Click("Expand description"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.descriptionModal.open || h.app.descriptionModal.description == "" || !h.tester.HasText("Copy as Markdown") {
		t.Fatalf("the dialog did not open: %+v", h.app.descriptionModal)
	}
	commit := h.app.descriptionModal.commit
	if !h.tester.HasText(commit.AuthorName+" <"+commit.AuthorEmail+">") && !h.tester.HasText(commit.AuthorName) {
		t.Errorf("the dialog does not name the author: %q", h.texts())
	}
	// The author's card opens over the dialog, and closing it leaves the dialog.
	if err := h.tester.Click("Copy commit hash"); err != nil {
		t.Log(err)
	}
	h.refresh()
	h.app.openAuthorCard(commit, false)
	h.refresh()
	h.press(t, ui.KeyEscape)
	h.refresh()
	if h.app.authorCard.open || !h.app.descriptionModal.open {
		t.Fatalf("Escape on the card: card=%v dialog=%v", h.app.authorCard.open, h.app.descriptionModal.open)
	}
	h.press(t, ui.KeyEscape)
	if h.app.descriptionModal.open {
		t.Error("Escape left the dialog open")
	}
}
