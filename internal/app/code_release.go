package app

import (
	"runtime/debug"
	"time"
)

// A large repository's file list, explorer rows and open index take tens of
// megabytes. A tab gives them up as soon as it is hidden and reads them again
// when it is shown; open documents and folder choices stay.
const (
	// codeReleaseRetryAfter is when a hidden tab that was busy tries again.
	codeReleaseRetryAfter = 30 * time.Second
	// codeReleaseMinFiles leaves small repositories loaded: they cost less than
	// a megabyte and would only be slower to come back to.
	codeReleaseMinFiles = 1000
)

// scheduleCodeRelease is replaced by tests.
var scheduleCodeRelease = func(run func()) { safeAfterFunc(codeReleaseRetryAfter, run) }

// hideCodeFiles is called when the tab stops being the one shown.
func (a *app) hideCodeFiles() {
	a.code.releaseSeq++
	a.stopLanguageServersLater()
	if !a.releaseCodeFiles() {
		a.releaseCodeFilesLater(a.code.releaseSeq)
	}
}

// releaseMarkdownPictures lets go of the pictures of the Markdown previews as
// the Editor is left. They are read again when it is next open, where each
// column was reading. One with edits
// not saved yet stays, for its undo.
func (a *app) releaseMarkdownPictures() {
	if a.markdownImages == nil {
		return
	}
	a.markdownImages = nil
	for _, document := range a.code.documents {
		for column, view := range document.markdownViews {
			if view.edited && codeDocumentModified(document) {
				continue
			}
			delete(document.markdownViews, column)
			if document.markdown == view {
				document.markdown = nil
			}
		}
	}
	// The page showing them goes with the next frame.
	releaseMemory()
}

// releaseCodeFilesLater covers a tab hidden while it was still listing,
// indexing or searching. Showing the tab again moves sequence on.
func (a *app) releaseCodeFilesLater(sequence uint64) {
	scheduleCodeRelease(func() {
		a.updateChanged(func() bool {
			if sequence != a.code.releaseSeq || a.repositoryWork.Context().Err() != nil {
				return false
			}
			// Still busy: look again later.
			if !a.releaseCodeFiles() && (a.code.filesLoading || len(a.code.files) >= codeReleaseMinFiles) {
				a.releaseCodeFilesLater(sequence)
			}
			return false
		})
	})
}

func (a *app) releaseCodeFiles() bool {
	c := &a.code
	if len(c.files) < codeReleaseMinFiles || c.filesLoading || c.searchIndex.busy ||
		c.searchRunning || c.searchReplaceRunning || c.fileOperationBusy {
		return false
	}
	a.resetCodeSearchIndex()
	c.filesToken++
	c.replaceFiles(nil)
	c.topFiles = nil
	a.forgetFolderNames()
	c.visiblePaths, c.rows, c.filterCache = nil, nil, codeFilterCache{}
	c.ignoredFiles, c.ignoredSet, c.ignoredSetOf = nil, nil, nil
	c.filesLoaded, c.released = false, true
	go func() {
		defer recoverBackgroundLog()
		debug.FreeOSMemory()
	}()
	return true
}

// showCodeFiles is called when the tab is shown: it cancels a pending release
// and reads again what one took.
func (a *app) showCodeFiles() {
	a.code.releaseSeq++
	a.lsp.keepRunning()
	if a.code.released {
		a.code.released = false
		a.requestCodeFiles()
	}
}
