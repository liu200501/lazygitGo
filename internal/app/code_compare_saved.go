package app

import (
	"errors"
	"slices"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/flit/textencoding"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func codeSavedComparable(document *codeDocument) bool {
	return document != nil && document.loaded && !document.binary && !isUntitledCodePath(document.path) &&
		document.state != nil && document.state.Buffer != nil
}

// compareWithSaved shows the text of a document beside its file as it is on
// disk now, which another program may have written since.
func (a *app) compareWithSaved(document *codeDocument) {
	if !codeSavedComparable(document) {
		return
	}
	read, onDisk := readWorkingFile, document.diskPath
	if onDisk == "" {
		onDisk = a.workingFilePath(document.path)
	}
	if a.location.IsRemote() && !isExternalCodePath(document.path) {
		read = a.readLanguageServerFile()
	} else {
		onDisk = repository.ResolveWSLLink(onDisk)
	}
	local, limit := !a.location.IsRemote() || isExternalCodePath(document.path), editorLimit(document.path)
	state := document.state
	go func() {
		defer a.recoverBackground()
		var data []byte
		var tooLarge int64
		var err error
		if local {
			tooLarge, err = editorFileSize(onDisk, limit)
		}
		if err == nil && tooLarge > 0 {
			err = errors.New(tr("The file on disk is too large to compare"))
		}
		if err == nil {
			data, err = read(onDisk)
		}
		a.updateChanged(func() bool {
			if a.code.documents[document.path] != document || document.state != state {
				return false
			}
			label := codePathLabel(document.path)
			if err != nil {
				a.notify("error", trf("%s could not be read from disk", label), safeError(err))
				return true
			}
			content, _ := textencoding.Decode(data)
			// The buffer's text has LF line ends, whatever the file's are.
			saved := editor.NewBuffer(string(content)).String()
			if saved == state.Buffer.String() {
				a.notify("info", tr("No differences from the file on disk"), label)
				return true
			}
			if a.workspaceTab != sectionCode {
				a.setWorkspaceTab(sectionCode)
			}
			a.compareEditorText(tr("Saved file")+" → "+label, saved, state.Buffer.String())
			if document.readOnly {
				return true
			}
			version := state.Buffer.Version()
			a.code.comparison.restore = func() {
				if a.code.documents[document.path] != document || document.state != state || state.Buffer.Version() != version {
					a.notify("warning", tr("File changed"), label)
					return
				}
				state.Buffer.Edit(replaceTextEdits(state.Buffer.String(), 0, saved)...)
				state.Refresh()
				a.code.comparison = nil
			}
			return true
		})
	}()
}

// compareSavedChoice compares the first of documents that has a file, for a
// question about them, or is nil when none has.
func (a *app) compareSavedChoice(documents ...*codeDocument) func() {
	at := slices.IndexFunc(documents, codeSavedComparable)
	if at < 0 {
		return nil
	}
	return func() { a.compareWithSaved(documents[at]) }
}
