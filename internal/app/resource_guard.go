package app

import (
	"sync"
	"time"
)

const (
	// freezeAfter is how long the window may go without answering before the
	// app asks the user what to do.
	freezeAfter = 10 * time.Second
	pingEvery   = 2 * time.Second
	// The app asks when it holds this share of the machine's memory, or of all
	// its cores for overloadWindows readings (a second each) in a row.
	overloadMemoryShare = 0.70
	overloadCPUPercent  = 90.0
	overloadWindows     = 15
	// After "Keep waiting" the question stays quiet for a while, longer each time.
	firstQuietPeriod = 30 * time.Second
	maxQuietPeriod   = 5 * time.Minute
)

// guardReason says why the app is asking.
type guardReason int

const (
	guardFrozen guardReason = iota
	guardMemory
	guardCPU
)

// resourceGuard watches the window and the machine. A frozen window cannot draw
// a dialog of its own, so the question is asked through prompt, which the
// platform shows outside the app.
type resourceGuard struct {
	// ping runs pong on the UI thread. It never runs while that thread is stuck.
	ping func(pong func())
	// prompt asks the user and reports whether to restart.
	prompt  func(reason guardReason) bool
	restart func()

	mu        sync.Mutex
	pingOut   bool
	pingSent  time.Time
	prompting bool
	quietTill time.Time
	quiet     time.Duration
	highCPU   int
}

// reset forgets what the guard saw before it was paused, so a ping left
// unanswered or a run of busy seconds from before does not count now.
func (g *resourceGuard) reset() {
	g.mu.Lock()
	g.pingOut = false
	g.highCPU = 0
	g.mu.Unlock()
}

// step runs once a second with the time and, when a new average came out, the
// snapshot.
func (g *resourceGuard) step(now time.Time, snapshot *resourceSnapshot) {
	g.mu.Lock()
	if g.prompting {
		g.mu.Unlock()
		return
	}
	var send bool
	if !g.pingOut && now.Sub(g.pingSent) >= pingEvery {
		g.pingOut, g.pingSent, send = true, now, true
	}
	reason, ask := guardReason(0), false
	if g.pingOut && now.Sub(g.pingSent) >= freezeAfter {
		reason, ask = guardFrozen, true
	}
	if snapshot != nil && !ask {
		if snapshot.TotalBytes > 0 && float64(snapshot.RSSBytes) >= overloadMemoryShare*float64(snapshot.TotalBytes) {
			reason, ask = guardMemory, true
		}
		if snapshot.HaveCPU && snapshot.CPUPercent >= overloadCPUPercent {
			g.highCPU++
		} else {
			g.highCPU = 0
		}
		if !ask && g.highCPU >= overloadWindows {
			reason, ask = guardCPU, true
		}
	}
	if ask && now.Before(g.quietTill) {
		ask = false
	}
	if ask {
		g.prompting = true
	}
	g.mu.Unlock()

	if send && g.ping != nil {
		g.ping(func() {
			g.mu.Lock()
			g.pingOut = false
			g.mu.Unlock()
		})
	}
	if ask {
		go g.ask(now, reason)
	}
}

func (g *resourceGuard) ask(now time.Time, reason guardReason) {
	defer func() {
		if recovered := recover(); recovered != nil {
			reportBackgroundPanic(recovered)
			g.mu.Lock()
			g.prompting = false
			g.pingOut = false
			g.mu.Unlock()
		}
	}()
	restart := g.prompt(reason)
	if restart {
		g.restart()
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.quiet == 0 {
		g.quiet = firstQuietPeriod
	} else {
		g.quiet = min(g.quiet*2, maxQuietPeriod)
	}
	g.quietTill = now.Add(g.quiet)
	g.prompting = false
	g.pingOut = false
	g.pingSent = now
	g.highCPU = 0
}
