package app

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// resetRebaseWorkspace drops repository-bound plans, marks and pending reads
// before another repository (or the picker) becomes visible. Tokens invalidate
// any editor read which was already in flight for the old session.
func (a *app) resetRebaseWorkspace() {
	a.rebaseModalOpen = false
	a.markedBaseCommit = repository.Commit{}
	a.selectedRebaseStep = -1
	a.rebaseTargetRef = ""
	a.rebaseDraft = nil
	a.rebasePlanToken++
	a.rebasePlan = nil
	a.rebasePlanText = ""
	a.rebasePlanEditorOpen = false
	a.rebasePlanLoading = false
	a.rebasePlanError = ""
}

func (a *app) activeRebaseState() *repository.OperationState {
	state := a.snapshot.OperationState
	if state == nil || (state.Type != repository.OperationTypeRebase && state.Type != repository.OperationTypePullRebase) {
		return nil
	}
	return state
}

// openRebaseWorkspace opens the Rebase TODO modal over whichever page is
// showing. Everything about a rebase lives there: the live steps and their
// Continue, Skip and Abort actions, the target-branch form for a new plan, and
// the todo editor.
func (a *app) openRebaseWorkspace() {
	a.rebaseModalOpen = true
}

// closeRebaseModal closes the whole modal, including its editor view.
func (a *app) closeRebaseModal() {
	a.rebaseModalOpen = false
	if a.rebasePlanEditorOpen {
		a.closeRebasePlanEditor()
	}
}

func (a *app) visibleRebaseSteps() []repository.OperationStep {
	if state := a.activeRebaseState(); state != nil {
		return state.Steps
	}
	if a.rebaseDraft != nil {
		return a.rebaseDraft.Steps
	}
	return nil
}

func rebaseStepLabel(step repository.OperationStep) string {
	description := step.Subject
	if step.Action == "update-ref" {
		description = step.UpdateRef
	} else if description == "" {
		description = strings.TrimSpace(step.Raw)
	}
	return fmt.Sprintf("%s · %s · %s", step.Status, step.Action, description)
}

func (a *app) markRebaseBase(commit repository.Commit) {
	if a.markedBaseCommit.Hash == commit.Hash {
		a.markedBaseCommit = repository.Commit{}
		return
	}
	// History loaders carry Git's full object ID. Keeping that value instead
	// of ShortHash makes the later --onto boundary immutable and unambiguous.
	a.markedBaseCommit = commit
	a.markedBaseCommit.ShortHash = ""
}

func (a *app) rebasePlans(session repository.Session) (repository.RebasePlanSession, error) {
	plans, ok := session.(repository.RebasePlanSession)
	if !ok {
		return nil, fmt.Errorf("%w: this session cannot read and compare Git's live rebase todo", repository.ErrOperationUnsupported)
	}
	return plans, nil
}

// rebaseOntoBranch centralizes marked-base behavior for local and remote
// branch menus. The legacy no-mark path remains exactly RebaseOntoBranch.
func (a *app) rebaseOntoBranch(ctx context.Context, session repository.Session, name string) error {
	if a.markedBaseCommit.Hash == "" {
		return requireBranchRemoteSession(session).RebaseOntoBranch(ctx, name)
	}
	plans, err := a.rebasePlans(session)
	if err != nil {
		return err
	}
	return plans.RebaseOntoBranchFromBase(ctx, name, a.markedBaseCommit.Hash)
}

func (a *app) clearMarkedRebaseBase() {
	a.markedBaseCommit = repository.Commit{}
}

func rebaseStepStatusColor(theme *ui.Theme, status repository.OperationStepStatus) s.Color {
	switch status {
	case repository.OperationStepCurrent:
		return theme.Warning
	case repository.OperationStepDone:
		return theme.Success
	default:
		return theme.TextMuted
	}
}

func rebaseStepDescription(step repository.OperationStep) string {
	if step.Action == "update-ref" {
		return step.UpdateRef
	}
	if step.Subject != "" {
		return step.Subject
	}
	return strings.TrimSpace(step.Raw)
}

