package app

import (
	"path"
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/repository"

	s "github.com/egoist/mygo/style"
)

// revealMovedChange follows a file that staging or unstaging moved to the other
// list: the folders around it are opened and the list scrolls to it, so that it
// need not be searched for among thousands. It is the file the action was on,
// or the chosen one of many; selected names it as it was before the action.
func (a *app) revealMovedChange(selected repositorySelection, before []repository.File) {
	find := func(files []repository.File) (repository.File, bool) {
		at := slices.IndexFunc(files, func(f repository.File) bool { return f.Path == selected.path })
		if at < 0 {
			return repository.File{}, false
		}
		return files[at], true
	}
	if a.moveToNextChange(selected) {
		return
	}
	old, was := find(before)
	file, is := find(a.snapshot.Files)
	if !was || !is || old.Staged == file.Staged && old.Unstaged == file.Unstaged {
		return
	}
	// The side it was chosen on, if it is still there, else the other.
	row := changeRow{file: file, staged: selected.staged, merge: file.HasMergeConflicts}
	if row.staged && !file.Staged || !row.staged && !file.Unstaged {
		row.staged = !row.staged
	}
	section, list := &a.changesExpanded, &a.fileList
	switch {
	case row.merge:
		row.staged, section, list = false, &a.mergeExpanded, &a.mergeList
	case row.staged:
		section, list = &a.stagedExpanded, &a.stagedList
	}
	*section = true
	for directory := path.Dir(file.Path); directory != "." && directory != "/"; directory = path.Dir(directory) {
		delete(a.fileTreeCollapsed, fileTreeCollapseKey(row.treeScope(), directory))
	}
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	index := changeRowIndex(a.changeRows, file.Path, row.staged)
	if index < 0 {
		return // a search or a filter leaves it out
	}
	a.selectedFile = index
	a.changeReveal = list
}

// scrollToMovedChange scrolls to the file revealMovedChange followed. It runs
// after a frame: the lists are made anew as their sections change size, and
// only the one then on screen can be scrolled.
func (a *app) scrollToMovedChange() {
	list := a.changeReveal
	if list == nil {
		return
	}
	a.changeReveal = nil
	if _, base, _ := a.changeSectionRows(list); base >= 0 && a.selectedFile >= base {
		list.ScrollTo(a.selectedFile-base, s.Center)
		redraw()
	}
}
