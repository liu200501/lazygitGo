package app

import (
	"errors"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// recoverBackground turns a panic on a background read into a reported
// failure, so a fault in the Git layer or in a third-party helper stays a
// failed read instead of taking the process down. Page-owned goroutines defer
// it first; shell and free-function workers use recoverBackgroundLog.
func (a *app) recoverBackground() {
	r := recover()
	if r == nil {
		return
	}
	reason := describeFault(r)
	if a.update == nil {
		// The page may not have been attached to a window yet.
		reportBackgroundPanic(r)
		return
	}
	// Reporting must not become another uncaught panic.
	defer func() {
		if recovered := recover(); recovered != nil {
			reportBackgroundPanic(recovered)
		}
	}()
	a.update(func() { a.reportBackgroundFault(reason) })
}

// recoverBackgroundLog is a last-resort boundary for goroutines that do not
// belong to a page. It must be deferred directly.
func recoverBackgroundLog() {
	if recovered := recover(); recovered != nil {
		reportBackgroundPanic(recovered)
	}
}

func reportBackgroundPanic(recovered any) {
	safego.Report(recovered)
}

func closeLanguageServerConnection(connection languageServerConnection) {
	defer recoverBackgroundLog()
	connection.Close()
}

// updateSafely runs a UI-thread callback and turns a panic into the page's
// safe screen. It is used for background completions, which arrive outside
// the frame's own error boundary.
func (a *app) updateSafely(fn func() bool) (changed bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			reportBackgroundPanic(recovered)
			func() {
				defer func() { _ = recover() }()
				a.recoverView(recovered)
			}()
			changed = false
		}
	}()
	return fn()
}

// reportBackgroundFault clears whatever the failed read was filling, records
// the reason in the pane it was reading for, and shows it, so nothing is left
// loading forever and the user can retry.
func (a *app) reportBackgroundFault(reason string) {
	if a.state == stateLoading {
		a.state = stateError
		a.errMessage = reason
	}
	// The pane the read was for shows the reason; one read runs at a time in
	// each pane, so the loading flag names it.
	terminalLoading := false
	for i := range a.term.sessions {
		terminalLoading = terminalLoading || a.term.sessions[i].loading
	}
	switch {
	case a.diffLoading:
		a.diffError = reason
	case a.blameLoading:
		a.blameError = reason
	case a.commitsLoading:
		a.commitsError = reason
	case a.authorsLoading:
		a.authorsError = reason
	case a.commitFilesLoading:
		a.commitFilesError = reason
	case a.commitDiffLoading:
		a.commitDiffError = reason
	case a.stashDiffLoading:
		a.stashDiffError = reason
	case a.stashFilesLoading:
		a.stashFilesError = reason
	case a.branchCommitsLoading:
		a.branchCommitsError = reason
	case a.reflogLoading:
		a.reflogError = reason
	case a.branchCommitFilesLoading:
		a.branchCommitFilesError = reason
	case a.branchCommitDiffLoading:
		a.branchCommitDiffError = reason
	case a.fileHistoryLoading:
		a.fileHistoryError = reason
	case a.fileHistoryLoadingMore:
		a.fileHistoryMoreError = reason
	case a.fileHistoryFilesLoading:
		a.fileHistoryFilesError = reason
	case a.fileHistoryDiffLoading:
		a.fileHistoryDiffError = reason
	case a.fileEditLoading:
		a.fileEditError = reason
	case terminalLoading:
		for i := range a.term.sessions {
			if a.term.sessions[i].loading {
				a.term.sessions[i].err = reason
			}
		}
	}
	if a.actionBusy {
		a.actionBusy = false
		a.actionError = reason
	}
	a.diffLoading = false
	a.blameLoading = false
	a.commitsLoading = false
	a.authorsLoading = false
	a.commitFilesLoading = false
	a.commitDiffLoading = false
	a.stashDiffLoading = false
	a.stashFilesLoading = false
	a.branchCommitsLoading = false
	a.reflogLoading = false
	a.branchCommitFilesLoading = false
	a.branchCommitDiffLoading = false
	a.fileHistoryLoading = false
	a.fileHistoryLoadingMore = false
	a.fileHistoryFilesLoading = false
	a.fileHistoryDiffLoading = false
	a.fileEditLoading = false
	for i := range a.term.sessions {
		a.term.sessions[i].loading = false
	}
	// Failed opening or refresh work must free the way for a retry rather than
	// leaving its loading flags set for the rest of the session.
	a.repositoryDetailsLoading = false
	a.refreshBusy = false
	a.historyLoading = false

	if a.commandLog != nil {
		a.commandLog.Note("Unexpected failure: " + reason)
	}
	a.notifyError(errors.New(reason))
}
