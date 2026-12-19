package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A pane too narrow for two columns stays unified from the first frame of the
// next diff it shows: moving between commits never flashes side by side.
func TestTheNextDiffOfANarrowPaneNeverShowsSideBySide(t *testing.T) {
	read := func(line string) *editor.DiffState {
		state, err := buildDiffState(editor.DiffSplit, true, repository.File{Path: "wip.txt"},
			repository.Diff{OldText: "wip line\n", NewText: "wip line\n" + line + "\n"}, repository.DiffOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	a := newApp(fakeOpener{})
	a.diffSplit = true
	a.commitDiffState = read("first")
	// The layout each viewer was made with: what its first frame draws.
	var made []editor.DiffLayout
	tt := ui.NewTester(func() {
		newUI()
		ui.DynamicOn(live(func() *editor.DiffState { return a.commitDiffState }), func(state *editor.DiffState) {
			a.hostDiffView(state, nil, func() {
				made = append(made, state.Layout)
				a.noteDiffWidth(state, editor.DiffView(state).Style(s.Grow(1)))
			})
		})
	}, diffSplitMinWidth-40, 300)
	t.Cleanup(tt.Close)
	for range 4 {
		tt.Frame()
	}
	if a.commitDiffState.Layout != editor.DiffUnified {
		t.Fatal("the narrow pane did not turn unified")
	}

	made = nil
	a.commitDiffState = read("second")
	redraw()
	for range 4 {
		tt.Frame()
	}
	if len(made) != 1 || made[0] != editor.DiffUnified {
		t.Fatalf("the next diff's viewers were made as %v, want unified from the start", made)
	}
}
