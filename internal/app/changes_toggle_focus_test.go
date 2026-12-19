package app

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The "a" key stages or unstages everything. The list that held the key moves
// its rows to the other section, which must not leave the keyboard on nothing:
// the next press has to reach the page again without a click.
func TestStageAllKeyKeepsTheKeyboardWhenTheListsChange(t *testing.T) {
	unstaged := []repository.File{
		{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "b.txt", Status: " M", Tracked: true, Unstaged: true},
	}
	staged := []repository.File{
		{Path: "a.txt", Status: "M ", Tracked: true, Staged: true},
		{Path: "b.txt", Status: "M ", Tracked: true, Staged: true},
	}
	h, calls := changesTestApp(t, unstaged)
	// The session answers the refresh after each action with the state the
	// action leaves, as git does.
	afterAction := func(files []repository.File) {
		session := h.app.session.(fakeSession)
		session.snapshot.Files = files
		h.app.session = session
	}
	var toggleCalls func() []string = func() []string {
		var out []string
		for _, call := range calls.all() {
			if call == "stage-all" || call == "unstage-all" {
				out = append(out, call)
			}
		}
		return out
	}
	toggles := func() int { return len(toggleCalls()) }
	lastToggle := func() string {
		all := toggleCalls()
		if len(all) == 0 {
			return ""
		}
		return all[len(all)-1]
	}
	if err := h.tester.Click("a.txt"); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	for i, want := range []string{"stage-all", "unstage-all", "stage-all", "unstage-all"} {
		if want == "stage-all" {
			afterAction(staged)
		} else {
			afterAction(unstaged)
		}
		h.press(t, ui.KeyA)
		h.waitFor(t, "press "+strconv.Itoa(i+1)+" to run "+want, func() bool { return toggles() == i+1 })
		h.settle(t)
		if got := lastToggle(); got != want {
			t.Fatalf("press %d ran %q, want %q (all: %v)", i+1, got, want, calls.all())
		}
		// The rows moved to the other section; the keyboard must still be on
		// one of the lists rather than on nothing, where no key reaches the page.
		if !h.tester.Focused("Changes") && !h.tester.Focused("Staged Changes") {
			t.Fatalf("after press %d the keyboard is on no changes list", i+1)
		}
	}
}
