package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const actionListDefaultWidth float32 = 360

// actionsView is the GitHub Actions workspace page: recent runs on the left
// and the chosen run's jobs and steps on the right.
func (a *app) actionsView() {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(&a.actions.listWidth, &a.workspacePaneCollapsed[sectionActions],
			"Expand list pane", a.actionsListPane, a.actionsDetailPane)
	})
}

func (a *app) actionsFilterSelect() {
	labels := make([]string, 0, len(a.actions.workflows)+1)
	allLabel := tr("All workflows")
	labels = append(labels, allLabel)
	for _, workflow := range a.actions.workflows {
		labels = append(labels, workflow.Name)
	}
	choice := bindFunc(func() string {
		if workflow, found := a.workflowByID(a.actions.filterID); found {
			return workflow.Name
		}
		return tr("All workflows")
	}, func(label string) {
		var id int64
		if label != tr("All workflows") {
			for _, workflow := range a.actions.workflows {
				if workflow.Name == label {
					id = workflow.ID
					break
				}
			}
		}
		a.setActionWorkflowFilter(id)
	})
	recordedInput(ui.Select(choice, labels)).Label(tr("Workflow")).Style(s.Width(150))
}

type actionsListSnapshot struct {
	token     uint64
	loading   bool
	loaded    bool
	errTitle  string
	errText   string
	runCount  int
	filterID  int64
	workflows int
}

func (a *app) actionsListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			paneTitle(actionsIcon, "GitHub Actions")
			ui.Spacer()
			ui.Show(live(func() bool { return len(a.actions.workflows) > 0 }), a.actionsFilterSelect)
			listRefreshButton(listRefresh{
				label:   "Refresh workflow runs",
				tooltip: "Read GitHub Actions runs again",
				busy:    func() bool { return a.actions.loading },
				run:     a.refreshGitHubActions,
			})
			primaryIconButton("Run workflow", "Run a GitHub Actions workflow", actionsIcon,
				func() bool {
					return !a.actions.loaded || a.actions.loading || a.actions.dispatchBusy
				}, a.openActionDispatchModal)
			paneCollapseButton(&a.workspacePaneCollapsed[sectionActions], "Collapse list pane")
		})
		ui.DynamicOn(live(func() actionsListSnapshot {
			return actionsListSnapshot{
				token:     a.actions.token,
				loading:   a.actions.loading,
				loaded:    a.actions.loaded,
				errTitle:  a.actions.errTitle,
				errText:   a.actions.err,
				runCount:  len(a.visibleActionRuns()),
				filterID:  a.actions.filterID,
				workflows: len(a.actions.workflows),
			}
		}), func(state actionsListSnapshot) {
			switch {
			case state.errTitle != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr(state.errTitle)).Style(s.TextColor(s.Palette.Danger))
					if state.errText != "" {
						ui.Text(state.errText).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
					}
					navButton(tr("Retry")).OnClick(handler(func() {
						a.actions.loaded = false
						a.refreshGitHubActions()
						redraw()
					}))
				})
			case state.loading && state.runCount == 0:
				loadingPane("Loading GitHub Actions", "Loading GitHub Actions…")
			case state.runCount == 0:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("No workflow runs yet.")).Style(s.TextColor(s.Palette.TextMuted))
				})
			default:
				a.actions.list.Chosen = a.selectActionRun
				list := a.keyboardList(&a.actions.list, a.visibleActionRuns, func(run githubWorkflowRun) int64 {
					return run.ID
				}, a.actionRunRow)
				list.Style(s.Grow(1), s.MinHeight(0), s.Gap(4))
			}
		})
	})
}

