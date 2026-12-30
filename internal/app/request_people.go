package app

import (
	"context"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Who is asked to review a request, and what they have said.

// canChooseReviewers says the reviewers of the chosen request can be changed.
func (a *app) canChooseReviewers() bool {
	offer, ok := a.requestOffer(forge.ActionReviewers)
	return ok && offer.Blocked == "" && a.changeRequests.detail != nil
}

func reviewerReader(client forge.Client, request forge.ChangeRequest) func(context.Context, string) ([]pickItem, bool, error) {
	return func(ctx context.Context, text string) ([]pickItem, bool, error) {
		people, more, err := client.ReviewerCandidates(ctx, request, text)
		return personItems(people), more, err
	}
}

// reviewersPicker is what every choice of reviewers has in common.
func reviewersPicker(client forge.Client, request forge.ChangeRequest) pickerRequest {
	return pickerRequest{
		icon: personIcon, title: "Choose reviewers", search: "Search people", none: "Nobody found", save: "Save",
		read: reviewerReader(client, request),
	}
}

func (a *app) chooseReviewers() {
	cr := &a.changeRequests
	item, ok := a.selectedChangeRequest()
	runner, able := a.session.(forgeCommandSession)
	if !ok || !able || !a.canChooseReviewers() || cr.mutationBusy {
		return
	}
	// Those who have answered cannot be taken off everywhere, but can be asked
	// again, which is beside their name.
	var chosen []pickItem
	answered := false
	for _, reviewer := range cr.detail.Side.Reviewers {
		if reviewer.Requested {
			chosen = append(chosen, personItem(reviewer.Person))
		} else {
			answered = true
		}
	}
	request := reviewersPicker(forge.NewCLIClient(runner), item)
	request.subject, request.chosen = requestNumberText(item)+" "+item.Title, chosen
	if answered {
		request.hint = "Those who have already reviewed are asked again when you choose them."
	}
	request.done = func(_, added, removed []pickItem) {
		a.setReviewers(item, forge.ReviewerChange{Add: pickedPeople(added), Remove: pickedPeople(removed)}, "Changed the reviewers")
	}
	a.openPicker(request)
}

func (a *app) setReviewers(item forge.ChangeRequest, change forge.ReviewerChange, done string) {
	a.beginRequestWrite(item, requestWrite{
		kind: forge.ActionReviewers, done: done, failed: "The reviewers were not changed",
		run: func(ctx context.Context, client forge.Client) error { return client.SetReviewers(ctx, item, change) },
	})
}

// reviewerSection lists the reviewers with what they said, and changes them.
func (a *app) reviewerSection(detail forge.Detail) {
	muted := s.TextColor(s.Palette.TextMuted)
	side := detail.Side
	title := tr("Reviewers")
	if n := len(side.Reviewers); n > 0 {
		title = trf("%d reviewers", n)
	}
	panelSectionWith(title, false, func() {
		a.panelEditButton("Choose reviewers", a.canChooseReviewers, a.chooseReviewers)
	}, func() {
		if side.ApprovalsLeft == 0 {
			ui.Text(tr("All required approvals given")).Style(muted, smallText(1))
		} else if side.ApprovalsLeft > 0 {
			ui.Text(trf("%d more approvals needed", side.ApprovalsLeft)).Style(muted, smallText(1))
		}
		if len(side.Reviewers) == 0 {
			panelNone()
		}
		for _, r := range side.Reviewers {
			a.panelPerson(r.Person, func() { a.reviewerState(r) })
		}
	})
}

// reviewerState is the mark behind a reviewer's name, and the way to ask one
// who has answered again.
func (a *app) reviewerState(r forge.Reviewer) {
	if !r.Awaited && (r.Approved || r.ChangesRequested) {
		ui.Show(liveBool(func() bool { return a.canChooseReviewers() && !a.requestCommentMine(r.Username) }), func() {
			flatIconButton("Ask for another review", "Ask for another review", refreshIcon, 13, 3,
				func() bool { return a.changeRequests.mutationBusy }, func() {
					if item, ok := a.selectedChangeRequest(); ok {
						a.setReviewers(item, forge.ReviewerChange{Add: []forge.Person{r.Person}}, "Asked for another review")
					}
				})
		})
	}
	mark := func(icon *ui.SVG, color s.Color, says string) {
		ui.Icon(icon).Style(s.FontSize(15), s.NoShrink(true), s.TextColor(color)).Label(tr(says)).Tooltip(tr(says))
	}
	switch {
	case r.Approved && r.Awaited:
		mark(historyIcon, s.Palette.TextMuted, "Approved an earlier version, asked again")
	case r.Approved:
		mark(checkCircleIcon, s.Palette.Success, "Approved")
	case r.ChangesRequested && r.Awaited:
		mark(historyIcon, s.Palette.Warning, "Asked for changes, then asked again")
	case r.ChangesRequested:
		mark(revertIcon, s.Palette.Warning, "Changes requested")
	default:
		ui.Box().Style(s.Width(14), s.Height(14), cornerRadius(7), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted), s.NoShrink(true)).
			Label(tr("Not reviewed yet")).Tooltip(tr("Not reviewed yet"))
	}
}

// panelEditButton changes what a part of the panel lists.
func (a *app) panelEditButton(label string, able func() bool, run func()) {
	ui.Show(liveBool(able), func() {
		flatIconButton(label, label, editIcon, 13, 3, func() bool { return a.changeRequests.mutationBusy }, run)
	})
}
