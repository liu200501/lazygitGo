package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// refusingSession fails the hosting calls that name a text, once let go.
type refusingSession struct {
	*changeRequestListSession
	naming string
	err    error
	let    chan struct{}
}

func (s refusingSession) RunHostingCommand(ctx context.Context, tool string, args []string) (string, error) {
	if !strings.Contains(strings.Join(args, " "), s.naming) {
		return s.changeRequestListSession.RunHostingCommand(ctx, tool, args)
	}
	if s.let != nil {
		<-s.let
	}
	// A change goes on without its page, so nothing may have cancelled it.
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "", s.err
}

func (h *harness) toldOf(title, reason string) bool {
	return slices.ContainsFunc(h.app.pendingToasts, func(toast appToast) bool {
		return toast.title == title && strings.Contains(toast.description, reason)
	}) || h.tester.HasText(title)
}

func TestFailedMergeIsToldEvenAfterLeaving(t *testing.T) {
	for _, leave := range []bool{false, true} {
		h, session := actionTestApp(t)
		let := make(chan struct{})
		h.app.session = refusingSession{session, "/merge", errors.New("gh: Base branch was modified (HTTP 405)"), let}
		item, _ := h.app.selectedChangeRequest()
		h.app.beginChangeRequestAction(item, forge.Action{Kind: forge.ActionMerge, Method: forge.MergeSquash, ExpectedHead: "abc"}, "Merged the request")
		if leave {
			h.app.resetChangeRequests()
		}
		close(let)
		h.waitFor(t, "the notice", func() bool { return h.toldOf("The request was not changed", "Base branch was modified") })
	}
}

func TestFailedCommentIsToldAndKept(t *testing.T) {
	h, session := actionTestApp(t)
	h.app.session = refusingSession{session, "/comments", errors.New("gh: Validation Failed (HTTP 422)"), nil}
	h.app.changeRequests.commentDraft = "Hello"
	h.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: "Hello"})
	h.waitFor(t, "the notice", func() bool { return h.toldOf("The request was not changed", "Validation Failed") })
	if h.app.changeRequests.commentDraft != "Hello" || !strings.Contains(h.app.changeRequests.mutationErr, "Validation Failed") {
		t.Errorf("draft %q, page error %q", h.app.changeRequests.commentDraft, h.app.changeRequests.mutationErr)
	}
}

func TestUnreadChecksAreTold(t *testing.T) {
	h, _ := actionTestApp(t)
	item, _ := h.app.selectedChangeRequest()
	detail := *h.app.changeRequests.detail
	detail.Unread = []forge.UnreadPart{{Part: forge.PartChecks, Err: errors.New("gh: Bad Gateway (HTTP 502)")}}
	h.app.showRequestDetail(item, detail)
	h.app.notifyUnreadParts(item, detail)
	told := len(h.app.pendingToasts)
	h.app.notifyUnreadParts(item, detail)
	if told == 0 || len(h.app.pendingToasts) != told {
		t.Errorf("%d notices, then %d: want one", told, len(h.app.pendingToasts))
	}
	h.refresh()
	if !slices.ContainsFunc(h.texts(), func(text string) bool { return strings.Contains(text, "Checks: gh: Bad Gateway") }) {
		t.Errorf("the page does not say so: %q", h.texts())
	}
	hostedShot(t, "unread-checks", h.tester)
}

func TestForgeErrorsAreTranslated(t *testing.T) {
	before := currentLanguage
	currentLanguage = "zh-Hans"
	t.Cleanup(func() { currentLanguage = before })
	if got := safeError(forge.ErrNothingToWaitFor); got == forge.ErrNothingToWaitFor.Error() {
		t.Errorf("stays in English: %q", got)
	}
}

// The notice of a missing part goes once the part can be read, even where
// there turns out to be nothing in it.
func TestReadingAMissingPartIsAChange(t *testing.T) {
	missing := forge.Detail{Unread: []forge.UnreadPart{{Part: forge.PartChecks, Err: errors.New("HTTP 502")}}}
	if changed, conversation := requestDetailChanged(missing, forge.Detail{}); !changed || conversation {
		t.Errorf("changed %v, conversation %v", changed, conversation)
	}
	if changed, _ := requestDetailChanged(missing, missing); changed {
		t.Error("still missing counts as a change")
	}
}
