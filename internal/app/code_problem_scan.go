package app

import (
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

const (
	// problemScanBatch is how many files load at once while a scan runs.
	problemScanBatch = 6
	// problemScanLimit stops a scan of a huge repository from taking the
	// machine: files past it are left out, and the list says so.
	problemScanLimit = 4000
)

// problemScan loads the workspace's source files in the background, as hidden
// documents, so the language servers read them and report their problems. It
// runs only when the user presses the button: reading every file costs time and
// memory.
type problemScan struct {
	paths     []string // files the scan loads
	started   int      // how many of them it has begun loading
	truncated bool
	cancelled bool
	finished  atomic.Bool
}

func (p *problemScan) running() bool { return p != nil && !p.finished.Load() }

// problemScanPaths are the files a language server is set up for that are not
// open yet.
func (a *app) problemScanPaths() (paths []string, truncated bool) {
	for _, path := range a.code.files {
		if a.code.documents[path] != nil || isScratchCodePath(path) {
			continue
		}
		if len(configuredLanguageServerProfiles(a.settings.LanguageServers, path)) == 0 {
			continue
		}
		if len(paths) == problemScanLimit {
			return paths, true
		}
		paths = append(paths, path)
	}
	return paths, false
}

// startProblemScan begins loading every file the servers cover.
func (a *app) startProblemScan() {
	if a.code.scan.running() || a.snapshot.Root == "" {
		return
	}
	paths, truncated := a.problemScanPaths()
	scan := &problemScan{paths: paths, truncated: truncated}
	if len(paths) == 0 {
		scan.finished.Store(true)
		a.code.scan = scan
		return
	}
	a.code.scan = scan
	go func() {
		defer a.recoverBackground()
		for !scan.finished.Load() {
			a.updateChanged(func() bool { return a.stepProblemScan(scan) })
			time.Sleep(120 * time.Millisecond)
		}
	}()
}

// stepProblemScan tops up the files loading, and ends the scan when all have
// loaded. It runs on the interface's thread.
func (a *app) stepProblemScan(scan *problemScan) bool {
	if a.code.scan != scan || scan.finished.Load() {
		scan.finished.Store(true)
		return false
	}
	if a.snapshot.Root == "" {
		scan.finished.Store(true)
		return true
	}
	loading := 0
	for _, path := range scan.paths[:scan.started] {
		if document := a.code.documents[path]; document != nil && document.loading {
			loading++
		}
	}
	for loading < problemScanBatch && scan.started < len(scan.paths) && !scan.cancelled {
		path := scan.paths[scan.started]
		scan.started++
		if a.code.documents[path] != nil {
			continue
		}
		document := &codeDocument{path: path, state: newCodeEditorState(path, nil)}
		document.state.Label = codePathLabel(path)
		if a.code.documents == nil {
			a.code.documents = make(map[string]*codeDocument)
		}
		a.code.documents[path] = document
		a.requestCodeDocument(document)
		loading++
	}
	if loading == 0 && (scan.cancelled || scan.started >= len(scan.paths)) {
		scan.finished.Store(true)
	}
	return true
}

// unloadProblemScan closes the hidden documents a scan opened, and the problems
// that came with them. Files in a tab stay.
func (a *app) unloadProblemScan() {
	scan := a.code.scan
	if scan == nil {
		return
	}
	scan.cancelled = true
	a.code.problemsRev++
	for _, path := range scan.paths[:scan.started] {
		if slices.Contains(a.code.tabs, path) {
			continue
		}
		if document := a.code.documents[path]; document != nil && len(document.views) == 0 {
			delete(a.code.documents, path)
		}
	}
	scan.finished.Store(true)
	a.code.scan = nil
}

// problemScanButton is the Problems list's button to read every file: it loads
// them, shows how far it has got, and unloads them again.
func (a *app) problemScanButton() {
	button := compactTextButton(navButtonBase())
	button.Label(tr("Load all files")).Tooltip(live(func() string {
		switch scan := a.code.scan; {
		case scan.running():
			return tr("Stop loading files")
		case scan != nil:
			return tr("Close the files that were loaded for their problems")
		}
		return tr("Open every file a language server covers, in the background, to find all of the project's problems. This can take a while on a large project.")
	}))
	button.OnClick(handler(func() {
		switch scan := a.code.scan; {
		case scan.running(), scan != nil:
			a.unloadProblemScan()
		default:
			a.startProblemScan()
		}
	}))
	button.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.Text(live(func() string {
				switch scan := a.code.scan; {
				case scan.running():
					return trf("Loading %d/%d — stop", scan.started, len(scan.paths))
				case scan != nil && scan.truncated:
					return trf("Unload (first %d files)", problemScanLimit)
				case scan != nil:
					return tr("Unload files") + " (" + strconv.Itoa(len(scan.paths)) + ")"
				}
				return tr("Load all files")
			})).Style(smallText(1), s.SingleLine(true))
		})
	})
}
