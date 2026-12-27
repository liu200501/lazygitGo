package app

import (
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Running work is told where the eyes are: on the button that was pressed, in
// the header beside the branch, and as a line along the header's edge. All wait
// spinnerDelay, so that a quick action does not flicker.

// workingElapsedAfter is when the time an action has taken starts to show.
const workingElapsedAfter = 3 * time.Second

// workingChoice is the color the settings chose for running work, nil for the
// theme's accent. It is the window's, as buttons draw it without an app.
var workingChoice atomic.Pointer[s.Color]

func setWorkingColor(settings appSettings) {
	if color, ok := accentColor(settings.WorkingColor); ok {
		workingChoice.Store(&color)
		return
	}
	workingChoice.Store(nil)
}

// workingColor is what running work is drawn in: the chosen color, or the
// accent of the theme.
func workingColor(t *ui.Theme) s.Color {
	if color := workingChoice.Load(); color != nil {
		return *color
	}
	return t.Accent
}

// workingInk draws text and spinners in workingColor.
func workingInk() s.Attr {
	return restyled(func(t *ui.Theme) s.Attr { return s.TextColor(workingColor(t)) })
}

// workingShown reports whether running work is on screen now.
func (a *app) workingShown() bool { return a.loadingVisible("working", a.working()) }

// workingText is what the running work is doing, in a few words. It stays as it
// was for the moment the indicator outlives the work.
func (a *app) workingText() string {
	switch {
	case !a.working():
	case a.actionBusy:
		doing, step := a.actionDoing, a.workingStep()
		switch {
		case doing != "" && step != "":
			a.workingLast = doing + " · " + step + "…"
		case doing+step != "":
			a.workingLast = doing + step + "…"
		default:
			a.workingLast = tr("Working…")
		}
	case a.commitChecking:
		a.workingLast = tr("Checking the staged changes") + "…"
	default:
		a.workingLast = tr("Running a command") + "…"
	}
	return a.workingLast
}

// startAction records what an action does, from the message it ends with.
func (a *app) startAction(message string) {
	a.actionStarted, a.actionTitle = time.Now(), message
	a.actionVerb, a.actionDoing = workingVerb(message)
	if a.actionPlan != "" {
		a.actionDoing, a.actionPlan = a.actionPlan, ""
	}
	a.actionStep = actionStepNone
}

// The steps of an action beside those the repository reports.
const (
	actionStepNone    = repository.StepGit
	actionStepReading = repository.ActionStep(-1)
)

// workingStep is the part of a long action that runs now, when it is not the
// Git command itself. In a large repository these take most of the time.
func (a *app) workingStep() string {
	if !a.actionBusy {
		return ""
	}
	switch a.actionStep {
	case repository.StepRecoveryPoint:
		return tr("Saving a recovery point")
	case repository.StepVerify:
		return tr("Recording the result")
	case actionStepReading:
		return tr("Reading the changes")
	}
	return ""
}

// actionStepReporter shows the steps of the action that started at started.
func (a *app) actionStepReporter(started time.Time) func(repository.ActionStep) {
	return func(step repository.ActionStep) {
		a.update(func() {
			if a.actionBusy && a.actionStarted.Equal(started) {
				a.actionStep = step
			}
		})
	}
}

// remoteActionRunning reports that a fetch, pull or push runs, wherever it was
// started: a push begins in its dialog, and the header's button tells of it.
func (a *app) remoteActionRunning(verbs ...string) func() bool {
	return func() bool {
		if !a.actionBusy || !a.workingShown() {
			return false
		}
		for _, verb := range verbs {
			if strings.HasPrefix(a.actionVerb, verb) {
				return true
			}
		}
		return false
	}
}

// workingBadge names the running work and how long it has taken. A press opens
// the command log, and the tip has the commands.
func (a *app) workingBadge() {
	ui.Show(live(a.workingShown), func() {
		badge := navButtonBase().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 7), s.MinWidth(0), s.Shrink(1), s.MaxWidth(420),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
			restyled(func(t *ui.Theme) s.Attr {
				color := workingColor(t)
				return s.Of(s.Background(color.Alpha(0.14)), s.Hover(s.Background(color.Alpha(0.24))))
			})).
			Label(live(func() string { return tr("Repository header") + ": " + a.workingText() })).
			OnClick(handler(a.openCommandLog))
		badge.Children(func() {
			ui.Spinner().Style(workingInk(), s.NoShrink(true)).Label(tr("Working"))
			ui.Text(live(a.workingText)).Style(s.FontWeight(s.Bold), workingInk(), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
			a.workingElapsed()
		})
		// What is running is read only as the tip shows: the command log is
		// copied for it.
		richTooltipFunc(badge, tr("Working in the background"), a.workingTip)
	})
}

