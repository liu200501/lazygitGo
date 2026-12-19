package app

import (
	"encoding/json"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

func (a *app) agentTaskFormModal() {
	state := &a.agents
	a.repositoryFormModal(&state.formOpen, 760, "New Agent Task",
		"Create a durable task and an isolated worktree for a coding agent.", fileBracesIcon, func() {
			ui.ScrollView().Style(s.MaxHeight(620), s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(a.agentTaskForm)
			})
		})
}

func (a *app) agentTaskForm() {
	state := &a.agents
	grow := s.Of(s.Grow(1), s.MinWidth(0))
	field := func(label, placeholder string, value *string) ui.Element {
		input := ui.TextInput(bind(value))
		if placeholder != "" {
			input.Placeholder(tr(placeholder))
		}
		return recordedField(input.Element).Label(tr(label))
	}
	area := func(label, placeholder string, value *string, lo, hi int) ui.Element {
		input := ui.TextArea(bind(value)).Lines(lo, hi)
		if placeholder != "" {
			input.Placeholder(tr(placeholder))
		}
		return input.Element.Label(tr(label))
	}
	manual := func() bool { return state.templateChoice == agentManualProfile }
	row := func(content func()) { ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(content) }

	field("Task title", "Add repository search", &state.title).AutoFocus()
	area("Agent request", "Describe the desired result and its acceptance criteria", &state.request, 4, 7)
	recordedInput(ui.Select(bind(&state.base), live(a.worktreeRefOptions))).Label(tr("Base ref"))
	field("New branch", "agent/repository-search", &state.branch)
	row(func() {
		field("Worktree path", "/path/to/agent-worktree", &state.path).Style(grow)
		navButton(tr("Use suggested path")).OnClick(handler(func() { state.path = a.suggestedAgentTaskPath() }))
	})
	ui.Text(tr("Workspace template")).Style(s.FontWeight(s.Bold))
	row(func() {
		recordedInput(ui.Select(bind(&state.templateChoice), live(func() []string { return agentTemplateOptions(state.templates) }))).
			Label(tr("Reusable profile")).Style(grow)
		navButton(tr("Apply")).Disabled(live(manual)).OnClick(handler(a.applySelectedAgentTemplate))
		flatIconButton("Delete selected workspace template", "Delete the reusable profile without changing existing tasks", trashIcon, 14, 4,
			func() bool { return manual() || state.templatesBusy }, a.confirmDeleteAgentTemplate)
	})
	row(func() {
		field("Template name", "Go service with isolated database", &state.templateName).Style(grow)
		navPrimaryButton(tr("Save profile as template")).
			Disabled(live(func() bool { return state.templatesBusy || strings.TrimSpace(state.templateName) == "" })).
			OnClick(handler(a.saveAgentTemplate))
	})
	ui.DynamicOn(live(func() string {
		var key strings.Builder
		for _, task := range state.tasks {
			if state.dependencies[task.ID] != nil {
				key.WriteString(task.ID + "\x00" + task.Title + "\x00")
			}
		}
		return key.String()
	}), func(key string) {
		if key == "" {
			return
		}
		ui.Text(tr("Prerequisite tasks (optional)")).Style(s.FontWeight(s.Bold))
		ui.ScrollView().Style(s.MaxHeight(90), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
				for _, task := range state.tasks {
					if selected := state.dependencies[task.ID]; selected != nil {
						recordedInput(ui.Checkbox(bind(selected), task.Title+" · "+agentShortHash(task.ID)))
					}
				}
			})
		})
	})
	ui.Text(tr("Agent command templates may use {worktree}, {task}, {request}, {promptFile}, {base}, {branch}, {sessionId}, {port}, {database}, and {cacheDir}. Values are shell-quoted.")).
		Style(s.TextColor(s.Palette.TextMuted))
	field("Launch command", "agent --prompt-file {promptFile}", &state.launchCommand)
	field("Resume command (optional)", "agent resume {sessionId}", &state.resumeCommand)
	row(func() {
		field("Setup command (optional)", "", &state.setupCommand).Style(grow)
		field("Test command (optional)", "", &state.testCommand).Style(grow)
	})
	field("Development/run command (optional)", "go run ./cmd/server --port {port}", &state.runCommand)
	row(func() {
		area("Nonsecret environment (KEY=value per line)", "", &state.environment, 2, 4).Style(grow)
		area("Sparse checkout paths (optional)", "", &state.sparsePaths, 2, 4).Style(grow)
	})
	area("Ignored files to copy explicitly (optional)",
		"One repository-relative file per line; never discovers or implicitly copies .env files", &state.ignoredFiles, 2, 3)
	row(func() {
		field("Development port", "0 or 1–65535", &state.developmentPort)
		field("Database name", "task_search", &state.databaseName).Style(grow)
		field("Cache directory", ".cache/agent", &state.cacheDirectory).Style(grow)
	})
	recordedInput(ui.Checkbox(bind(&state.launchAfterAdd), tr("Launch after creating the worktree")))
	invalid := func() bool {
		_, profileErr := a.agentFormProfile()
		return profileErr != nil || strings.TrimSpace(state.title) == "" || strings.TrimSpace(state.base) == "" ||
			strings.TrimSpace(state.branch) == "" || strings.TrimSpace(state.branch) == "agent/" ||
			strings.TrimSpace(state.path) == "" || (state.launchAfterAdd && strings.TrimSpace(state.launchCommand) == "")
	}
	ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
		dialogSecondaryButton(tr("Cancel")).Disabled(live(func() bool { return a.actionBusy })).
			OnClick(handler(func() { state.formOpen = false }))
		navPrimaryButton(tr("Create agent task")).Disabled(live(func() bool { return a.actionBusy || invalid() })).
			OnClick(handler(a.beginCreateAgentTask))
	})
}

