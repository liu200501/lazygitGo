package app

import (
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
)

func (a *app) agentReviewView() {
	review := &a.agents.review
	muted := s.TextColor(s.Palette.TextMuted)
	loading := live(func() bool { return review.loading })
	cannotAccept := live(func() bool { _, ok := a.agentAcceptEligibility(); return !ok })
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(10), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			navButton(tr("Back to tasks")).OnClick(handler(a.closeAgentReview))
			title := live(func() string { return review.title })
			ui.Text(title).Tooltip(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.DynamicOn(live(func() [2]int {
				current, total := agentBatchReviewCounts(a.agents.batch, review.taskID)
				return [2]int{current, total}
			}), func(counts [2]int) {
				if counts[0] > 0 {
					ui.Badge(trf("Review %d of %d", counts[0], counts[1]))
					flatIconButton("Next review", "Finish inspecting this task and open the next selected review; no readiness is inferred",
						continueIcon, 14, 4, nil, a.advanceAgentBatchReview)
				}
			})
			navButton(tr("Accept commits")).Disabled(cannotAccept).OnClick(handler(a.confirmAcceptAgentCommits))
			navButton(tr("Merge branch")).Disabled(cannotAccept).OnClick(handler(a.confirmMergeAgentTask))
			navButton(tr("Refresh review")).Disabled(loading).OnClick(handler(a.reloadAgentReview))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string { return trf("Base: %s", agentShortHash(review.base)) })).Style(muted).Selectable()
			ui.Show(live(func() bool { return review.head != "" }), func() {
				ui.Text(live(func() string { return trf("Captured HEAD: %s", agentShortHash(review.head)) })).Style(muted).Selectable()
			})
			worktree := live(func() string { return review.worktree })
			ui.Text(worktree).Tooltip(worktree).Style(muted, s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.DynamicOn(live(func() agentReviewMode { return review.mode }), func(current agentReviewMode) {
				for _, choice := range []struct {
					mode  agentReviewMode
					label string
				}{
					{agentReviewFinal, "Final files"},
					{agentReviewCommits, "Commit range"},
					{agentReviewDirty, "Dirty only"},
				} {
					make := navButton
					if current == choice.mode {
						make = navPrimaryButton
					}
					make(tr(choice.label)).Disabled(loading).OnClick(handler(func() { a.setAgentReviewMode(choice.mode) }))
				}
			})
		})
		ui.Text(tr("Final files compares the fixed base directly with commits, staged and unstaged edits, and untracked files as one net result.")).Style(muted)
		ui.Show(live(func() bool { return len(review.dirtyFiles) > 0 }), func() {
			ui.Text(tr("Accept is available after the agent commits its remaining staged, unstaged, and untracked output.")).
				Style(s.TextColor(s.Palette.Warning))
		})
		a.agentReviewExecution()
		a.agentCheckpointControls()
		type shape struct {
			loading bool
			err     string
		}
		ui.DynamicOn(live(func() shape { return shape{review.loading, review.err} }), func(now shape) {
			switch {
			case now.loading:
				loadingPane("Loading agent review", "Loading agent review…")
			case now.err != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Text(now.err).Style(s.TextColor(s.Palette.Danger)).Selectable()
					navButton(tr("Try again")).OnClick(handler(a.reloadAgentReview))
				})
			default:
				if review.listWidth <= 0 {
					review.listWidth = 280
				}
				a.collapsibleContentPaneSplit(&review.listWidth, &a.workspacePaneCollapsed[sectionAgents],
					"Expand review list", func() {
						islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(7), s.Padding(10))).Children(a.agentReviewList)
					}, func() {
						islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(a.agentReviewDiff)
					})
			}
		})
	})
}

