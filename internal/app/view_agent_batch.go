package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

import ()

func agentBatchStatusLabel(status agentBatchResultStatus) string {
	switch status {
	case agentBatchQueued:
		return "Queued"
	case agentBatchRunning:
		return "Running"
	case agentBatchPassed:
		return "Passed"
	case agentBatchFailed:
		return "Failed"
	case agentBatchSkipped:
		return "Skipped"
	case agentBatchCurrent:
		return "Open"
	case agentBatchVisited:
		return "Visited"
	case agentBatchExcluded:
		return "Unavailable"
	default:
		return "Pending"
	}
}

func (a *app) agentBatchModal() {
	state := &a.agents.batch
	a.repositoryFormModal(&state.open, 860, "Coordinated tests and reviews",
		"Select explicit tasks. Test results and review visits remain independent and never imply readiness.", commandIcon, func() {
			ui.Text(tr("Nothing is selected by default. Queued tests use available terminal capacity; stopping the queue never kills a running process. Review queue visits are inspection only.")).
				Style(s.TextColor(s.Palette.TextMuted)).Selectable()
			pending := func() bool { return agentBatchHasPendingTests(state.tests) }
			ui.ScrollView().Style(s.MaxHeight(460), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(live(func() string {
						return fmt.Sprintf("%v %+v %+v", state.ordered, state.tests, state.reviews)
					}), func(string) { a.agentBatchResults() })
				})
			})
			none := live(func() bool { return pending() || len(state.ordered) == 0 })
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Show(live(pending), func() {
					navButton(tr("Stop queued tests")).OnClick(handler(a.stopQueuedAgentTests))
					navButton(tr("Try waiting tests")).OnClick(handler(a.pumpAgentTestBatch))
				})
				navButton(tr("Start review queue")).Disabled(none).OnClick(handler(a.startSelectedAgentReviews))
				navPrimaryButton(tr("Queue selected tests")).Disabled(none).OnClick(handler(a.queueSelectedAgentTests))
			})
		})
}

func (a *app) agentBatchResults() {
	state := &a.agents.batch
	muted := s.TextColor(s.Palette.TextMuted)
	pending := live(func() bool { return agentBatchHasPendingTests(state.tests) })
	heading := s.Of(s.FontWeight(s.Bold), s.Padding(6, 0, 0, 0))
	outcome := func(title string, status agentBatchResultStatus, detail string, color s.Color) {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(title+" · "+tr(agentBatchStatusLabel(status))).Style(s.TextColor(color), s.FontWeight(s.Bold))
			if detail != "" {
				ui.Text(detail).Style(s.TextColor(color)).Selectable()
			}
		})
	}
	ui.Text(tr("Explicit task selection")).Style(s.FontWeight(s.Bold))
	if len(state.ordered) == 0 {
		ui.Text(tr("No active agent tasks are available.")).Style(muted)
	}
	for _, task := range state.ordered {
		choice := state.selected[task.ID]
		if choice == nil {
			continue
		}
		ui.Column().Style(s.Gap(2)).Children(func() {
			recordedInput(ui.Checkbox(bind(choice), task.Title+" · "+agentShortHash(task.ID))).Disabled(pending)
			if task.Profile.TestCommand == "" {
				ui.Text(tr("No test command configured")).Style(smallText(1), s.TextColor(s.Palette.Warning))
			} else {
				ui.Text(task.Profile.TestCommand).Tooltip(task.Profile.TestCommand).Style(smallText(1), muted, s.SingleLine(true))
			}
		})
	}
	if len(state.tests) > 0 {
		ui.Text(tr("Independent test queue results")).Style(heading)
		for _, result := range state.tests {
			color := s.Palette.TextMuted
			switch result.Status {
			case agentBatchRunning:
				color = s.Palette.Accent
			case agentBatchPassed:
				color = s.Palette.Success
			case agentBatchFailed:
				color = s.Palette.Danger
			case agentBatchSkipped:
				color = s.Palette.Warning
			}
			outcome(result.Title, result.Status, result.Detail, color)
		}
	}
	if len(state.reviews) > 0 {
		ui.Text(tr("Review queue · visits are not approvals")).Style(heading)
		for _, result := range state.reviews {
			color := s.Palette.TextMuted
			switch result.Status {
			case agentBatchCurrent:
				color = s.Palette.Accent
			case agentBatchExcluded:
				color = s.Palette.Warning
			}
			outcome(result.Title, result.Status, result.Detail, color)
		}
	}
}
