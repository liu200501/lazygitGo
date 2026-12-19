package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

import ()

func (a *app) agentIntegrationSelectionCount() int {
	count := 0
	for _, task := range a.agentIntegration.ordered {
		if selected := a.agentIntegration.selected[task.ID]; selected != nil && *selected {
			count++
		}
	}
	return count
}

func (a *app) agentIntegrationModal() {
	state := &a.agentIntegration
	a.repositoryFormModal(&state.open, 900, "Agent integration dry run",
		"Explicit captured-SHA merges in a detached worktree. Integration success never means task readiness.", worktreesIcon, func() {
			muted := s.TextColor(s.Palette.TextMuted)
			ui.Text(tr("DRY RUN · No push, foreground checkout, task worktree, task status, or durable BaseCommit is changed. Dependencies must be selected explicitly; archived tasks are not offered.")).
				Style(s.TextColor(s.Palette.Warning)).Selectable()
			working := func(shown func() bool, message string) {
				ui.Show(live(shown), func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Spinner()
						ui.Text(tr(message)).Style(muted)
					})
				})
			}
			working(func() bool { return state.running }, "Capturing exact task HEADs and merging only those immutable SHAs…")
			working(func() bool { return state.cleaning }, "Removing only the confirmed isolated worktree…")
			shown := live(func() string {
				return fmt.Sprintf("%v %v %q %+v %+v %+v %q %v %v %q %v %v", state.completed, state.ordered, state.baseCommit,
					state.captured, state.exclusions, state.steps, state.err, state.stopped, state.succeeded,
					state.worktreePath, state.worktreeCreated, state.cleanupDone)
			})
			ui.ScrollView().Style(s.MaxHeight(480), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(shown, func(string) { a.agentIntegrationResults() })
				})
			})
			ui.DynamicOn(shown, func(string) { a.agentIntegrationOutcome() })
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Show(live(func() bool { return !state.completed }), func() {
					navPrimaryButton(tr("Review dry-run confirmation")).
						Disabled(live(func() bool { return state.running || state.cleaning || a.agentIntegrationSelectionCount() == 0 })).
						OnClick(handler(a.beginAgentIntegrationDryRun))
				})
				ui.Show(live(func() bool { return state.worktreeCreated }), func() {
					navButton(tr("Force remove isolated worktree")).
						Disabled(live(func() bool { return state.running || state.cleaning })).
						OnClick(handler(a.confirmAgentIntegrationCleanup))
				})
			})
		})
}

func (a *app) agentIntegrationResults() {
	state := &a.agentIntegration
	muted := s.TextColor(s.Palette.TextMuted)
	warning := s.TextColor(s.Palette.Warning)
	bold := s.FontWeight(s.Bold)
	text := func(value string, attrs ...s.Attr) { ui.Text(value).Style(attrs...).Selectable() }
	group := func(content func()) { ui.Column().Style(s.Gap(2)).Children(content) }
	if !state.completed {
		ui.Text(tr("Selected active tasks · dependency-first order")).Style(bold)
		busy := live(func() bool { return state.running || state.cleaning })
		for index, task := range state.ordered {
			selected := state.selected[task.ID]
			if selected == nil {
				continue
			}
			group(func() {
				recordedInput(ui.Checkbox(bind(selected), fmt.Sprintf("%d. %s · %s", index+1, task.Title, agentShortHash(task.ID)))).Disabled(busy)
				text(tr("Worktree: ")+task.WorktreePath, smallText(1), muted)
				text(tr("Recorded BaseCommit: ")+task.BaseCommit, smallText(1), muted)
			})
		}
	}
	if state.baseCommit != "" {
		text(tr("Immutable integration BASE SHA: ")+state.baseCommit, bold)
	}
	if len(state.captured) > 0 {
		ui.Text(tr("Exact task captures · branch names are never merged")).Style(bold)
		for _, captured := range state.captured {
			color := muted
			if captured.DirtySummary != "" {
				color = warning
			}
			group(func() {
				text(captured.Task.Title+" · "+agentShortHash(captured.Task.ID), bold)
				text("CAPTURED_HEAD "+captured.CapturedHead, s.TextColor(s.Palette.Accent))
				text("BaseCommit "+captured.Task.BaseCommit, color)
				text(tr("Worktree: ")+captured.Task.WorktreePath, color)
				if captured.DirtySummary != "" {
					text(tr("EXCLUDED · ")+captured.DirtySummary, warning)
				}
			})
		}
	}
	if len(state.exclusions) > 0 {
		ui.Text(tr("NON-CLEAN SELECTION · excluded or unavailable tasks")).Style(warning, bold)
		for _, exclusion := range state.exclusions {
			text(exclusion.Title+" · "+exclusion.Reason, warning)
		}
	}
	if len(state.steps) > 0 {
		ui.Text(tr("Per-step integration results")).Style(bold)
		for index, step := range state.steps {
			label, color := tr("Merged"), s.Palette.Success
			switch step.Status {
			case agentIntegrationStopped:
				label, color = tr("STOPPED · conflict or error"), s.Palette.Danger
			case agentIntegrationNotRun:
				label, color = tr("Not run"), s.Palette.TextMuted
			}
			tint := s.TextColor(color)
			group(func() {
				text(fmt.Sprintf("%d. %s · %s", index+1, step.Title, label), tint, bold)
				text("CAPTURED_HEAD "+step.CapturedHead, tint)
				if step.Detail != "" {
					text(step.Detail, tint)
				}
			})
		}
	}
}

func (a *app) agentIntegrationOutcome() {
	state := &a.agentIntegration
	muted := s.TextColor(s.Palette.TextMuted)
	text := func(value string, attrs ...s.Attr) { ui.Text(value).Style(attrs...).Selectable() }
	if state.err != "" {
		color := s.Palette.Warning
		if state.stopped {
			color = s.Palette.Danger
		}
		text(state.err, s.TextColor(color))
	}
	if state.completed && state.succeeded {
		color := s.Palette.Success
		message := tr("Dry-run integration completed. This is only an integration result; tasks are not marked ready or done.")
		if len(state.exclusions) > 0 {
			color = s.Palette.Warning
			message = tr("Dry-run integration completed with NON-CLEAN exclusions. Review them; task readiness is unchanged.")
		}
		text(message, s.TextColor(color))
	}
	if state.completed && state.stopped {
		text(tr("Dry run stopped at the first merge conflict/error. Later tasks were not attempted; the isolated worktree is retained for inspection."),
			s.TextColor(s.Palette.Danger))
	}
	if state.worktreePath != "" {
		switch {
		case state.worktreeCreated:
			ui.Text(tr("Detached integration worktree · KEPT FOR INSPECTION")).Style(s.FontWeight(s.Bold))
		case state.cleanupDone:
			ui.Text(tr("Detached integration worktree · explicitly removed")).Style(muted)
		default:
			ui.Text(tr("Requested detached integration worktree path")).Style(muted)
		}
		text(state.worktreePath, s.TextColor(s.Palette.Accent))
	}
}
