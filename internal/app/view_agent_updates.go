package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

import ()

func (a *app) agentUpdateSelectionCount() int {
	count := 0
	for _, task := range a.agents.updates.ordered {
		choice := a.agents.updates.selected[task.ID]
		if choice != nil && *choice {
			count++
		}
	}
	return count
}

func (a *app) agentUpdateRebaseReadyCount() int {
	count := 0
	for _, result := range a.agents.updates.results {
		choice := a.agents.updates.selected[result.TaskID]
		if choice != nil && *choice && result.Checked && result.Status == agentUpdatePending && result.HeadSHA != "" {
			count++
		}
	}
	return count
}

func agentUpdateResultLabel(status agentUpdateResultStatus) string {
	switch status {
	case agentUpdateRunning:
		return "Running"
	case agentUpdateSucceeded:
		return "Succeeded"
	case agentUpdateConflicted:
		return "Conflicted"
	case agentUpdateFailed:
		return "Failed"
	default:
		return "Pending"
	}
}

func (a *app) agentUpdateModal() {
	state := &a.agents.updates
	a.repositoryFormModal(&state.open, 920, "Coordinated agent updates",
		"Fetch once, check exact task worktrees, then explicitly rebase selected tasks.", worktreesIcon, func() {
			muted := s.TextColor(s.Palette.TextMuted)
			busy := func() bool { return state.checking || state.running }
			ui.Text(tr("No push, readiness inference, task lifecycle change, or durable BaseCommit rewrite. Ahead/behind describes commits only. A durable safety checkpoint is required before every rebase.")).
				Style(s.TextColor(s.Palette.Warning)).Selectable()
			ui.Show(live(busy), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner()
					ui.Text(live(func() string {
						if state.running {
							return tr("Processing explicit task targets sequentially…")
						}
						return tr("Fetching once and checking explicit task targets…")
					})).Style(muted)
				})
			})
			ui.ScrollView().Style(s.MaxHeight(440), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(func() {
					ui.DynamicOn(live(func() string { return fmt.Sprintf("%v %+v", state.ordered, state.results) }),
						func(string) { a.agentUpdateResults() })
				})
			})
			ui.Show(live(func() bool { return state.err != "" }), func() {
				ui.Text(live(func() string { return state.err })).Style(s.TextColor(s.Palette.Warning)).Selectable()
			})
			ui.Show(live(func() bool { return state.cancelRequested && busy() }), func() {
				ui.Text(tr("No new task will be scheduled. The current Git operation still reports its actual outcome.")).Style(muted)
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Show(live(busy), func() {
					dialogSecondaryButton(tr("Stop after current task")).
						Disabled(live(func() bool { return state.cancelRequested })).OnClick(handler(a.stopAgentUpdateScheduling))
				})
				navButton(tr("Fetch and check")).
					Disabled(live(func() bool { return busy() || a.session == nil || a.agentUpdateSelectionCount() == 0 })).
					OnClick(handler(a.beginAgentUpdateFetchAndCheck))
				navPrimaryButton(tr("Rebase selected")).
					Disabled(live(func() bool { return busy() || a.agentUpdateRebaseReadyCount() == 0 })).
					OnClick(handler(a.beginAgentUpdateRebase))
			})
		})
}

func (a *app) agentUpdateResults() {
	state := &a.agents.updates
	muted := s.TextColor(s.Palette.TextMuted)
	bold := s.FontWeight(s.Bold)
	busy := live(func() bool { return state.checking || state.running })
	text := func(value string, attrs ...s.Attr) { ui.Text(value).Style(attrs...).Selectable() }
	ui.Text(tr("Explicit task selection · nothing is selected by default")).Style(bold)
	for _, task := range state.ordered {
		choice := state.selected[task.ID]
		if choice == nil {
			continue
		}
		ui.Column().Style(s.Gap(2)).Children(func() {
			recordedInput(ui.Checkbox(bind(choice), task.Title+" · "+agentShortHash(task.ID))).Disabled(busy)
			text(tr("BaseRef: ")+task.BaseRef, smallText(1), s.TextColor(s.Palette.Accent))
			text(tr("Fixed BaseCommit: ")+task.BaseCommit, smallText(1), muted)
			text(tr("Worktree: ")+task.WorktreePath, smallText(1), muted)
		})
	}
	if len(state.results) == 0 {
		return
	}
	ui.Text(tr("Per-task status captures and update results")).Style(bold, s.Padding(6, 0, 0, 0))
	for _, result := range state.results {
		color := s.Palette.TextMuted
		switch result.Status {
		case agentUpdateSucceeded:
			color = s.Palette.Success
		case agentUpdateFailed:
			color = s.Palette.Danger
		case agentUpdateConflicted:
			color = s.Palette.Warning
		case agentUpdateRunning:
			color = s.Palette.Accent
		}
		tint := s.TextColor(color)
		ui.Column().Style(s.Gap(3), s.Padding(6, 0)).Children(func() {
			text(result.Title+" · "+tr(agentUpdateResultLabel(result.Status)), tint, bold)
			text(fmt.Sprintf("BaseRef %s · ahead %d · behind %d", result.BaseRef, result.Ahead, result.Behind), tint)
			if result.HeadSHA != "" {
				text("CAPTURED_HEAD "+result.HeadSHA, tint)
			}
			if result.BaseSHA != "" {
				text("RESOLVED_BASE "+result.BaseSHA, tint)
			}
			text("FIXED_BASE_COMMIT "+result.BaseCommit, muted)
			if result.Error != "" {
				text(result.Error, s.TextColor(s.Palette.Danger))
			}
			if result.Detail != "" {
				text(result.Detail, tint)
			}
			if result.Status == agentUpdateConflicted {
				ui.Row().Style(s.Gap(8)).Children(func() {
					navPrimaryButton(tr("Continue rebase")).Disabled(busy).
						OnClick(handler(func() { a.confirmAgentUpdateRecovery(result.TaskID, false) }))
					dialogSecondaryButton(tr("Abort rebase")).Disabled(busy).
						OnClick(handler(func() { a.confirmAgentUpdateRecovery(result.TaskID, true) }))
				})
			}
		})
	}
}
