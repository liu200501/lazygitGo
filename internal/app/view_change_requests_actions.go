package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// A server works out whether a request can merge after it changes; these many
// more reads are made while it says it is still checking.
const changeRequestCheckingReads = 3

var changeRequestCheckingPause = 2 * time.Second

// loadChangeRequestStanding reads what can be done to a request. It is never
// cached: whether it can merge changes with every push and check.
func (a *app) loadChangeRequestStanding(item forge.ChangeRequest, client forge.Client, keep bool) {
	cr := &a.changeRequests
	cr.standingPending = false
	// The answer for the request being read again replaces the one held.
	if !keep {
		cr.standing, cr.standingErr = nil, ""
	}
	if !forge.CanWrite(item.Provider) || cr.readOnly != "" || !a.canWriteToHost() {
		return
	}
	cr.standingPending = true
	token, generation := cr.detailToken, a.generation
	ctx := a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		for read := 0; ; read++ {
			standing, err := client.Standing(ctx, item)
			if ctx.Err() != nil {
				return
			}
			current := make(chan bool, 1)
			a.updateChanged(func() bool {
				ok := token == a.changeRequests.detailToken && generation == a.generation
				current <- ok
				if !ok {
					return false
				}
				a.changeRequests.standingPending = false
				if err != nil {
					a.changeRequests.standingErr = safeError(forge.Explain(err))
				} else {
					a.changeRequests.standing, a.changeRequests.standingErr = &standing, ""
					if standing.Viewer != "" {
						a.changeRequests.viewer, a.changeRequests.viewerAvatar = standing.Viewer, standing.ViewerAvatar
					}
				}
				return true
			})
			merge, _ := standing.Offer(forge.ActionMerge)
			if err != nil || merge.Blocked != forge.BlockedChecking || read >= changeRequestCheckingReads {
				return
			}
			select {
			case ok := <-current:
				if !ok {
					return
				}
			case <-ctx.Done():
				return
			}
			select {
			case <-time.After(changeRequestCheckingPause):
			case <-ctx.Done():
				return
			}
		}
	}()
}

// requestOffer is what the selected request's standing says about an action.
func (a *app) requestOffer(kind forge.ActionKind) (forge.Offer, bool) {
	if a.changeRequests.standing == nil || a.requestReadOnly() {
		return forge.Offer{}, false
	}
	return a.changeRequests.standing.Offer(kind)
}

