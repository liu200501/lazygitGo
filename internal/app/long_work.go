package app

import (
	"context"
	"errors"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// Work that can take a while is followed in one place, from its beginning to
// its end, for what the system shows of it: the notification once it is over
// (desktop_notifications.go), the progress bar on the Dock icon or taskbar
// button, and the computer staying awake meanwhile.

type workKind uint8

const (
	// workOther only has a notification: it is not known to be long.
	workOther workKind = iota
	workClone
	workFetch
	workPull
	workPush
	workTransfer
	workBisect
)

// showsProgress says the kind is shown on the Dock icon or taskbar button.
func (k workKind) showsProgress() bool { return k >= workClone && k <= workTransfer }

// staysAwake says the computer must not go to sleep in the middle of it.
func (k workKind) staysAwake() bool { return k != workOther }

const (
	// workBarDelay is how long work goes on before the bar shows.
	workBarDelay = 1500 * time.Millisecond
	// workBarInterval and workBarStep are the least time and change between two
	// states of the bar, which each go to another process.
	workBarInterval = 250 * time.Millisecond
	workBarStep     = 0.01
	// workBarFailure is how long the bar shows a failure.
	workBarFailure = 3 * time.Second
)

// progressBar is the Dock icon's or taskbar button's bar.
type progressBar interface {
	SetProgressBar(mygo.ProgressBar)
}

// awakeKeeper keeps the computer, but not its display, from going to sleep.
type awakeKeeper interface {
	KeepAwake(reason string) (release func())
}

type systemAwakeKeeper struct{}

func (systemAwakeKeeper) KeepAwake(reason string) func() { return mygo.Power.KeepAwake(reason, false) }

// workTracker follows the work of all tabs. Only the UI thread touches it.
type workTracker struct {
	bar   progressBar
	awake awakeKeeper
	// awakeOff is the user's choice.
	awakeOff func() bool
	// ended is told of work that finished, unless it was cancelled.
	ended func(*app, finishedOperation)
	now   func() time.Time
	// after runs a function later, on the UI thread.
	after func(time.Duration, func())
	// colorsFailure says that the system's bar has a colour for a failure.
	// Without one, a bar that stays would look like work that goes on.
	colorsFailure bool

	works       []*longWork
	release     func()
	shown       mygo.ProgressBar
	shownAt     time.Time
	failedUntil time.Time
	failedValue float64
	closed      bool
}

// longWork is one piece of work. A nil one, of an app without a window, does
// nothing.
type longWork struct {
	tracker *workTracker
	owner   *app
	kind    workKind
	started time.Time
	op      finishedOperation
	// fraction is how much is done, when known.
	fraction float64
	known    bool
	ended    bool
	// landed says that its goroutine has handed its end to the UI thread.
	landed atomic.Bool
}

func newWorkTracker() *workTracker {
	return &workTracker{now: time.Now, awakeOff: func() bool { return false }, colorsFailure: runtime.GOOS == "windows",
		after: func(time.Duration, func()) {}}
}

// beginWork starts following work of this page.
func (a *app) beginWork(kind workKind, op finishedOperation) *longWork {
	t := a.work
	if t == nil || t.closed {
		return nil
	}
	w := &longWork{tracker: t, owner: a, kind: kind, started: t.now(), op: op}
	t.works = append(t.works, w)
	if kind.showsProgress() {
		t.after(workBarDelay, t.sync)
	}
	t.sync()
	return w
}

// progress tells how much is done. known is false while that cannot be told.
func (w *longWork) progress(fraction float64, known bool) {
	if w == nil || w.ended {
		return
	}
	w.fraction, w.known = min(max(fraction, 0), 1), known
	w.tracker.sync()
}

// finish ends the work with its result. Only the first end counts.
func (w *longWork) finish(err error) {
	if w == nil || w.ended {
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, errFetchCancelled) {
		w.cancel()
		return
	}
	t := w.tracker
	took := t.now().Sub(w.started)
	if err != nil && t.colorsFailure && w.kind.showsProgress() && took >= workBarDelay {
		t.failedUntil, t.failedValue = t.now().Add(workBarFailure), 1
		if w.known {
			t.failedValue = w.fraction
		}
		t.after(workBarFailure, t.sync)
	}
	w.cancel()
	if t.ended != nil && !t.closed {
		op := w.op
		op.took, op.err = took, err
		t.ended(w.owner, op)
	}
}

// cancel ends the work without a word.
func (w *longWork) cancel() {
	if w == nil || w.ended {
		return
	}
	w.ended = true
	w.tracker.works = slices.DeleteFunc(w.tracker.works, func(other *longWork) bool { return other == w })
	w.tracker.sync()
}

// land says that the work's goroutine is about to hand over its end. Any
// goroutine may call it.
func (w *longWork) land() {
	if w != nil {
		w.landed.Store(true)
	}
}

// abandonWork ends work whose goroutine ends without having done so, as after a
// panic. The goroutine defers it.
func (a *app) abandonWork(w *longWork) {
	if w != nil && !w.landed.Load() {
		a.update(w.cancel)
	}
}

// drop ends the work of a page that closes.
func (t *workTracker) drop(owner *app) {
	for _, w := range slices.Clone(t.works) {
		if w.owner == owner {
			w.cancel()
		}
	}
}

// close ends everything as the window closes.
func (t *workTracker) close() {
	t.closed = true
	for _, w := range slices.Clone(t.works) {
		w.cancel()
	}
	t.sync()
}

// sync makes the system show what goes on now.
func (t *workTracker) sync() {
	t.syncAwake()
	t.syncBar()
}

func (t *workTracker) syncAwake() {
	wanted := !t.closed && !t.awakeOff() && slices.ContainsFunc(t.works, func(w *longWork) bool { return w.kind.staysAwake() })
	switch {
	case wanted && t.release == nil && t.awake != nil:
		t.release = t.awake.KeepAwake(tr("Git work or a file transfer is under way"))
	case !wanted && t.release != nil:
		release := t.release
		t.release = nil
		release()
	}
}

func (t *workTracker) syncBar() {
	if t.bar == nil {
		return
	}
	next, now := t.wantedBar(), t.now()
	if next == t.shown {
		return
	}
	if next.State == t.shown.State && next.State == mygo.ProgressNormal && next.Value < 1 &&
		(now.Sub(t.shownAt) < workBarInterval || max(next.Value-t.shown.Value, t.shown.Value-next.Value) < workBarStep) {
		return
	}
	t.shown, t.shownAt = next, now
	t.bar.SetProgressBar(next)
}

// wantedBar is one bar for all the work: how much is done on average, or that
// something goes on when that is not known of each.
func (t *workTracker) wantedBar() mygo.ProgressBar {
	if t.closed {
		return mygo.ProgressBar{}
	}
	now := t.now()
	count, sum, known := 0, 0.0, true
	for _, w := range t.works {
		if !w.kind.showsProgress() || now.Sub(w.started) < workBarDelay {
			continue
		}
		count++
		sum += w.fraction
		known = known && w.known
	}
	switch {
	case now.Before(t.failedUntil):
		return mygo.ProgressBar{State: mygo.ProgressError, Value: t.failedValue}
	case count == 0:
		return mygo.ProgressBar{}
	case !known:
		return mygo.ProgressBar{State: mygo.ProgressIndeterminate}
	}
	return mygo.ProgressBar{State: mygo.ProgressNormal, Value: sum / float64(count)}
}

// gitProgress places the progress of one of Git's phases in the whole of a
// clone or fetch, of which the download takes most. The phases before it say
// nothing of how long the whole takes.
func gitProgress(phase string, percent int, known bool) (float64, bool) {
	from, to := 0.0, 0.0
	switch {
	case !known:
	case strings.HasPrefix(phase, "Receiving objects"):
		from, to = 0, 0.8
	case strings.HasPrefix(phase, "Resolving deltas"):
		from, to = 0.8, 0.95
	case strings.HasPrefix(phase, "Updating files"):
		from, to = 0.95, 1
	}
	return from + (to-from)*float64(percent)/100, to > 0
}

// remoteWorkMessages are messages of actions that talk to a server, besides
// those among workingVerbs.
var remoteWorkMessages = []string{
	"Pushed %d branches", "Pushed %d commits", "Pushed %d tag%s to %s", "Pushed %s and %d stacked branch%s", "Pushed to %s for review",
	"Fetched %s/%s into local branch %s", "Fetched and checked out %s/%s",
}

// workKindOf tells the kind of an action by the message it ends with.
func workKindOf(message string) workKind {
	if message == "" {
		return workOther
	}
	done, _ := workingVerb(message)
	if done == "" {
		for _, pattern := range remoteWorkMessages {
			if messageIs(message, pattern) {
				done = pattern
				break
			}
		}
	}
	switch {
	case strings.HasPrefix(done, "Fetched"):
		return workFetch
	case strings.HasPrefix(done, "Pulled"):
		return workPull
	case strings.HasPrefix(done, "Pushed"), strings.HasPrefix(done, "Force-pushed"):
		return workPush
	}
	return workOther
}

// messageIs says that a message is the translation of format, filled in.
func messageIs(message, format string) bool {
	pattern := regexp.QuoteMeta(tr(format))
	pattern = strings.ReplaceAll(strings.ReplaceAll(pattern, "%s", ".*?"), "%d", `\d+`)
	matched, err := regexp.MatchString("^"+pattern+"$", message)
	return err == nil && matched
}
