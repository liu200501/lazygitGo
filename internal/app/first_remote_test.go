package app

import (
	"image/png"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A repository created locally has no remote and so no remote branch: the
// Remote group is still there, and it is where the first remote is added.
func TestBranchesOfferTheFirstRemote(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.Remotes = nil
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}}
	h.app.setWorkspaceTab(sectionBranches)
	h.refresh()
	for _, want := range []string{"REMOTE", "Add a remote to push this repository and share it."} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("Branches is missing %q: %q", want, h.texts())
		}
	}
	if _, ok := h.tester.Find("Add remote"); !ok {
		t.Fatal("the Remote heading lost its add button")
	}
	if err := h.tester.Click("Add the first remote"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.showRemoteForm {
		t.Fatal("the button did not open the form")
	}
	h.app.showRemoteForm = false

	// A remote with nothing read from it keeps the group, to edit or remove it.
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@example.com:a/b.git"}}}
	h.refresh()
	if _, ok := h.tester.Find("Manage remotes"); !ok {
		t.Fatalf("a remote without branches cannot be managed: %q", h.texts())
	}
	if _, ok := h.tester.Find("Add the first remote"); ok {
		t.Fatal("a repository with a remote still asks for its first one")
	}
}

// With no remote the dialog holds only the way to add one; with some, the list
// can be folded away and brought back.
func TestManageRemotesDialogEmptyAndFolded(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.settings.AutoFetchInterval = 0
	h.app.setWorkspaceTab(sectionBranches)
	h.app.snapshot.Remotes = nil
	h.app.snapshotSeq++
	h.app.openRemoteManager()
	h.refresh()
	h.refresh()
	if _, ok := h.tester.Find("Collapse remote list"); ok {
		t.Fatal("an empty dialog has a list pane")
	}
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@example.com:a/origin.git"}}}
	h.app.snapshotSeq++
	h.refresh()
	h.refresh()
	// The search narrows the list by name: a letter the URL alone has finds
	// nothing.
	h.app.remoteManager.query = "x"
	h.refresh()
	h.refresh()
	if len(h.app.listedRemotes()) != 0 || !h.tester.HasText("No remotes match") {
		t.Fatalf("the search kept %v", h.app.listedRemotes())
	}
	if path := os.Getenv("REMOTE_SHOT"); path != "" {
		f, _ := os.Create(path)
		png.Encode(f, h.tester.Image())
		f.Close()
	}
	h.app.remoteManager.query = "Orig"
	if len(h.app.listedRemotes()) != 1 {
		t.Fatal("the search did not find the name")
	}
	h.app.remoteManager.query = ""
	h.refresh()
	for _, label := range []string{"Collapse remote list", "Show the remote list"} {
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		h.tester.Advance(time.Second)
		h.refresh()
	}
	if h.app.remoteListCollapsed {
		t.Fatal("the list did not come back")
	}
}

// The gear opens a dialog listing each remote beside the chosen one's settings
// and actions.
func TestManageRemotesDialogShowsTheChosenRemote(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.settings.AutoFetchInterval = 0
	h.app.setWorkspaceTab(sectionBranches)
	h.app.snapshot.Remotes = []repository.Remote{
		{Name: "origin", URLs: []string{"git@example.com:a/origin.git"}},
		{Name: "upstream", URLs: []string{"git@example.com:b/upstream.git"}},
	}
	h.app.snapshotSeq++
	h.refresh()
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("click %q: %v: %q", label, err, h.texts())
		}
		h.refresh()
		h.refresh()
	}
	click("Manage remotes")
	if h.app.remoteManager.url != "git@example.com:a/origin.git" {
		t.Fatalf("the first remote is not shown: %+v", h.app.remoteManager)
	}
	click("upstream")
	if h.app.remoteManager.name != "upstream" || h.app.remoteManager.url != "git@example.com:b/upstream.git" {
		t.Fatalf("the chosen remote is not shown: %+v", h.app.remoteManager)
	}
	for _, label := range []string{"Fetch remote", "Remove remote", "Copy URL", "Open in browser", "Copy web URL", "Edit web URL", "Add remote"} {
		if _, ok := h.tester.Find(label); !ok {
			t.Errorf("no %q in the dialog", label)
		}
	}
	// A confirmation opened from the dialog leaves it open underneath.
	click("Remove remote")
	click("Cancel")
	if !h.app.remoteManager.open {
		t.Fatal("cancelling the confirmation closed the dialog")
	}
	// So does closing a form opened above it, by its button or by Escape.
	click("Edit web URL")
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.refresh()
	if h.app.showRemoteWebURLForm || !h.app.remoteManager.open {
		t.Fatalf("Escape on the web URL form: form %v, dialog %v", h.app.showRemoteWebURLForm, h.app.remoteManager.open)
	}
	h.app.remoteManager.url = "git@example.com:b/moved.git"
	h.refresh()
	if !h.tester.HasText("Save changes") {
		t.Fatalf("an edit offers no way to save it: %q", h.texts())
	}
	click("Restore original")
	if h.app.remoteManager.url != "git@example.com:b/upstream.git" || h.tester.HasText("Save changes") {
		t.Fatalf("the edit stayed: %+v", h.app.remoteManager)
	}
}

