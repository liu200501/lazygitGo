package app

import (
	"path"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// changeMarks is what the Code tree highlights: every uncommitted file by its
// path, and every folder with such a file somewhere below it.
type changeMarks struct {
	first  *repository.File
	length int
	files  map[string]repository.File
	// folders is true for a folder that holds a conflict.
	folders map[string]bool
}

// codeChangeMarks rebuilds the marks only when the status is reloaded, which
// replaces the files slice as a whole.
func (a *app) codeChangeMarks() *changeMarks {
	files := a.snapshot.Files
	var first *repository.File
	if len(files) > 0 {
		first = &files[0]
	}
	marks := &a.code.changeMarks
	if marks.files != nil && marks.first == first && marks.length == len(files) {
		return marks
	}
	*marks = changeMarks{first: first, length: len(files),
		files: make(map[string]repository.File, len(files)), folders: make(map[string]bool)}
	for _, file := range files {
		marks.files[file.Path] = file
		for folder := path.Dir(file.Path); folder != "." && folder != "/"; folder = path.Dir(folder) {
			marks.folders[folder] = marks.folders[folder] || file.HasMergeConflicts
		}
	}
	return marks
}

// folderColor is the name color of a folder with changes below it.
func (m *changeMarks) folderColor(theme *ui.Theme, folder string) (s.Color, bool) {
	conflicted, changed := m.folders[folder]
	if !changed {
		return s.Color{}, false
	}
	if conflicted {
		return theme.Danger, true
	}
	return theme.Warning, true
}