// changeRequestActions is the card's row of buttons that change the request.
func (a *app) changeRequestActions(item forge.ChangeRequest) {
	merge, canMerge := a.requestOffer(forge.ActionMerge)
	approve, canApprove := a.requestOffer(forge.ActionApprove)
	_, canReady := a.requestOffer(forge.ActionReady)
	_, canDraft := a.requestOffer(forge.ActionDraft)
	_, canClose := a.requestOffer(forge.ActionClose)
	_, canReopen := a.requestOffer(forge.ActionReopen)
	_, canAuto := a.requestOffer(forge.ActionAutoMerge)
	_, canCancelAuto := a.requestOffer(forge.ActionCancelAutoMerge)
	update, canUpdate := a.requestOffer(forge.ActionUpdateBranch)
	busy := liveBool(func() bool { return a.changeRequests.mutationBusy })
	// Where nobody approves their own request, the button would never work.
	canApprove = canApprove && approve.Blocked != forge.BlockedOwnRequest
	if standing := a.changeRequests.standing; standing != nil && standing.Verdict == forge.VerdictApprove {
		// Some servers take it twice. The card says it was given already.
		canApprove = false
	}
	if canMerge {
		button := navPrimaryButton(tr("Merge…")).
			Disabled(liveBool(func() bool { return a.changeRequests.mutationBusy || merge.Blocked != "" })).
			OnClick(handler(func() { a.confirmMergeRequest(item) }))
		if merge.Blocked != "" {
			button.Tooltip(tr(merge.Blocked))
		}
	}
	if canAuto {
		navButton(tr("Auto-merge…")).Tooltip(tr("Have the server merge it once the required checks pass")).
			Disabled(busy).OnClick(handler(func() { a.confirmAutoMergeRequest(item) }))
	}
	if canCancelAuto {
		navButton(tr("Cancel auto-merge")).Tooltip(tr("Keep the server from merging the chosen request by itself")).
			Disabled(busy).OnClick(handler(func() { a.cancelAutoMergeRequest(item) }))
	}
	if canApprove && approve.Blocked != forge.BlockedApproved {
		button := navButton(tr("Approve")).
			Disabled(liveBool(func() bool { return a.changeRequests.mutationBusy || approve.Blocked != "" })).
			OnClick(handler(a.approveRequest))
		if approve.Blocked != "" {
			button.Tooltip(tr(approve.Blocked))
		}
	}
	if len(a.reviewVerdicts()) > 0 {
		navButton(tr("Review…")).Tooltip(tr("Comment, approve or ask for changes, and send the comments that wait")).
			Disabled(busy).OnClick(handler(func() { a.openReview("") }))
	}
	if canReopen {
		navButton(tr("Reopen request")).OnClick(handler(func() { a.confirmReopenRequest(item) }))
	}
	ui.Spacer()
	// Behind a target that asks for nothing, the way to catch up is an extra.
	if canUpdate && update.Blocked == "" && !a.updateInTheWay(item) {
		navButton(tr("Update branch")).Tooltip(tr("Bring the source branch up to date with its target, on the server")).
			Disabled(busy).OnClick(handler(func() { a.confirmUpdateOnServer(item) }))
	}
	// A draft's way to ready is beside the check that says it is one.
	if canReady && !item.Draft {
		navButton(tr("Ready for review")).OnClick(handler(func() { a.confirmReadyRequest(item) }))
	}
	if canDraft {
		navButton(tr("Convert to draft")).OnClick(handler(func() { a.confirmDraftRequest(item) }))
	}
	if canClose {
		navButton(tr("Close request")).OnClick(handler(func() { a.confirmCloseRequest(item) }))
	}
}

// updateInTheWay says the merge waits for the source branch to catch up, which
// the card then says with the way to do it.
func (a *app) updateInTheWay(item forge.ChangeRequest) bool {
	merge, _ := a.requestOffer(forge.ActionMerge)
	return merge.Blocked == forge.BlockedBehind || a.requestHasUpdateNotice(item)
}

// confirmUpdateOnServer has the server bring the source branch up to date.
func (a *app) confirmUpdateOnServer(item forge.ChangeRequest) {
	standing, head := a.changeRequests.standing, a.requestHead()
	if standing == nil || len(standing.UpdateMethods) == 0 {
		return
	}
	methods, choice := slices.Clone(standing.UpdateMethods), 0
	detail := "The server does it, and your own files stay as they are. Pull the branch afterwards if you have it here."
	if len(methods) == 1 {
		detail = "The server merges the target into the branch, and your own files stay as they are. Pull the branch afterwards if you have it here."
		if methods[0] == forge.MergeRebase {
			detail = "The server replays the branch's commits onto the target, and your own files stay as they are. Whoever has the branch has to fetch it anew."
		}
	}
	request := confirmRequest{
		title:        "Update branch",
		flow:         &confirmFlow{lead: tr("Bringing"), source: item.SourceBranch, link: tr("up to date with"), target: item.TargetBranch},
		message:      item.Title,
		detail:       detail,
		confirmLabel: "Update",
		icon:         updateIcon,
		run: func() {
			a.beginChangeRequestAction(item, forge.Action{Kind: forge.ActionUpdateBranch, Method: methods[choice], ExpectedHead: head}, "Updated the branch")
		},
	}
	if len(methods) > 1 {
		request.choice, request.choiceChips = &choice, true
		for _, method := range methods {
			how := confirmChoice{"Merge", "Merge the target into the branch, which adds one commit to it"}
			if method == forge.MergeRebase {
				how = confirmChoice{"Rebase", "Replay the branch's commits onto the target. Whoever has the branch has to fetch it anew"}
			}
			request.choices = append(request.choices, how)
		}
	}
	a.askConfirm(request)
}

