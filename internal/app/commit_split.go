package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	commitSplitLabel  = "Split into several commits"
	commitSplitDetail = "Group the changed files into separate commits, after a preview you can change"
	// commitSplitShownFiles is how many files of a commit show until all are
	// asked for.
	commitSplitShownFiles = 8
)

// commitSplitPart is one commit of the preview.
type commitSplitPart struct {
	summary *ui.Signal[string]
	files   []int
	all     bool // every file shows, not only the first ones
}

type commitSplitUIState struct {
	open    bool
	loading bool
	err     string
	plan    repository.CommitSplitPlan
	parts   []*commitSplitPart
	// out are the files that go into no commit.
	out []int
	// revision counts the changes of the preview's shape, for its rows.
	revision   uint64
	token      uint64
	generation uint64
	cancel     context.CancelFunc
}

// canSplitCommit reports whether there are changes to divide.
func (a *app) canSplitCommit() bool {
	_, ok := a.session.(repository.CommitSplitSession)
	return ok && !a.jjMode() && a.canMutateGitWorkspace() && !a.commitBlockedByOperation() && len(a.snapshot.Files) > 1
}

func commitSplitState(ctx commandContext) commandState {
	state := repositoryState(ctx)
	state.Visible = ctx.App == nil || !ctx.App.jjMode()
	if state.Enabled && !ctx.App.canSplitCommit() {
		state.Enabled = false
		state.DisabledReason = "There are not enough changed files to split"
	}
	return state
}

// openCommitSplit suggests how to divide the changes.
func (a *app) openCommitSplit() {
	if a.actionBusy || !a.canSplitCommit() {
		return
	}
	a.closeCommitSplit()
	state := &a.commitSplit
	session := a.session.(repository.CommitSplitSession)
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	token := state.token + 1
	*state = commitSplitUIState{open: true, loading: true, generation: a.generation, token: token, cancel: cancel}
	go func() {
		defer a.recoverBackground()
		plan, err := session.PlanCommitSplit(ctx)
		a.update(func() {
			if !state.open || state.token != token || state.generation != a.generation {
				return
			}
			state.loading = false
			state.revision++
			switch {
			case errors.Is(err, repository.ErrNothingToSplit):
				state.err = tr("There are not enough changed files to split")
			case err != nil:
				state.err = safeError(err)
			default:
				state.plan = plan
				for _, part := range plan.Parts {
					state.parts = append(state.parts, newCommitSplitPart(part.Summary, part.Files))
				}
			}
		})
	}()
}

func newCommitSplitPart(summary string, files []int) *commitSplitPart {
	return &commitSplitPart{summary: ui.NewSignal(summary).OwnedWrite(), files: slices.Clone(files)}
}

func (a *app) closeCommitSplit() {
	if a.commitSplit.cancel != nil {
		a.commitSplit.cancel()
		a.commitSplit.cancel = nil
	}
	a.commitSplit.open = false
}

// place is the commit file i goes into, counted from 0, or -1.
func (state *commitSplitUIState) place(i int) int {
	return slices.IndexFunc(state.parts, func(part *commitSplitPart) bool { return slices.Contains(part.files, i) })
}

// move puts file i into commit to: -1 leaves it out, and one past the last
// commit makes a new one. A commit left without files goes away.
func (state *commitSplitUIState) move(i, to int) {
	from := state.place(i)
	if from == to {
		return
	}
	remove := func(files []int) []int {
		return slices.DeleteFunc(files, func(file int) bool { return file == i })
	}
	add := func(files []int) []int {
		files = append(files, i)
		slices.Sort(files)
		return files
	}
	state.out = remove(state.out)
	switch {
	case to < 0:
		state.out = add(state.out)
	case to >= len(state.parts):
		state.parts = append(state.parts, newCommitSplitPart("", []int{i}))
	default:
		state.parts[to].files = add(state.parts[to].files)
	}
	if from >= 0 {
		if state.parts[from].files = remove(state.parts[from].files); len(state.parts[from].files) == 0 {
			state.parts = slices.Delete(state.parts, from, from+1)
		}
	}
	state.revision++
}

// join puts the files of commit n into the one above it, whose message stays.
func (state *commitSplitUIState) join(n int) {
	if n < 1 || n >= len(state.parts) {
		return
	}
	above := state.parts[n-1]
	above.files = append(above.files, state.parts[n].files...)
	slices.Sort(above.files)
	if strings.TrimSpace(above.summary.Peek()) == "" {
		above.summary.Set(state.parts[n].summary.Peek())
	}
	state.parts = slices.Delete(state.parts, n, n+1)
	state.revision++
}