func (a *app) agentReviewExecution() {
	review := &a.agents.review
	ui.DynamicOn(live(func() string { return review.taskID }), func(string) {
		if _, ok := a.agentReviewTask(); !ok {
			return
		}
		task := func() agentwork.Task { task, _ := a.agentReviewTask(); return task }
		busy := func() bool { return a.agents.mutating[review.taskID] }
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.End)).Children(func() {
			ui.TextArea(bind(&review.feedback)).Lines(2, 3).Placeholder(tr("Describe what the agent should change")).
				Element.Label(tr("Reviewer feedback")).Style(s.Grow(1), s.MinWidth(0))
			ui.Column().Style(s.Gap(8)).Children(func() {
				navButton(tr("Run tests")).Disabled(live(func() bool {
					current := task()
					running := current.LastTest != nil && current.LastTest.Status == agentwork.TestStatusRunning
					return busy() || running || current.Profile.TestCommand == ""
				})).OnClick(handler(func() { a.runAgentTests(review.taskID) }))
				navButton(tr("Request changes")).Disabled(live(func() bool {
					current := task()
					return busy() || current.Status != agentwork.StatusReadyForReview ||
						strings.TrimSpace(review.feedback) == "" || current.Profile.ResumeCommand == ""
				})).OnClick(handler(func() { a.requestAgentChanges(review.feedback) }))
			})
		})
		ui.DynamicOn(live(func() string { return agentViewKey(task().LastTest) }), func(string) {
			result := task().LastTest
			if result == nil {
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(trf("Last test: %s", tr(agentTestStatusLabel(result.Status)))).Style(s.FontWeight(s.Bold))
				if result.ExitCode != nil {
					ui.Text(trf("Exit code: %d", *result.ExitCode)).Style(s.TextColor(s.Palette.TextMuted))
				}
				ui.Text(result.Command).Tooltip(result.Command).
					Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			})
		})
	})
}

func agentTestStatusLabel(status agentwork.TestStatus) string {
	switch status {
	case agentwork.TestStatusRunning:
		return "Running"
	case agentwork.TestStatusPassed:
		return "Passed"
	case agentwork.TestStatusFailed:
		return "Failed"
	default:
		return string(status)
	}
}

func (a *app) agentCheckpointControls() {
	review := &a.agents.review
	muted := s.TextColor(s.Palette.TextMuted)
	// The newest checkpoint is chosen until the reader picks another.
	choose := func() {
		task, ok := a.agentReviewTask()
		if !ok || len(task.Checkpoints) == 0 {
			return
		}
		if _, selected := a.selectedAgentCheckpoint(task); !selected {
			review.checkpointID = task.Checkpoints[len(task.Checkpoints)-1].ID
			redraw()
		}
	}
	choose()
	ui.Watch(uiRevision().Get, func(_, _ int) { choose() })
	ui.DynamicOn(live(func() string {
		task, ok := a.agentReviewTask()
		if !ok {
			return ""
		}
		return agentViewKey(task.ID, task.Checkpoints)
	}), func(key string) {
		task, ok := a.agentReviewTask()
		if !ok {
			return
		}
		ids := make([]string, len(task.Checkpoints))
		for index, checkpoint := range task.Checkpoints {
			ids[index] = checkpoint.ID
		}
		busy := func() bool { return a.agents.checkpointBusy[task.ID] }
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.End)).Children(func() {
			if len(ids) > 0 {
				recordedInput(ui.Select(bind(&review.checkpointID), ids)).Label(tr("Task checkpoint")).Style(s.Grow(1), s.MinWidth(0))
			} else {
				ui.Text(tr("No task checkpoints yet.")).Style(muted, s.Grow(1))
			}
			navButton(tr("Create checkpoint")).Disabled(live(busy)).OnClick(handler(func() {
				a.createAgentCheckpoint(task.ID, "Manual review checkpoint", func(err error) {
					if err != nil || !review.open || review.taskID != task.ID {
						return
					}
					if current, found := a.agentReviewTask(); found && len(current.Checkpoints) > 0 {
						review.checkpointID = current.Checkpoints[len(current.Checkpoints)-1].ID
					}
				})
			}))
			navButton(tr("Restore checkpoint")).Disabled(live(func() bool {
				_, found := a.selectedAgentCheckpoint(task)
				return busy() || !found
			})).OnClick(handler(func() { a.confirmRestoreAgentCheckpoint(task, review.checkpointID) }))
		})
		ui.DynamicOn(live(func() string { return review.checkpointID }), func(string) {
			checkpoint, found := a.selectedAgentCheckpoint(task)
			if !found {
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(checkpoint.Reason).Tooltip(checkpoint.Reason).
					Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				ui.Text(trf("Captured HEAD: %s", agentShortHash(checkpoint.HeadCommit))).Style(muted)
				ui.Text(checkpoint.CreatedAt.Local().Format("2006-01-02 15:04")).Style(muted)
			})
		})
		ui.Text(tr("Checkpoints preserve staged, unstaged, and untracked WIP. Restore requires the captured HEAD and saves the current WIP first.")).Style(muted)
	})
}

