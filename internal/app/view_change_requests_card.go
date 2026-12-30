package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The merge card, laid out as GitLab's: whether the request can be merged, each
// thing in the way with its way out, then the buttons that change the request.
// Nothing is said until what it rests on has been read, so it never shows the
// state from before the last change.

// mergeBlocker is one thing in the way of a merge.
type mergeBlocker struct {
	text   string
	action string // the button that clears it, if the app can
	run    func()
}

// requestCardReading says the card's facts are being read or changed.
func (a *app) requestCardReading() bool {
	cr := &a.changeRequests
	if cr.quiet && cr.standing != nil {
		return cr.detailLoading
	}
	return cr.detailLoading || cr.detailRereading || cr.standingPending || cr.mutationBusy
}

func (a *app) mergeBlockers(item forge.ChangeRequest) (blockers []mergeBlocker, checking bool) {
	merge, canMerge := a.requestOffer(forge.ActionMerge)
	if _, ready := a.requestOffer(forge.ActionReady); ready && item.Draft {
		blockers = append(blockers, mergeBlocker{tr("The request must not be a draft."), "Mark as ready",
			func() { a.confirmReadyRequest(item) }})
	}
	conflicts, behind := false, false
	if a.requestHasUpdateNotice(item) {
		conflicts, behind = requestNeedsUpdate(a.changeRequests.detail.MergeStatus)
		blocker := mergeBlocker{text: tr("This request is behind its target branch.")}
		if conflicts {
			blocker.text = tr("This request has conflicts with its target branch.")
		}
		if offer, ok := a.requestOffer(forge.ActionUpdateBranch); ok && offer.Blocked == "" && !conflicts {
			blocker.action, blocker.run = "Update branch", func() { a.confirmUpdateOnServer(item) }
		} else if a.canMutateGitWorkspace() && a.requestRemoteName() != "" {
			blocker.action, blocker.run = "Update branch", func() { a.confirmUpdateRequestBranch(item, a.requestRemoteName()) }
		}
		blockers = append(blockers, blocker)
	}
	if !canMerge {
		return blockers, false
	}
	switch merge.Blocked {
	case "":
	case forge.BlockedChecking:
		checking = true
	default:
		said := merge.Blocked == forge.BlockedDraft && item.Draft && len(blockers) > 0 ||
			merge.Blocked == forge.BlockedConflicts && conflicts || merge.Blocked == forge.BlockedBehind && behind
		if !said {
			blocker := mergeBlocker{text: tr(merge.Blocked)}
			if offer, ok := a.requestOffer(forge.ActionUpdateBranch); ok && offer.Blocked == "" && merge.Blocked == forge.BlockedBehind {
				blocker.action, blocker.run = "Update branch", func() { a.confirmUpdateOnServer(item) }
			}
			blockers = append(blockers, blocker)
		}
	}
	return blockers, checking
}

// requestAccessHint says what the credentials lack, or that the repository is
// archived, when that alone is why the request cannot be written to. It is
// empty otherwise.
func (a *app) requestAccessHint(item forge.ChangeRequest) string {
	if !forge.CanWrite(item.Provider) || !a.canWriteToHost() {
		return ""
	}
	return a.changeRequests.readOnlyReason()
}

// requestCardShown says there is something for the card to say.
func (a *app) requestCardShown(item forge.ChangeRequest) bool {
	cr := &a.changeRequests
	reading, writable := a.requestCardReading(), !a.requestReadOnly()
	if writable && cr.standingErr != "" && !reading {
		return true
	}
	open := item.State == forge.StateOpen
	_, canReopen := a.requestOffer(forge.ActionReopen)
	switch {
	case item.State == forge.StateMerged, reading && !writable:
		return false
	case reading:
		return true
	case !open:
		return writable && canReopen
	case writable:
		return true
	}
	blockers, _ := a.mergeBlockers(item)
	return len(blockers) > 0
}

