package app

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func actionTestApp(t *testing.T) (*harness, *changeRequestListSession) {
	t.Helper()
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "gh",
		output:      `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://github.com/octo/project/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request standing", func() bool {
		cr := &h.app.changeRequests
		return len(cr.items) > 0 && !cr.detailLoading && (cr.standing != nil || cr.standingErr != "")
	})
	h.app.changeRequests.standingErr = ""
	h.app.changeRequests.standing = &forge.Standing{
		Offers:          []forge.Offer{{Kind: forge.ActionMerge}, {Kind: forge.ActionClose}, {Kind: forge.ActionDraft}},
		Methods:         []forge.MergeMethod{forge.MergeSquash},
		CanDeleteBranch: true,
		Head:            "abc",
	}
	h.refresh()
	return h, session
}

func (s *changeRequestListSession) called(want ...string) bool {
	return slices.ContainsFunc(s.recorded(), func(args []string) bool {
		return len(args) >= len(want) && slices.Equal(args[:len(want)], want)
	})
}

func TestMergeAsksBeforeItMerges(t *testing.T) {
	h, session := actionTestApp(t)
	merge := []string{"api", "--method", "PUT", "repos/{owner}/{repo}/pulls/42/merge"}
	if err := h.tester.Click("Merge…"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if h.app.confirm == nil || session.called(merge...) {
		t.Fatal("merge did not ask first")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "the merge", func() bool {
		return !h.app.changeRequests.mutationBusy && session.called(append(merge, "--raw-field", "merge_method=squash", "--raw-field", "sha=abc")...)
	})
	if got := h.app.changeRequests.items[0].State; got != forge.StateMerged {
		t.Fatalf("row state = %s", got)
	}
}

func TestCloseAsksBeforeItCloses(t *testing.T) {
	h, session := actionTestApp(t)
	closeCall := []string{"api", "--method", "PATCH", "repos/{owner}/{repo}/pulls/42", "--raw-field", "state=closed"}
	if err := h.tester.Click("Close request"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if h.app.confirm == nil || session.called(closeCall...) {
		t.Fatal("close did not ask first")
	}
	h.app.cancelConfirm()
	if session.called(closeCall...) {
		t.Fatal("a cancelled close still closed")
	}
}

func TestReadOnlyTokenHidesActions(t *testing.T) {
	h, _ := actionTestApp(t)
	h.app.changeRequests.readOnly = forge.HintGitHubReadOnly
	h.refresh()
	for _, label := range []string{"Merge…", "Close request", "Convert to draft"} {
		if h.tester.HasText(label) {
			t.Errorf("%q shown with a read-only token", label)
		}
	}
}

// A host's listing can lag behind a request just opened.
func TestCreatedRequestShowsBeforeTheListingHasIt(t *testing.T) {
	h, _ := actionTestApp(t)
	h.app.changeRequests.created = &forge.ChangeRequest{Provider: forge.GitHub, Number: 43, Title: "Just opened"}
	h.app.refreshChangeRequests()
	h.waitFor(t, "the listing", func() bool { return !h.app.changeRequests.loading })
	item, ok := h.app.selectedChangeRequest()
	if !ok || item.Number != 43 || len(h.app.changeRequests.items) != 2 {
		t.Fatalf("selected %+v of %d", item, len(h.app.changeRequests.items))
	}
}

func TestChosenMergeMethodIsTheOneSent(t *testing.T) {
	h, session := actionTestApp(t)
	h.app.changeRequests.standing.Methods = []forge.MergeMethod{forge.MergeCommit, forge.MergeSquash}
	h.refresh()
	if err := h.tester.Click("Merge…"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if err := h.tester.Click("Squash"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	h.app.acceptConfirm()
	h.waitFor(t, "the merge", func() bool { return !h.app.changeRequests.mutationBusy })
	if !session.called("api", "--method", "PUT", "repos/{owner}/{repo}/pulls/42/merge", "--raw-field", "merge_method=squash") {
		t.Fatalf("calls = %q", session.recorded())
	}
}

// The + is reached the way a reader reaches it: the Changes tab of the whole
// window, with the pointer beside a line's number.
func TestChangesTabCommentsOnALine(t *testing.T) {
	h, session := actionTestApp(t)
	cr := &h.app.changeRequests
	cr.detail = &forge.Detail{HeadSHA: "abc", Files: []forge.ChangedFile{{
		Path: "notes.txt", Status: "modified", Patch: "@@ -1,3 +1,3 @@\n alpha\n-beta\n+beta from branch\n gamma\n",
	}}}
	cr.detailLoading = false
	h.refresh()
	// The request's third tab; the sidebar has a "Changes" of its own.
	cr.tab = 2
	h.refresh()
	h.refresh()
	state := cr.diffState
	if state == nil || state.OnGutterButton == nil {
		t.Fatalf("the diff takes no comments: %q", h.texts())
	}
	state.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	if cr.lineTarget == nil || cr.lineTarget.NewLine != 2 || cr.lineTarget.OldLine != 0 {
		t.Fatalf("line target = %+v, want the added line", cr.lineTarget)
	}
	h.refresh()
	h.refresh()
	h.tester.Type("looks good")
	h.refresh()
	if cr.lineDraft != "looks good" {
		t.Fatalf("draft = %q: %q", cr.lineDraft, h.texts())
	}
	if err := h.tester.Click("Post line comment"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the comment", func() bool {
		// The page stays up while the request is read again.
		if cr.detailLoading || cr.detail == nil {
			t.Fatal("posting a comment emptied the page")
		}
		return !cr.mutationBusy && cr.lineTarget == nil && !cr.detailRereading
	})
	h.refresh()
	if !h.tester.HasText("Comment posted") {
		t.Fatalf("no notice of the posted comment: %q", h.texts())
	}
	if !session.called("api", "--method", "POST", "repos/{owner}/{repo}/pulls/42/comments") {
		t.Fatalf("calls = %q", session.recorded())
	}
}

// Changing between rich text and Markdown shows the other editor at once, not
// when something else has the diff laid out.
func TestLineCommentChangesEditorAtOnce(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	cr.detail = &forge.Detail{HeadSHA: "abc", Files: []forge.ChangedFile{{
		Path: "notes.txt", Status: "modified", Patch: "@@ -1,3 +1,3 @@\n alpha\n-beta\n+beta from branch\n gamma\n",
	}}}
	cr.detailLoading = false
	h.refresh()
	cr.tab = 2
	h.refresh()
	h.refresh()
	cr.diffState.OnGutterButton(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	h.refresh()
	h.refresh()
	for _, tab := range []string{"Markdown", "Rich text", "Markdown"} {
		if err := h.tester.Click(tab); err != nil {
			t.Fatal(err)
		}
		// No h.refresh: only the frame the click itself asks for.
		h.tester.Frame()
		box, ok := h.tester.Find("Comment on line")
		if !ok || box.W < 100 || box.H < 40 {
			t.Fatalf("%s shows no editor: found %v at %+v", tab, ok, box)
		}
	}
}

// A request read again, as after a comment, shows on the page already open.
func TestOpenPageShowsTheRequestReadAgain(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	if h.app.changeRequests.tab != 0 || h.reads("a new comment") {
		t.Fatalf("the Overview is not open: %q", h.texts())
	}
	next := *cr.detail
	next.Discussions = []forge.Discussion{{Author: "me", Body: "a new comment"}}
	cr.detail = &next
	h.refresh()
	h.refresh()
	if !h.reads("a new comment") {
		t.Fatalf("the open page kept the old request: %q", h.texts())
	}
}

// commitBranchSession has the request's code already.
type commitBranchSession struct {
	*changeRequestListSession
	repository.RequestCheckoutSession
}

func (commitBranchSession) HasCommit(context.Context, string) bool { return true }

func (commitBranchSession) BranchesContaining(context.Context, repository.Commit) ([]string, error) {
	return []string{"main", "feature"}, nil
}

func (commitBranchSession) BranchCommits(context.Context, string, int) ([]repository.Commit, error) {
	return []repository.Commit{{Hash: "newer"}, {Hash: "wanted"}}, nil
}

// A request's commit opens in Branches, on the request's own branch.
func TestRequestCommitOpensInBranches(t *testing.T) {
	h, session := actionTestApp(t)
	h.app.session = commitBranchSession{changeRequestListSession: session}
	item, _ := h.app.selectedChangeRequest()
	h.app.openRequestCommit(item, "wanted")
	h.waitFor(t, "the commit in Branches", func() bool {
		a := h.app
		return a.workspaceTab == sectionBranches && a.selectedBranchCommit == 1 && a.branchCommitReveal == ""
	})
	if got := h.app.snapshot.Branches[h.app.selectedBranch].Name; got != "feature" {
		t.Fatalf("branch = %q, want the request's own", got)
	}
}

// Only the viewer's own comment can be deleted, and it asks first.
func TestDeleteOwnComment(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	next := *cr.detail
	next.Discussions = []forge.Discussion{
		{ID: "1", CommentID: "1", Author: "someone", Body: "theirs"},
		{ID: "2", CommentID: "2", Author: "me", Body: "mine"},
	}
	standing := *cr.standing
	standing.Viewer = "me"
	cr.detail, cr.standing = &next, &standing
	h.refresh()
	h.refresh()
	if err := h.tester.Click("Delete comment"); err != nil {
		t.Fatalf("no single delete button: %v", err)
	}
	if h.app.confirm == nil || h.app.confirm.message != "mine" {
		t.Fatalf("confirm = %+v, want one for the viewer's comment", h.app.confirm)
	}
}

// The account is read after the request, so the comment box and the reader's
// own comments follow it without the conversation being drawn again.
func TestCommentBoxShowsWhoWrites(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	next := *cr.detail
	next.Discussions = []forge.Discussion{{ID: "2", CommentID: "2", Author: "me", Body: "mine"}}
	standing := *cr.standing
	standing.Viewer = "me"
	cr.detail, cr.standing, cr.viewer = &next, nil, ""
	h.refresh()
	h.refresh()
	if _, ok := h.tester.Find("You"); !ok {
		t.Fatalf("the comment box has an empty face: %q", h.texts())
	}
	if _, ok := h.tester.Find("Delete comment"); ok {
		t.Fatal("a comment was taken for the reader's before the account was known")
	}
	cr.standing = &standing
	h.refresh()
	if _, ok := h.tester.Find("You"); ok {
		t.Fatal("the comment box did not follow the account")
	}
	if _, ok := h.tester.Find("Delete comment"); !ok {
		t.Fatal("the reader's own comment cannot be deleted")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "comment-face", h.tester)
	}
}