func (a *app) confirmRestoreAgentCheckpoint(task agentwork.Task, checkpointID string) {
	checkpoint, ok := a.selectedAgentCheckpoint(task)
	if !ok || checkpoint.ID != checkpointID || a.agents.checkpointBusy[task.ID] {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Restore agent checkpoint",
		message:      trf("Restore %s?", checkpoint.Reason),
		detail:       tr("lazygitGo saves the current WIP first, then restores the checkpoint's staged, unstaged, and untracked files. Newer commits prevent restoration."),
		confirmLabel: "Restore checkpoint",
		run: func() {
			a.restoreAgentCheckpoint(task.ID, checkpoint.ID)
		},
	})
}

func (a *app) agentReviewList() {
	review := &a.agents.review
	type shape struct {
		mode  agentReviewMode
		count int
	}
	current := func() shape {
		switch review.mode {
		case agentReviewCommits:
			return shape{review.mode, len(review.commits)}
		case agentReviewDirty:
			return shape{review.mode, len(review.dirtyFiles)}
		}
		return shape{review.mode, len(review.finalFiles)}
	}
	ui.DynamicOn(live(current), func(now shape) {
		title := tr("Final files")
		switch now.mode {
		case agentReviewCommits:
			title = tr("Agent commits")
		case agentReviewDirty:
			title = tr("Uncommitted files")
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Badge(strconv.Itoa(now.count))
			paneCollapseButton(&a.workspacePaneCollapsed[sectionAgents], "Collapse review list")
		})
		if now.count == 0 {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("Nothing to show in this view")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		rows := func() []agentReviewRow {
			trackUI()
			var out []agentReviewRow
			switch review.mode {
			case agentReviewCommits:
				for _, commit := range review.commits {
					out = append(out, agentReviewRow{key: commit.Hash, label: commit.Subject, hash: commit.ShortHash, commit: true})
				}
			case agentReviewDirty:
				for _, file := range review.dirtyFiles {
					out = append(out, agentReviewRow{key: fmt.Sprintf("%s:%t:%t", file.Path, file.Staged, file.Unstaged),
						label: file.Path, status: file.Status, added: file.LinesAdded, deleted: file.LinesDeleted})
				}
			default:
				for _, file := range review.finalFiles {
					out = append(out, agentReviewRow{key: file.Path + "\x00" + file.PreviousPath,
						label: file.Path, status: file.Status, added: file.LinesAdded, deleted: file.LinesDeleted})
				}
			}
			return out
		}
		review.list.Selected = &review.selectedRow
		review.list.Key = func(index int) any { return rows()[index].key }
		review.list.Label = func(index int) string { return rows()[index].label }
		review.list.Chosen = func(index int) { a.selectAgentReviewRow(index) }
		list := a.keyboardList(&review.list, rows, func(r agentReviewRow) agentReviewRow { return r },
			func(item agentReviewRow, row ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 8)).Children(func() {
					if item.commit {
						ui.Text(item.label).Tooltip(item.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
						ui.Text(item.hash).Style(rowStatusColor(row, s.Palette.TextMuted))
						return
					}
					fileTypeMark(item.label, 13, row.Selected)
					ui.Text(item.label).Tooltip(item.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
					ui.DynamicOn(row.Selected, func(selected bool) {
						fileDiffStatCounts(item.label, item.added, item.deleted, selected)
					})
					statusSlot(statusLetter(item.status), rowStatusColor(row, s.Palette.Warning))
				})
			})
		list.Style(s.Grow(1), s.MinHeight(0))
	})
}

