package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// menuActionSession records what the menus' newer actions ask for.
type menuActionSession struct{ branchMenuSession }

func (s menuActionSession) CherryPickWith(_ context.Context, commits []repository.Commit, o repository.PickOptions) error {
	s.calls.record(fmt.Sprintf("pick-with:%s:%v:%v:%d", commits[0].Hash, o.NoCommit, o.RecordOrigin, o.Mainline))
	return nil
}

func (s menuActionSession) RevertWith(_ context.Context, commits []repository.Commit, o repository.PickOptions) error {
	s.calls.record(fmt.Sprintf("revert-with:%s:%v:%d", commits[0].Hash, o.NoCommit, o.Mainline))
	return nil
}

func (s menuActionSession) RefCommit(_ context.Context, ref string) (repository.Commit, error) {
	s.calls.record("ref-commit:" + ref)
	return repository.Commit{Hash: "abababab", ShortHash: "abababa", Subject: "Tip of " + ref}, nil
}

func (s menuActionSession) PreviewPushUpTo(_ context.Context, hash string) (repository.PushUpTo, error) {
	return repository.PushUpTo{Branch: "main", Remote: "origin", Target: "main", Hash: hash, Total: 1, Kept: 1, Subjects: []string{"c1c1c1c Initial commit"}}, nil
}

func (s menuActionSession) PushUpTo(_ context.Context, push repository.PushUpTo) error {
	s.calls.record("push-up-to:" + push.Hash)
	return nil
}

func menuActionApp(t *testing.T, tab int) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.session = menuActionSession{branchMenuSession{h.app.session.(fakeSession)}}
	h.openSection(t, tab)
	return h, calls
}

func (h *harness) waitConfirm(t *testing.T, title string) {
	t.Helper()
	h.waitFor(t, "the "+title+" question", func() bool { return h.app.confirm != nil && h.app.confirm.title == title })
	h.settle(t)
}

func TestBranchMenuPushesAnotherBranch(t *testing.T) {
	h, calls := menuActionApp(t, sectionBranches)
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Push")
	h.waitConfirm(t, "Push")
	h.clickButton(t, "Continue")
	h.waitForCall(t, calls, "push-stack:feature")
}

func TestBranchMenuResetsTheCurrentBranch(t *testing.T) {
	for _, test := range []struct{ row, item, ref string }{
		{"feature", "Hard reset current branch to this", "refs/heads/feature"},
		{"main (local)", "Hard reset to upstream", "refs/remotes/origin/main"},
	} {
		t.Run(test.row, func(t *testing.T) {
			h, calls := menuActionApp(t, sectionBranches)
			h.rightClick(t, test.row)
			h.chooseMenuItem(t, test.item)
			h.waitConfirm(t, "Hard Reset")
			if !calls.has("ref-commit:" + test.ref) {
				t.Fatalf("read another ref: %q", calls.all())
			}
			if !strings.Contains(h.app.confirm.message, "main") || !h.app.confirm.destructive {
				t.Fatalf("question %q", h.app.confirm.message)
			}
			h.clickButton(t, "Hard reset")
			h.waitForCall(t, calls, "reset-hard:abababab")
		})
	}
}

func TestBranchMenuSetsTheUpstreamOfTheRowClicked(t *testing.T) {
	h, _ := menuActionApp(t, sectionBranches)
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Set upstream…")
	h.waitConfirm(t, "Set upstream")
	// feature has no counterpart, so there is nothing to confirm yet.
	if !h.app.confirm.disabled {
		t.Fatal("an upstream could be set before one was chosen")
	}
	h.clickAndSettle(t, "Remote branch")
	h.tester.Type("origin/feature/menus")
	h.refresh()
	if h.app.confirm.disabled {
		t.Fatalf("a remote branch that exists was refused; texts %q", h.texts())
	}
}

func TestBranchMenuTagsTheTipAndComparesWithUpstream(t *testing.T) {
	h, calls := menuActionApp(t, sectionBranches)
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Create a tag here")
	h.waitFor(t, "the tag form", func() bool { return h.app.showCommitTagForm })
	if h.app.commitTagCommit.Hash != "abababab" {
		t.Fatalf("tagging %q", h.app.commitTagCommit.Hash)
	}
	h.app.showCommitTagForm = false
	h.refresh()
	h.rightClick(t, "main (local)")
	h.chooseMenuItem(t, "Compare with upstream")
	h.waitFor(t, "the comparison", func() bool { return calls.hasPrefix("compare-files:origin/main:main") })
}

func TestRemoteBranchCheckoutAsksForTheLocalName(t *testing.T) {
	h, _ := branchSelectionApp(t)
	h.app.session = branchMenuSession{fakeSession: h.app.session.(fakeSession)}
	h.rightClick(t, "origin/feature/menus")
	h.chooseMenuItem(t, "Checkout as local branch")
	h.waitConfirm(t, "Checkout as local branch")
	if h.app.remoteLocalBranch != "feature/menus" || h.app.confirm.disabled {
		t.Fatalf("name %q, disabled %v", h.app.remoteLocalBranch, h.app.confirm.disabled)
	}
	if _, ok := h.tester.AccessNamed("Local branch name"); !ok {
		t.Fatalf("no name field; texts %q", h.texts())
	}
}