// New branch sits on the LOCAL heading, at its right end.
func TestNewBranchSitsOnTheLocalHeading(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.setWorkspaceTab(sectionBranches)
	h.refresh()
	button, ok := h.tester.Find("New branch")
	if !ok {
		t.Fatalf("New branch is missing: %q", h.texts())
	}
	heading, ok := h.tester.Find("Local")
	if !ok {
		t.Fatal("the LOCAL heading is missing")
	}
	if button.Y < heading.Y || button.Y+button.H > heading.Y+heading.H ||
		button.X < heading.X+heading.W/2 || button.X+button.W > heading.X+heading.W {
		t.Errorf("New branch %+v is not at the right of the LOCAL heading %+v", button, heading)
	}
	if err := h.tester.Click("New branch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.branchGroupCollapsed[0] {
		t.Error("pressing New branch folded the group")
	}
}

// Before the first commit the branch page has nothing to list beside the
// branches, so it only says so.
func TestBranchPageBeforeTheFirstCommitIsEmpty(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.HeadHash, h.app.snapshot.Unborn = "", true
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}}
	h.app.setWorkspaceTab(sectionBranches)
	h.app.selectBranchRow(0)
	h.refresh()
	if !h.tester.HasText("No commits yet. Make the first commit in Changes.") {
		t.Fatalf("the page does not say there are no commits: %q", h.texts())
	}
	for _, gone := range []string{"Commits", "Select a commit to see its files and diff.", "No commits on this branch yet."} {
		if slices.Contains(h.texts(), gone) {
			t.Errorf("the empty page still shows %q", gone)
		}
	}
}

// Push with nowhere to push to asks for the remote instead of failing.
func TestPushWithoutARemoteAsksForOne(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.snapshot.Remotes = nil
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}}
	h.refresh()
	if err := h.tester.Click("Push"); err != nil {
		t.Fatal(err)
	}
	if !h.app.showRemoteForm || h.app.confirm != nil {
		t.Fatalf("form %v, confirmation %+v", h.app.showRemoteForm, h.app.confirm)
	}

	h.app.showRemoteForm = false
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin"}}
	h.app.confirmPush()
	if h.app.showRemoteForm || h.app.confirm == nil {
		t.Fatal("a repository with a remote did not ask to confirm the push")
	}
}

// The edit dialog is also the way back to having no remote.
func TestEditRemoteDialogCanRemoveTheRemote(t *testing.T) {
	h := menuTestApp(t)
	h.app.openEditRemote(h.app.snapshot.Remotes[0])
	h.refresh()
	if h.tester.HasText("Restore original") {
		t.Error("an unchanged form offers to restore it")
	}
	h.app.remoteURL = "git@example.com:other.git"
	h.refresh()
	if !h.tester.HasText("Restore original") {
		t.Error("an edited form cannot be restored")
	}
	if err := h.tester.Click("Remove remote"); err != nil {
		t.Fatal(err)
	}
	if h.app.confirm == nil || h.app.confirm.title != "Remove Remote" {
		t.Fatalf("no confirmation before removing: %+v", h.app.confirm)
	}
}

// A new remote's branches show without the user having to fetch.
func TestAddingARemoteFetchesIt(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.settings.AutoFetchInterval = 0
	h.app.openAddRemote()
	h.app.remoteName, h.app.remoteURL = "upstream", "git@example.com:team/project.git"
	h.app.beginAddRemote()
	h.waitFor(t, "a fetch of the new remote", func() bool { return calls.has("fetch") })
}

