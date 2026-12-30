package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func jjTestEntry(id, subject string) repository.Commit {
	return repository.Commit{Subject: subject, JJ: &repository.CommitJJ{OperationID: repository.OperationID(id)}}
}

func TestJJOperationWords(t *testing.T) {
	language := currentLanguage
	t.Cleanup(func() { currentLanguage = language })
	currentLanguage = "en"
	commit, operation := strings.Repeat("ab", 20), strings.Repeat("cd", 64)
	for _, c := range []struct{ subject, kind, text string }{
		{"check out git remote's branch: main", "Checkout", "Check out main"},
		{"fetch from git remote into empty repo", "Fetch", "fetch from git remote into empty repo"},
		{"add git remote origin", "Remote", "add git remote origin"},
		{"add workspace 'default'", "Workspace", "add workspace 'default'"},
		{"snapshot working copy", "Snapshot", "Edits in the working copy"},
		{"describe commit " + commit, "Describe", "describe commit abababab"},
		{"undo: restore to operation " + operation, "Undo", "undo: restore to operation cdcdcdcdcdcd"},
		{"edit commit metadata for commit " + commit, "Rewrite", "edit commit metadata for commit abababab"},
		{"edit commit " + commit, "Checkout", "edit commit abababab"},
		{"push bookmark main to git remote origin", "Push", "push bookmark main to git remote origin"},
		{"something new in jj: x", "Other", "something new in jj: x"},
	} {
		entry := jjTestEntry("1234", c.subject)
		if kind, text := reflogEntryKind(entry), jjOperationText(entry); kind != c.kind || text != c.text {
			t.Errorf("%q: got %q, %q; want %q, %q", c.subject, kind, text, c.kind, c.text)
		}
	}
	if got := jjOperationText(jjTestEntry(strings.Repeat("0", 128), "")); got != "Start of the operation log" {
		t.Errorf("the root is called %q", got)
	}
	for _, word := range jjOperationWords {
		found := false
		for _, kind := range jjOperationKinds {
			found = found || kind == word.kind
		}
		if !found {
			t.Errorf("the filter has no %q", word.kind)
		}
	}
}

// The steps follow the stacks jj's own undo and redo keep.
func TestJJUndoAndRedoSteps(t *testing.T) {
	a, b, c := jjTestEntry("a", "A"), jjTestEntry("b", "B"), jjTestEntry("c", "C")
	root := jjTestEntry("000", "")
	undoC := jjTestEntry("d", jjUndoPrefix+"b")
	undoB := jjTestEntry("e", jjUndoPrefix+"a")
	redoB := jjTestEntry("f", jjRedoPrefix+"d")
	for _, test := range []struct {
		name       string
		log        []repository.Commit
		undo, redo string
	}{
		{"plain", []repository.Commit{c, b, a, root}, "C", "-"},
		{"after one undo", []repository.Commit{undoC, c, b, a, root}, "B", "C"},
		{"after two undos", []repository.Commit{undoB, undoC, c, b, a, root}, "A", "B"},
		{"after a redo", []repository.Commit{redoB, undoB, undoC, c, b, a, root}, redoB.Subject, "C"},
		{"at the start", []repository.Commit{root}, "-", "-"},
		{"not loaded yet", []repository.Commit{undoB}, "?", "?"},
		{"empty", nil, "-", "-"},
	} {
		say := func(step jjStep) string {
			switch {
			case !step.possible:
				return "-"
			case !step.known:
				return "?"
			}
			return step.entry.Subject
		}
		if undo, redo := say(jjUndoStep(test.log, 0)), say(jjRedoStep(test.log, 0)); undo != test.undo || redo != test.redo {
			t.Errorf("%s: undo %q, redo %q; want %q, %q", test.name, undo, redo, test.undo, test.redo)
		}
	}
}

func TestOperationPagesKeepListsApart(t *testing.T) {
	changes := repository.OperationChanges{
		Commits: []repository.OperationChange{{Added: true}},
		Sections: []repository.OperationSection{
			{Title: "Changed working copy default@", Lines: []string{"+ aaaaaaaa 11111111 x"}},
			{Title: "Changed local tags", Lines: []string{"v1:", "+ aaaaaaaa 11111111 x", "- (absent)"}},
			{Title: "Changed remote tags", Lines: []string{"v1@origin:", "+ tracked aaaaaaaa 11111111 x", "- untracked (absent)"}},
			{Title: "Changed remote bookmarks", Lines: []string{
				"topic@origin:", "+ tracked aaaaaaaa 11111111 x", "- untracked aaaaaaaa 11111111 x",
				"old@origin:", "+ untracked (absent)", "- tracked aaaaaaaa 11111111 x"}},
		},
	}
	pages := operationPages(changes)
	if len(pages) != 3 || pages[0].kind != operationCommitsPage || pages[1].count != 2 || pages[2].count != 1 {
		t.Fatalf("pages = %+v", pages)
	}
	if tag := pages[2].refs[1]; tag.ref.Name != "v1" || len(tag.remotes) != 1 {
		t.Errorf("the remote's tag is not on the local one's row: %+v", tag)
	}
	for i, want := range []string{"Now tracked", "Deleted"} {
		if got, _ := operationRefState(pages[1].refs[i+1].ref); got != want {
			t.Errorf("bookmark %d is %q, want %q", i, got, want)
		}
	}
}
