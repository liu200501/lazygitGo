package app

import (
	"strings"

	"github.com/FleetingEcho/flit"
)

// The system's file notifications can be late, and can be lost without a word.
// So after a search every file's size and times are compared with the index's.
// If something the search did not see has changed, the search runs once more.

// localCodeFileList returns what lists the files as the Code page does. It is
// called on the UI thread, since tests replace listCodeFiles.
func localCodeFileList(root string, plain bool) func() ([]string, error) {
	list := listCodeFiles
	return func() ([]string, error) {
		if plain {
			found, err := listPlainCodeFiles(root)
			return found.Paths, err
		}
		return list(root)
	}
}

// recheckCodeSearch runs the last search again after files it did not see
// changed. The results stay on screen until the new ones replace them.
func (a *app) recheckCodeSearch() {
	if a.code.searchSubmittedOptions.Query == "" || a.code.searchSubmitted != strings.TrimSpace(a.code.searchQuery) ||
		a.code.searchRunning || a.code.searchReplaceRunning ||
		a.code.scope != scopeWorkspace && a.code.scope != scopeTags {
		return
	}
	a.code.searchRechecking = true
	a.startCodeSearch(flit.AllResults, true)
}