func (a *app) actionRunRow(run githubWorkflowRun, row ui.ListRow) {
	choose := func() {
		if a.actions.selected != row.Index() {
			a.selectActionRun(row.Index())
		}
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.MinWidth(0), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(7, 8+scrollbarGutter(t), 7, 8)
	}))
	element.Children(func() {
		githubRunStateDot(run.Status, run.Conclusion)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			title := run.DisplayTitle
			if title == "" {
				title = run.Name
			}
			ui.Text(title).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(title)
			secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
			ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Align(s.Center)).Children(func() {
				ui.Text(fmt.Sprintf("#%d", run.RunNumber)).Style(secondary)
				ui.Text(run.Name).Style(secondary, s.SingleLine(true), s.MinWidth(0))
				ui.Text(githubRunStateLabel(run.Status, run.Conclusion)).Style(secondary)
				if !run.CreatedAt.IsZero() {
					ui.Text(relTime(run.CreatedAt.Unix())).Style(secondary)
				}
			})
		})
	})
	element.OnClick(handler(func() {
		choose()
		a.actions.list.Focus()
	}))
	element.ObserveInput(a.rightClickChooses(handler(choose)))
}

type actionDetailSnapshot struct {
	runID      int64
	token      uint64
	loading    bool
	loaded     bool
	err        string
	jobs       int
	actionBusy bool
	actionErr  string
}

func (a *app) actionsDetailPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
		ui.DynamicOn(live(func() actionDetailSnapshot {
			return actionDetailSnapshot{
				runID:      a.actions.detailRunID,
				token:      a.actions.detailToken,
				loading:    a.actions.detailLoading,
				loaded:     a.actions.detailLoaded,
				err:        a.actions.detailErr,
				jobs:       len(a.actions.jobs),
				actionBusy: a.actions.actionBusy,
				actionErr:  a.actions.actionErr,
			}
		}), func(state actionDetailSnapshot) {
			run, hasRun := a.selectedActionRun()
			switch {
			case state.runID == 0 || !hasRun:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(actionsIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Select a workflow run")).Style(s.FontWeight(s.Bold))
					ui.Text(tr("Choose a workflow run on the left to see its jobs and steps.")).
						Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				})
			case state.loading && !state.loaded:
				loadingPane("Loading jobs and steps", "Loading jobs and steps…")
			case state.err != "" && state.jobs == 0:
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(tr("Could not load this workflow run.")).Style(s.TextColor(s.Palette.Danger))
					ui.Text(state.err).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
					navButton(tr("Retry")).OnClick(handler(func() {
						if current, ok := a.selectedActionRun(); ok {
							a.requestActionRunDetail(current.ID, true)
							redraw()
						}
					}))
				})
			default:
				a.actionRunDetail(run, state)
			}
		})
	})
}