func (state *commitSplitUIState) swap(n, with int) {
	if min(n, with) < 0 || max(n, with) >= len(state.parts) {
		return
	}
	state.parts[n], state.parts[with] = state.parts[with], state.parts[n]
	state.revision++
}

// ready reports whether every commit has a message.
func (state *commitSplitUIState) ready() bool {
	return !state.loading && len(state.parts) > 0 && !slices.ContainsFunc(state.parts, func(part *commitSplitPart) bool {
		return strings.TrimSpace(part.summary.Get()) == ""
	})
}

// runCommitSplit makes the commits. Changes that are not staged yet are staged
// first, so that the checks of an ordinary commit look at them too. The dialog
// stays until the commits are made: a refusal leaves the groups as they were
// arranged.
func (a *app) runCommitSplit() {
	state := &a.commitSplit
	if !state.open || a.actionBusy || a.commitChecking || !state.ready() {
		return
	}
	state.err = ""
	token, plan := state.token, state.plan
	var parts []repository.CommitPart
	var stage []repository.File
	for _, part := range state.parts {
		parts = append(parts, repository.CommitPart{Files: slices.Clone(part.files), Summary: strings.TrimSpace(part.summary.Peek())})
		for _, i := range part.files {
			stage = append(stage, repository.File{Path: plan.Files[i].Path})
		}
	}
	same := func() bool { return state.open && state.token == token }
	commit := func() {
		if !same() {
			return
		}
		a.beginRepositoryActionMessage(trf("Made %d commits", len(parts)), "", func(ctx context.Context, session repository.Session) error {
			splitter, ok := session.(repository.CommitSplitSession)
			if !ok {
				return errors.New("splitting commits is not available")
			}
			err := splitter.CommitSplit(ctx, plan, parts)
			var stopped *repository.SplitStoppedError
			// With some commits made, or the changes moved, the preview is no
			// longer true.
			if errors.As(err, &stopped) || errors.Is(err, repository.ErrSplitChanged) {
				a.update(func() {
					if same() {
						a.closeCommitSplit()
					}
				})
			} else if err != nil {
				a.update(func() {
					if same() {
						state.err = safeError(err)
					}
				})
			}
			return err
		}, func() {
			if same() {
				a.closeCommitSplit()
			}
		})
	}
	// The app's own hooks judge one message at a time.
	var guard func(n int)
	guard = func(n int) {
		if n == len(parts) {
			commit()
			return
		}
		a.guardCommit(parts[n].Summary, "", func() { guard(n + 1) })
	}
	check := func() { a.afterStagedCheck(func() { guard(0) }) }
	if plan.Staged {
		check()
		return
	}
	a.beginRepositoryActionMessage(trf("Staged %d files", len(stage)), "", func(ctx context.Context, session repository.Session) error {
		return requireChangesSession(session).StageFiles(ctx, stage)
	}, func() {
		if same() {
			check()
		}
	})
}

