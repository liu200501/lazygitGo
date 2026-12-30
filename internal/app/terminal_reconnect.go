package app

import (
	"context"
	"os"
	"slices"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// A window that loses the connection to a background shell finds it again by
// itself. Where the process that kept the shell is gone, a new shell takes its
// place, and the coding agent goes on with its conversation.

const (
	// keptRetryLimit is how often in a row that is tried, and keptRetryForget
	// how long after a loss the next counts as the first again.
	keptRetryLimit  = 8
	keptRetryForget = 2 * time.Minute
)

// keptRetries are the waits before each try; the last is for all later ones.
var keptRetries = []time.Duration{300 * time.Millisecond, time.Second, 3 * time.Second, 10 * time.Second}

// retryKeptTerminal connects to a kept shell again after a wait. lost is the
// connection that ended, nil for a try that failed.
func (a *app) retryKeptTerminal(session *terminalSessionState, lost *termhost.Conn) {
	if time.Since(session.lostAt) > keptRetryForget {
		session.retries = 0
	}
	if session.retries >= keptRetryLimit {
		return
	}
	session.lostAt = time.Now()
	wait := keptRetries[min(session.retries, len(keptRetries)-1)]
	session.retries++
	id, attempt, generation, store := session.id, session.attempt, a.generation, a.terminalStore()
	safego.AfterFunc(wait, func() {
		if lost != nil && !mayTakeBack(store, lost) {
			return
		}
		a.updateChanged(func() bool {
			index, current := a.terminalSessionByID(id)
			if current == nil || generation != a.generation || current.attempt != attempt || current.ended == "" {
				return false
			}
			a.startTerminalAt(index)
			return a.terminalVisible()
		})
	})
}

// mayTakeBack is false when another window may have the shell. A host of an
// older version does not tell that, so only one that is gone is known to have
// lost it.
func mayTakeBack(store termhost.Store, lost *termhost.Conn) bool {
	if _, told := lost.Taken(); told {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hosts, _, silent := store.Hosts(ctx)
	return !slices.Contains(hosts, lost.Host) && !slices.Contains(silent, lost.Host)
}

// resumeCutOff readies a terminal whose shell may be gone for a new one: where
// the old one was, and with its agent's conversation, as after a restart of the
// computer (replacement).
func (a *app) resumeCutOff(session *terminalSessionState) {
	if dir := savedFolder(session); dir != "" && dir != session.startDir {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			session.startDir = dir
		}
	}
	if a.settings.ResumeAgentsOff || session.resume != "" || session.agent.talk() == "" {
		return
	}
	if !a.takenElsewhere(session) {
		session.resume = session.agent.resume()
	}
}

// takenElsewhere says another terminal goes on with the session's conversation:
// no two take the same up.
func (a *app) takenElsewhere(session *terminalSessionState) bool {
	for i := range a.term.sessions {
		other := &a.term.sessions[i]
		if other.id != session.id && other.agent.talk() == session.agent.talk() && (other.ended == "" || other.id < session.id) {
			return true
		}
	}
	return false
}

// tellLostTerminals says that hosts ended with shells in them. before is what
// ran at the last read, and running what does now.
func (s *shell) tellLostTerminals(lost lostTerminals) {
	a := s.activeApp()
	if lost.count == 0 || a == nil {
		return
	}
	a.notifyTranslated("error", trf("Background terminals lost: %d", lost.count),
		trf("The process that kept them ended unexpectedly. New ones take their place, and coding agents go on with their conversation where they can. What it said last is in %s", lost.log))
}

type lostTerminals struct {
	count int
	log   string
}

// lostSince finds the shells whose host is gone though it should not be.
func lostSince(store termhost.Store, before, running []termhost.Info) (lost lostTerminals) {
	logs := map[string]string{}
	for _, info := range before {
		if slices.ContainsFunc(running, func(now termhost.Info) bool { return now.Host == info.Host }) {
			continue
		}
		log, known := logs[info.Host]
		if !known {
			log = store.Crashed(info.Host)
			logs[info.Host] = log
		}
		if log != "" {
			lost.count++
			lost.log = log
		}
	}
	return lost
}