// rebaseStepRow renders the operation model, never a Commit row. In
// particular, update-ref has no fabricated commit hash and every full SHA is
// available as selectable text rather than only a short display hash.
func (a *app) rebaseStepRow(row ui.ListRow, step repository.OperationStep) {
	status := string(step.Status)
	if status == "" {
		status = "draft"
	}
	window := ui.Current()
	theme := ui.Untrack(window.Theme)
	width := ui.Untrack(window.Size().Get).Width
	narrow := width < 900 || (len(step.Hash) > 40 && width < 1200)
	muted := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	badge := func() {
		rowBadge(strings.ToUpper(step.Action), row.Selected).Tooltip(step.Raw)
		rowBadge(tr(status), row.Selected).Style(s.Dynamic(func() s.Attr {
			return s.TextColor(rebaseStepStatusColor(window.Theme(), step.Status))
		}))
	}
	hash := func() {
		if step.Hash == "" {
			return
		}
		text := ui.Text(step.Hash).Selectable().Tooltip(step.Hash).Style(muted, smallText(1), s.MinWidth(0))
		if narrow {
			text.Style(s.Grow(1))
		} else {
			text.Style(s.SingleLine(true), s.Shrink(1))
		}
	}
	description := rebaseStepDescription(step)
	if narrow {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(7, 8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				badge()
				if step.Action == "update-ref" {
					ui.Text(tr("updates")).Style(muted, smallText(1))
				}
			})
			hash()
			ui.Text(description).Style(s.MinWidth(0)).Tooltip(step.Raw)
		})
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
		badge()
		if step.Hash != "" {
			// Leave enough room for every hexadecimal character at the current
			// font size. Long SHA-256 IDs switch to the wrapping row above.
			ui.Box().Style(s.Width(float32(len(step.Hash))*theme.FontSize*0.65 + 8)).Children(hash)
		}
		ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(description).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(step.Raw)
			if step.Action == "update-ref" {
				ui.Text(tr("Git updates this ref when the rebase finishes")).Style(muted, smallText(2), s.SingleLine(true))
			}
		})
	})
}

func (a *app) rebaseOperationButtons() {
	type shown struct {
		active, conflicts, canContinue, canSkip, canAbort bool
	}
	conflicts := func() bool { return conflictedFileCount(a.snapshot.Files) > 0 }
	unreadable := func() bool {
		state := a.activeRebaseState()
		return state != nil && state.StepsError != ""
	}
	ui.DynamicOn(live(func() shown {
		if a.activeRebaseState() == nil {
			return shown{}
		}
		return shown{true, conflicts(), a.operationCan(repository.OperationActionContinue),
			a.operationCan(repository.OperationActionSkip), a.operationCan(repository.OperationActionAbort)}
	}), func(now shown) {
		if !now.active {
			return
		}
		if now.conflicts {
			iconTextButton("Resolve conflicts", "Open the existing conflict resolver in Changes", conflictIcon, false, func() {
				a.rebaseModalOpen = false
				a.setWorkspaceTab(sectionChanges)
			})
		}
		if now.canContinue {
			tooltip := "Continue through preflight and the Operation driver"
			if a.location.IsRemote() {
				tooltip = "Continue checks use fully trusted local commands and are disabled for SSH workspaces"
			}
			iconTextButtonState("Continue", tooltip, continueIcon, false,
				func() bool { return a.actionBusy || conflicts() || unreadable() }, a.confirmContinueOperation)
		}
		if now.canSkip {
			iconTextButtonState("Skip", "Skip the current Git todo step", skipIcon, false,
				func() bool { return a.actionBusy || unreadable() }, a.confirmSkipOperation)
		}
		if now.canAbort {
			iconTextButtonState("Abort", "Abort through the Operation driver", abortIcon, false,
				func() bool { return a.actionBusy }, a.confirmAbortOperation)
		}
	})
}

