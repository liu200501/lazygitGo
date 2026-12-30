package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// heldPostSession answers a post only once released, with the given failure.
type heldPostSession struct {
	*changeRequestListSession
	release chan error
}

func (s heldPostSession) RunHostingCommand(ctx context.Context, tool string, args []string) (string, error) {
	output, err := s.changeRequestListSession.RunHostingCommand(ctx, tool, args)
	if slices.Contains(args, "POST") {
		if failure := <-s.release; failure != nil {
			return "", failure
		}
	}
	return output, err
}

func twoRequestsApp(t *testing.T) (*harness, *changeRequestListSession, func(row int)) {
	t.Helper()
	h, session := actionTestApp(t)
	cr := &h.app.changeRequests
	other := cr.items[0]
	other.Number, other.Title = 43, "Another one"
	cr.items = append(slices.Clone(cr.items), other)
	return h, session, func(row int) {
		cr.selected = row
		h.app.loadSelectedChangeRequestDetail(false)
		h.waitFor(t, "the request", func() bool { return !cr.detailLoading })
		h.refresh()
	}
}

func TestDraftsStayWithTheirRequest(t *testing.T) {
	h, _, choose := twoRequestsApp(t)
	cr := &h.app.changeRequests
	target := &forge.LineTarget{Path: "a.go", NewLine: 1, HeadSHA: "head-of-42"}
	cr.commentDraft, cr.replyFor, cr.replyDraft = "meant for 42", "9", "answer"
	cr.lineTarget, cr.lineDraft = target, "on a line"

	choose(1)
	if cr.commentDraft != "" || cr.replyFor != "" || cr.replyDraft != "" || cr.lineTarget != nil || cr.lineDraft != "" {
		t.Fatalf("drafts of 42 show on 43: %+v", cr.draftsOf(cr.draftFor))
	}
	cr.commentDraft = "meant for 43"
	choose(0)
	if cr.commentDraft != "meant for 42" || cr.replyDraft != "answer" || cr.lineTarget != target || cr.lineDraft != "on a line" {
		t.Fatalf("drafts of 42 were lost: %+v", cr.draftsOf(cr.draftFor))
	}
	choose(1)
	if cr.commentDraft != "meant for 43" {
		t.Fatalf("draft of 43 = %q", cr.commentDraft)
	}
}

func TestPostFinishingAfterLeavingItsRequest(t *testing.T) {
	for _, failure := range []error{nil, errors.New("HTTP 500: no luck")} {
		h, session, choose := twoRequestsApp(t)
		cr := &h.app.changeRequests
		held := heldPostSession{session, make(chan error, 1)}
		h.app.session = held
		cr.commentDraft = "meant for 42"
		h.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: cr.commentDraft})
		choose(1)
		cr.commentDraft = "meant for 43"
		h.app.pendingToasts = nil
		held.release <- failure
		h.waitFor(t, "the post", func() bool { return !cr.mutationBusy })

		if cr.commentDraft != "meant for 43" || cr.mutationErr != "" {
			t.Errorf("43 was touched: draft %q, error %q", cr.commentDraft, cr.mutationErr)
		}
		left := cr.draftsOf("github:42")
		if failure == nil && left.comment != "" {
			t.Errorf("the posted text is still a draft: %q", left.comment)
		}
		if failure != nil {
			if left.comment != "meant for 42" || !strings.Contains(left.err, "no luck") {
				t.Errorf("after a failure 42 holds %+v", left)
			}
			if !h.tester.HasText("The request was not changed") {
				h.refresh()
				if !h.tester.HasText("The request was not changed") {
					t.Errorf("the failure was not said: %q", h.texts())
				}
			}
		}
	}
}

func TestIssueDraftsStayWithTheirIssue(t *testing.T) {
	h, _ := openIssuesHarness(t)
	st := &h.app.issues
	first := st.selected
	st.comment = "for the first"
	h.app.chooseIssueRow(first + 1)
	if st.comment != "" {
		t.Fatalf("the draft followed to the other issue: %q", st.comment)
	}
	h.app.chooseIssueRow(first)
	if st.comment != "for the first" {
		t.Fatalf("the draft was lost: %q", st.comment)
	}
	h.app.refreshIssues()
	h.waitFor(t, "the reload", func() bool { return !st.loading && !st.reading })
	if st.comment != "for the first" {
		t.Fatalf("a refresh lost the draft: %q", st.comment)
	}
}
