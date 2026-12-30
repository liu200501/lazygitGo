package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The shortcuts of a remote branch act on the chosen row, and each opens a
// dialog the user can see. Space checks the branch out as a local branch, so
// it opens that form; Shift+Space is the detached checkout's confirmation.
func TestRemoteBranchShortcutsActOnTheChosenBranch(t *testing.T) {
	const chosen = "origin/feature/menus"
	for _, test := range []struct {
		name string
		mods ui.Modifiers
		key  ui.Key
	}{
		{"checkout", 0, ui.KeySpace},
		{"checkout detached", ui.Shift, ui.KeySpace},
		{"set upstream", 0, ui.KeyU},
		{"merge", ui.Shift, ui.KeyM},
		{"rebase", 0, ui.KeyR},
		{"delete", 0, ui.KeyD},
	} {
		t.Run(test.name, func(t *testing.T) {
			h, _ := branchSelectionApp(t)
			if test.name != "checkout" { // with a local branch that follows it, that one is checked out
				h.app.snapshot.Branches = append(h.app.snapshot.Branches,
					repository.Branch{Name: "feature/menus", DisplayName: "feature/menus", UpstreamRemote: "origin", UpstreamBranch: "feature/menus"})
			}
			// A checkout is refused while the tree has changes.
			h.app.snapshot.Files = nil
			h.app.branchRowsVersion++
			h.refresh()
			if err := h.tester.Click(chosen); err != nil {
				t.Fatal(err)
			}
			h.refresh()

			h.tester.Key(test.mods, test.key)
			h.refresh()

			if test.name == "checkout" {
				if h.app.confirm == nil || h.app.confirm.title != tr("Checkout as local branch") || h.app.remoteLocalBranch != "feature/menus" {
					t.Fatalf("Space did not open the local-branch checkout form: shown %v, name %q",
						h.app.confirm != nil, h.app.remoteLocalBranch)
				}
				return
			}
			if h.app.confirm == nil {
				t.Fatalf("no confirmation opened; texts %q", h.tester.Texts())
			}
			said := h.app.confirm.title + " " + h.app.confirm.message + " " + h.app.confirm.detail
			if !strings.Contains(said, chosen) || strings.Contains(said, "origin/main") {
				t.Fatalf("the confirmation is not about %s: %q", chosen, said)
			}
		})
	}
}
