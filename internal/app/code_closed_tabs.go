package app

import (
	"os"
	"slices"
)

// closedCodeFileGone is a seam for tests, whose files are not on disk.
var closedCodeFileGone = func(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

// maxClosedCodeTabs is how many closed tabs can be opened again.
const maxClosedCodeTabs = 50

// closedCodeTab is a tab the user closed, and where it was.
type closedCodeTab struct {
	place    codeNavigationLocation
	diskPath string
	readOnly bool
	index    int
}

// rememberClosedCodeTab keeps the place of the tab of path in a column, which
// is about to close. A file never saved is not kept: its text is gone.
func (a *app) rememberClosedCodeTab(path string, column int) {
	document := a.code.documents[path]
	index := a.code.columnIndex(column)
	if document == nil || index < 0 || isUntitledCodePath(path) {
		return
	}
	tab := closedCodeTab{
		place:    codeNavigationLocation{path: path, columnID: column},
		diskPath: document.diskPath, readOnly: document.readOnly && document.diskPath != "" && !isExternalCodePath(path),
		index: slices.Index(a.code.columnAt(index).tabs, path),
	}
	state := document.state
	if view := document.views[column]; view != nil {
		state = view
	}
	if state != nil && document.loaded && !document.binary {
		position := state.CursorPos()
		tab.place.line, tab.place.column, tab.place.scroll = position.Line+1, position.Col, state.ScrollY()
	}
	a.code.closedTabs = append(a.code.closedTabs, tab)
	a.code.closedTabs = a.code.closedTabs[max(0, len(a.code.closedTabs)-maxClosedCodeTabs):]
}

// reopenClosedCodeTab opens the last closed tab where it was. One opened again
// since, or whose file is gone, is passed over for the one before.
func (a *app) reopenClosedCodeTab() {
	if a.code.fileOperationBusy {
		return
	}
	for len(a.code.closedTabs) > 0 {
		last := len(a.code.closedTabs) - 1
		tab := a.code.closedTabs[last]
		a.code.closedTabs = a.code.closedTabs[:last]
		path := tab.place.path
		if slices.Contains(a.code.allTabs(), path) {
			continue
		}
		if !a.location.IsRemote() || isExternalCodePath(path) {
			onDisk := tab.diskPath
			if onDisk == "" {
				onDisk = a.workingFilePath(path)
			}
			if closedCodeFileGone(onDisk) {
				continue
			}
		}
		if column := a.code.columnIndex(tab.place.columnID); column >= 0 {
			a.code.setFocus(column)
			a.adoptFocusedCodeView()
		}
		a.openCodeDocumentLocation(path, tab.diskPath, tab.readOnly, tab.place.line, tab.place.column, true)
		if document := a.code.documents[path]; document != nil && document.state != nil {
			if scroll := tab.place.scroll; document.loaded {
				document.state.SetScrollY(scroll)
			} else {
				document.pendingScroll = &scroll
			}
		}
		if at := slices.Index(a.code.tabs, path); at > tab.index && tab.index >= 0 {
			a.code.tabs = slices.Insert(slices.Delete(a.code.tabs, at, at+1), tab.index, path)
			a.code.activeTab = tab.index
		}
		redraw()
		return
	}
	a.notify("info", tr("No closed tab to reopen"), "")
}
