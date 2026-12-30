package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui/editor"
)

func threadedChanges(t *testing.T) (*harness, *changeRequestListSession) {
	t.Helper()
	h, session := actionTestApp(t)
	cr := &h.app.changeRequests
	patch := "@@ -1,3 +1,3 @@\n alpha\n-beta\n+beta from branch\n gamma\n"
	cr.detail = &forge.Detail{HeadSHA: "abc", Files: []forge.ChangedFile{
		{Path: "docs/notes.txt", Status: "modified", Patch: patch, Additions: 1, Deletions: 1},
		{Path: "docs/other.txt", Status: "modified", Patch: patch},
		{Path: "main.go", Status: "modified", Patch: patch},
	}, Discussions: []forge.Discussion{
		{ID: "t1", CommentID: "1", Author: "rev", Body: "why from branch?", Path: "docs/notes.txt", Line: 2, Kind: forge.DiscussionCode, Resolvable: true},
		{ID: "t2", CommentID: "2", Author: "rev", Body: "old text mattered", Path: "main.go", Line: 2, OldSide: true, Kind: forge.DiscussionCode, Resolvable: true},
		{ID: "t3", CommentID: "3", Author: "rev", Body: "long settled", Path: "main.go", Line: 3, Kind: forge.DiscussionCode, Resolvable: true, Resolved: true},
		{ID: "t4", CommentID: "4", Author: "rev", Body: "of an older version", Path: "main.go", Line: 1, Kind: forge.DiscussionCode, Outdated: true, Resolvable: true},
	}}
	cr.detailLoading = false
	cr.tab = 2
	for range 4 {
		h.refresh()
	}
	return h, session
}

func threadLines(state *editor.DiffState) map[string]editor.DiffAnnotation {
	notes := map[string]editor.DiffAnnotation{}
	for _, note := range state.Annotations {
		if key, ok := note.Key.(requestThreadNote); ok {
			notes[key.id] = note
		}
	}
	return notes
}

// Discussions are drawn in the diff, each under the line it is about.
func TestDiscussionsShowUnderTheirLines(t *testing.T) {
	h, _ := threadedChanges(t)
	cr := &h.app.changeRequests
	notes := threadLines(cr.diffState)
	if note, ok := notes["t1"]; len(notes) != 1 || !ok || note.Side != editor.DiffNew || note.Line != 1 {
		t.Fatalf("notes.txt has %+v", notes)
	}
	if !h.reads("why from branch?") {
		t.Fatalf("the discussion is not drawn: %q", h.texts())
	}
	if measured := cr.threadHeights["t1"]; measured <= 0 || notes["t1"].Height != measured {
		t.Errorf("room = %v, needs %v", notes["t1"].Height, measured)
	}

	// Stepping crosses files, and leaves out what is settled or outdated.
	h.app.stepThread(1)
	if cr.threadAt != "t1" {
		t.Fatalf("first step went to %q", cr.threadAt)
	}
	h.app.stepThread(1)
	for range 6 {
		h.refresh()
	}
	notes = threadLines(cr.diffState)
	if cr.threadAt != "t2" || cr.expandedFile != "main.go" || len(notes) != 2 || notes["t2"].Side != editor.DiffOld || notes["t2"].Line != 1 {
		t.Fatalf("second step: at %q in %q with %+v", cr.threadAt, cr.expandedFile, notes)
	}
	if cr.threadReveal != "" {
		t.Error("the discussion was never scrolled to")
	}
	h.app.stepThread(1)
	if cr.threadAt != "t1" {
		t.Errorf("the last open discussion does not lead to the first, but to %q", cr.threadAt)
	}
}

// The changed files are grouped by folder, and a folder folds.
func TestChangedFilesAreATree(t *testing.T) {
	h, _ := threadedChanges(t)
	if !h.app.fileTreeMode {
		h.app.fileTreeMode = true
		h.refresh()
		h.refresh()
	}
	if !h.tester.HasText("docs") || !h.tester.HasText("notes.txt") {
		t.Fatalf("no folder: %q", h.texts())
	}
	h.app.toggleFileTreeDirectory(fileTreeRequestScope, "docs")
	h.refresh()
	h.refresh()
	if err := h.tester.Click("docs/other.txt"); err == nil {
		t.Error("a folded folder still lists its files")
	}
	if err := h.tester.Click("main.go"); err != nil {
		t.Fatal(err)
	}
	if h.app.changeRequests.expandedFile != "main.go" {
		t.Errorf("chosen = %q", h.app.changeRequests.expandedFile)
	}
}

// A comment shows before the server has it, and goes back to its box if the
// server refuses it.
func TestCommentShowsAtOnceAndComesBackWhenRefused(t *testing.T) {
	h, session := actionTestApp(t)
	cr := &h.app.changeRequests
	held := heldPostSession{session, make(chan error, 1)}
	h.app.session = held
	before := cr.detail
	cr.commentDraft = "at once"
	h.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: "at once"})
	if n := len(cr.detail.Discussions); n != 1 || cr.detail.Discussions[0].ID != pendingComment || cr.commentDraft != "" {
		t.Fatalf("not shown at once: %+v, draft %q", cr.detail.Discussions, cr.commentDraft)
	}
	h.refresh()
	cr.commentDraft = "next"
	held.release <- errors.New("HTTP 500: no luck")
	h.waitFor(t, "the refusal", func() bool { return !cr.mutationBusy })
	if cr.detail != before || cr.commentDraft != "at once\n\nnext" {
		t.Fatalf("after the refusal: %d discussions, draft %q", len(cr.detail.Discussions), cr.commentDraft)
	}
}