func TestBranchWebURLFollowsTheHost(t *testing.T) {
	h, _ := menuActionApp(t, sectionBranches)
	h.app.settings.HostingAccounts = []hostingAccount{{ID: "g", Provider: hostingProviderGitea, URL: "https://git.team.dev"}}
	for remote, want := range map[string]string{
		"git@github.com:team/app.git":    "https://github.com/team/app/tree/fix/a%23b",
		"git@gitlab.com:team/app.git":    "https://gitlab.com/team/app/-/tree/fix/a%23b",
		"git@bitbucket.org:team/app.git": "https://bitbucket.org/team/app/branch/fix/a%23b",
		"git@git.team.dev:team/app.git":  "https://git.team.dev/team/app/src/branch/fix/a%23b",
	} {
		h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{remote}}}
		if got := h.app.branchWebURL("origin", "fix/a#b"); got != want {
			t.Errorf("%s: %q, want %q", remote, got, want)
		}
	}
	if got := h.app.branchWebURL("gone", "main"); got != "" {
		t.Errorf("an unknown remote gave %q", got)
	}
}

func TestCommitMenuCherryPickAndRevertOptions(t *testing.T) {
	h, calls := menuActionApp(t, sectionHistory)
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Cherry-pick onto current branch")
	h.waitConfirm(t, "Cherry-pick Commit")
	h.clickAndSettle(t, "Do not commit")
	h.clickButton(t, "Cherry-pick")
	h.waitForCall(t, calls, "pick-with:c1c1c1c1:true:false:0")
	h.waitFor(t, "the action to finish", func() bool { return !h.app.actionBusy })

	merge := repository.Commit{Hash: "d3d3d3d3", ShortHash: "d3d3d3d", Subject: "Merge", Parents: []string{"c2c2c2c2", "c1c1c1c1"}}
	h.app.confirmCommitActionFor(merge, true)
	h.refresh()
	if len(h.app.confirm.choices) != 2 || !strings.Contains(h.app.confirm.choices[1].detail, "Initial commit") {
		t.Fatalf("parents offered: %+v", h.app.confirm.choices)
	}
	*h.app.confirm.choice = 1
	h.clickButton(t, "Revert")
	h.waitForCall(t, calls, "revert-with:d3d3d3d3:false:2")
}

func TestCommitMenuPushesUpToACommit(t *testing.T) {
	h, calls := menuActionApp(t, sectionHistory)
	h.rightClick(t, "Initial commit")
	h.chooseMenuItem(t, "Push up to this commit")
	h.waitConfirm(t, "Push Up to This Commit")
	if !slices.Contains(h.texts(), "c1c1c1c Initial commit") {
		t.Fatalf("the commits are not shown: %q", h.texts())
	}
	h.clickButton(t, "Push")
	h.waitForCall(t, calls, "push-up-to:c1c1c1c1")
}

func TestBatchMenuComparesExactlyTwoCommits(t *testing.T) {
	h, calls := menuActionApp(t, sectionHistory)
	h.app.toggleCommitForBatch(h.app.snapshot.Commits[0])
	h.app.toggleCommitForBatch(h.app.snapshot.Commits[1])
	h.refresh()
	h.rightClick(t, "Second commit")
	h.chooseMenuItem(t, "Compare the two commits")
	h.waitFor(t, "the comparison, older to newer", func() bool { return calls.hasPrefix("compare-files:c1c1c1c1:c2c2c2c2") })
}

func TestBatchBranchesArePushedAndPinnedTogether(t *testing.T) {
	h, calls := menuActionApp(t, sectionBranches)
	h.app.confirmPushBranches([]string{"main", "feature"})
	h.refresh()
	h.clickButton(t, "Push")
	h.waitForCall(t, calls, "push-stack:main,feature")
	h.app.setBranchesPinned([]string{"main", "feature"}, true)
	h.app.setBranchesPinned([]string{"main"}, false)
	if got := h.app.pinnedBranches(); !slices.Equal(got, []string{"feature"}) {
		t.Fatalf("pinned %q", got)
	}
}

func TestCommitMenuActsOnTheRefsOfACommit(t *testing.T) {
	h, calls := menuActionApp(t, sectionHistory)
	commits := slices.Clone(h.app.visibleCommits())
	commits[1].Marks = &repository.CommitMarks{Refs: []repository.CommitRef{
		{Name: "feature", Kind: repository.CommitRefBranch}, {Name: "origin/feature/menus", Kind: repository.CommitRefRemote},
	}}
	h.app.snapshot.Commits = commits
	h.app.snapshot.Files = nil
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", Branches: []repository.RemoteBranch{{Name: "feature/menus"}}}}
	h.app.historyFilter.matches = commits // History starts narrowed to the current branch
	h.refresh()
	h.rightClick(t, "Initial commit")
	h.requireMenuLabels(t, "Checkout feature", "Branches and tags")
	h.chooseMenuItem(t, "Checkout feature")
	h.waitForCall(t, calls, "checkout:feature")
	h.waitFor(t, "the checkout to finish", func() bool { return !h.app.actionBusy })
}

func TestRightClickOnATickedBranchActsOnAllOfThem(t *testing.T) {
	h, _ := menuActionApp(t, sectionBranches)
	h.app.toggleBranchForBatch("main")
	h.app.toggleBranchForBatch("feature")
	h.refresh()
	h.rightClick(t, "feature")
	h.requireMenuLabels(t, "Push branches", "Copy branch names", "Delete branches")
	h.chooseMenuItem(t, "Copy branch names")
	if got := h.tester.Clipboard(); got != "main\nfeature" {
		t.Fatalf("copied %q", got)
	}
}
