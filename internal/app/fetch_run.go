package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// errFetchCancelled is a fetch the user stopped: not a failure to report.
var errFetchCancelled = errors.New("fetch cancelled")

// fetchRun is the fetch in progress. Its figures are the UI thread's.
type fetchRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	// remote is the one asked for, empty for every remote.
	remote   string
	progress repository.FetchProgress
	// manual is a Fetch the user pressed, which closing the window leaves be.
	manual bool
	byUser atomic.Bool
}

// newFetchRun claims the progress line. It runs on the UI thread.
func (a *app) newFetchRun(remote string) *fetchRun {
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	// What an earlier fetch had to say is old news once another starts.
	a.fetchNoticeClosed = true
	a.fetching = &fetchRun{ctx: ctx, cancel: cancel, remote: remote}
	return a.fetching
}

// performFetch fetches on a worker, showing how far it has got.
func (a *app) performFetch(run *fetchRun, session repository.Session, prune bool) error {
	defer run.cancel()
	var err error
	if tracked, ok := session.(repository.ProgressFetchSession); ok {
		var shown repository.FetchProgress
		err = tracked.FetchWithProgress(run.ctx, run.remote, prune, func(progress repository.FetchProgress) {
			if progress == shown {
				return
			}
			// The remote before this one is done: show its branches now.
			next := shown.Remote != "" && progress.Remote != shown.Remote
			shown = progress
			a.updateChanged(func() bool {
				if a.fetching != run {
					return false
				}
				run.progress = progress
				if run.manual {
					a.actionWork.progress(gitProgress(progress.Phase, progress.Percent, progress.Known))
				}
				if next {
					a.requestQuietRefresh()
				}
				return true
			})
		})
	} else {
		remotes := requireBranchRemoteSession(session)
		switch {
		case run.remote != "":
			err = remotes.FetchRemote(run.ctx, run.remote)
		case prune:
			err = remotes.FetchPrune(run.ctx)
		default:
			err = remotes.Fetch(run.ctx)
		}
	}
	a.updateChanged(func() bool {
		if a.fetching != run {
			return false
		}
		a.fetching = nil
		if a.fetchAgain {
			a.fetchAgain = false
			a.fetchRemotes()
		}
		return true
	})
	if err != nil && run.byUser.Load() {
		return errFetchCancelled
	}
	return err
}

// recordFetchFailure keeps what a failed fetch said, so the Fetch button can
// show it and offer to try again. It runs on the UI thread.
func (a *app) recordFetchFailure(run *fetchRun, err error) {
	a.autoFetchStopped = true
	a.stoppedRemote, a.stoppedByFailure = a.fetchName(run), true
	a.fetchError = safeError(err)
	a.fetchNoticeClosed = false
}

// reportFetchFailure notes a fetch that failed, as opposed to one the user
// stopped, and hands the error on to the caller unchanged.
func (a *app) reportFetchFailure(run *fetchRun, err error) error {
	if err != nil && !errors.Is(err, errFetchCancelled) && !errors.Is(err, context.Canceled) {
		a.updateChanged(func() bool {
			a.recordFetchFailure(run, err)
			return true
		})
	}
	return err
}

// fetchFailure is why the last fetch failed, or "" when it did not: the Fetch
// button turns to a warning until a fetch works. A fetch the user stopped is
// not one, and neither is one still running.
func (a *app) fetchFailure() string {
	if a.fetching != nil || !a.autoFetchStopped || !a.stoppedByFailure {
		return ""
	}
	if a.fetchError == "" {
		return tr("Fetch failed.")
	}
	return a.fetchError
}

// cancelFetch stops the fetch in progress. When the user asks, automatic
// fetching waits for a Fetch by hand, or the timer would start it over.
func (a *app) cancelFetch(byUser bool) {
	run := a.fetching
	if run == nil {
		return
	}
	a.fetchAgain = false
	if byUser {
		run.byUser.Store(true)
		a.autoFetchStopped = true
		a.stoppedRemote, a.stoppedByFailure = a.fetchName(run), false
		a.fetchNoticeClosed = false
		a.notifyTranslated("info", "Fetch", "Fetch cancelled")
	} else {
		a.lastAutoFetch = time.Time{}
	}
	run.cancel()
}

// fetchBusy says a fetch is already running, for a second one asked by hand.
func (a *app) fetchBusy() bool {
	if a.fetching == nil {
		return false
	}
	a.notifyTranslated("info", "Fetch", "A fetch is already running. Cancel it to start another.")
	return true
}

// fetchName is the remote a fetch is on, as far as it can be told.
func (a *app) fetchName(run *fetchRun) string {
	switch {
	case run.progress.Remote != "":
		return run.progress.Remote
	case run.remote != "":
		return run.remote
	case len(a.snapshot.Remotes) == 1:
		return a.snapshot.Remotes[0].Name
	}
	return ""
}

// continueFetch starts the stopped fetch over, in the background: Git cannot
// pick up a partial download.
func (a *app) continueFetch() {
	a.autoFetchStopped = false
	a.fetchRemotes()
}

// fetchLine is the line under the branches, split around the remote it names
// so that the name can stand out. remote is empty when it names none.
type fetchLine struct{ before, remote, after string }

// text is the line as one sentence, for reading it out and comparing.
func (l fetchLine) text() string {
	return strings.Join(strings.Fields(l.before+" "+l.remote+" "+l.after), " ")
}

// namedLine splits a translated sentence around the remote's name. A full stop
// left alone after the name is dropped.
func namedLine(sentence, name string) fetchLine {
	before, after, _ := strings.Cut(tr(sentence), "%s")
	after = strings.TrimSpace(after)
	if after == "." || after == "。" {
		after = ""
	}
	return fetchLine{strings.TrimSpace(before), name, after}
}