// confirmRequestState asks before a change of the request's own state.
func (a *app) confirmRequestState(item forge.ChangeRequest, title, detail string, kind forge.ActionKind, done string) {
	a.askConfirm(confirmRequest{
		title:        title,
		message:      requestNumberText(item) + " " + item.Title,
		detail:       detail,
		confirmLabel: title,
		run:          func() { a.beginChangeRequestAction(item, forge.Action{Kind: kind}, done) },
	})
}

func (a *app) confirmReopenRequest(item forge.ChangeRequest) {
	a.confirmRequestState(item, "Reopen request", "It is open for review and merging again.", forge.ActionReopen, "Reopened the request")
}

func (a *app) confirmDraftRequest(item forge.ChangeRequest) {
	a.confirmRequestState(item, "Convert to draft", "It cannot be merged until it is marked as ready again.", forge.ActionDraft, "Converted to draft")
}

func (a *app) approveRequest() {
	a.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationApprove, HeadSHA: a.requestHead()})
}

// confirmApproveRequest asks first, for the palette: unlike the button, its row
// does not stand beside the request it approves.
func (a *app) confirmApproveRequest(item forge.ChangeRequest) {
	key, head := changeRequestKey(item), a.requestHead()
	a.askConfirm(confirmRequest{
		title:        "Approve pull request",
		message:      requestNumberText(item) + " " + item.Title,
		detail:       "Your approval is posted to the server.",
		confirmLabel: "Approve",
		run: func() {
			// Only what was on screen when it was asked is approved.
			if now, ok := a.selectedChangeRequest(); ok && changeRequestKey(now) == key && a.requestHead() == head {
				a.approveRequest()
			}
		},
	})
}

func (a *app) confirmReadyRequest(item forge.ChangeRequest) {
	a.confirmRequestState(item, "Mark as ready", "Reviewers can merge it from then on.", forge.ActionReady, "Marked as ready for review")
}

// requestHead is the commit the reader is looking at: the loaded detail's,
// which the diff shows, else the standing's.
func (a *app) requestHead() string {
	if detail := a.changeRequests.detail; detail != nil && detail.HeadSHA != "" {
		return detail.HeadSHA
	}
	if standing := a.changeRequests.standing; standing != nil {
		return standing.Head
	}
	return ""
}

func (a *app) confirmCloseRequest(item forge.ChangeRequest) {
	a.askConfirm(confirmRequest{
		title:        "Close request",
		message:      requestNumberText(item) + " " + item.Title,
		detail:       "It is closed without merging. You can reopen it later.",
		confirmLabel: "Close request",
		destructive:  true,
		run: func() {
			a.beginChangeRequestAction(item, forge.Action{Kind: forge.ActionClose}, "Closed the request")
		},
	})
}

func mergeMethodChoice(method forge.MergeMethod, fastForward bool) confirmChoice {
	switch method {
	case forge.MergeSquash:
		return confirmChoice{"Squash", "Join the branch's commits into one commit on the target"}
	case forge.MergeRebase:
		return confirmChoice{"Rebase", "Replay the branch's commits onto the target, with no merge commit"}
	}
	if fastForward {
		return confirmChoice{"Fast-forward", "Move the target branch to these commits"}
	}
	return confirmChoice{"Merge commit", "Keep the branch's commits and join them with a merge commit"}
}

func (a *app) confirmMergeRequest(item forge.ChangeRequest) {
	a.confirmMergeRequestAs(item, forge.ActionMerge)
}

// confirmAutoMergeRequest asks how the server is to merge the request, once
// what it waits for is done.
func (a *app) confirmAutoMergeRequest(item forge.ChangeRequest) {
	a.confirmMergeRequestAs(item, forge.ActionAutoMerge)
}

func (a *app) cancelAutoMergeRequest(item forge.ChangeRequest) {
	a.beginChangeRequestAction(item, forge.Action{Kind: forge.ActionCancelAutoMerge}, "The request will not merge by itself any more")
}

