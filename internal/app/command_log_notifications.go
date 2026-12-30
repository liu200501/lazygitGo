package app

import "github.com/FleetingEcho/lazygitGo/internal/repository"

type commandLogFailureTarget struct {
	log *repository.CommandLog
	id  uint64
}

// openFailedCommand follows an actual command identity, not a substring or
// current index. A stale or evicted target falls back to the ordinary log.
func (a *app) openFailedCommand(target *commandLogFailureTarget) {
	a.openGitCommandLog()
	if target == nil || target.log == nil || target.id == 0 || target.log != a.commandLog {
		return
	}
	for _, entry := range target.log.Entries() {
		if entry.ID() != target.id {
			continue
		}
		a.selectCommandLogSectionOf(entry)
		selected := *target
		a.commandLogReveal = &selected
		// The error was clicked to see what failed: show the failed commands,
		// over all time, so the one it names is in the list and not buried.
		if entry.Failed {
			a.commandLogStatus = commandLogStatusFailed
			a.commandLogRange = commandLogRangeAll
		}
		return
	}
}

func (a *app) openFailedCommandAction(target *commandLogFailureTarget) func() {
	if target == nil {
		return a.openGitCommandLog
	}
	selected := *target
	return func() { a.openFailedCommand(&selected) }
}

// attachRepositoryCommandLog ties the logger for the newly opened repository
// to the window. The listener never reads mutable app fields on its own thread;
// atomic visibility selects whether a live command-log repaint is necessary.
func (a *app) attachRepositoryCommandLog(log *repository.CommandLog) {
	if log != a.commandLog {
		a.actionFailure = nil
		a.commandLogReveal = nil
		a.commandLogExpanded = nil
		a.resetCommandLogPaging()
	}
	a.commandLog = log
	if log == nil {
		return
	}
	log.SetListener(func() {
		if !a.liveOutputVisible() || !a.commandLogFramePending.CompareAndSwap(false, true) {
			return
		}
		// Queue one publication for a burst rather than allowing every output
		// append to repaint or fill the main-thread queue. Visibility is checked
		// again on the UI thread so a closed log or background tab stays quiet.
		a.updateChanged(func() bool {
			a.commandLogFramePending.Store(false)
			return a.liveOutputVisible()
		})
	})
}

// liveOutputVisible reports whether anything on screen shows command output as
// it arrives: the command log, or the palette's shell-command panel.
func (a *app) liveOutputVisible() bool {
	return a.commandLogVisible.Load() || a.paletteOutputVisible.Load()
}

// openCommandLog shows a fresh, bounded page of background Git commands. User
// commands stay one explicit tab away; no records are fetched during rendering.
func (a *app) openCommandLog() {
	a.commandLogOpen = true
	a.commandLogVisible.Store(true)
	a.commandLogReveal = nil
	a.commandLogUser = false
	a.commandLogKeys = false
	a.commandLogNotifications = false
	a.commandLogHooks = false
	a.notificationQuery = ""
	a.commandLogQuery = ""
	a.commandLogExpanded = nil
	a.resetCommandLogFilters()
	a.resetCommandLogPaging()
}

func (a *app) openGitCommandLog() {
	a.openCommandLog()
}

// confirmClearCommandLog asks before the log is emptied: the records and their
// output are the only trace of what the app ran, and clearing cannot be undone.
func (a *app) confirmClearCommandLog(shown int) {
	a.askConfirm(confirmRequest{
		title:        "Clear Command Log",
		message:      "Clear the command log?",
		detail:       "Every recorded command and its output is removed, including the ones not shown by the current filter. This cannot be undone.",
		confirmLabel: "Clear",
		destructive:  true,
		run:          a.clearCommandLog,
	})
}

// clearCommandLog removes the records and every view that still presents
// them. The status island's error and navigation target are command-log state,
// so neither may outlive the record the user explicitly cleared.
func (a *app) clearCommandLog() {
	if a.commandLog != nil {
		a.commandLog.Clear()
	}
	a.actionError = ""
	a.actionFailure = nil
	a.commandLogReveal = nil
	a.commandLogExpanded = nil
	a.resetCommandLogPaging()
}

func (a *app) closeCommandLog() {
	a.commandLogOpen = false
	a.commandLogReveal = nil
	a.commandLogVisible.Store(false)
}
