package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"
)

// While the computer sleeps, and until its network is likely back, lazygitGo
// starts nothing on its own account: a fetch or a read over SSH begun then only
// fails or hangs. Work the user started is never touched.

// powerEvents is the part of MyGo's power module the window listens to.
type powerEvents interface {
	OnSuspend(func()) (off func())
	OnResume(func()) (off func())
}

var systemPower powerEvents = mygo.Power

const (
	// wakeSettleDelay is how long after waking the network gets to return.
	// Another resume event meanwhile starts it anew.
	wakeSettleDelay = 4 * time.Second
	// missedWakeAfter ends a hold no resume event ended: the system called the
	// sleep off, or did not tell. It is wall time, which passes during sleep.
	missedWakeAfter = time.Minute
)

// scheduleWake runs fn after the delay, unless stop is called first.
var scheduleWake = func(delay time.Duration, fn func()) (stop func() bool) {
	return safeAfterFunc(delay, fn).Stop
}

// sleepWatch is the window's view of the computer sleeping. It is used on the
// UI thread only.
type sleepWatch struct {
	off []func()
	// held is set from the first sign of sleep until the wake has settled.
	held bool
	// since is when the hold began, in wall time.
	since time.Time
	// timer stops the settling delay that runs, nil when none does. serial
	// tells that delay's callback from one that was replaced.
	timer  func() bool
	serial uint64
	closed bool
	// checks cancels the connection checks under way.
	checks context.CancelFunc
}

// watchSleep listens for sleep and wake until the window shuts down.
func (s *shell) watchSleep(events powerEvents) {
	s.sleep.off = append(s.sleep.off,
		events.OnSuspend(safeEvent0(func() { s.postMain(s.systemSuspending) })),
		events.OnResume(safeEvent0(func() { s.postMain(s.systemResumed) })))
}

// stopSleepWatch ends the listeners, the delay and the checks. An event that is
// already queued finds the watch closed.
func (s *shell) stopSleepWatch() {
	w := &s.sleep
	w.closed = true
	for _, off := range w.off {
		off()
	}
	w.off = nil
	w.stopTimer()
	s.cancelConnectionChecks()
}

func (w *sleepWatch) stopTimer() {
	w.serial++
	if w.timer != nil {
		w.timer()
		w.timer = nil
	}
}

func (w *sleepWatch) hold() {
	w.held = true
	w.since = time.Now().Round(0)
}

func (s *shell) systemSuspending() {
	w := &s.sleep
	if w.closed {
		return
	}
	w.stopTimer()
	w.hold()
	s.cancelConnectionChecks()
	// An automatic fetch cut off by the sleep would count as a failure and end
	// automatic fetching. Cancelled, it is due again after the wake.
	for _, t := range s.tabs {
		if t.app != nil && t.app.fetching != nil && !t.app.fetching.manual {
			t.app.cancelFetch(false)
		}
	}
}

func (s *shell) systemResumed() {
	w := &s.sleep
	if w.closed {
		return
	}
	w.stopTimer()
	w.hold()
	serial := w.serial
	w.timer = scheduleWake(wakeSettleDelay, func() {
		s.postMain(func() {
			if !w.closed && w.serial == serial {
				s.wakeSettled()
			}
		})
	})
}

// recoverMissedWake is the refresh timer's look at a hold nothing ended.
func (s *shell) recoverMissedWake() {
	w := &s.sleep
	if w.held && w.timer == nil && time.Now().Round(0).Sub(w.since) > missedWakeAfter {
		s.systemResumed()
	}
}

// wakeSettled checks the connections and catches up the page on screen. The
// others are read when they are next shown, as after any time away.
func (s *shell) wakeSettled() {
	s.sleep.timer = nil
	s.sleep.held = false
	s.checkConnections()
	switch s.windowActivity {
	case windowForeground:
		s.refreshForegroundTab()
	case windowBackground:
		if a := s.activeApp(); a != nil {
			a.requestAmbientRefresh()
		}
	}
	s.invalidate()
}

// automaticWorkHeld reports whether the app should start nothing on its own in
// this page: the computer sleeps or just woke, or the page's connection to its
// host is in doubt.
func (a *app) automaticWorkHeld() bool {
	return a.sleeping != nil && a.sleeping() || a.connectionHeld()
}