// rebaseOverviewBody is the modal's first view: the live rebase with its
// steps and actions, or the form that starts a new plan.
func (a *app) rebaseOverviewBody(listHeight float32) {
	muted := s.TextColor(s.Palette.TextMuted)
	failure := func(read func() string) {
		ui.DynamicOn(live(read), func(text string) {
			if text != "" {
				ui.Text(text).Style(s.TextColor(s.Palette.Danger)).Tooltip(text)
			}
		})
	}
	type state struct {
		active           bool
		stepsError, onto string
	}
	ui.DynamicOn(live(func() state {
		if current := a.activeRebaseState(); current != nil {
			return state{true, current.StepsError, current.OntoSHA}
		}
		return state{}
	}), func(now state) {
		if !now.active {
			a.rebaseDraftControls()
			return
		}
		if now.stepsError != "" {
			ui.Text(now.stepsError).Style(s.TextColor(s.Palette.Danger)).Tooltip(now.stepsError)
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(tr("Current / pending / done steps come from Git's done and git-rebase-todo files.")).
				Style(muted, smallText(1), s.Grow(1), s.MinWidth(160))
			a.rebaseOperationButtons()
		})
		if now.onto != "" {
			ui.Text(tr("onto ")+now.onto).Selectable().Tooltip(now.onto).Style(smallText(2), muted, s.MinWidth(0))
		}
	})
	failure(func() string { return a.rebasePlanError })
	ui.Show(live(func() bool { return len(a.visibleRebaseSteps()) == 0 }), func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(min(listHeight, 220)), s.Align(s.Center), s.Justify(s.Center),
			s.Gap(8), s.Padding(20)).Children(func() {
			ui.Icon(rebaseIcon).Style(s.FontSize(28), muted)
			ui.Text(tr("No rebase todo to display")).Style(s.FontWeight(s.Bold))
			ui.Text(tr("Choose a target ref to generate Git's actual plan, or start a rebase from a branch.")).
				Style(muted, s.TextAlign(s.Center), s.MaxWidth(520))
		})
	}, func() {
		list := a.keyboardList(&a.rebaseStepList, a.visibleRebaseSteps,
			func(step repository.OperationStep) string { return fmt.Sprintf("%+v", step) },
			func(step repository.OperationStep, row ui.ListRow) { a.rebaseStepRow(row, step) })
		list.Style(s.Width(s.Fill), s.Height(listHeight))
		ui.DynamicOn(live(func() string {
			steps := a.visibleRebaseSteps()
			if a.activeRebaseState() == nil || a.selectedRebaseStep < 0 || a.selectedRebaseStep >= len(steps) {
				return ""
			}
			return fmt.Sprintf("%+v", steps[a.selectedRebaseStep])
		}), func(chosen string) {
			if chosen != "" {
				a.rebaseStepActions(a.visibleRebaseSteps()[a.selectedRebaseStep])
			}
		})
	})
}

func (a *app) rebaseDraftControls() {
	type draft struct {
		prepared       bool
		target, marked string
	}
	busy := liveBool(func() bool { return a.actionBusy })
	ui.DynamicOn(live(func() draft {
		if a.rebaseDraft != nil {
			// A prepared draft owns its resolved boundary. Clearing a later UI
			// mark cannot turn this draft into an ordinary rebase.
			return draft{true, a.rebaseDraft.TargetRef, a.rebaseDraft.MarkedBaseSHA}
		}
		return draft{marked: a.markedBaseCommit.Hash}
	}), func(now draft) {
		rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
		ui.Column().Style(s.Gap(7), s.Padding(9, 10), s.Background(s.Palette.Surface), rounded).Children(func() {
			if !now.prepared {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
					input := textInput(bind(&a.rebaseTargetRef)).Placeholder(tr("target-branch"))
					recordedField(input.Element).Label(tr("Rebase target ref")).Style(s.Grow(1), s.MinWidth(220)).Disabled(busy).AutoFocus()
					input.OnSubmit(handler(a.prepareRebasePlan))
					navPrimaryButton(tr("Prepare plan")).Disabled(liveBool(func() bool {
						return a.actionBusy || strings.TrimSpace(a.rebaseTargetRef) == ""
					})).OnClick(handler(a.prepareRebasePlan))
				})
			} else {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					pillBadge(tr("Draft generated by Git"))
					ui.Text(now.target).Style(s.FontWeight(s.Bold))
					ui.Spacer()
					navPrimaryButton(tr("Start")).Label(tr("Edit & start")).Disabled(busy).OnClick(handler(a.openDraftRebasePlan))
				})
			}
			if now.marked == "" {
				mutedNote(tr("No marked base: an ordinary rebase will not pass --onto."))
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
				pillBadge(tr("Marked base"))
				ui.Text(now.marked).Selectable().Tooltip(now.marked).Style(smallText(1), s.MinWidth(0), s.Grow(1))
				navButton(tr("Clear mark")).Disabled(now.prepared).OnClick(handler(a.clearMarkedRebaseBase))
			})
			mutedNote(tr("The draft will use git rebase --onto <target> <full-base-SHA>."))
		})
	})
}