func (a *app) actionRunDetail(run githubWorkflowRun, state actionDetailSnapshot) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1), s.MinWidth(0)).Children(func() {
			githubRunStateDot(run.Status, run.Conclusion)
			title := run.DisplayTitle
			if title == "" {
				title = run.Name
			}
			ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(16), s.MinWidth(0)).Tooltip(title)
			ui.Text(githubRunStateLabel(run.Status, run.Conclusion)).
				Style(githubRunStateTextStyle(run.Status, run.Conclusion), smallText(1))
		})
		url := strings.TrimSpace(run.HTMLURL)
		iconTextButtonState("Open in browser", "Open this workflow run on GitHub", externalLinkIcon, false,
			func() bool { return url == "" || !ui.SafeToOpen(url) || a.openExternalURL == nil }, func() {
				if a.openExternalURL != nil && ui.SafeToOpen(url) {
					a.openExternalURL(url)
				}
			})
		iconTextButtonState("Re-run", "Re-run this workflow run", refreshIcon, false,
			func() bool { return a.actions.actionBusy || !strings.EqualFold(run.Status, "completed") }, func() {
				a.mutateGitHubActionRun(run, "rerun")
			})
		iconTextButtonState("Cancel run", "Cancel this workflow run", closeIcon, false,
			func() bool { return a.actions.actionBusy || !githubRunIsActive(run) }, func() {
				a.mutateGitHubActionRun(run, "cancel")
			})
	})
	meta := []string{fmt.Sprintf("#%d", run.RunNumber)}
	if run.Name != "" {
		meta = append(meta, run.Name)
	}
	if run.HeadBranch != "" {
		meta = append(meta, run.HeadBranch)
	}
	if run.Event != "" {
		meta = append(meta, run.Event)
	}
	if !run.CreatedAt.IsZero() {
		meta = append(meta, relTime(run.CreatedAt.Unix()))
	}
	ui.Text(strings.Join(meta, " · ")).Style(s.TextColor(s.Palette.TextMuted), smallText(1)).Selectable()
	if state.actionErr != "" {
		ui.Text(state.actionErr).Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
	}
	ui.Divider()
	ui.Text(tr("Jobs")).Style(s.FontWeight(s.Bold), smallText(-1))
	if state.loading && state.loaded {
		ui.Text(tr("Refreshing jobs and steps…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	}
	if state.err != "" && state.jobs > 0 {
		ui.Text(state.err).Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
	}
	if state.jobs == 0 {
		ui.Text(tr("No jobs reported for this run yet.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		return
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
			for _, job := range a.actions.jobs {
				a.actionJobCard(job)
			}
		})
	})
}

func (a *app) actionJobCard(job githubJob) {
	ui.Column().Style(s.Gap(6), s.Padding(10), s.Width(s.Fill),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Background(s.Palette.Surface.Alpha(0.5))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
			githubRunStateDot(job.Status, job.Conclusion)
			ui.Text(job.Name).Style(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true), s.MinWidth(0)).Tooltip(job.Name)
			ui.Text(githubRunStateLabel(job.Status, job.Conclusion)).
				Style(githubRunStateTextStyle(job.Status, job.Conclusion), smallText(1))
		})
		for _, step := range job.Steps {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Padding(0, 0, 0, 14)).Children(func() {
				githubRunStateDot(step.Status, step.Conclusion)
				ui.Text(step.Name).Style(s.Grow(1), s.SingleLine(true), s.MinWidth(0), smallText(1)).Tooltip(step.Name)
				ui.Text(githubRunStateLabel(step.Status, step.Conclusion)).
					Style(githubRunStateTextStyle(step.Status, step.Conclusion), smallText(2))
			})
		}
	})
}

// githubRunIsActive reports whether a run can still be cancelled.
func githubRunIsActive(run githubWorkflowRun) bool {
	if strings.EqualFold(run.Status, "completed") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(run.Status)) {
	case "queued", "in_progress", "waiting", "pending", "requested":
		return true
	}
	return false
}

// githubRunStateLabel translates GitHub's status and conclusion vocabulary.
func githubRunStateLabel(status, conclusion string) string {
	switch strings.ToLower(strings.TrimSpace(conclusion)) {
	case "success":
		return tr("Success")
	case "failure":
		return tr("Failure")
	case "cancelled":
		return tr("Cancelled")
	case "skipped":
		return tr("Skipped")
	case "timed_out":
		return tr("Timed out")
	case "action_required":
		return tr("Action required")
	case "neutral":
		return tr("Neutral")
	case "stale":
		return tr("Stale")
	case "startup_failure":
		return tr("Startup failure")
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "queued":
		return tr("Queued")
	case "in_progress":
		return tr("In progress")
	case "waiting":
		return tr("Waiting")
	case "pending":
		return tr("Pending")
	case "requested":
		return tr("Requested")
	case "completed":
		return tr("Completed")
	}
	if strings.TrimSpace(status) == "" {
		return tr("Unknown")
	}
	return status
}

func githubRunStateColor(theme *ui.Theme, status, conclusion string) s.Color {
	value := strings.ToLower(strings.TrimSpace(conclusion))
	if value == "" {
		value = strings.ToLower(strings.TrimSpace(status))
	}
	switch value {
	case "success":
		return theme.Success
	case "failure", "timed_out", "startup_failure", "cancelled":
		return theme.Danger
	case "in_progress", "queued", "waiting", "pending", "requested":
		return theme.Accent
	case "skipped", "neutral", "stale", "completed":
		return theme.TextMuted
	}
	return theme.Warning
}

func githubRunStateDot(status, conclusion string) {
	ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
		return s.Background(githubRunStateColor(t, status, conclusion))
	}))
}