// agentReviewRow is a commit or a file of the review's list.
type agentReviewRow struct {
	key, label, status, hash string
	added, deleted           int
	commit                   bool
}

func (a *app) agentReviewDiff() {
	review := &a.agents.review
	// What is shown is read as it is chosen.
	read := func() bool {
		type reading struct {
			files, diff bool
			key         string
		}
		now := func() reading { return reading{review.commitFiles != nil, review.diffLoading, review.diffKey} }
		before := now()
		if review.mode == agentReviewCommits {
			if _, ok := a.selectedAgentReviewCommit(); !ok {
				return false
			}
			if review.commitFiles == nil {
				a.requestAgentReviewCommitFiles()
				return now() != before
			}
		}
		if a.agentReviewFileLabel() != "" {
			a.requestAgentReviewDiff()
		}
		return now() != before
	}
	read()
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if read() {
			redraw()
		}
	})
	ui.DynamicOn(live(func() string {
		commit, _ := a.selectedAgentReviewCommit()
		return agentViewKey(review.mode, commit.Hash, review.commitFiles, review.selectedCommitFile, a.agentReviewFileLabel(),
			review.diffLoading, review.diffError, fmt.Sprintf("%p", review.diffState))
	}), func(string) { a.agentReviewDiffContent() })
}

func (a *app) agentReviewDiffContent() {
	review := &a.agents.review
	muted := s.TextColor(s.Palette.TextMuted)
	if review.mode == agentReviewCommits {
		commit, ok := a.selectedAgentReviewCommit()
		if !ok {
			message := tr("Select a commit to inspect its files")
			a.emptyRegion("empty-agent-commit", message,
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Text(message).Style(muted)
			})
			return
		}
		ui.Text(commit.Subject).Style(s.FontWeight(s.Bold)).Selectable()
		ui.Text(commit.Hash).Style(muted).Selectable()
		if review.commitFiles == nil {
			loadingPane("Loading commit files", "Loading commit files…")
			return
		}
		if len(review.commitFiles) == 0 {
			ui.Text(tr("This commit has no changed files")).Style(muted)
			return
		}
		paths := make([]string, len(review.commitFiles))
		for index, file := range review.commitFiles {
			paths[index] = file.Path
		}
		chosen := bindFunc(func() string { return review.selectedCommitFile }, func(path string) {
			if path != review.selectedCommitFile {
				review.selectedCommitFile = path
				a.clearAgentReviewDiff()
			}
		})
		recordedInput(ui.Select(chosen, paths)).Label(tr("Commit file"))
	}
	path := a.agentReviewFileLabel()
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		if path == "" {
			ui.Text(tr("Select a file to see its diff.")).Style(muted, s.Grow(1))
		} else {
			ui.Text(path).Tooltip(path).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		}
		navButton(tr("Send file to worktree")).
			Disabled(live(func() bool { return review.diffPatch == "" || review.diffLoading || a.actionBusy })).
			OnClick(handler(a.sendAgentReviewFile))
		a.diffViewOptions()
	})
	if path == "" {
		return
	}
	switch {
	case review.diffLoading:
		loadingPane("Loading diff", "Loading diff…")
	case review.diffError != "":
		ui.Text(review.diffError).Style(s.TextColor(s.Palette.Danger)).Selectable()
	case review.diffState != nil:
		a.keyboardDiffViewer(review.diffState)
	default:
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(tr("No textual diff")).Style(muted)
		})
	}
}
