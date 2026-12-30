package app

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type bisectRunUI struct {
	open    bool
	command string
	cancel  context.CancelFunc
	done    <-chan struct{}
	step    int
	current string
}

func (a *app) bisectRunControls() {
	canRun := func() bool {
		b := a.snapshot.Bisect
		_, supported := a.session.(repository.BisectRunSession)
		return supported && !a.location.IsRemote() && !a.jjMode() && b != nil && b.Active &&
			b.Done == "" && b.Current != "" && b.NewTerm == "bad" && b.OldTerm == "good"
	}
	ui.Show(live(func() bool { return canRun() || a.bisectRun.step > 0 }), func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Show(live(func() bool { return a.bisectRun.cancel != nil }), func() {
				navButton(tr("Stop tests")).OnClick(handler(func() {
					if cancel := a.bisectRun.cancel; cancel != nil {
						cancel()
					}
				}))
			}, func() {
				ui.Show(live(canRun), func() {
					iconTextButtonState("Automate bisect", "Run a test command on each commit", terminalIcon, false,
						func() bool { return a.actionBusy || a.customCommandRunning },
						func() { a.bisectRun.open = !a.bisectRun.open })
				})
			})
			ui.Show(live(func() bool { return a.bisectRun.step > 0 }), func() {
				iconTextButtonState("View log", "Open Command log", logIcon, false, func() bool { return false }, a.openCommandLog)
			})
		})
		ui.Show(live(func() bool { return canRun() && a.bisectRun.open && a.bisectRun.cancel == nil }), func() {
			ui.Text(tr("Run only trusted commands. Each checkout runs the command in the repository root.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			ui.Text(tr("Exit 0 = good · 1–124 = bad · 125 = skip · other = stop")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				input := textInput(bind(&a.bisectRun.command)).Placeholder(tr("Test command"))
				recordedField(input.Element).Label(tr("Test command")).Style(s.Grow(1), s.MinWidth(0)).AutoFocus()
				navPrimaryButton(tr("Run")).Label(tr("Run tests")).Disabled(liveBool(func() bool {
					return a.actionBusy || a.customCommandRunning || strings.TrimSpace(a.bisectRun.command) == ""
				})).OnClick(handler(a.startBisectRun))
			})
		})
	})
}

// Never turn a missing executable, signal or cancellation into a bad mark.
func bisectVerdict(err error) (string, error) {
	if err == nil {
		return "good", nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch code := exit.ExitCode(); {
		case code == 125:
			return "skip", nil
		case code > 0 && code < 125:
			return "bad", nil
		}
	}
	return "", err
}

func runBisectTest(ctx context.Context, root, command, hash string, log *repository.CommandLog) (string, error) {
	id, complete := log.BeginUserCommandEntry("[" + shortBisectHash(hash) + "] " + command)
	output, err := runShellWithOutput(ctx, root, command, &lockedOutput{
		limit: repository.CommandOutputLimit,
		emit:  func(chunk string) { log.AppendOutput(id, chunk) },
	})
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	term, err := bisectVerdict(err)
	result := term
	if err != nil {
		result = err.Error()
	}
	complete(result+"\n"+output, err != nil)
	return term, err
}

func (a *app) startBisectRun() {
	runner, ok := a.session.(repository.BisectRunSession)
	b := a.snapshot.Bisect
	command := strings.TrimSpace(a.bisectRun.command)
	if !ok || a.actionBusy || a.customCommandRunning || a.location.IsRemote() || a.jjMode() ||
		b == nil || !b.Active || b.Done != "" || b.Current == "" || a.snapshot.Root == "" || command == "" {
		return
	}
	root, log, generation, expected := a.snapshot.Root, a.commandLog, a.generation, b.Current
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	finished := make(chan struct{})
	a.bisectRun = bisectRunUI{command: command, cancel: cancel, done: finished, current: expected, step: 1}
	var done string
	var runErr error
	a.actionKind = workBisect
	a.beginRepositoryActionMessage("", "", func(context.Context, repository.Session) error {
		defer close(finished)
		defer cancel()
		n := 0
		done, runErr = runner.BisectRun(ctx, expected, func(ctx context.Context, hash string) (string, error) {
			n++
			step := n
			a.update(func() {
				if a.generation == generation && a.bisectRun.cancel != nil {
					a.bisectRun.current, a.bisectRun.step = hash, step
				}
			})
			return runBisectTest(ctx, root, command, hash, log)
		})
		a.update(func() {
			if a.generation == generation {
				a.bisectRun.cancel = nil
			}
		})
		// Refresh the checkout even on a stop or an inconclusive result.
		return nil
	}, func() {
		switch {
		case errors.Is(runErr, context.Canceled):
			a.notify("info", tr("Bisect tests stopped"), "")
		case runErr != nil:
			detail := safeError(runErr)
			if errors.Is(runErr, repository.ErrBisectMoved) {
				detail = tr("The bisect candidate changed. Check the current revision before continuing.")
			} else if errors.Is(runErr, repository.ErrBisectDirty) {
				detail = tr("Tracked files have changed. Review them before continuing.")
			}
			a.notify("error", tr("Bisect tests stopped"), detail)
		case done != "":
			a.notify("success", "Bisect found the first bad commit", done)
		}
	})
}
