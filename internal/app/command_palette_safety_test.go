package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui/editor"
)

func TestJJPaletteOffersNothingThatMovesGit(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.session = jjFakeSession{h.app.session}
	s := newShell(nil)
	ctx := commandContext{Shell: s, App: h.app}

	h.app.setWorkspaceTab(sectionHistory)
	const checkout = "history/checkout-as-branch"
	if _, ok := catalogCandidate(s.catalogFor(ctx).Search(ctx, "checkout the chosen commit", nil), checkout); ok {
		t.Errorf("%s is listed in a jj repository", checkout)
	}
	if result := s.catalogFor(ctx).Invoke(ctx, checkout); result.Accepted() {
		t.Errorf("%s is accepted in a jj repository", checkout)
	}

	s.palette.open = true
	for _, query := range []string{"@", "@feature", "@origin"} {
		s.palette.query = query
		for _, spec := range s.dynamicCommandSpecs(ctx) {
			if spec.Prefix == '@' && (!strings.HasPrefix(string(spec.ID), "branches/graph/") || len(spec.Actions) != 0) {
				t.Errorf("jj %q offers %s with %d actions", query, spec.ID, len(spec.Actions))
			}
		}
	}

	h.app.setWorkspaceTab(sectionChanges)
	s.palette.query, s.palette.filesChangedOnly = "/two", true
	found := false
	for _, spec := range s.dynamicCommandSpecs(ctx) {
		if spec.ID != "files/select/two.txt" {
			continue
		}
		found = true
		for _, action := range spec.Actions {
			if strings.HasPrefix(action.Label, "Stage") {
				t.Errorf("jj offers %q, which writes the Git index", action.Label)
			}
		}
	}
	if !found {
		t.Fatal("the changed file is missing")
	}
}

// The row's action stages or unstages the file it names, whatever the Changes
// list has selected or hides.
func TestPaletteStageActsOnTheNamedFileOnly(t *testing.T) {
	files := []repository.File{
		{Path: "one.txt", Status: "M ", Staged: true, Tracked: true},
		{Path: "two.txt", Status: "??", Unstaged: true, Added: true},
		{Path: "part.txt", Status: "MM", Staged: true, Unstaged: true, Tracked: true},
	}
	for _, test := range []struct {
		name, file, want string
		arrange          func(a *app)
	}{
		{"filtered out", "two.txt", "stage:two.txt", func(a *app) { a.fileSearch = "one" }},
		{"folded away", "two.txt", "stage:two.txt", func(a *app) { a.changesExpanded = false }},
		{"selected diff lines", "two.txt", "stage:two.txt", func(a *app) {
			a.diffState, a.diffPatch = &editor.DiffState{LineSelection: true}, "patch"
			a.lineSelectMode, a.lineSelectRanges = true, []editor.DiffLineRange{{Start: 1, End: 1}}
		}},
		{"partly staged", "part.txt", "stage:part.txt", func(*app) {}},
		{"staged", "one.txt", "unstage:one.txt", func(*app) {}},
	} {
		t.Run(test.name, func(t *testing.T) {
			h, calls := menuTestAppWithCalls(t)
			a := h.app
			a.snapshot.Files = files
			h.refresh()
			a.selectedFile = slices.IndexFunc(a.changeRows, func(row changeRow) bool { return row.isFile() && row.file.Path == "one.txt" })
			test.arrange(a)
			h.refresh()

			s := newShell(nil)
			ctx := commandContext{Shell: s, App: a}
			s.palette.open, s.palette.query, s.palette.filesChangedOnly = true, "/", true
			if result := s.catalogFor(ctx).InvokeAction(ctx, commandID("files/select/"+test.file), 1); !result.Accepted() {
				t.Fatalf("not accepted: %s", result.Reason)
			}
			h.waitFor(t, "the action", func() bool { return !a.actionBusy })
			var got []string
			for _, call := range calls.all() {
				if strings.HasPrefix(call, "stage") || strings.HasPrefix(call, "unstage") || strings.HasPrefix(call, "apply-") {
					got = append(got, call)
				}
			}
			if !slices.Equal(got, []string{test.want}) {
				t.Errorf("calls = %v, want [%s]", got, test.want)
			}
		})
	}
}

// A pin or a Recent entry holds a command ID, which must keep meaning the same
// stash when another one is added above it.
func TestPaletteStashCommandsFollowTheStash(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	s := newShell(nil)
	s.tabs = []*tab{{app: h.app}}
	ctx := commandContext{Shell: s, App: h.app}
	mine := repository.Stash{Index: 0, Name: "stash@{0}: mine", Hash: "aaaa1111"}
	h.app.snapshot.Stashes = []repository.Stash{mine}
	ids := map[string]commandID{}
	for _, c := range s.catalogFor(ctx).Search(ctx, "stash mine", nil) {
		if strings.HasPrefix(string(c.ID), "stash/") {
			ids[c.Label] = c.ID
		}
	}
	pop := ids["Pop stash: "+mine.Name]
	if pop == "" || ids["Apply stash: "+mine.Name] == "" {
		t.Fatalf("stash commands = %v", ids)
	}
	mine.Index, mine.Name = 1, "stash@{1}: mine"
	h.app.snapshot.Stashes = []repository.Stash{{Index: 0, Name: "stash@{0}: other", Hash: "bbbb2222"}, mine}
	for _, id := range ids {
		for _, spec := range workspaceObjectSpecs(h.app) {
			if spec.ID == id && !strings.HasSuffix(spec.Label, mine.Name) {
				t.Errorf("%s now means %q", id, spec.Label)
			}
		}
	}
	if result := s.catalogFor(ctx).Invoke(ctx, pop); !result.Accepted() {
		t.Fatalf("not accepted: %s", result.Reason)
	}
	if h.app.confirm == nil || !strings.Contains(h.app.confirm.message, mine.Name) {
		t.Fatalf("confirmation = %+v, want one naming %q", h.app.confirm, mine.Name)
	}
}
