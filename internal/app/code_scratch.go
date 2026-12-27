package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Editor's tabs are keyed by a file's path in the workspace. Two kinds of
// tab have no such path: a new file not yet saved, as VS Code's Untitled-1, and
// one saved outside the workspace. Their keys start with a NUL byte, which no
// file name holds: a place that forgets about them gets an error from the
// system instead of reading or writing some file of the workspace.
const (
	untitledCodePrefix = "\x00untitled/"
	externalCodePrefix = "\x00file/"
	untitledCodeName   = "Untitled-"
	plainTextLanguage  = "Plain Text"
)

func isUntitledCodePath(path string) bool { return strings.HasPrefix(path, untitledCodePrefix) }
func isExternalCodePath(path string) bool { return strings.HasPrefix(path, externalCodePrefix) }
func isScratchCodePath(path string) bool  { return strings.HasPrefix(path, "\x00") }

// codePathLabel is a tab's path as it is read: the key itself for a file of
// the workspace.
func codePathLabel(path string) string {
	if isUntitledCodePath(path) {
		return strings.TrimPrefix(path, untitledCodePrefix)
	}
	return strings.TrimPrefix(path, externalCodePrefix)
}

// codeDocumentLanguage is what colors a document: what the user chose for it,
// else what its name tells.
func codeDocumentLanguage(document *codeDocument) *editor.Language {
	if document.language == "" {
		return editor.LanguageFor(document.path)
	}
	return editor.LanguageNamed(document.language)
}

// setCodeDocumentLanguage takes a language's name, plainTextLanguage, or "" to
// go by the file's name again.
func (a *app) setCodeDocumentLanguage(document *codeDocument, name string) {
	document.language = name
	if document.state != nil && document.state.Buffer != nil {
		document.state.Buffer.SetLanguage(codeDocumentLanguage(document))
	}
	a.code.recoveryInputValid = false
	redraw()
}

// newUntitledCodeFile opens an empty tab in the focused column, under the
// lowest number no open one has.
func (a *app) newUntitledCodeFile() {
	if a.code.fileOperationBusy {
		return
	}
	path := ""
	for number := 1; ; number++ {
		path = untitledCodePrefix + untitledCodeName + strconv.Itoa(number)
		if a.code.documents[path] == nil {
			break
		}
	}
	a.openUntitledCodeDocument(path)
	a.focusPane("code-editor")
}

func (a *app) openUntitledCodeDocument(path string) *codeDocument {
	if a.code.documents == nil {
		a.code.documents = make(map[string]*codeDocument)
	}
	document := &codeDocument{path: path, loaded: true, state: newCodeEditorState(path, nil)}
	document.state.Label = codePathLabel(path)
	a.configureCodeBlame(document)
	a.code.documents[path] = document
	a.openCodeDocumentLocation(path, "", false, 0, 0, true)
	return document
}

// saveUntitledCodeDocument asks where to put a new file and writes it there.
// Its tab then becomes that file's, unless it is being closed. done hears
// whether it was written; choosing no place is not.
func (a *app) saveUntitledCodeDocument(document *codeDocument, closing bool, done func(bool)) {
	finish := func(ok bool) {
		if done != nil {
			done(ok)
		}
	}
	if document.saving || a.code.fileOperationBusy || a.code.documents[document.path] != document {
		finish(false)
		return
	}
	name := codePathLabel(document.path)
	if language := document.state.Buffer.Language(); language != nil && len(language.Extensions) > 0 {
		name += language.Extensions[0]
	}
	options := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save As"),
		DefaultPath: a.patchDialogDefaultPath(name),
		ButtonLabel: tr("Save"),
	}
	document.saving = true
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		chosen, err := chooseSavePath(options)
		a.update(func() {
			document.saving = false
			if generation != a.generation || a.code.documents[document.path] != document {
				finish(false)
				return
			}
			if err != nil {
				a.failCodeSave(document, err)
				finish(false)
				return
			}
			if chosen == "" {
				finish(false)
				return
			}
			// The text as it is now: the dialog may have stayed open a while.
			var content bytes.Buffer
			if _, err := document.state.Buffer.WriteTo(&content); err != nil {
				a.failCodeSave(document, err)
				finish(false)
				return
			}
			// The dialog has already asked about replacing a file.
			if err := writeWorkingFile(chosen, content.Bytes()); err != nil {
				a.failCodeSave(document, err)
				finish(false)
				return
			}
			document.state.Buffer.MarkSaved()
			document.saveError = ""
			if closing {
				document.saved = true
			} else {
				a.adoptSavedCodeDocument(document, chosen, content.Bytes())
			}
			finish(true)
		})
	}()
}

// codeKeyForFile is the tab key of the file at chosen, a full path on this
// computer.
func (a *app) codeKeyForFile(chosen string) string {
	if !a.location.IsRemote() {
		if relative, err := filepath.Rel(a.snapshot.Root, chosen); err == nil {
			if relative = filepath.ToSlash(relative); validCodeManagedPath(relative) {
				return relative
			}
		}
	}
	return externalCodePrefix + chosen
}

