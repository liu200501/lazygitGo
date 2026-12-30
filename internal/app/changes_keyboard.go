package app

import (
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The keys of the Changes page act on what is chosen, in one order everywhere:
// the lines picked in the diff, else the chosen folder's files, else the file.

// stageNext is where the list goes once the file at from has left its section,
// so that one key press after another works through the list.
type stageNext struct {
	from, path string
	directory  string // the folder left, when one was chosen
	staged     bool
}

// chosenDirectoryFiles are the files a chosen folder holds in its own section,
// as far as the list shows them, and whether a folder is chosen.
func (a *app) chosenDirectoryFiles() (files []repository.File, row changeRow, chosen bool) {
	if a.selectedFile < 0 || a.selectedFile >= len(a.changeRows) || !a.changeRows[a.selectedFile].isDirectory() {
		return nil, changeRow{}, false
	}
	row = a.changeRows[a.selectedFile]
	return a.directoryFiles(row), row, true
}

func (a *app) directoryFiles(row changeRow) []repository.File {
	if row.merge {
		return nil // conflicts are resolved one by one
	}
	var files []repository.File
	for _, file := range a.sectionFiles(row.staged) {
		if strings.HasPrefix(file.Path, row.directory+"/") {
			files = append(files, file)
		}
	}
	return files
}

// planStageNext chooses the row after the chosen one, or before it at the end
// of the section, to move to when files leaves the section.
func (a *app) planStageNext(from string, staged bool, files []repository.File) {
	leaving := make(map[string]bool, len(files))
	for _, file := range files {
		leaving[file.Path] = true
	}
	stays := func(i int) bool {
		row := a.changeRows[i]
		return row.isFile() && !row.merge && row.staged == staged && !leaving[row.file.Path]
	}
	a.stageNext = nil
	directory := ""
	if _, row, ok := a.chosenDirectoryFiles(); ok {
		directory = row.directory
	}
	for i := a.selectedFile + 1; i < len(a.changeRows); i++ {
		if stays(i) {
			a.stageNext = &stageNext{from: from, directory: directory, path: a.changeRows[i].file.Path, staged: staged}
			return
		}
	}
	for i := min(a.selectedFile, len(a.changeRows)) - 1; i >= 0; i-- {
		if stays(i) {
			a.stageNext = &stageNext{from: from, directory: directory, path: a.changeRows[i].file.Path, staged: staged}
			return
		}
	}
}

// planDiscardNext is planStageNext for a discard of files, when the chosen row
// is among them.
func (a *app) planDiscardNext(from string, files []repository.File) {
	if change, ok := a.selectedChange(); ok {
		if change.staged || !slices.ContainsFunc(files, func(file repository.File) bool { return file.Path == change.file.Path }) {
			return
		}
	} else if _, row, ok := a.chosenDirectoryFiles(); !ok || row.staged {
		return
	}
	a.planStageNext(from, false, files)
}

// moveToNextChange chooses the planned row once the file it stands in for has
// left its section, and reports whether it did.
func (a *app) moveToNextChange(selected repositorySelection) bool {
	next := selected.next
	if next == nil {
		return false
	}
	target := -1
	for i, row := range a.changeRows {
		if next.directory != "" && row.directory == next.directory && row.isDirectory() && row.staged == next.staged && !row.merge {
			return false
		}
		if !row.isFile() || row.staged != next.staged || row.merge {
			continue
		}
		switch row.file.Path {
		case next.from:
			return false // it stayed, in whole or in part
		case next.path:
			target = i
		}
	}
	if target < 0 {
		return false
	}
	a.selectedFile = target
	a.changeReveal = &a.fileList
	if next.staged {
		a.changeReveal = &a.stagedList
	}
	return true
}

// discardChosen is the discard key of the Changes list.
func (a *app) discardChosen() {
	if files, _, ok := a.chosenDirectoryFiles(); ok {
		a.confirmBatchDiscard(files)
		return
	}
	if _, picked := a.selectedLineCount(); picked {
		a.confirmDiscardSelectedLines()
		return
	}
	a.confirmDiscardSelected()
}
