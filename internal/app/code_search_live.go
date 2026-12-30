package app

import "github.com/FleetingEcho/flit"

func (a *app) flitChanged(names ...string) {
	if len(names) == 0 {
		return
	}
	a.checkLanguageServerFiles(names...)
	if l := a.code.searchIndex.live; l != nil {
		for _, name := range names {
			l.Changed(name, false)
		}
	} else if !a.code.searchIndex.busy {
		a.invalidateCodeSearchIndex()
	}
}

func (a *app) runLiveFlit(l *flit.Live) {
	defer a.recoverBackground()
	l.Run(func(relist, compact bool) {
		info := l.Info()
		over := l.OverBudget()
		a.updateChanged(func() bool {
			state := &a.code.searchIndex
			if state.live != l || l.Stopped() {
				return false
			}
			state.updated = info.Updated
			state.documents = info.Documents
			state.bytes = info.Bytes
			state.oversized = codeSearchLargeFileNames(info.Skipped)
			state.largeFiles = codeSearchLargeFileNames(info.Large)
			if l.TakeRerun() {
				a.recheckCodeSearch()
			}
			if relist && !a.codeFilesPartial() {
				a.requestCodeFiles()
			}
			if (compact || over) && !state.busy && !state.rebuildScheduled {
				state.compact = compact
				state.requested = false
				a.ensureCodeSearchIndex()
			}
			return a.workspaceTab == sectionCode
		})
	})
}

// largeLimitBytes is the chosen size of the largest file searched in blocks: -1
// is none, and 0 the default.
func largeLimitBytes(gib int) int64 {
	switch gib {
	case -1:
		return 0
	case 1:
		return 1 << 30
	}
	return flit.DefaultLargeLimit
}
