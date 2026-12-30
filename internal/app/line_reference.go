package app

import (
	"fmt"

	"github.com/egoist/mygo/ui/editor"
)

const copyLineReferenceLabel = "Copy line reference"

// lineReference names lines of a file the way people and coding agents read
// them: path:12 or path:12-20, or the path alone when first is 0.
func lineReference(path string, first, last int) string {
	if first <= 0 {
		return path
	}
	if last > first {
		return fmt.Sprintf("%s:%d-%d", path, first, last)
	}
	return fmt.Sprintf("%s:%d", path, first)
}

func (a *app) copyLineReference(services uiServices, path string, first, last int) {
	if path != "" {
		a.notifyCopied(services, "line reference", lineReference(path, first, last))
	}
}

func (a *app) copyDocumentLineReference(services uiServices, document *codeDocument) {
	if document == nil || document.state == nil || document.state.Buffer == nil {
		return
	}
	first, last := codeSelectedLines(document)
	a.copyLineReference(services, document.path, first, last)
}

// copyChangeLineReference copies the chosen changed file, with the lines picked
// in its diff or the one the caret is on.
func (a *app) copyChangeLineReference(services uiServices) {
	change, ok := a.detailChange()
	if !ok {
		return
	}
	first, last := a.changeCaretLines()
	a.copyLineReference(services, change.file.Path, first, last)
}

// changeCaretLines are the lines of the chosen file picked in its diff, or the
// one the caret is on, 0 when the diff does not tell.
func (a *app) changeCaretLines() (first, last int) {
	_, editing := a.diffEditing()
	switch {
	case editing && a.diffEdit.diff != nil:
		first = a.diffEdit.diff.CursorPos().Line + 1
		last = first
	// Only a diff holding the whole file counts its lines as the file does.
	case a.diffState != nil && a.diffWhole != "":
		if lines, ok := a.diffState.SelectedLines(); ok {
			if lines.Side == editor.DiffNew {
				first, last = lines.Start+1, lines.End+1
			}
		} else if a.diffState.ActiveSide() == editor.DiffNew {
			first = a.diffState.CursorPos().Line + 1
			last = first
		}
	}
	return first, last
}
