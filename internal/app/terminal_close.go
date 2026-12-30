package app

import (
	"slices"
	"strings"
	"time"
)

// terminalUse counts what closing some terminals would stop. A shell on a
// remote host cannot be asked what it runs, so it is counted apart.
type terminalUse struct{ total, running, remote int }

func (u *terminalUse) add(session *terminalSessionState) {
	u.total++
	switch {
	case session.pane == nil || session.ended != "" || session.settling():
	case session.remote:
		u.remote++
	case session.kept != nil:
		if session.kept.Busy() {
			u.running++
		}
	case terminalHasRunningProcess(session.pane):
		u.running++
	}
}

// settling reports a new shell nobody has typed in: what runs in it is what its
// own profile starts, which takes a moment and is nothing to ask about.
func (session *terminalSessionState) settling() bool {
	return !session.typed && !session.remote && time.Since(session.opened) < 10*time.Second
}

// busy reports whether closing the terminals may stop a command.
func (u terminalUse) busy() bool { return u.running > 0 || u.remote > 0 }

// message says what closing the terminals would stop, or how many idle ones
// would close.
func (u terminalUse) message() string {
	if !u.busy() {
		return trf("%d idle terminals will be closed.", u.total)
	}
	var lines []string
	switch {
	case u.running == 1:
		lines = append(lines, tr("1 terminal is running a command."))
	case u.running > 1:
		lines = append(lines, trf("%d terminals are running commands.", u.running))
	}
	switch {
	case u.remote == 1:
		lines = append(lines, tr("1 SSH terminal may still be running a command."))
	case u.remote > 1:
		lines = append(lines, trf("%d SSH terminals may still be running commands.", u.remote))
	}
	return strings.Join(lines, "\n")
}

// detail is what closing costs: the given text, unless every shell is idle.
func (u terminalUse) detail(busy string) string {
	if u.busy() {
		return busy
	}
	return "No command is running in them."
}

func (a *app) terminalUse(include func(*terminalSessionState) bool) terminalUse {
	var use terminalUse
	for i := range a.term.sessions {
		if session := &a.term.sessions[i]; include == nil || include(session) {
			use.add(session)
		}
	}
	return use
}

// confirmClosingTabs asks about running terminals first and unsaved files
// after, so calling off the first question leaves everything as it was.
func (s *shell) confirmClosingTabs(tabs []*tab, run func()) {
	s.confirmTerminalTabs(tabs, func() { s.confirmCodeTabs(tabs, run) })
}

// confirmTerminalTabs asks once for all the pages whose terminals may still be
// running a command, on the first of them.
func (s *shell) confirmTerminalTabs(tabs []*tab, run func()) {
	var use terminalUse
	var names []string
	var first *tab
	for _, candidate := range tabs {
		if s.indexOf(candidate) < 0 && !candidate.app.term.free {
			continue
		}
		page := candidate.app.terminalUse(candidate.app.terminalEndsWithTab)
		if !page.busy() {
			continue
		}
		if first == nil {
			first = candidate
		}
		use.running += page.running
		use.remote += page.remote
		name := repoName(candidate.app.snapshot.Root)
		if candidate.app.term.free {
			name = s.terminals.entry(candidate.terminalsKey()).name
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if first == nil {
		run()
		return
	}
	if first.app.term.free {
		s.terminals.selected = first.terminalsKey()
		s.showTerminals()
	} else {
		s.activate(s.indexOf(first))
	}
	first.app.askConfirm(confirmRequest{
		title:        "Terminals in use",
		message:      use.message(),
		detail:       trf("Closing stops what they run, and unsaved work in them is lost. Repositories: %s", strings.Join(names, ", ")),
		confirmLabel: "Close",
		destructive:  true,
		run:          run,
	})
	s.invalidate()
}

// tabsNeedAnswer reports whether closing the pages will ask something, so a
// hidden window can be shown first.
func tabsNeedAnswer(tabs []*tab) bool {
	return slices.ContainsFunc(tabs, func(page *tab) bool {
		return len(page.app.dirtyCodePaths()) > 0 || page.app.terminalUse(page.app.terminalEndsWithTab).busy()
	})
}