// workingElapsed counts the seconds of work that takes some.
func (a *app) workingElapsed() {
	window := ui.Current()
	now := ui.NewSignal(time.Now())
	var tick func()
	tick = func() {
		window.After(time.Second, safeEvent0(func() {
			now.Set(time.Now())
			tick()
		}))
	}
	tick()
	elapsed := live(func() string {
		at := now.Get()
		if a.actionStarted.IsZero() || at.Sub(a.actionStarted) < workingElapsedAfter {
			return ""
		}
		return elapsedText(at.Sub(a.actionStarted))
	})
	ui.Show(func() bool { return elapsed() != "" }, func() {
		ui.Text(elapsed).Style(workingInk(), s.NoShrink(true), smallText(1))
	})
}

// workingLine runs along the lower edge of the header, or of the card's bar beside
// the terminals, while work goes on.
func (a *app) workingLine() {
	ui.Show(live(a.workingShown), workingLineBox)
}

func workingLineBox() {
	ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(0), s.Height(2)).
		Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
			color := workingColor(p.Theme())
			if p.Preferences().ReduceMotion {
				p.Fill(r, color.Alpha(.7), 1)
				return
			}
			p.AnimationFrameRate(30)
			p.Fill(r, color.Alpha(.16), 1)
			x, width := workingLineSegment(r.W, p.Now())
			if width > 0 {
				p.Fill(ui.Rect{X: r.X + x, Y: r.Y, W: width, H: r.H}, color, 1)
			}
		}))
}

// workingPreviewShown is how long the settings show what running work looks like.
const workingPreviewShown = 5 * time.Second

// workingColorTest is a button that shows the marks of running work beside it
// for a moment, in the color chosen. It runs nothing: the header, dimmed behind
// the settings, stays as it is.
func workingColorTest() {
	window := ui.Current()
	shown := ui.NewSignal(false)
	cancel := func() {}
	ui.OnCleanup(safeEvent0(func() { cancel() }))
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
		iconTextButton("Test", "Show for a few seconds what running work looks like", playIcon, false, func() {
			cancel()
			shown.Set(true)
			cancel = window.After(workingPreviewShown, safeEvent0(func() { shown.Set(false) }))
		}).Label(tr("Test the working color"))
		ui.Show(shown.Get, func() {
			ui.Row().Label(tr("Working color preview")).Style(s.Position(s.Relative), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Padding(5, 8, 7, 8),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 7), s.MinWidth(0),
					restyled(func(t *ui.Theme) s.Attr {
						return s.Of(s.Radius(t.Radius), s.Background(workingColor(t).Alpha(0.14)))
					})).Children(func() {
					ui.Spinner().Style(workingInk(), s.NoShrink(true)).Label(tr("Working"))
					ui.Text(tr("Working…")).Style(s.FontWeight(s.Bold), workingInk(), s.SingleLine(true), s.MinWidth(0))
				})
				workingLineBox()
			})
		})
	})
}

// workingLineSegment is the lit part of a line: it enters at the left end and
// leaves at the right one, over and over.
func workingLineSegment(width float32, now time.Time) (x, length float32) {
	const period = 1600
	full := width * .3
	start := float32(now.UnixMilli()%period)/period*(width+full) - full
	end := min(start+full, width)
	start = max(start, 0)
	return start, max(end-start, 0)
}

// actionRun is an action a press started.
type actionRun struct {
	app     *app
	started time.Time
}

// startedAction is the latest action begun, by which a button learns that its
// press began one. Only the UI thread touches it.
var startedAction *actionRun

// slow reports that the action still runs, after spinnerDelay.
func (r *actionRun) slow() bool {
	return r != nil && r.app.actionBusy && r.app.actionStarted.Equal(r.started) && r.app.workingShown()
}
