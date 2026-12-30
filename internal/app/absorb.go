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
	absorbLabel = "Absorb staged changes"
	// absorbPreviewLines is how many lines of each side of a hunk are shown.
	absorbPreviewLines = 4
)

type absorbState struct {
	open    bool
	loading bool
	// includePushed also offers the commits a remote already has.
	includePushed bool
	err           string
	plan          repository.AbsorbPlan
	// picks hold, for each hunk, the name of where it goes.
	picks      []*ui.Signal[string]
	token      uint64
	generation uint64
	cancel     context.CancelFunc
}

// openAbsorb shows where each staged hunk would go.
func (a *app) openAbsorb() {
	if _, ok := a.session.(repository.AbsorbSession); !ok || a.actionBusy {
		return
	}
	a.closeAbsorb()
	a.absorb = absorbState{open: true, generation: a.generation, token: a.absorb.token}
	a.readAbsorbPlan()
}

func (a *app) closeAbsorb() {
	if a.absorb.cancel != nil {
		a.absorb.cancel()
		a.absorb.cancel = nil
	}
	a.absorb.open = false
}

func (a *app) readAbsorbPlan() {
	state := &a.absorb
	session, ok := a.session.(repository.AbsorbSession)
	if !ok {
		return
	}
	if state.cancel != nil {
		state.cancel()
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	state.token++
	state.loading, state.err, state.cancel = true, "", cancel
	state.plan, state.picks = repository.AbsorbPlan{}, nil
	token, pushed := state.token, state.includePushed
	go func() {
		defer a.recoverBackground()
		plan, err := session.PlanAbsorb(ctx, pushed)
		a.update(func() {
			if !state.open || state.token != token || state.generation != a.generation {
				return
			}
			state.loading = false
			switch {
			case errors.Is(err, repository.ErrNothingStaged):
				state.err = tr("Stage the changes to absorb first.")
			case errors.Is(err, repository.ErrNothingToAbsorbInto):
				state.err = tr("No commit here can take the changes. Commits already pushed are left out unless you include them.")
			case errors.Is(err, context.Canceled):
			case err != nil:
				state.err = safeError(err)
			default:
				state.plan = plan
				for _, hunk := range plan.Hunks {
					state.picks = append(state.picks, ui.NewSignal(absorbChoice(plan, hunk.Target)).OwnedWrite())
				}
			}
		})
	}()
}

// absorbChoice names where a hunk goes: a commit of the plan, or nowhere.
func absorbChoice(plan repository.AbsorbPlan, target int) string {
	if target < 0 || target >= len(plan.Commits) {
		return tr("Keep staged")
	}
	commit := plan.Commits[target]
	return commit.ShortHash + " " + commit.Subject
}

// absorbChoices are where a hunk may go: nowhere, its own commit and the newer
// ones.
func absorbChoices(plan repository.AbsorbPlan, hunk repository.AbsorbHunk) []string {
	choices := []string{absorbChoice(plan, -1)}
	for i := 0; i <= hunk.Oldest && i < len(plan.Commits); i++ {
		choices = append(choices, absorbChoice(plan, i))
	}
	return choices
}

// absorbTargets reads the choices back as commit indexes, with how many hunks
// are absorbed and into how many commits.
func (a *app) absorbTargets() (targets []int, hunks, commits int) {
	state := &a.absorb
	into := map[int]bool{}
	for i, pick := range state.picks {
		target := slices.Index(absorbChoices(state.plan, state.plan.Hunks[i]), pick.Get()) - 1
		if target >= 0 {
			hunks++
			into[target] = true
		} else {
			target = -1
		}
		targets = append(targets, target)
	}
	return targets, hunks, len(into)
}

func (a *app) runAbsorb() {
	state := &a.absorb
	targets, hunks, _ := a.absorbTargets()
	if hunks == 0 || a.actionBusy {
		return
	}
	plan := state.plan
	a.closeAbsorb()
	a.beginRepositoryActionMessage(trf("Absorbed %d changes", hunks), "",
		func(ctx context.Context, session repository.Session) error {
			absorber, ok := session.(repository.AbsorbSession)
			if !ok {
				return errors.New("absorb is not available")
			}
			return absorber.Absorb(ctx, plan, targets)
		}, nil)
}

func (a *app) absorbModal() {
	state := &a.absorb
	shown := func() bool { return state.open && state.generation == a.generation }
	a.actionDialog(shown, 880, absorbLabel, a.closeAbsorb, func(panel, _ ui.Element) {
		panel.Style(s.Height(listDialogHeight))
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(absorbLabel)).Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(tr("Each change goes into the commit that last touched those lines. Files on disk are not changed, and Undo takes it back.")).
					Style(muted, smallText(1))
			})
			iconButton("Close", "Escape", closeIcon, nil, a.closeAbsorb)
		})
		box := ui.Checkbox(bind(&state.includePushed), tr("Include pushed commits (needs a force push)"))
		box.OnChange(handler(a.readAbsorbPlan))
		ui.Divider()
		dialogRest(func() {
			ui.DynamicOn(live(func() [2]uint64 {
				ready := uint64(0)
				if !state.loading {
					ready = 1
				}
				return [2]uint64{state.token, ready}
			}), func(now [2]uint64) {
				switch {
				case now[1] == 0:
					dialogMiddle(func() {
						ui.Spinner().Label(tr("Searching Git…"))
						ui.Text(tr("Searching Git…")).Style(muted)
					})
				case state.err != "":
					dialogMiddle(func() { ui.Text(state.err).Style(muted, s.MinWidth(0)).Selectable() })
				default:
					a.absorbPreview()
				}
			})
		})
	})
}