// changeRequestCard is what can be done to the request, under its header.
func (a *app) changeRequestCard(item forge.ChangeRequest) {
	muted := s.TextColor(s.Palette.TextMuted)
	cr := &a.changeRequests
	writable := !a.requestReadOnly()
	if writable && cr.standingErr != "" && !a.requestCardReading() {
		ui.Text(trf("Actions are unavailable: %s", cr.standingErr)).Style(muted, smallText(1))
		writable = false
	}
	reading := a.requestCardReading()
	// Read only, there is nothing to wait for a card about.
	if reading && !writable {
		return
	}
	open := item.State == forge.StateOpen
	_, canReopen := a.requestOffer(forge.ActionReopen)
	if !open && !(writable && canReopen) && !reading {
		return
	}
	// A merged request has nothing to say or do.
	if item.State == forge.StateMerged {
		return
	}
	var blockers []mergeBlocker
	checking := false
	if open && !reading {
		blockers, checking = a.mergeBlockers(item)
	}
	_, canMerge := a.requestOffer(forge.ActionMerge)
	canMerge = canMerge && writable
	// Without a way to merge and nothing in the way, there is no card to draw.
	if !writable && len(blockers) == 0 {
		return
	}

	section := s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(10, 14))
	divider := func() { ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border)) }
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
		ui.Row().Style(section, s.MinHeight(48)).Children(func() {
			switch {
			case reading:
				message := tr("Checking if the request can be merged…")
				if cr.mutationBusy {
					message = tr("Applying the change…")
				}
				ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr("Working"))
				ui.Text(message).Style(s.FontWeight(s.Bold))
			case !open:
				mergeMark(s.Palette.TextMuted)
				ui.Text(tr("The request is closed.")).Style(s.FontWeight(s.Bold))
			case a.requestAutoMerging():
				ui.Icon(historyIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Accent))
				ui.Text(tr("The server merges this by itself once the required checks pass.")).Style(s.FontWeight(s.Bold))
			case len(blockers) > 0:
				mergeMark(s.Palette.Danger)
				ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
					ui.Text(tr("Merge blocked:")).Style(s.FontWeight(s.Bold))
					if len(blockers) == 1 {
						ui.Text(tr("1 check failed"))
					} else {
						ui.Text(trf("%d checks failed", len(blockers)))
					}
				})
			case checking:
				ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr("Working"))
				ui.Text(tr(forge.BlockedChecking)).Style(s.FontWeight(s.Bold))
			case canMerge:
				ui.Icon(checkCircleIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Success))
				ui.Text(tr("Ready to merge!")).Style(s.FontWeight(s.Bold))
			default:
				mergeMark(s.Palette.TextMuted)
				ui.Text(tr("You cannot merge this request.")).Style(s.FontWeight(s.Bold))
			}
		})
		if reading {
			return
		}
		for _, blocker := range blockers {
			divider()
			ui.Row().Style(section, s.Padding(7, 14, 7, 18), s.Background(s.Palette.Surface)).Children(func() {
				mergeMark(s.Palette.Danger)
				ui.Text(blocker.text).Style(s.Grow(1), s.MinWidth(0))
				if blocker.action == "" {
					return
				}
				navButton(tr(blocker.action)).
					Disabled(liveBool(func() bool { return a.actionBusy || a.changeRequests.mutationBusy })).
					OnClick(handler(blocker.run))
			})
		}
		if writable {
			if verdict := a.ownVerdict(); verdict != "" {
				divider()
				ui.Row().Style(section, s.Padding(7, 14, 7, 18), s.Background(s.Palette.Surface)).Children(func() { a.ownVerdictLine(item, verdict) })
			}
			divider()
			ui.Row().Style(section, s.Wrap(true), s.Gap(8), s.Background(s.Palette.Surface)).Children(func() {
				a.changeRequestActions(item)
			})
		}
	})
}

// ownVerdict is what the reader's own review of the request says now, or "".
func (a *app) ownVerdict() forge.Verdict {
	if standing := a.changeRequests.standing; standing != nil && !a.requestReadOnly() &&
		(standing.Verdict == forge.VerdictApprove || standing.Verdict == forge.VerdictChanges) {
		return standing.Verdict
	}
	return ""
}

func (a *app) ownVerdictLine(item forge.ChangeRequest, verdict forge.Verdict) {
	icon, color, says := checkCircleIcon, s.Palette.Success, "You approved this."
	if verdict == forge.VerdictChanges {
		icon, color, says = revertIcon, s.Palette.Warning, "You asked for changes."
	}
	ui.Icon(icon).Style(s.FontSize(18), s.NoShrink(true), s.TextColor(color))
	ui.Text(tr(says)).Style(s.Grow(1), s.MinWidth(0))
	if offer, ok := a.requestOffer(forge.ActionWithdraw); ok {
		button := navButton(tr("Take back")).
			Disabled(liveBool(func() bool { return a.changeRequests.mutationBusy || offer.Blocked != "" })).
			OnClick(handler(func() { a.confirmWithdrawVerdict(item) }))
		if offer.Blocked != "" {
			button.Tooltip(tr(offer.Blocked))
		}
	}
}

// mergeMark is the round stop sign beside a thing in the way.
func mergeMark(color s.Color) {
	ui.Row().Style(s.Width(18), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		cornerRadius(9), s.Background(color)).Children(func() {
		ui.Box().Style(s.Width(8), s.Height(2), s.Background(s.Palette.AccentText))
	})
}