func (a *app) agentsView() {
	a.agentOverlapModal()
	a.agentIntegrationModal()
	a.agentUpdateModal()
	a.agentBatchModal()
	ui.DynamicOn(live(func() bool { return a.agents.review.open }), func(reviewing bool) {
		if reviewing {
			a.clearWorktreeStatuses()
			a.agentReviewView()
			return
		}
		a.agentTasksPage()
	})
}

func (a *app) agentTasksPage() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.workspacePaneCollapsed[sectionAgents],
			"Expand task list", func() {
				islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(a.agentTaskListPane)
			}, func() {
				islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(a.agentTaskDetail)
			})
	})
}

type agentTaskRow struct {
	id, title string
	status    agentwork.Status
}

func (a *app) agentTaskListPane() {
	state := &a.agents
	paneTitleAction(fileBracesIcon, "Agent tasks", listRefresh{}, "New Agent Task",
		"Isolated coding-agent work with a durable task identity", func() bool { return a.actionBusy }, a.beginNewAgentTask, func() {
			paneCollapseButton(&a.workspacePaneCollapsed[sectionAgents], "Collapse list pane")
		})
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		flatIconButton("Refresh tasks", "Reload durable Agent tasks", refreshIcon, 14, 4,
			func() bool { return state.loading }, a.refreshAgentTasks)
		flatIconButton("Analyze overlaps", "Compare committed and dirty results across active tasks", compareIcon, 14, 4,
			func() bool { return state.loading || state.overlap.loading }, a.beginAgentOverlapAnalysis)
		flatIconButton("Integration dry run", "Merge explicitly selected captured commits in an isolated worktree", commitIcon, 14, 4,
			func() bool { return state.loading || a.agentIntegration.running }, a.beginAgentIntegrationDryRun)
		flatIconButton("Coordinated updates", "Fetch once, inspect target divergence, and rebase explicit tasks with checkpoints", refreshIcon, 14, 4,
			func() bool { return state.loading || state.updates.checking || state.updates.running }, a.beginAgentUpdateCenter)
		flatIconButton("Batch tests and reviews", "Queue explicit task tests and inspect selected results in a review queue", commandIcon, 14, 4,
			func() bool { return state.loading }, a.beginAgentBatchCenter)
		ui.Show(live(func() bool { return state.loading }), func() {
			ui.Text(tr("Loading…")).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
	type shape struct {
		err   string
		empty bool
	}
	ui.DynamicOn(live(func() shape { return shape{state.err, len(state.tasks) == 0} }), func(now shape) {
		if now.err != "" {
			ui.Text(now.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
			return
		}
		if now.empty {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No agent tasks in this repository")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				ui.Text(tr("Create a task to give an agent its own worktree.")).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		}
		rows := func() []agentTaskRow {
			trackUI()
			out := make([]agentTaskRow, len(state.tasks))
			for index, task := range state.tasks {
				out[index] = agentTaskRow{task.ID, task.Title, task.Status}
			}
			return out
		}
		state.list.Selected = &state.selectedRow
		state.list.Key = func(index int) any { return state.tasks[index].ID }
		state.list.Label = func(index int) string { return state.tasks[index].Title }
		state.list.Chosen = func(index int) {
			if index >= 0 && index < len(state.tasks) {
				state.selectedTaskID = state.tasks[index].ID
			}
		}
		list := a.keyboardList(&state.list, rows, func(r agentTaskRow) agentTaskRow { return r },
			func(task agentTaskRow, row ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(7, 8), s.Align(s.Center)).Children(func() {
					ui.Text(task.title).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					rowBadge(tr(agentTaskStatusLabel(task.status)), row.Selected)
					if task.status == agentwork.StatusRunning {
						ui.Text(tr("●")).Style(s.TextColor(s.Palette.Success))
					}
				})
			})
		list.Style(s.Grow(1), s.MinHeight(0))
	})
}

func (a *app) agentTaskDetail() {
	state := &a.agents
	// revealed is the activity record the page was asked to show.
	revealed := state.activityReveal
	state.activityReveal = ""
	statuses := func() {
		task, ok := a.selectedAgentTask()
		if !ok || task.WorktreePath == "" {
			a.clearWorktreeStatuses()
			return
		}
		before := a.worktreeStatuses
		a.requestWorktreeStatuses(task.WorktreePath, false)
		if a.worktreeStatuses != before {
			redraw()
		}
	}
	statuses()
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if state.activityReveal != "" {
			revealed, state.activityReveal = state.activityReveal, ""
			redraw()
		}
		statuses()
	})
	ui.DynamicOn(live(func() string {
		task, ok := a.selectedAgentTask()
		if !ok {
			return ""
		}
		key := agentViewKey(task, revealed, state.activityNotice, a.agents.mutating[task.ID], a.actionBusy)
		for _, worktree := range a.displayedWorktrees() {
			if worktree.Path == task.WorktreePath {
				key += agentViewKey(worktree, a.deferredWorktreeStatusLabel())
			}
		}
		return key
	}), func(string) { a.agentTaskSummary(revealed) })
}

// agentViewKey names everything a part of the Agents page shows, so the part is
// made again as any of it changes.
func agentViewKey(values ...any) string {
	data, err := json.Marshal(values)
	if err != nil {
		return fmt.Sprintf("%+v", values)
	}
	return string(data)
}

func (a *app) agentTaskSummary(revealed string) {
	muted := s.TextColor(s.Palette.TextMuted)
	task, ok := a.selectedAgentTask()
	if !ok {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(tr("Select an agent task")).Style(muted)
		})
		return
	}
	line := func(text string, attrs ...s.Attr) {
		ui.Text(text).Style(attrs...).Selectable()
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(task.Title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
		ui.Badge(tr(agentTaskStatusLabel(task.Status)))
	})
	line(task.WorktreePath, muted)
	line(trf("Branch: %s", task.Branch))
	line(trf("Base: %s (%s)", task.BaseRef, agentShortHash(task.BaseCommit)))
	if len(task.DependsOn) > 0 {
		titles := make([]string, 0, len(task.DependsOn))
		for _, dependencyID := range task.DependsOn {
			title := agentShortHash(dependencyID)
			for _, dependency := range a.agents.tasks {
				if dependency.ID == dependencyID {
					title = dependency.Title
					break
				}
			}
			titles = append(titles, title)
		}
		line(tr("Depends on: ")+strings.Join(titles, ", "), muted)
	}
	for _, worktree := range a.displayedWorktrees() {
		if worktree.Path != task.WorktreePath {
			continue
		}
		switch {
		case worktree.Missing:
			ui.Text(tr("The worktree path is missing.")).Style(muted)
		case worktree.StatusDeferred:
			ui.Text(a.deferredWorktreeStatusLabel()).Style(muted)
		default:
			line(trf("Worktree changes: %d staged, %d modified, %d untracked", worktree.Staged, worktree.Modified, worktree.Untracked))
			line(trf("Branch divergence: %d ahead, %d behind", worktree.Ahead, worktree.Behind))
		}
		break
	}
	if task.LastTest != nil {
		line(trf("Last test: %s", tr(agentTestStatusLabel(task.LastTest.Status))))
	}
	if a.agents.activityNotice != "" {
		line(a.agents.activityNotice, s.TextColor(s.Palette.Warning))
	}
	if len(task.Activity) > 0 {
		ui.Text(tr("Recent activity")).Style(s.FontWeight(s.Bold))
		first := max(0, len(task.Activity)-3)
		if revealed != "" {
			first = 0
		}
		for _, activity := range task.Activity[first:] {
			row := ui.Row().Style(s.Gap(8), s.Align(s.Center))
			if tooltip := agentActivityTooltip(activity); tooltip != "" {
				row.Tooltip(tooltip)
			}
			if revealed != "" && activity.ID == revealed {
				row.Style(s.BorderWidth(1), s.BorderColor(s.Palette.Accent), s.Padding(3))
				row.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
			row.Children(func() {
				ui.Text(agentActivityTimestamp(activity)).Style(smallText(2), muted)
				ui.Text(agentActivitySummary(activity)).Style(smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			})
		}
	}
	if task.Request != "" {
		ui.Text(tr("Request")).Style(s.FontWeight(s.Bold))
		line(task.Request)
	}
	if task.Summary != "" {
		ui.Text(tr("Latest summary")).Style(s.FontWeight(s.Bold))
		line(task.Summary)
	}
	if task.ExitCode != nil {
		ui.Text(trf("Last process exit code: %d", *task.ExitCode)).Style(muted)
	}
	if !task.UpdatedAt.IsZero() {
		ui.Text(tr("Updated: ") + agentTaskUpdated(task)).Style(muted)
	}
	a.agentTaskActions(task)
	if task.Profile.LaunchCommand == "" {
		ui.Text(tr("This task has no launch command. Create future tasks with launch, setup, and test commands to run agents directly.")).
			Style(s.TextColor(s.Palette.Warning))
	}
}

func (a *app) agentTaskActions(task agentwork.Task) {
	busy := a.agents.mutating[task.ID] || a.actionBusy
	when := func(disabled bool) func() bool { return func() bool { return disabled } }
	actionBusy := func() bool { return a.actionBusy }
	ui.Row().Style(s.Gap(6)).Children(func() {
		launchLabel, launchTooltip := "Launch agent", "Launch this task in its explicit worktree"
		if task.Status != agentwork.StatusReady {
			launchLabel, launchTooltip = "Resume agent", "Resume this task in its explicit worktree"
		}
		canLaunch := task.Status != agentwork.StatusRunning && task.Status != agentwork.StatusArchived && task.Profile.LaunchCommand != ""
		primaryIconButton(launchLabel, launchTooltip, continueIcon, when(busy || !canLaunch), func() {
			a.launchAgentTask(task.ID, task.Status != agentwork.StatusReady)
		})
		flatIconButton("Open worktree", "Open this task's worktree", folderOpenIcon, 14, 4, actionBusy, a.openSelectedAgentWorktree)
		flatIconButton("Review changes", "Review the fixed-Base final result", markReviewedIcon, 14, 4,
			func() bool { return a.actionBusy || task.Status == agentwork.StatusArchived }, func() { a.openAgentReview(task) })
		testRunning := task.LastTest != nil && task.LastTest.Status == agentwork.TestStatusRunning
		flatIconButton("Run tests", "Run the profile's tests without changing review readiness", commandIcon, 14, 4,
			when(busy || testRunning || task.Profile.TestCommand == ""), func() { a.runAgentTests(task.ID) })
		flatIconButton("Run profile", "Run the development command with this task's resources", terminalIcon, 14, 4,
			when(task.Status == agentwork.StatusArchived || task.Profile.RunCommand == ""), func() { a.runAgentProfile(task.ID) })
	})
	ui.Row().Style(s.Gap(6)).Children(func() {
		canReview := task.Status == agentwork.StatusExited || task.Status == agentwork.StatusFailed
		flatIconButton("Mark ready for review", "Explicitly mark this task ready; process exits and test results never do this automatically",
			markReviewedIcon, 14, 4, when(busy || !canReview), func() { a.setAgentTaskStatus(task, agentwork.StatusReadyForReview) })
		flatIconButton("Mark done", "Mark a reviewed task done", commitIcon, 14, 4,
			when(busy || task.Status != agentwork.StatusReadyForReview), func() { a.setAgentTaskStatus(task, agentwork.StatusDone) })
		flatIconButton("Archive task", "Archive only the task; preserve its worktree and changes", stashIcon, 14, 4,
			when(busy || task.Status == agentwork.StatusArchived || task.Status == agentwork.StatusRunning),
			func() { a.confirmArchiveAgentTask(task) })
	})
}

// Archiving only hides the durable task from the active workflow. It never
// removes the agent's worktree, branch, commits, or uncommitted output.
func (a *app) confirmArchiveAgentTask(task agentwork.Task) {
	if task.Status == agentwork.StatusArchived || task.Status == agentwork.StatusRunning {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Archive agent task",
		message:      trf("Archive %s?", task.Title),
		detail:       tr("The worktree, branch, commits, and uncommitted changes are preserved. Remove them separately only after reviewing the result."),
		confirmLabel: "Archive task",
		run: func() {
			a.setAgentTaskStatus(task, agentwork.StatusArchived)
		},
	})
}