func (a *app) absorbPreview() {
	state := &a.absorb
	plan := state.plan
	muted := s.TextColor(s.Palette.TextMuted)
	warn := func(text string) { ui.Text(text).Style(s.TextColor(s.Palette.Warning), smallText(1)) }
	if len(plan.Stacked) > 0 {
		warn(trf("These branches keep pointing at the old commits: %s", strings.Join(plan.Stacked, ", ")))
	}
	if len(plan.Skipped) > 0 {
		warn(trf("Stay staged (new, deleted, renamed or binary files): %s", strings.Join(plan.Skipped, ", ")))
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for i, hunk := range plan.Hunks {
				a.absorbHunkRow(i, hunk)
			}
		})
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Text(live(func() string {
			_, hunks, commits := a.absorbTargets()
			return trf("%d of %d changes go into %d commits", hunks, len(state.picks), commits)
		})).Style(muted, s.Grow(1), s.MinWidth(0))
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeAbsorb))
		navPrimaryButton(tr("Absorb")).Disabled(live(func() bool {
			_, hunks, _ := a.absorbTargets()
			return hunks == 0 || a.actionBusy
		})).OnClick(handler(a.runAbsorb))
	})
}

func (a *app) absorbHunkRow(index int, hunk repository.AbsorbHunk) {
	state := &a.absorb
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Background(s.Palette.Surface),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			name := hunk.Path + ":" + strconv.Itoa(hunk.Line)
			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Bold)).Tooltip(name)
			selectField(state.picks[index], absorbChoices(state.plan, hunk)).Label(trf("Where %s goes", name)).
				Style(s.Width(380), s.NoShrink(true))
		})
		lines := func(sign string, text []string, color s.Color) {
			for i, line := range text {
				if i == absorbPreviewLines {
					ui.Text(sign+" …").Style(s.TextColor(color), smallText(1))
					return
				}
				ui.Text(sign+" "+strings.TrimRight(line, "\r\n")).
					Style(s.TextColor(color), smallText(1), s.Font("monospace"), s.SingleLine(true))
			}
		}
		lines("−", hunk.Removed, s.Palette.Danger)
		lines("+", hunk.Added, s.Palette.Success)
	})
}