func (a *app) prepareRebasePlan() {
	if a.actionBusy || a.session == nil {
		return
	}
	target := strings.TrimSpace(a.rebaseTargetRef)
	if target == "" {
		return
	}
	marked := a.markedBaseCommit.Hash
	a.rebasePlanError = ""
	var prepared repository.RebasePlan
	a.beginRepositoryActionMessage("", "", func(ctx context.Context, session repository.Session) error {
		plans, err := a.rebasePlans(session)
		if err != nil {
			return err
		}
		prepared, err = plans.PrepareRebasePlan(ctx, repository.RebasePlanOptions{TargetRef: target, MarkedBase: marked})
		return err
	}, func() {
		a.rebaseDraft = &prepared
		a.openDraftRebasePlan()
	})
}

func (a *app) openActiveRebasePlan() {
	if a.session == nil || a.actionBusy || a.activeRebaseState() == nil {
		return
	}
	a.rebasePlanToken++
	token := a.rebasePlanToken
	session := a.session
	ctx := a.repositoryWork.Context()
	a.rebasePlanEditorOpen = true
	a.rebasePlanLoading = true
	a.rebasePlanError = ""
	a.rebasePlan = nil
	a.rebasePlanText = ""
	go func() {
		defer a.recoverBackground()
		plans, err := a.rebasePlans(session)
		var plan repository.RebasePlan
		if err == nil {
			plan, err = plans.ReadRebasePlan(ctx)
		}
		a.update(func() {
			if token != a.rebasePlanToken || !a.rebasePlanEditorOpen {
				return
			}
			a.rebasePlanLoading = false
			if err != nil {
				a.rebasePlanError = safeError(err)
				return
			}
			a.rebasePlan = &plan
			a.rebasePlanText = plan.Text
		})
	}()
}

func (a *app) openDraftRebasePlan() {
	if a.rebaseDraft == nil {
		return
	}
	plan := *a.rebaseDraft
	a.rebasePlan = &plan
	a.rebasePlanText = plan.Text
	a.rebasePlanError = ""
	a.rebasePlanLoading = false
	a.rebasePlanEditorOpen = true
	a.rebasePlanToken++
}

func (a *app) closeRebasePlanEditor() {
	a.rebasePlanEditorOpen = false
	a.rebasePlanLoading = false
	a.rebasePlan = nil
	a.rebasePlanText = ""
	a.rebasePlanToken++
}

func (a *app) saveRebasePlan() {
	plan := a.rebasePlan
	if plan == nil || a.actionBusy {
		return
	}
	edited := a.rebasePlanText
	active := plan.Active
	message := tr("Updated the active rebase todo")
	if !active {
		message = tr("Started the rebase plan")
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
		plans, err := a.rebasePlans(session)
		if err != nil {
			return err
		}
		if active {
			return plans.EditRebasePlan(ctx, *plan, edited)
		}
		return plans.StartRebasePlan(ctx, *plan, edited)
	}, func() {
		if active {
			a.closeRebasePlanEditor()
		} else {
			a.rebaseDraft = nil
			a.clearMarkedRebaseBase()
			a.closeRebaseModal()
		}
	})
}