// What is typed on one thread or line waits there while another is open.
func TestUnsentRepliesWaitInTheirThreads(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	cr.openReply("a")
	cr.replyDraft = "for a"
	cr.openReply("b")
	if cr.replyDraft != "" {
		t.Fatalf("b shows %q", cr.replyDraft)
	}
	cr.replyDraft = "for b"
	cr.openReply("a")
	if cr.replyDraft != "for a" {
		t.Fatalf("a shows %q", cr.replyDraft)
	}
	one, two := &forge.LineTarget{Path: "x", NewLine: 1}, &forge.LineTarget{Path: "x", NewLine: 2}
	cr.openLine(one, editor.DiffNew)
	cr.lineDraft = "line one"
	cr.openLine(two, editor.DiffNew)
	cr.openLine(one, editor.DiffNew)
	if cr.lineDraft != "line one" {
		t.Errorf("line one shows %q", cr.lineDraft)
	}
}

// Coming back to the page reads the request again; what is being written stays
// where it is, with a notice in place of the new content.
func TestReturningReadsTheRequestAgain(t *testing.T) {
	for _, writing := range []bool{false, true} {
		h, _ := actionTestApp(t)
		cr := &h.app.changeRequests
		stale := *cr.detail
		stale.Description = "before"
		cr.detail = &stale
		if writing {
			cr.commentDraft = "half a thought"
		}
		cr.checkedAt = time.Time{}
		h.app.checkHostingPage(true)
		if cr.loading || cr.detailLoading {
			t.Fatal("a quiet reading shows itself")
		}
		h.waitFor(t, "the reading", func() bool { return !cr.checking })
		h.refresh()
		if writing {
			if cr.detail.Description != "before" || cr.news == nil || !h.tester.HasText("There is new activity on this request") {
				t.Fatalf("no notice while writing: %q", h.texts())
			}
			if err := h.tester.Click("Show new content"); err != nil {
				t.Fatal(err)
			}
		}
		if cr.detail.Description != "Details" || cr.news != nil {
			t.Fatalf("writing %v: description %q, news %v", writing, cr.detail.Description, cr.news != nil)
		}
		if writing && cr.commentDraft != "half a thought" {
			t.Errorf("draft = %q", cr.commentDraft)
		}
	}
}

func TestMergeListingKeepsLaterPages(t *testing.T) {
	at := func(n, minute int) forge.ChangeRequest {
		return forge.ChangeRequest{Provider: forge.GitHub, Number: n, UpdatedAt: time.Unix(int64(minute*60), 0)}
	}
	numbers := func(items []forge.ChangeRequest) (out []int) {
		for _, item := range items {
			out = append(out, item.Number)
		}
		return out
	}
	current := []forge.ChangeRequest{at(4, 40), at(3, 30), at(2, 20), at(1, 10)}
	// 3 was closed, and 1 just changed.
	first := []forge.ChangeRequest{at(1, 50), at(4, 40), at(2, 20)}
	if got := numbers(mergeListing(append(current, at(0, 5)), first, 2, true)); !slices.Equal(got, []int{1, 4, 2, 0}) {
		t.Errorf("merged = %v", got)
	}
	if got := numbers(mergeListing(current, first[:1], 1, true)); !slices.Equal(got, []int{1}) {
		t.Errorf("one page = %v", got)
	}
}

func issueWithText(t *testing.T) (*harness, *issueSession) {
	h, session := openIssuesHarness(t)
	h.app.issues.comment = "kept"
	return h, session
}

// An issue read again while a comment is being written does not take it away.
func TestReturningToAnIssueKeepsTheDraft(t *testing.T) {
	h, _ := issueWithText(t)
	st := &h.app.issues
	stale := *st.detail
	stale.Issue.Body, stale.Comments = "an older text", nil
	st.detail, st.checkedAt = &stale, time.Time{}
	h.app.checkHostingPage(true)
	h.waitFor(t, "the reading", func() bool { return !st.checking })
	h.refresh()
	if st.comment != "kept" || st.news == nil || !h.tester.HasText("There is new activity on this issue") {
		t.Fatalf("draft %q, news %v", st.comment, st.news != nil)
	}
}

func TestHTMLCommentsAreNotShown(t *testing.T) {
	for in, want := range map[string]string{
		"<!-- bot -->\nThanks":     "Thanks",
		"a <!-- x --> b<!-- y -->": "a  b",
		"`<!-- shown -->`":         "`<!-- shown -->`",
		"<!-- never closed":        "<!-- never closed",
	} {
		if got := withoutHTMLComments(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	if got := eventLink.ReplaceAllString("started session [138](https://x.test/a) by @b", "$1"); got != "started session 138 by @b" {
		t.Errorf("event = %q", got)
	}
}
