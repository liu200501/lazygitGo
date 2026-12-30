package app

import (
	"time"
)

const (
	// defaultAutoSaveDelay is the seconds of quiet after which a changed file
	// is saved: long enough not to save in the middle of a thought, short
	// enough that little is lost.
	defaultAutoSaveDelay = 3
	maxAutoSaveDelay     = 600
)

// scheduleCodeAutoSave is a seam so tests need not wait for a timer.
var scheduleCodeAutoSave = func(delay time.Duration, run func()) { safeAfterFunc(delay, run) }

// autoSaveCandidate is a file auto-save may write: a file of the
// workspace, here or over SSH, that is open for editing and changed. Untitled
// files ask where to go, and files outside the workspace are left to the user.
func (a *app) autoSaveCandidate(document *codeDocument) bool {
	return document != nil && !isUntitledCodePath(document.path) && !isExternalCodePath(document.path) &&
		!document.readOnly && !document.loading && codeDocumentModified(document)
}

// syncCodeAutoSave schedules a save for every changed file that has not got one
// waiting. An edit made before the timer runs moves the save to the end of its
// own quiet period, and a file that failed to save is not tried again until
// it is edited again.
func (a *app) syncCodeAutoSave() {
	delay := a.settings.AutoSaveDelay
	if delay <= 0 {
		return
	}
	for _, document := range a.code.documents {
		if !a.autoSaveCandidate(document) {
			continue
		}
		version := document.state.Buffer.Version()
		if version == document.autoSaveVersion {
			continue
		}
		document.autoSaveVersion = version
		generation := a.generation
		scheduleCodeAutoSave(time.Duration(delay)*time.Second, func() {
			a.updateChanged(func() bool {
				if generation != a.generation || a.code.documents[document.path] != document {
					return false
				}
				a.autoSaveCodeDocument(document, version)
				return true
			})
		})
	}
}

// autoSaveCodeDocument saves document if it still holds the text the timer was
// set for. Typing since then has set its own timer.
func (a *app) autoSaveCodeDocument(document *codeDocument, version uint64) {
	if a.settings.AutoSaveDelay <= 0 || !a.autoSaveCandidate(document) || document.state.Buffer.Version() != version ||
		a.code.fileOperationBusy || a.code.languageEditRunning {
		return
	}
	a.code.autoSaving = true
	defer func() { a.code.autoSaving = false }()
	a.saveCodeDocument(document)
	// A save that was refused, as one whose file changed on disk, waits for
	// the next edit instead of asking again every few seconds.
	document.autoSaveVersion = document.state.Buffer.Version()
}