// replaceRebaseRawLine replaces exactly one complete executable line. Counting
// exact lines, rather than substrings, prevents a duplicate or a comment from
// being changed accidentally.
func replaceRebaseRawLine(text, oldLine, newLine string) (string, error) {
	lines := strings.Split(text, "\n")
	found := 0
	for index, line := range lines {
		if line == oldLine {
			lines[index] = newLine
			found++
		}
	}
	if found != 1 {
		return "", fmt.Errorf("rebase step line occurs %d times; refresh and select it again", found)
	}
	return strings.Join(lines, "\n"), nil
}

func rebaseActionLine(raw, action string) string {
	_, rest := splitRebaseInstructionForView(raw)
	return action + " " + rest
}

func splitRebaseInstructionForView(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if index := strings.IndexAny(raw, " \t"); index >= 0 {
		return raw[:index], strings.TrimSpace(raw[index+1:])
	}
	return raw, ""
}

func (a *app) changeActiveRebaseStep(step repository.OperationStep, action string) {
	if a.actionBusy || a.session == nil || step.Status != repository.OperationStepPending || step.Hash == "" {
		return
	}
	run := func() {
		a.beginRepositoryActionMessage(trf("Changed %s to %s", step.Hash, action), "", func(ctx context.Context, session repository.Session) error {
			plans, err := a.rebasePlans(session)
			if err != nil {
				return err
			}
			plan, err := plans.ReadRebasePlan(ctx)
			if err != nil {
				return err
			}
			matched := false
			edited := plan.Text
			for _, candidate := range plan.Steps {
				if candidate.Hash != step.Hash || candidate.Raw != step.Raw {
					continue
				}
				if matched {
					return fmt.Errorf("rebase step %s is duplicated; edit the whole todo instead", step.Hash)
				}
				matched = true
				edited, err = replaceRebaseRawLine(plan.Text, candidate.Raw, rebaseActionLine(candidate.Raw, action))
				if err != nil {
					return err
				}
			}
			if !matched {
				return fmt.Errorf("%w: selected step is no longer pending", repository.ErrRebasePlanChanged)
			}
			return plans.EditRebasePlan(ctx, plan, edited)
		}, nil)
	}
	if action != "drop" {
		run()
		return
	}
	a.askConfirm(confirmRequest{
		title: "Drop Rebase Step", message: trf("Change %s to drop?", step.Hash),
		detail:       tr("The line remains in Git's todo as an explicit drop; it is not deleted."),
		confirmLabel: "Drop", destructive: true, run: run,
	})
}

func (a *app) rebaseStepActions(step repository.OperationStep) {
	if step.Status != repository.OperationStepPending || step.Hash == "" {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center), s.Wrap(true)).Children(func() {
		mutedNote(tr("Selected pending commit:"))
		for _, action := range []string{"pick", "reword", "edit", "squash", "fixup", "drop"} {
			navButton(tr(action)).Disabled(liveBool(func() bool { return a.actionBusy || step.Action == action })).
				OnClick(handler(func() { a.changeActiveRebaseStep(step, action) }))
		}
	})
}