func (a *app) commitSplitModal() {
	state := &a.commitSplit
	shown := func() bool { return state.open && state.generation == a.generation }
	a.actionDialog(shown, 860, commitSplitLabel, a.closeCommitSplit, func(panel, _ ui.Element) {
		panel.Style(s.Height(listDialogHeight))
		muted := s.TextColor(s.Palette.TextMuted)
		a.dialogHeader(splitBelowIcon, tr(commitSplitLabel), func() string {
			if state.loading || state.err != "" && len(state.parts) == 0 {
				return tr(commitSplitDetail)
			}
			if state.plan.Staged {
				return tr("Only what is staged is divided. Changes that are not staged stay as they are.")
			}
			return tr("Nothing is staged, so every change is divided.")
		}, "Close", a.closeCommitSplit)
		ui.Divider()
		type shape struct {
			token, revision uint64
			loading         bool
		}
		dialogRest(func() {
			ui.DynamicOn(live(func() shape { return shape{state.token, state.revision, state.loading} }), func(now shape) {
				switch {
				case now.loading:
					dialogMiddle(func() {
						ui.Spinner().Label(tr("Grouping the changes…"))
						ui.Text(tr("Grouping the changes…")).Style(muted)
					})
				case len(state.plan.Files) < 2:
					dialogMiddle(func() { ui.Text(state.err).Style(muted, s.MinWidth(0)).Selectable() })
				default:
					ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 8, 0, 0)).Children(func() {
							for n, part := range state.parts {
								a.commitSplitCard(n, part)
							}
							if len(state.out) > 0 {
								commitSplitPanel(func() {
									ui.Text(tr("Not committed")).Style(s.FontWeight(s.Bold))
									for _, i := range state.out {
										a.commitSplitFile(i, -1)
									}
								})
							}
						})
					})
				}
			})
		})
		ui.Show(live(func() bool { return !state.loading && len(state.plan.Files) > 1 }), func() {
			ui.Show(live(func() bool { return state.err != "" }), func() {
				ui.Text(live(func() string { return state.err })).Style(s.TextColor(s.Palette.Danger), smallText(1)).Selectable()
			})
			ui.Text(tr("Files are grouped by their names and by what was committed together before. Check the groups: a commit may not build on its own.")).
				Style(muted, smallText(1))
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(live(func() string {
					return trf("%d files into %d commits", len(state.plan.Files)-len(state.out), len(state.parts))
				})).Style(muted, s.Grow(1), s.MinWidth(0))
				busy := func() bool { return a.actionBusy || a.commitChecking }
				dialogSecondaryButton(tr("Cancel")).Disabled(live(busy)).OnClick(handler(a.closeCommitSplit))
				ui.DynamicOn(live(func() int { return len(state.parts) }), func(count int) {
					navPrimaryButton(trf("Make %d commits", count)).
						Disabled(live(func() bool { return busy() || !state.ready() })).OnClick(handler(a.runCommitSplit))
				})
			})
		})
	})
}

func commitSplitPanel(body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(body)
}

func (a *app) commitSplitCard(n int, part *commitSplitPart) {
	state := &a.commitSplit
	commitSplitPanel(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(strconv.Itoa(n+1)).Style(s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Bold), s.MinWidth(18))
			recordedField(textInput(part.summary).Placeholder(tr("Commit message")).Element).
				Label(trf("Message of commit %d", n+1)).Style(s.Grow(1), s.MinWidth(0))
			iconButton("Join with the commit above", "Join with the commit above", mergeIcon,
				func() bool { return n == 0 }, func() { state.join(n) })
			iconButton("Move commit up", "Make this commit earlier", arrowUpIcon,
				func() bool { return n == 0 }, func() { state.swap(n, n-1) })
			iconButton("Move commit down", "Make this commit later", arrowDownIcon,
				func() bool { return n == len(state.parts)-1 }, func() { state.swap(n, n+1) })
		})
		shown := part.files
		if !part.all && len(shown) > commitSplitShownFiles+1 {
			shown = shown[:commitSplitShownFiles]
		}
		for _, i := range shown {
			a.commitSplitFile(i, n)
		}
		if more := len(part.files) - len(shown); more > 0 {
			ui.Row().Children(func() {
				dialogSecondaryButton(trf("Show %d more files", more)).OnClick(handler(func() {
					part.all = true
					state.revision++
				}))
			})
		}
	})
}

// commitSplitFile is a file's row, with the commit it goes into.
func (a *app) commitSplitFile(i, n int) {
	state := &a.commitSplit
	file := state.plan.Files[i]
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		color := s.Palette.Warning
		switch file.Status {
		case "A":
			color = s.Palette.Success
		case "D":
			color = s.Palette.Danger
		}
		ui.Text(file.Status).Style(s.TextColor(color), s.FontWeight(s.Bold), smallText(1), s.MinWidth(18))
		name := file.Path
		if file.PreviousPath != "" {
			name = file.PreviousPath + " → " + file.Path
		}
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(name)
		choices := make([]string, 0, len(state.parts)+2)
		for k := range state.parts {
			choices = append(choices, trf("Commit %d", k+1))
		}
		choices = append(choices, tr("New commit"), tr("Leave out"))
		at := n
		if at < 0 {
			at = len(choices) - 1
		}
		pick := bindFunc(func() string { return choices[at] }, func(chosen string) {
			to := slices.Index(choices, chosen)
			if to == len(choices)-1 {
				to = -1
			}
			state.move(i, to)
		})
		recordedInput(selectField(pick, choices)).Label(trf("Where %s goes", file.Path)).
			Style(s.Width(150), s.NoShrink(true))
	})
}
