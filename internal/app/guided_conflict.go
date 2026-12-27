package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type guidedStageExplanation struct {
	title, short, full string
}

func guidedConflictStageExplanation(tab int) guidedStageExplanation {
	switch tab {
	case 0:
		return guidedStageExplanation{
			title: "Base: common ancestor",
			short: "Read-only original code from Git stage 1.",
			full:  "Compare the common ancestor with both sides before choosing a resolution.",
		}
	case 1:
		return guidedStageExplanation{
			title: "Current: your branch",
			short: "Read-only current-branch content from Git stage 2.",
			full:  "Read what your branch changed relative to the common ancestor.",
		}
	case 2:
		return guidedStageExplanation{
			title: "Incoming: other branch",
			short: "Read-only incoming content from Git stage 3.",
			full:  "Read what the incoming branch changed relative to the common ancestor.",
		}
	default:
		return guidedStageExplanation{
			title: "Result: editable resolution",
			short: "Choose a side or edit the working-tree resolution.",
			full:  "Review the Result, then use Mark resolved to stage the file exactly as it is.",
		}
	}
}

// guidedConflictStageGuide is scoped to the section the reader actually sees.
// Its own measured pane, not the window, selects page-length or concise help.
func (a *app) guidedConflictStageGuide() {
	card := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Gap(4), s.Padding(7, 9),
		s.Background(s.Palette.Accent.Alpha(0.06)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.22)), cockpitRadius(0)).
		Label(tr("Conflict guidance"))
	size := card.Size()
	wide := func() bool { return size.Get().Width >= 480 }
	stage := live(func() int { return a.conflictStageTab })
	explanation := func() guidedStageExplanation { return guidedConflictStageExplanation(stage()) }
	card.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
			ui.Text(func() string { return tr(a.conflictWord(explanation().title)) }).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
			ui.Show(live(func() bool { return a.conflictState != nil && len(a.conflictState.regions) > 0 }), func() {
				pillBadge(live(func() string {
					if state := a.conflictState; state != nil {
						return trf("Hunk %d of %d", state.selected+1, len(state.regions))
					}
					return ""
				}))
			})
		})
		ui.Text(func() string {
			message := explanation()
			if wide() {
				return tr(a.conflictWord(message.full))
			}
			return tr(a.conflictWord(message.short))
		}).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		ui.Show(func() bool { return wide() && stage() != 3 }, func() {
			ui.Text(tr("This stage is read-only; Result remains editable in its own view.")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		})
	})
}

// guidedOperationStep is a position in the resolution workflow, not saved
// progress. The current position is derived from the live operation, selected
// file and Result on every frame.
type guidedOperationStep int

const (
	guidedReadConflict guidedOperationStep = iota
	guidedChooseResult
	guidedMarkResolved
	guidedReviewStaged
	guidedContinue
)

func (a *app) guidedOperationSelection() (repository.File, bool) {
	if change, ok := a.selectedChange(); ok {
		return change.file, true
	}
	if a.conflictState != nil {
		return repository.File{Path: a.conflictState.path, HasMergeConflicts: true}, true
	}
	if a.conflictSides != nil {
		return a.conflictSides.file, true
	}
	return repository.File{}, false
}

func (a *app) guidedOperationCurrentStep() guidedOperationStep {
	if conflictedFileCount(a.snapshot.Files) > 0 {
		file, selected := a.guidedOperationSelection()
		if !selected || !file.HasMergeConflicts || a.conflictStageTab != 3 {
			return guidedReadConflict
		}
		if a.conflictState != nil && a.conflictState.path == file.Path && len(a.conflictState.regions) == 0 {
			return guidedMarkResolved
		}
		return guidedChooseResult
	}
	if hasStagedFiles(a.snapshot.Files) {
		return guidedReviewStaged
	}
	return guidedContinue
}

func guidedOperationStepStatus(step, current guidedOperationStep, continueAvailable bool) string {
	if step == current {
		return tr("Current")
	}
	if step < current {
		return tr("Earlier")
	}
	if step == guidedContinue && continueAvailable {
		return tr("Available")
	}
	return tr("Next")
}