// fetchStatus says how far the fetch has got, whose stopped, or how current
// the ahead and behind counts are. It is empty when there is nothing to say.
func (a *app) fetchStatus() fetchLine {
	run := a.fetching
	if run == nil {
		switch name := a.stoppedRemote; {
		case a.autoFetchStopped && !a.fetchNoticeClosed && a.stoppedByFailure && name != "":
			return namedLine("Fetching %s failed.", name)
		case a.autoFetchStopped && !a.fetchNoticeClosed && a.stoppedByFailure:
			return fetchLine{before: tr("Fetch failed.")}
		case a.autoFetchStopped && !a.fetchNoticeClosed && name != "":
			return namedLine("Stopped fetching %s.", name)
		case a.autoFetchStopped && !a.fetchNoticeClosed:
			return fetchLine{before: tr("Fetch stopped.")}
		case a.lastFetched.IsZero():
			return fetchLine{}
		}
		return fetchLine{before: trf("Last fetched %s", relativeTime(a.lastFetched))}
	}
	line := fetchLine{before: tr("Fetching…")}
	if name := a.fetchName(run); name != "" {
		line = namedLine("Fetching %s…", name)
		line.after = strings.TrimPrefix(line.after, "…")
	}
	var parts []string
	if run.progress.Phase != "" {
		step := tr(run.progress.Phase)
		if run.progress.Known {
			step += " " + strconv.Itoa(run.progress.Percent) + "%"
		}
		parts = append(parts, step)
	}
	if run.progress.Size != "" {
		parts = append(parts, run.progress.Size)
	}
	if len(parts) > 0 {
		line.after = strings.TrimSpace(line.after + " · " + strings.Join(parts, " · "))
	}
	return line
}

// fetchMark is the kind of state the fetch line is in, for its icon.
type fetchMark uint8

const (
	fetchMarkNone fetchMark = iota
	fetchMarkRunning
	fetchMarkFailed
	fetchMarkStopped
	fetchMarkDone
)

func (a *app) fetchMarkNow() fetchMark {
	switch {
	case a.fetching != nil:
		return fetchMarkRunning
	case a.autoFetchStopped && !a.fetchNoticeClosed && a.stoppedByFailure:
		return fetchMarkFailed
	case a.autoFetchStopped && !a.fetchNoticeClosed:
		return fetchMarkStopped
	case a.lastFetched.IsZero():
		return fetchMarkNone
	}
	return fetchMarkDone
}

// fetchMarkIcon draws the icon of a fetch line: a download while it runs, a
// red cross when it failed, a warning when it stopped, a clock for the last
// time it finished.
func fetchMarkIcon(mark fetchMark) {
	icon, color := historyIcon, s.Palette.TextMuted
	switch mark {
	case fetchMarkNone:
		return
	case fetchMarkRunning:
		icon, color = fetchIcon, s.Palette.Accent
	case fetchMarkFailed:
		icon, color = errorIcon, s.Palette.Danger
	case fetchMarkStopped:
		icon, color = warningIcon, s.Palette.Warning
	}
	ui.Icon(icon).Style(s.FontSize(13), s.NoShrink(true), s.TextColor(color))
}

// fetchStatusLine draws fetchStatus, with the way to stop a running fetch.
func (a *app) fetchStatusLine() {
	// A faint band marks the line off from the list or dialog it sits under.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Padding(6, 10), themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Radius(t.Radius), s.Background(t.Text.Alpha(0.025)))
	})).Children(func() {
		muted := []s.Attr{s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true)}
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.DynamicOn(live(a.fetchMarkNow), fetchMarkIcon)
			ui.Text(live(func() string { return a.fetchStatus().before })).Style(muted...).Style(s.NoShrink(true))
			ui.Show(live(func() bool { return a.fetchStatus().remote != "" }), func() {
				pillBadge(live(func() string { return a.fetchStatus().remote })).Style(s.NoShrink(true))
			})
			ui.Text(live(func() string { return a.fetchStatus().after })).Style(muted...).Style(s.MinWidth(0))
		})
		ui.Show(live(func() bool { return a.fetching == nil && a.autoFetchStopped && !a.fetchNoticeClosed }), func() {
			ui.DynamicOn(live(func() bool { return a.stoppedByFailure }), func(failed bool) {
				label := tr("Continue")
				if failed {
					label = tr("Retry")
				}
				lineButton(label).Label(label).OnClick(handler(a.continueFetch))
			})
			flatIconButton("Dismiss", "Dismiss", closeIcon, 13, 3, nil, func() { a.fetchNoticeClosed = true })
		})
		ui.Show(live(func() bool { return a.fetching != nil }), func() {
			lineButton(tr("Cancel")).Label(tr("Cancel fetch")).
				OnClick(handler(func() { a.cancelFetch(true) }))
		})
	})
}

// lineButton is a button small enough to sit on a line of small text.
func lineButton(label string) ui.Element {
	return smallTextButton(dialogSecondaryButton(label)).
		Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.NoShrink(true), smallText(1))
}

// fetchErrorSummary shortens an error for a tooltip: its first lines, which
// is where Git says what went wrong.
func fetchErrorSummary(message string) string {
	lines := strings.Split(strings.TrimSpace(message), "\n")
	if len(lines) > 4 {
		lines = append(lines[:4], "…")
	}
	text := strings.Join(lines, "\n")
	if runes := []rune(text); len(runes) > 400 {
		text = string(runes[:400]) + "…"
	}
	return text
}