// adoptSavedCodeDocument makes a new file's tab the tab of the file it became,
// keeping the editor and its undo history.
func (a *app) adoptSavedCodeDocument(document *codeDocument, chosen string, content []byte) {
	source, destination := document.path, a.codeKeyForFile(chosen)
	// Writing over a file that is open: its buffer is of what is gone.
	if a.code.documents[destination] != nil {
		a.removeCodeDocument(destination)
	}
	// A name that says what the file is wins over what was chosen before.
	if editor.LanguageFor(destination) != nil {
		document.language = ""
	}
	document.localStamp, document.localStampKnown = stampLocalFile(content), true
	external := isExternalCodePath(destination)
	if external {
		document.diskPath = chosen
	}
	document.blameEnabled = !external
	_, compares := a.session.(repository.IndexTextSession)
	document.state.ChangeColumn = compares && !external
	a.rekeyCodeDocument(source, destination)
	document.state.Label = codePathLabel(destination)
	a.configureGoLanguageDocument(document)
	a.configureCodeBlame(document)
	if !external {
		a.rememberCodeFile(destination)
		a.requestCodeFiles()
		a.flitChanged(destination)
	}
	redraw()
}

// saveExternalCodeDocument writes a file outside the workspace, which is on
// this computer whatever the workspace is.
func (a *app) saveExternalCodeDocument(document *codeDocument, overwrite bool) {
	if document.state == nil || document.state.Buffer == nil || !document.state.Buffer.Modified() {
		return
	}
	var content bytes.Buffer
	if _, err := document.state.Buffer.WriteTo(&content); err != nil {
		a.failCodeSave(document, err)
		return
	}
	encoded, err := textencoding.Encode(content.Bytes(), document.encoding)
	if err != nil {
		a.failCodeSave(document, err)
		return
	}
	if err := writeWorkingFileChecked(document.diskPath, encoded, document.localStamp, document.localStampKnown && !overwrite); err != nil {
		a.failCodeSave(document, err)
		if errors.Is(err, errLocalFileModified) {
			a.confirmCodeDocumentConflict(document)
		}
		return
	}
	document.state.Buffer.MarkSaved()
	document.localStamp, document.localStampKnown = stampLocalFile(encoded), true
	document.saveError = ""
}

// saveUntitledInTurn is Save All's: each new file asks for its place, and
// choosing none stops there.
func (a *app) saveUntitledInTurn(documents []*codeDocument) {
	if len(documents) == 0 {
		return
	}
	a.saveUntitledCodeDocument(documents[0], false, func(ok bool) {
		if ok {
			a.saveUntitledInTurn(documents[1:])
		}
	})
}

// saveUntitledThen saves the new files among documents one dialog after the
// other, for a close, and hands on the rest. done(false) stops the close.
func (a *app) saveUntitledThen(documents []*codeDocument, done func(rest []*codeDocument, ok bool)) {
	index := slices.IndexFunc(documents, func(document *codeDocument) bool { return isUntitledCodePath(document.path) })
	if index < 0 {
		done(documents, true)
		return
	}
	document := documents[index]
	rest := slices.Delete(slices.Clone(documents), index, index+1)
	a.saveUntitledCodeDocument(document, true, func(ok bool) {
		if !ok {
			done(rest, false)
			return
		}
		a.saveUntitledThen(rest, done)
	})
}

// hasOpenDialog says a question or a form is in front of the page.
func (a *app) hasOpenDialog() bool { return a.confirm != nil || a.openFormName(true) != "" }

// showDroppedFiles brings the Editor to the front and opens files in it.
func (a *app) showDroppedFiles(files []string) {
	if a.settingsUI.open {
		a.closeSettings()
	}
	a.diffFullscreen, a.branchFullscreen = false, false
	if !a.sectionVisible(sectionCode) {
		a.setSectionVisible(sectionCode, true)
		a.saveSettings()
	}
	a.setWorkspaceTab(sectionCode)
	a.openDroppedFiles(files)
}

// openDroppedFiles opens the files among paths in the focused column and hands
// back the rest, folders among them. Each file gets a tab of its own: a drop
// replaces no tab, and no file opened later replaces the dropped one.
func (a *app) openDroppedFiles(paths []string) (rest []string) {
	var files []string
	for _, path := range paths {
		absolute, err := filepath.Abs(strings.TrimSpace(path))
		if info, statErr := os.Stat(absolute); err != nil || statErr != nil || !info.Mode().IsRegular() {
			rest = append(rest, path)
			continue
		}
		files = append(files, absolute)
	}
	for _, file := range files {
		key, diskPath := a.codeKeyForFile(file), ""
		if isExternalCodePath(key) {
			diskPath = file
		}
		a.openCodeDocumentLocation(key, diskPath, false, 0, 0, true)
	}
	if len(files) > 0 {
		a.focusPane("code-editor")
		redraw()
	}
	return rest
}