func githubRunStateTextStyle(status, conclusion string) s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		return s.TextColor(githubRunStateColor(t, status, conclusion))
	})
}

// actionDispatchModal is the form that triggers a GitHub Actions workflow.
func (a *app) actionDispatchModal() {
	a.repositoryFormModal(&a.actions.dispatchOpen, 640, "Run workflow",
		"Start a GitHub Actions workflow on a branch or tag", actionsIcon, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				options := make([]string, 0, len(a.actions.workflows))
				for _, workflow := range a.actions.workflows {
					options = append(options, workflow.Name)
				}
				choice := bindFunc(func() string {
					if workflow, found := a.workflowByID(a.actions.dispatchWorkflowID); found {
						return workflow.Name
					}
					return ""
				}, func(label string) {
					for _, workflow := range a.actions.workflows {
						if workflow.Name == label && workflow.ID != a.actions.dispatchWorkflowID {
							a.selectDispatchWorkflow(workflow.ID)
							redraw()
							return
						}
					}
				})
				recordedInput(ui.Select(choice, options)).Label(tr("Workflow")).Style(s.Width(s.Fill))
				ref := ui.TextInput(bind(&a.actions.dispatchRef))
				ref.Placeholder(tr("e.g. main")).Label(tr("Branch or tag")).Style(s.Width(s.Fill))
				recordedField(ref.Element)
				ui.DynamicOn(live(func() int { return a.actions.dispatchVersion }), func(_ int) {
					a.actionDispatchInputsView()
				})
				ui.Show(live(func() bool { return a.actions.dispatchFailure != "" }), func() {
					ui.Text(live(func() string { return a.actions.dispatchFailure })).
						Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() {
						a.actions.dispatchOpen = false
						redraw()
					}))
					navPrimaryButton(tr("Run workflow")).
						Disabled(liveBool(func() bool { return a.actions.dispatchBusy })).
						OnClick(handler(a.submitActionDispatch))
				})
			})
		})
}

func (a *app) actionDispatchInputsView() {
	state := &a.actions
	switch {
	case state.dispatchLoading:
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label(tr("Loading workflow inputs"))
			ui.Text(tr("Loading workflow inputs…")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	case state.dispatchErr != "":
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(tr("Could not read the workflow definition.")).Style(s.TextColor(s.Palette.Danger), smallText(1))
			ui.Text(state.dispatchErr).Style(s.TextColor(s.Palette.TextMuted), smallText(2)).Selectable()
		})
	case !state.dispatchCanRun:
		ui.Text(tr("This workflow cannot be triggered manually. Add on: workflow_dispatch to the workflow file to run it from here.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	case len(state.dispatchInputs) == 0:
		ui.Text(tr("This workflow has no inputs.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	default:
		ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
			for _, input := range state.dispatchInputs {
				input := input
				ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
					label := input.Name
					if input.Required {
						label += " *"
					}
					ui.Text(label).Style(s.FontWeight(s.Bold), smallText(1))
					if input.Description != "" {
						ui.Text(input.Description).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					}
					switch {
					case input.Type == "boolean":
						choice := bindFunc(func() string {
							if strings.EqualFold(state.dispatchValues[input.Name], "true") {
								return "true"
							}
							return "false"
						}, func(value string) {
							state.dispatchValues[input.Name] = value
						})
						recordedInput(ui.Select(choice, []string{"true", "false"})).Label(input.Name).Style(s.Width(s.Fill))
					case input.Type == "choice" && len(input.Options) > 0:
						choice := bindFunc(func() string {
							return state.dispatchValues[input.Name]
						}, func(value string) {
							state.dispatchValues[input.Name] = value
						})
						recordedInput(ui.Select(choice, input.Options)).Label(input.Name).Style(s.Width(s.Fill))
					default:
						field := ui.TextInput(bindFunc(func() string {
							return state.dispatchValues[input.Name]
						}, func(value string) {
							state.dispatchValues[input.Name] = value
						}))
						field.Placeholder(input.Default).Label(input.Name).Style(s.Width(s.Fill))
						recordedField(field.Element)
					}
				})
			}
		})
	}
}
