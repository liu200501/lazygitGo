package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func shortOperationSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func operationProgress(state repository.OperationState) string {
	if state.Step > 0 && state.Total > 0 {
		return trf("Step %d of %d", state.Step, state.Total)
	}
	return ""
}

func operationTooltip(state repository.OperationState) string {
	var lines []string
	if len(state.FullRefs) > 0 {
		lines = append(lines, strings.Join(state.FullRefs, "\n"))
	}
	for _, item := range []struct {
		label string
		sha   string
	}{{"onto", state.OntoSHA}, {"orig", state.OrigSHA}, {"incoming", state.IncomingSHA}, {"stopped", state.StoppedSHA}} {
		if item.sha != "" {
			lines = append(lines, item.label+": "+item.sha)
		}
	}
	if state.HistoryPatch != nil {
		lines = append(lines,
			"history kind: "+string(state.HistoryPatch.Kind),
			"history step: "+string(state.HistoryPatch.Step),
			"source: "+state.HistoryPatch.SourceSHA,
			"destination: "+state.HistoryPatch.DestinationSHA,
			"patch digest: "+state.HistoryPatch.PatchDigest,
			"compensation digest: "+state.HistoryPatch.CompensationSHA)
	}
	return strings.Join(lines, "\n")
}

// operationControls keeps recovery actions with the operation context in the
// Changes pane. Continue and Abort retain the same preflight, fingerprint and
// confirmation paths they used in the repository header.
func (a *app) operationControls() {
	busy := live(func() bool { return a.actionBusy })
	conflicts := live(func() int { return conflictedFileCount(a.snapshot.Files) })
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(6),
		s.Wrap(true), s.Padding(0, 10, 8, 10)).Label(tr("Operation context")).Children(func() {
		ui.Show(live(func() bool { return a.operationCan(repository.OperationActionContinue) && !a.mergeInProgress() }), func() {
			iconTextButtonState("Continue", "Continue the interrupted operation", continueIcon, false,
				func() bool { return busy() || conflicts() > 0 }, func() {
					if !a.actionBusy && !hasConflictedFiles(a.snapshot.Files) {
						a.confirmContinueOperation()
					}
				}).Tooltip(func() string {
				if count := conflicts(); count > 0 {
					return trf("Resolve conflicts before continuing (%d remaining)", count)
				}
				return tr("Continue the interrupted operation")
			})
		})
		ui.Show(live(func() bool { return a.operationCan(repository.OperationActionSkip) }), func() {
			iconTextButtonState("Skip", "Skip the stopped step and continue the remaining operation", skipIcon, false,
				busy, a.confirmSkipOperation)
		})
		ui.Show(live(func() bool { return a.operationCan(repository.OperationActionAbort) }), func() {
			iconTextButtonState("Abort", "Abort the interrupted operation", abortIcon, false, busy, a.confirmAbortOperation)
		})
	})
}

// operationContextView is the compact recovery card above Changes. Every ref,
// SHA and count comes from Git's live operation metadata; no commit list or
// short branch name is used to fill in missing facts.
func (a *app) operationContextView() {
	card := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6)).Label(tr("Operation context"))
	size := card.Size()
	wide := func() bool { return size.Get().Width >= 360 }
	guided := live(func() bool {
		return normalizeConflictActionStyle(a.settings.ConflictActionStyle) == conflictActionStyleGuided
	})
	guidedDetail := func() bool { return guided() && !a.guidedOperationGuideHidden }
	card.Children(func() {
		ui.DynamicOn(live(func() *repository.OperationState { return a.snapshot.OperationState }), func(state *repository.OperationState) {
			if state == nil {
				return
			}
			tooltip := operationTooltip(*state)
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(s.Palette.Accent.Alpha(0.09)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.28)), cockpitRadius(0)).Tooltip(tooltip).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(10), s.Padding(8, 10)).Children(func() {
					ui.Icon(branchIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
							ui.Text(strings.ToUpper(string(state.Type))).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
							if progress := operationProgress(*state); progress != "" {
								ui.Show(func() bool { return !guidedDetail() }, func() { pillBadge(progress) })
							}
							if state.HistoryPatch != nil {
								pillBadge(tr("Custom Patch") + " · " + string(state.HistoryPatch.Step))
							}
							if state.Done > 0 {
								ui.Show(wide, func() {
									ui.Text(trf("%d completed", state.Done)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
								})
							}
						})
						a.operationDetails(state, tooltip, wide, guidedDetail)
					})
					if state.Type == repository.OperationTypeRebase || state.Type == repository.OperationTypePullRebase {
						iconButton("Back to Rebase TODO", "Return to the real rebase steps after resolving conflicts", rebaseIcon,
							nil, a.openRebaseWorkspace).Style(s.Width(30), s.Height(26))
					}
					ui.Show(live(a.hasRestorableFileRecovery), func() {
						rowIconButton(tr("Conflict recovery"), tr("Restore an original unresolved file and its index stages"), softResetIcon, a.openConflictRecovery)
					})
				})
				if state.AutostashHeld {
					ui.Text(tr("Uncommitted changes are set aside and will return when this operation finishes or is aborted.")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Padding(0, 10, 8, 10))
				}
				a.operationControls()
			})
		})
		ui.Show(guided, a.guidedOperationGuide)
	})
}

func (a *app) operationDetails(state *repository.OperationState, tooltip string, wide, guidedDetail func() bool) {
	context := strings.Join(state.FullRefs, " · ")
	if context == "" {
		context = shortOperationSHA(state.StoppedSHA)
		if context == "" {
			context = shortOperationSHA(state.OntoSHA)
		}
	}
	if context != "" {
		ui.Text(func() string {
			if wide() {
				return context
			}
			return strings.TrimPrefix(strings.TrimPrefix(context, "refs/heads/"), "refs/remotes/")
		}).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MinWidth(0),
			s.SingleLine(func() bool { return !guidedDetail() })).Tooltip(tooltip)
	}
	count := live(func() int { return conflictedFileCount(a.snapshot.Files) })
	ui.Show(func() bool { return count() > 0 && !guidedDetail() }, func() {
		ui.Text(func() string {
			n := count()
			return trf("%d file%s with conflicts", n, plural(n))
		}).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger), smallText(1))
		ui.Text(live(a.operationGuidance)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
}

// openConflictRecovery shows the newest conflict that can be restored.
func (a *app) openConflictRecovery() {
	a.openActivityRecovery()
	for _, record := range a.snapshot.FileRecoveries {
		if fileRecoveryCanRestore(record) && fileRecoveryHasUnresolved(record) {
			a.journalReveal = record.PreviewID()
			return
		}
	}
}