// requestAutoMerging says the server is waiting to merge the chosen request.
func (a *app) requestAutoMerging() bool {
	standing := a.changeRequests.standing
	return standing != nil && standing.AutoMerging
}

func (a *app) confirmMergeRequestAs(item forge.ChangeRequest, kind forge.ActionKind) {
	standing := a.changeRequests.standing
	head := a.requestHead()
	if standing == nil || len(standing.Methods) == 0 || head == "" {
		return
	}
	methods := slices.Clone(standing.Methods)
	choice, message, remove := 0, "", standing.DeleteBranch
	choices := make([]confirmChoice, len(methods))
	for i, method := range methods {
		choices[i] = mergeMethodChoice(method, standing.FastForward)
	}
	// GitHub's waiting merge leaves the branch to the repository's own setting.
	canDelete := standing.CanDeleteBranch
	done := "Merged the request"
	if kind == forge.ActionAutoMerge {
		done = "The server will merge the request by itself"
		canDelete = canDelete && item.Provider != forge.GitHub
	}
	remove = remove && canDelete
	request := confirmRequest{
		title:        trf("Merge %s", changeRequestKind(item.Provider)+" "+requestNumberText(item)),
		message:      item.Title,
		flow:         &confirmFlow{lead: tr("Merging"), source: item.SourceBranch, link: tr("into"), target: item.TargetBranch},
		confirmLabel: "Merge",
		icon:         pullRequestIcon,
		multiline:    true,
		choice:       &choice,
		choices:      choices,
		choiceChips:  true,
		run: func() {
			a.beginChangeRequestAction(item, forge.Action{
				Kind: kind, Method: methods[choice], Message: message,
				DeleteBranch: remove, ExpectedHead: head,
			}, done)
		},
	}
	request.options = func() {
		textArea(bind(&message)).Placeholder(tr("Commit message (optional)")).Label(tr("Commit message (optional)")).
			Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(180))
		if canDelete {
			recordedInput(ui.Checkbox(bind(&remove), trf("Delete branch %s after merging", item.SourceBranch)))
		}
	}
	if kind == forge.ActionAutoMerge {
		request.title = trf("Auto-merge %s", changeRequestKind(item.Provider)+" "+requestNumberText(item))
		request.detail = "The server merges it as soon as the required checks pass. You can cancel until then."
		request.confirmLabel = "Auto-merge"
	}
	if standing.ServerMerges {
		request.flow, request.choice, request.choices, request.options = nil, nil, nil, nil
		request.multiline = false
		request.detail = "The server merges it by the project's submit type."
	}
	a.askConfirm(request)
}

// requestWrite is a change of a request as a whole: what is done, and what is
// said of it.
type requestWrite struct {
	kind forge.ActionKind
	run  func(ctx context.Context, client forge.Client) error
	// done and failed title the notice; failed has a usual one.
	done, failed string
	// quietFailure leaves telling of a failure to after.
	quietFailure bool
	// texts are sent with the files they name, which are uploaded first.
	texts []*string
	// update changes the request's row before it is read again.
	update func(*forge.ChangeRequest)
	// moved says the source branch gets commits on the server.
	moved bool
	after func(err error)
}

// beginChangeRequestAction changes a request's own state, then reads it again.
func (a *app) beginChangeRequestAction(item forge.ChangeRequest, action forge.Action, done string) {
	a.beginRequestWrite(item, requestWrite{
		kind: action.Kind, done: done, moved: action.Kind == forge.ActionUpdateBranch,
		run: func(ctx context.Context, client forge.Client) error { return client.Perform(ctx, item, action) },
	})
}