// guidedOperationGuide teaches the existing workflow from real repository
// state. Earlier/Current/Next describe position without claiming that a step
// completed; in particular, an unmerged file never gets a false resolved tick.
func (a *app) guidedOperationGuide() {
	ui.Show(live(func() bool { return a.guidedOperationGuideHidden }), func() {
		compactTextButton(navButton(tr("Show guide"))).Label(tr("Show guided conflict instructions")).
			OnClick(handler(func() { a.guidedOperationGuideHidden = false }))
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Padding(10), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), cockpitRadius(0)).Label(tr("Guided conflict resolution")).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Guided conflict resolution")).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
				compactTextButton(navButton(tr("Hide guide"))).Label(tr("Hide guided conflict instructions")).
					OnClick(handler(func() { a.guidedOperationGuideHidden = true }))
			})
			a.guidedOperationFile()
			a.guidedOperationChecklist()
			a.guidedOperationRecovery()
		})
	})
}

func (a *app) guidedOperationFile() {
	remaining := live(func() int { return conflictedFileCount(a.snapshot.Files) })
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(6), s.Wrap(true)).Children(func() {
		ui.DynamicOn(live(func() string {
			if state := a.snapshot.OperationState; state != nil {
				return operationProgress(*state)
			}
			return ""
		}), func(progress string) {
			if progress != "" {
				pillBadge(progress)
			}
		})
		ui.Show(func() bool { return remaining() > 0 }, func() {
			ui.Text(func() string {
				n := remaining()
				return trf("%d file%s with conflicts", n, plural(n))
			}).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger), smallText(1))
		}, func() {
			ui.Text(tr("No conflicts left to resolve")).Style(s.TextColor(s.Palette.Success), smallText(1))
		})
	})
	ui.DynamicOn(live(func() string {
		file, _ := a.guidedOperationSelection()
		return file.Path
	}), func(path string) {
		if path == "" {
			return
		}
		ui.Text(trf("File: %s", path)).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		hunk := live(func() string {
			if state := a.conflictState; state != nil && state.path == path && len(state.regions) > 0 {
				return trf("Hunk %d of %d", state.selected+1, len(state.regions))
			}
			return ""
		})
		ui.Show(func() bool { return hunk() != "" }, func() {
			ui.Text(hunk).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}

func (a *app) guidedOperationChecklist() {
	current := live(a.guidedOperationCurrentStep)
	canContinue := live(func() bool {
		return conflictedFileCount(a.snapshot.Files) == 0 && a.operationCan(repository.OperationActionContinue)
	})
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Label(tr("Conflict resolution checklist")).Children(func() {
		for i, label := range []string{"Read conflict", "Choose or edit Result", "Mark resolved", "Review staged", "Continue"} {
			step := guidedOperationStep(i)
			status := func() string { return guidedOperationStepStatus(step, current(), canContinue()) }
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(7)).
				Label(func() string { return tr(label) + ": " + status() }).Children(func() {
				ui.Text(tr(label)).Style(s.Grow(1), s.MinWidth(0))
				pillBadge(status).Style(smallText(2), s.TextColor(func() s.Color {
					switch {
					case step == current():
						return s.Palette.Accent
					case step == guidedContinue && canContinue():
						return s.Palette.Success
					default:
						return s.Palette.TextMuted
					}
				}))
			})
		}
	})
}

func (a *app) guidedOperationRecovery() {
	muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
	ui.Text(tr("Made a mistake here? Restore unresolved returns the saved unresolved file and Git stages.")).Style(muted)
	ui.Dynamic(func() {
		trackUI()
		file, _ := a.guidedOperationSelection()
		record, available := a.latestFileRecovery(file.Path, true)
		if !available {
			ui.Text(tr("No recovery is available for the selected file.")).Style(muted)
			if a.hasRestorableFileRecovery() {
				compactTextButton(navButton(tr("Show recovery and checkpoints"))).OnClick(handler(a.openConflictRecovery))
			}
			return
		}
		status, tip := fileRecoveryStatus(record)
		color, label := s.Palette.Accent, tr("Restore unresolved")
		if record.Status == repository.FileRecoveryInterrupted {
			color, label = s.Palette.Danger, tr("Retry")
		}
		ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(7), s.Align(s.Center), s.Wrap(true)).Children(func() {
			pillBadge(status).Style(s.Background(color.Alpha(0.14)), s.TextColor(color)).Tooltip(tr(tip))
			compactTextButton(navButton(label)).Label(label).
				Tooltip(tr("Restore this saved state; newer changes to the same file stop the compare-and-swap")).
				Disabled(live(func() bool { return a.actionBusy })).OnClick(handler(func() { a.confirmRestoreFileRecovery(record) }))
		})
		if record.Status == repository.FileRecoveryInterrupted && record.Error != "" {
			ui.Text(record.Error).Style(s.TextColor(s.Palette.Danger), smallText(2), s.MinWidth(0), s.MaxWidth(s.Percent(100)))
		}
	})
}
