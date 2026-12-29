package app

import "time"

// languageServersIdleAfter is how long a hidden tab keeps its language servers.
// They are programs of hundreds of megabytes and read the whole project again
// when they start, so a short look at another tab does not end them.
const languageServersIdleAfter = 10 * time.Minute

// scheduleLanguageServerStop runs run once the time is up, unless the returned
// function is called first. It is replaced by tests.
var scheduleLanguageServerStop = func(run func()) (cancel func()) {
	timer := safeAfterFunc(languageServersIdleAfter, run)
	return func() { timer.Stop() }
}

// stopLanguageServersLater is called when the tab stops being the one shown.
func (a *app) stopLanguageServersLater() {
	a.lsp.keepRunning()
	sequence := a.code.releaseSeq
	a.lsp.cancelIdleStop = scheduleLanguageServerStop(func() {
		a.updateChanged(func() bool {
			if sequence == a.code.releaseSeq && a.repositoryWork.Context().Err() == nil {
				a.stopIdleLanguageServers()
			}
			return false
		})
	})
}

// stopIdleLanguageServers ends the servers of a hidden tab. The open files and
// their edits are the Editor's: a server started again is given them anew.
func (a *app) stopIdleLanguageServers() {
	ids := []string{goLanguageServerID}
	for id := range a.lsp.additional {
		ids = append(ids, id)
	}
	a.lsp.resetRepository()
	a.lsp.watches = nil
	a.lsp.idle = true
	// A server started again says nothing of a file without problems, which
	// would leave the old ones standing.
	for _, id := range ids {
		a.clearLanguageServerDiagnostics(id)
	}
}

// keepRunning calls off the stop of a hidden tab's servers.
func (s *languageServerUIState) keepRunning() {
	if s.cancelIdleStop != nil {
		s.cancelIdleStop()
		s.cancelIdleStop = nil
	}
}