// beginRequestWrite changes a request, then reads it again. A failure is never
// retried: after a lost answer the server may have acted.
func (a *app) beginRequestWrite(item forge.ChangeRequest, write requestWrite) {
	cr := &a.changeRequests
	if a.session == nil || a.requestReadOnly() || cr.mutationBusy {
		return
	}
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		return
	}
	if write.failed == "" {
		write.failed = "The request was not changed"
	}
	cr.mutationToken++
	token, generation := cr.mutationToken, a.generation
	cr.mutationBusy, cr.mutationErr, cr.quiet = true, "", false
	client := forge.NewCLIClient(runner)
	page, uploader := a.changeRequestWorkContext(), a.uploader()
	subject := requestNumberText(item) + " " + item.Title
	go func() {
		defer a.recoverBackground()
		err := a.draftFiles.post(page, uploader, func(ctx context.Context) error { return write.run(ctx, client) }, write.texts...)
		a.updateChanged(func() bool {
			if token != a.changeRequests.mutationToken || generation != a.generation {
				return a.notifyLeftWrite(write.failed, subject, err)
			}
			a.changeRequests.mutationBusy = false
			kept, lost := errors.Is(err, forge.ErrBranchNotDeleted), forge.PostedWithoutFiles(err)
			switch {
			case kept:
				a.notify("error", "Merged, but the branch was not deleted", safeError(err))
			case lost:
				a.notify("error", "Posted, but its files were not added", safeError(err))
			case err == nil:
				a.notify("success", write.done, subject)
			case !write.quietFailure:
				a.notify("error", write.failed, safeError(err))
			}
			changed := err == nil || kept || lost
			if changed && (write.kind == forge.ActionMerge || write.moved && !item.CrossRepo) && a.canFetchAndTag() && len(a.snapshot.Remotes) > 0 {
				// A branch has moved on the server; the graph should show it.
				a.fetchRemotes()
			}
			a.showChangedRequest(item, write, changed)
			if write.after != nil {
				write.after(err)
			}
			return true
		})
	}()
}

// showChangedRequest updates the row in place, so the request stays on screen,
// and reads it again from the server.
func (a *app) showChangedRequest(item forge.ChangeRequest, write requestWrite, changed bool) {
	cr := &a.changeRequests
	key := changeRequestKey(item)
	row := slices.IndexFunc(cr.items, func(other forge.ChangeRequest) bool { return changeRequestKey(other) == key })
	a.forgetChangeRequests()
	if row >= 0 && changed {
		items := slices.Clone(cr.items)
		updated := &items[row]
		updated.UpdatedAt = time.Now()
		switch write.kind {
		case forge.ActionMerge:
			updated.State, updated.EndedAt = forge.StateMerged, updated.UpdatedAt
		case forge.ActionClose:
			updated.State, updated.EndedAt = forge.StateClosed, updated.UpdatedAt
		case forge.ActionReopen:
			updated.State, updated.EndedAt = forge.StateOpen, time.Time{}
		case forge.ActionReady, forge.ActionDraft:
			updated.Draft = write.kind == forge.ActionDraft
			// GitLab keeps the draft state in the title.
			updated.Title = strings.TrimPrefix(updated.Title, "Draft: ")
			if updated.Draft && updated.Provider == forge.GitLab {
				updated.Title = "Draft: " + updated.Title
			}
		}
		if write.update != nil {
			write.update(updated)
		}
		cr.items = items
		cr.countsKey = ""
		a.loadChangeRequestCounts(a.changeRequestQuery())
	}
	if selected, ok := a.selectedChangeRequest(); ok && changeRequestKey(selected) == key {
		a.loadChangeRequestDetail(selected, true)
	}
}

// withCreatedRequest puts a request just opened at the top of a listing that
// does not have it yet, and selects it.
func (a *app) withCreatedRequest(items []forge.ChangeRequest) []forge.ChangeRequest {
	cr := &a.changeRequests
	created := cr.created
	if created == nil || cr.filter != 0 || cr.search != "" || cr.filters.active() > 0 {
		return items
	}
	cr.created = nil
	key := changeRequestKey(*created)
	row := slices.IndexFunc(items, func(item forge.ChangeRequest) bool { return changeRequestKey(item) == key })
	if row < 0 {
		items, row = append([]forge.ChangeRequest{*created}, items...), 0
	}
	cr.selected = row
	return items
}