// rebasePlanModal is the Rebase TODO dialog. It shows the rebase overview, or
// its todo editor once a plan is being edited; both live in the same dialog so
// opening Rebase never replaces the page underneath.
func (a *app) rebasePlanModal() {
	shown := func() bool { return (a.rebaseModalOpen || a.rebasePlanEditorOpen) && a.confirm == nil }
	busy := func() bool { return a.actionBusy }
	closeCurrent := func() {
		if a.rebasePlanEditorOpen {
			a.closeRebasePlanEditor()
		} else {
			a.closeRebaseModal()
		}
	}
	a.actionDialog(shown, 900, "Rebase TODO", closeCurrent, func(panel, _ ui.Element) {
		panel.Style(s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(20), s.Gap(12))
		window := ui.Current()
		height := ui.Untrack(window.Size().Get).Height
		editorHeight := min(max(height-300, 100), 440)
		listHeight := min(max(height-340, 160), 420)
		editing := func() bool { return a.rebasePlanEditorOpen }
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Icon(rebaseIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Rebase TODO")).Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.DynamicOn(live(func() string {
						if state := a.activeRebaseState(); state != nil {
							return operationProgress(*state)
						}
						return ""
					}), func(progress string) {
						if progress != "" {
							pillBadge(progress)
						}
					})
				})
				ui.Text(live(func() string {
					if editing() {
						return tr("The complete plan is compared before anything is replaced.")
					}
					return tr("Start or inspect a real Git rebase plan.")
				})).Style(muted, smallText(1))
			})
			type header struct{ edit, fresh bool }
			ui.DynamicOn(live(func() header {
				if editing() {
					return header{}
				}
				active := a.activeRebaseState() != nil
				return header{active, !active && a.rebaseDraft != nil}
			}), func(now header) {
				if now.edit {
					iconTextButtonState("Edit TODO", "Compare-and-swap edit Git's complete remaining todo", editIcon,
						false, busy, a.openActiveRebasePlan)
				} else if now.fresh {
					iconTextButtonState("New plan", "Discard this draft and generate another", stageIcon, false, busy, func() {
						a.rebaseDraft = nil
						a.rebasePlanError = ""
					})
				}
			})
			iconButton("Close rebase plan", "Escape", closeIcon, busy, a.closeRebaseModal)
		})
		// The body can shrink and scroll while the header and action row stay
		// committed inside the panel on compact-height windows.
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.DynamicOn(live(editing), func(on bool) {
					if on {
						a.rebasePlanEditorBody(editorHeight)
						return
					}
					a.rebaseOverviewBody(listHeight)
				})
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(live(editing), func(on bool) {
				if !on {
					dialogSecondaryButton(tr("Close")).Disabled(liveBool(busy)).OnClick(handler(a.closeRebaseModal))
					return
				}
				dialogSecondaryButton(tr("Back")).Label(tr("Back to the rebase overview")).Disabled(liveBool(busy)).
					OnClick(handler(a.closeRebasePlanEditor))
				ui.DynamicOn(live(func() bool { return a.rebasePlan != nil && a.rebasePlan.Active }), func(active bool) {
					label, name := tr("Start"), tr("Start rebase")
					if active {
						label, name = tr("Save"), tr("Save TODO")
					}
					navPrimaryButton(label).Label(name).Disabled(liveBool(func() bool {
						return a.actionBusy || a.rebasePlanLoading || a.rebasePlan == nil
					})).OnClick(handler(a.saveRebasePlan))
				})
			})
		})
	})
}

// rebasePlanEditorBody edits the whole todo as Git wrote it.
func (a *app) rebasePlanEditorBody(editorHeight float32) {
	type state struct {
		loading, loaded, active bool
		err                     string
	}
	ui.DynamicOn(live(func() state {
		return state{a.rebasePlanLoading, a.rebasePlan != nil, a.rebasePlan != nil && a.rebasePlan.Active, a.rebasePlanError}
	}), func(now state) {
		if now.loading {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Label(tr("Loading Git's rebase todo"))
				ui.Text(tr("Loading Git's rebase todo…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		} else if now.loaded {
			if now.active {
				pillBadge(tr("Active todo · whole-file CAS"))
			} else {
				pillBadge(tr("Draft · captured from Git"))
			}
			textArea(bind(&a.rebasePlanText)).Label(tr("Complete Git rebase todo")).
				Style(s.Height(editorHeight)).Disabled(liveBool(func() bool { return a.actionBusy }))
			mutedNote(tr("Change pick/reword/edit/squash/fixup/drop or reorder lines. Do not delete or duplicate lines; exec, update-ref, reset, label and merge directives are preserved."))
		}
		if now.err != "" {
			ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
		}
	})
}