// The branches a fetch brings replace the empty group's hint.
func TestFetchedBranchesReplaceTheEmptyRemoteHint(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.AutoFetchInterval = 0
	h.app.setWorkspaceTab(sectionBranches)
	remotes := h.app.snapshot.Remotes
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin"}}
	h.app.snapshotSeq++
	h.refresh()
	const hint = "No remote branches yet. Push or fetch to see them."
	if !h.tester.HasText(hint) {
		t.Fatalf("no hint for a remote with no branches: %q", h.texts())
	}
	h.app.snapshot.Remotes = remotes
	h.app.snapshotSeq++
	h.refresh()
	h.refresh()
	if h.tester.HasText(hint) || len(h.app.branchLists().remotes) == 0 {
		t.Fatalf("the hint stayed over %d branches: %q", len(h.app.branchLists().remotes), h.texts())
	}
}

// A running fetch says so and can be stopped, which holds automatic fetching.
func TestARunningFetchCanBeCancelled(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.AutoFetchInterval = 0
	h.app.setWorkspaceTab(sectionBranches)
	run := h.app.newFetchRun("")
	run.progress = repository.FetchProgress{Remote: "linux", Phase: "Receiving objects", Percent: 45, Known: true, Size: "2.30 GiB"}
	h.app.fetchAgain = true
	h.refresh()
	if got := h.app.fetchStatus().text(); got != "Fetching linux · Receiving objects 45% · 2.30 GiB" || !h.tester.HasText("linux") {
		t.Fatalf("no progress line: %q %q", got, h.texts())
	}
	if err := h.tester.Click("Cancel fetch"); err != nil {
		t.Fatal(err)
	}
	if run.ctx.Err() == nil || !h.app.autoFetchStopped || h.app.fetchAgain {
		t.Fatalf("cancel: ctx=%v stopped=%v again=%v", run.ctx.Err(), h.app.autoFetchStopped, h.app.fetchAgain)
	}
	// The worker ends the run; then the line offers to fetch again.
	h.app.fetching = nil
	h.refresh()
	for _, want := range []string{"Fetch cancelled", "Stopped fetching", "linux"} {
		if !h.tester.HasText(want) {
			t.Fatalf("no %q after cancelling: %q", want, h.texts())
		}
	}
	if _, ok := h.tester.Find("Continue"); !ok {
		t.Fatalf("no way to fetch again: %q", h.texts())
	}
	// The line can be put away, until another fetch.
	if err := h.tester.Click("Dismiss"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.tester.HasText("Stopped fetching") {
		t.Fatalf("the closed line stayed: %q", h.texts())
	}
	// Another fetch puts the old line away for good.
	h.app.fetchNoticeClosed = false
	h.app.newFetchRun("origin")
	h.app.fetching = nil
	h.refresh()
	if h.tester.HasText("Stopped fetching") || !h.app.autoFetchStopped {
		t.Fatalf("the old line came back: stopped=%v %q", h.app.autoFetchStopped, h.texts())
	}
	// Continue fetches again, without holding up other actions.
	h.app.fetchNoticeClosed = false
	h.refresh()
	if err := h.tester.Click("Continue"); err != nil {
		t.Fatal(err)
	}
	if h.app.autoFetchStopped || h.app.fetching == nil || h.app.actionBusy {
		t.Fatalf("continue: stopped=%v fetching=%v busy=%v", h.app.autoFetchStopped, h.app.fetching != nil, h.app.actionBusy)
	}
	h.app.fetching = nil
	h.app.newFetchRun("")
	h.refresh()
	if _, ok := h.tester.Find("Cancel fetch"); !ok {
		t.Fatalf("no line for the next fetch: %q", h.texts())
	}
}

// With no remote, Fetch stands out and asks for one instead of being dead.
func TestFetchWithoutARemoteAsksForOne(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.snapshot.Remotes = nil
	h.app.snapshotSeq++
	h.refresh()
	if path := os.Getenv("FETCH_SHOT"); path != "" {
		f, _ := os.Create(path)
		png.Encode(f, h.tester.Image())
		f.Close()
	}
	if err := h.tester.Click("Fetch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.showRemoteForm || calls.has("fetch") {
		t.Fatalf("form %v, fetched %v", h.app.showRemoteForm, calls.has("fetch"))
	}
}
