package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// branchMergeCheck is the "check merge conflicts toward" dialog: one branch,
// the branch it would be merged into, and what that merge would hit. Nothing
// in the repository changes.
type branchMergeCheck struct {
	open    bool
	source  string
	target  string
	running bool
	done    bool
	err     string
	result  repository.MergeCheck
	cancel  context.CancelFunc
	// token tells a result that was stopped or replaced from the current one.
	token int
}

func (a *app) openBranchMergeCheck(source string) {
	a.cancelBranchMergeCheck()
	a.mergeCheck = branchMergeCheck{open: true, source: source, token: a.mergeCheck.token + 1}
}

func (a *app) closeBranchMergeCheck() {
	a.cancelBranchMergeCheck()
	a.mergeCheck.open = false
}

func (a *app) cancelBranchMergeCheck() {
	if a.mergeCheck.cancel != nil {
		a.mergeCheck.cancel()
		a.mergeCheck.cancel = nil
	}
	a.mergeCheck.running = false
	a.mergeCheck.token++
}

// startBranchMergeCheck merges the source into the target in memory.
func (a *app) startBranchMergeCheck(target string) {
	a.cancelBranchMergeCheck()
	state := &a.mergeCheck
	state.target, state.done, state.err, state.result = target, false, "", repository.MergeCheck{}
	session := a.session
	if session == nil || target == "" {
		return
	}
	state.running = true
	token, source, generation := state.token, state.source, a.generation
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.cancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		var check repository.MergeCheck
		var err error
		if checker, ok := session.(mergeCheckSession); ok {
			check, err = checker.CheckMerge(ctx, target, source)
		} else {
			err = repository.ErrMergeCheckUnsupported
		}
		a.update(func() {
			if generation != a.generation || token != a.mergeCheck.token {
				return
			}
			a.mergeCheck.running, a.mergeCheck.cancel = false, nil
			switch {
			case errors.Is(err, repository.ErrMergeCheckUnsupported):
				a.mergeCheck.err = tr("This Git cannot check a merge without doing it; Git 2.38 or newer is needed.")
			case err != nil:
				a.mergeCheck.err = safeError(err)
			default:
				a.mergeCheck.result, a.mergeCheck.done = check, true
			}
		})
	}()
}

// mergeCheckTargets are the local branches the source could be merged into.
func (a *app) mergeCheckTargets(source string) []string {
	var names []string
	for _, branch := range a.snapshot.Branches {
		if branch.Name != source && !branch.DetachedHead {
			names = append(names, branch.Name)
		}
	}
	return names
}

func (a *app) branchMergeCheckModal() {
	a.actionDialog(func() bool { return a.confirm == nil && a.mergeCheck.open }, 520, "Check merge conflicts", a.closeBranchMergeCheck, func(_, _ ui.Element) {
		a.dialogHeader(conflictIcon, tr("Check merge conflicts"), func() string {
			return trf("Merging %s into…", a.mergeCheck.source)
		}, "Close merge conflict check", a.closeBranchMergeCheck)
		prompt := tr("Choose a branch")
		ui.DynamicOn(live(func() string { return a.mergeCheck.source }), func(source string) {
			names := append([]string{prompt}, a.mergeCheckTargets(source)...)
			choice := bindFunc(func() string {
				if a.mergeCheck.target == "" {
					return prompt
				}
				return a.mergeCheck.target
			}, func(name string) {
				if name != prompt && slices.Contains(names, name) {
					a.startBranchMergeCheck(name)
				}
			})
			recordedButton(selectField(choice, names)).Label(tr("Merge target")).Style(s.Width(s.Fill))
		})
		ui.DynamicOn(live(func() string { return a.mergeCheckSummary() }), func(string) { a.mergeCheckResult() })
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Close")).OnClick(handler(a.closeBranchMergeCheck))
		})
	})
}

// mergeCheckSummary keys the result so it is drawn again when it changes.
func (a *app) mergeCheckSummary() string {
	m := a.mergeCheck
	return fmt.Sprintf("%t %t %q %q %d", m.running, m.done, m.err, m.target, len(m.result.Conflicts))
}

func (a *app) mergeCheckResult() {
	m := a.mergeCheck
	switch {
	case m.running:
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Label(tr("Checking merge conflicts"))
			ui.Text(trf("Checking %s into %s…", m.source, m.target)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			bareIconButton("Cancel conflict check", "Stop checking for merge conflicts", closeIcon, a.cancelBranchMergeCheck)
		})
	case m.err != "":
		ui.Text(m.err).Style(s.TextColor(s.Palette.Danger))
	case m.done && len(m.result.Conflicts) == 0:
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(checkCircleIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Success))
			ui.Text(trf("No conflicts: %s merges into %s cleanly.", m.source, m.target)).Style(s.TextColor(s.Palette.Success))
		})
	case m.done:
		files := len(m.result.Conflicts)
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Warning))
				ui.Text(trf("%d conflicting file(s) when merging %s into %s", files, m.source, m.target)).
					Style(s.TextColor(s.Palette.Warning), s.FontWeight(s.Bold))
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(220)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					for _, conflict := range m.result.Conflicts {
						ui.Text(conflict.Path).Style(smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(conflict.Path)
					}
				})
			})
		})
	default:
		mutedNote(tr("Choose the branch to merge into. Nothing in the repository changes."))
	}
}
