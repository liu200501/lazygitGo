package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"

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
	reportBackgroundPanic(r)
	if a.update == nil {
		// The page may not have been attached to a window yet.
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

// safeAfterFunc is time.AfterFunc for a callback that does not end the app.
func safeAfterFunc(d time.Duration, fn func()) *time.Timer { return safego.AfterFunc(d, fn) }

// safeKeys is safeEventBool for a callback that takes a key.
func safeKeys(fn func(ui.Modifiers, ui.Key) bool) func(ui.Modifiers, ui.Key) bool {
	return func(mods ui.Modifiers, key ui.Key) bool {
		return safeEventBool(func(key ui.Key) bool { return fn(mods, key) })(key)
	}
}

// safeCallback is safeEvent for a callback that a goroutine other than the
// window's makes, which must not touch the page.
func safeCallback[A any](fn func(A)) func(A) {
	return func(value A) {
		defer recoverBackgroundLog()
		fn(value)
	}
}

// safeDraw contains a panic of an element's Draw or DrawOver, which no
// ui.Errored takes. What it draws is decoration, so the page stays; but it runs
// for every frame, so after a fault it draws nothing until the element is made
// again.
func safeDraw(draw func(*ui.Painter, ui.Rect)) func(*ui.Painter, ui.Rect) {
	failed := false
	return func(p *ui.Painter, r ui.Rect) {
		if failed {
			return
		}
		defer func() {
			if recovered := recover(); recovered != nil {
				failed = true
				reportBackgroundPanic(recovered)
			}
		}()
		draw(p, r)
	}
}

// safeCanvas is safeDraw for what a ui.Canvas is drawn with. The window may
// run it again by itself, outside the Draw that asked for it.
func safeCanvas(draw func(*ui.Painter)) func(*ui.Painter) {
	contained := safeDraw(func(p *ui.Painter, _ ui.Rect) { draw(p) })
	return func(p *ui.Painter) { contained(p, ui.Rect{}) }
}

// clipPaint is p.Clip that takes its clip off again when draw panics: left on,
// it would cut everything the window paints after it.
func clipPaint(p *ui.Painter, r ui.Rect, radius float32, draw func()) {
	var fault *safego.PanicError
	p.Clip(r, radius, func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				fault = safego.Fault(recovered)
			}
		}()
		draw()
	})
	if fault != nil {
		panic(fault)
	}
}

// safeMarkdownOptions contains the panics of every callback of the Markdown
// editor. The stores run off the window's thread, so theirs become the error
// that the editor reports.
func safeMarkdownOptions(o mdeditor.Options) mdeditor.Options {
	o.OnLineHeight = safeEvent(o.OnLineHeight)
	o.OnFontSize = safeEvent(o.OnFontSize)
	o.OnContentWidth = safeEvent(o.OnContentWidth)
	o.OpenLocalLink = safeEvent(o.OpenLocalLink)
	o.OpenWikiLink = safeEvent(o.OpenWikiLink)
	o.Completers = slices.Clone(o.Completers)
	for i := range o.Completers {
		if find := o.Completers[i].Find; find != nil {
			o.Completers[i].Find = func(query string) (found []mdeditor.Completion) {
				safeEvent0(func() { found = find(query) })()
				return found
			}
		}
	}
	o.FullScreen = safeEvent(o.FullScreen)
	o.OnImageSettings = safeEvent(o.OnImageSettings)
	o.OpenMarkdown = safeEvent(o.OpenMarkdown)
	o.DownloadImage = safeEvent(o.DownloadImage)
	o.DownloadMarkdown = safeEvent(o.DownloadMarkdown)
	o.OnChange = safeEvent0(o.OnChange)
	o.OnError = safeEvent(o.OnError)
	if o.OnLink != nil {
		o.OnLink = safeEventBool(o.OnLink)
	}
	if task := o.OnTask; task != nil {
		o.OnTask = func(at int, checked bool) { safeEvent0(func() { task(at, checked) })() }
	}
	if media := o.Media; media != nil {
		o.Media = func(src string) (player *ui.VideoPlayer, err error) {
			defer safego.Catch(&err)
			return media(src)
		}
	}
	if store := o.ImageStore; store != nil {
		o.ImageStore = func(ctx context.Context, files []mdeditor.ImageFile, folder string) (images []mdeditor.Image, err error) {
			defer safego.Catch(&err)
			return store(ctx, files, folder)
		}
	}
	if store := o.FileStore; store != nil {
		o.FileStore = func(ctx context.Context, paths []string, folder string) (files []mdeditor.File, err error) {
			defer safego.Catch(&err)
			return store(ctx, paths, folder)
		}
	}
	return o
}
