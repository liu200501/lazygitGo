package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// readWorkingFile and writeWorkingFile are how the pane reaches the working
// tree. They are seams so a test can edit a file it holds in memory, as
// chooseSavePath is for the diff export.
var readWorkingFile = func(path string) ([]byte, error) {
	return os.ReadFile(repository.ResolveWSLLink(path))
}

var writeWorkingFile = func(path string, data []byte) error {
	path = repository.ResolveWSLLink(path)
	restore := repository.KeepWSLMode(path)
	if err := mygo.WriteFileSafely(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return err
	}
	return restore()
}

var writeWorkingFileChecked = func(path string, data []byte, expected localFileStamp, known bool) error {
	if !known {
		return writeWorkingFile(path, data)
	}
	path = repository.ResolveWSLLink(path)
	restore := repository.KeepWSLMode(path)
	if err := mygo.WriteFileSafelyChecked(path, func() error {
		return checkLocalFileStamp(path, expected, true)
	}, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return err
	}
	return restore()
}

type localFileStamp [sha256.Size]byte

var errLocalFileModified = errors.New("file was modified on disk; reopen it before saving")

func stampLocalFile(content []byte) localFileStamp { return sha256.Sum256(content) }

// checkLocalFileStamp refuses to overwrite a file whose contents no longer
// match what the editor read. Reading the contents instead of comparing only
// size and modification time also catches fast, same-size replacements.
func checkLocalFileStamp(path string, previous localFileStamp, known bool) error {
	if !known {
		return nil
	}
	content, err := readWorkingFile(path)
	if err != nil {
		return err
	}
	if stampLocalFile(content) != previous {
		return errLocalFileModified
	}
	return nil
}

// errBinaryFile reports a file the pane refuses to edit: its bytes include a
// NUL, which the text editor cannot carry back unchanged.
var errBinaryFile = errors.New("binary file")

// workingFilePath turns a path relative to the repository root into the one
// on disk. A path the session already made absolute, or a frame with no
// repository, is left as it is.
func (a *app) workingFilePath(path string) string {
	if isExternalCodePath(path) {
		return codePathLabel(path)
	}
	if a.snapshot.Root == "" || a.absoluteCodePath(path) {
		return path
	}
	return filepath.Join(a.snapshot.Root, path)
}

// toggleFileEdit turns the pane between the diff of the selected file and an
// editor of the file itself.
func (a *app) toggleFileEdit() {
	if a.fileEditing {
		a.closeFileEdit()
		return
	}
	a.openFileEdit()
}

// openFileEdit shows the working-tree text of the selected file in place of
// its diff. Only a file with unstaged changes has working-tree text the pane
// can edit: a staged file shows the index, and a deleted one has no text. A
// conflicted file is edited whole here too, with its markers in plain sight,
// as well as in the pane that resolves it.
func (a *app) openFileEdit() {
	change, ok := a.detailChange()
	if a.session == nil || !ok {
		return
	}
	file := change.diffFile()
	if file.Deleted || !file.Unstaged {
		return
	}
	a.fileEditing = true
	a.fileEditKey = file.Path
	a.fileEditState = nil
	a.fileEditLoading = false
	a.fileEditBinary = false
	a.fileEditPreview = nil
	a.fileEditError = ""
	a.fileEditSaveError = ""
	a.fileEditTriedVersion = 0
	a.requestFileEdit()
}

// requestFileEdit reads the selected file's text from the working tree, for the
// editor that replaces its diff. The read is token-guarded so changing the
// selection drops an answer the pane no longer shows.
func (a *app) requestFileEdit() {
	change, ok := a.detailChange()
	if !ok || !a.fileEditing {
		return
	}
	file := change.diffFile()
	if file.Deleted || !file.Unstaged {
		a.resetFileEdit()
		return
	}
	path := file.Path
	if a.location.IsRemote() {
		a.requestRemoteFileEdit(path)
		return
	}
	onDisk := a.workingFilePath(path)
	a.fileEditToken++
	token := a.fileEditToken
	a.fileEditKey = path
	a.fileEditLoading = true
	a.fileEditBinary = false
	a.fileEditPreview = nil
	a.fileEditError = ""
	a.fileEditSaveError = ""
	a.fileEditTriedVersion = 0
	a.fileEditState = nil

	go func() {
		defer a.recoverBackground()
		// A binary file that is no image is not read (see sniffBinaryFile).
		var content []byte
		binary, unread := false, false
		onDisk := repository.ResolveWSLLink(onDisk)
		tooLarge, err := editorFileSize(onDisk, editorLimit(path))
		if err != nil || tooLarge > 0 {
			unread = true
		} else if !isMediaPath(path) && sniffBinaryFile(onDisk) {
			binary, unread = true, true
		} else {
			content, err = readWorkingFile(onDisk)
			binary = err == nil && bytes.IndexByte(content, 0) >= 0
		}
		var preview *mediaPreview
		var state *editor.State
		if err == nil && !unread {
			if binary || isMediaPath(path) {
				decoded := decodeMediaData(content)
				if decoded.bitmap != nil {
					preview = &decoded
					binary = true
				}
			}
			if !binary && hasHugeLine(content) {
				tooLarge = int64(len(content))
			} else if !binary {
				buffer := editor.NewBuffer(string(content))
				buffer.SetLanguage(editor.LanguageFor(path))
				state = &editor.State{
					BracketColors: true, Buffer: buffer,
					SoftWrap:    true,
					LineNumbers: editor.LineNumbersOn,
					Label:       path,
				}
			}
		}
		a.update(func() {
			if token != a.fileEditToken || !a.fileEditing {
				return
			}
			a.fileEditLoading = false
			if tooLarge > 0 {
				a.fileEditError = tr("This file is too large to open here.")
				return
			}
			if binary || binaryByName(file.Path) {
				a.fileEditBinary = true
				a.fileEditPreview = preview
				return
			}
			if err != nil {
				a.fileEditError = safeError(err)
				return
			}
			a.fileEditState = state
		})
	}()
}

// saveFileEdits writes what was typed into the pane's file editor back to the
// working tree. It runs at the top of every frame that shows the editor, and
// once more as the editor closes, so switching files or closing the app never
// loses the last keys. A failed write is kept on screen and tried again when
// the text changes.
func (a *app) saveFileEdits() {
	if a.location.IsRemote() {
		a.saveRemoteFileEdits(nil)
		return
	}
	state := a.fileEditState
	if state == nil || state.Buffer == nil || !state.Buffer.Modified() {
		return
	}
	version := state.Buffer.Version()
	if a.fileEditSaveError != "" && version == a.fileEditTriedVersion {
		return
	}
	a.fileEditTriedVersion = version

	var content bytes.Buffer
	if _, err := state.Buffer.WriteTo(&content); err != nil {
		a.fileEditSaveError = safeError(err)
		return
	}
	if err := writeWorkingFile(a.workingFilePath(a.fileEditKey), content.Bytes()); err != nil {
		a.fileEditSaveError = safeError(err)
		return
	}
	state.Buffer.MarkSaved()
	a.fileEditSaveError = ""
}

// closeFileEdit saves the typed text, leaves the editor and reads the diff
// again so the pane shows the change just made.
func (a *app) closeFileEdit() {
	if !a.fileEditing {
		return
	}
	if a.location.IsRemote() {
		a.closeRemoteFileEdit()
		return
	}
	a.saveFileEdits()
	a.resetFileEdit()
	a.resetFileDiff()
}

// resetFileEdit drops the pane's file editor and anything reading one.
func (a *app) resetFileEdit() {
	a.code.remoteFileEdit.save.invalidate()
	a.code.remoteFileEdit.client = nil
	a.code.remoteFileEdit.stampKnown = false
	a.code.remoteFileEdit.closing = false
	a.fileEditing = false
	a.fileEditKey = ""
	a.fileEditState = nil
	a.fileEditLoading = false
	a.fileEditBinary = false
	a.fileEditPreview = nil
	a.fileEditError = ""
	a.fileEditSaveError = ""
	a.fileEditTriedVersion = 0
	a.fileEditToken++
}

// flushEdits synchronizes the existing Changes/conflict editors and keeps dirty
// Editor preview tabs. Code documents are saved only by explicit user actions.
func (a *app) flushEdits() {
	a.saveFileEdits()
	a.pinModifiedCodePreview()
	// A tab with unsaved text is kept rather than replaced by the next file.
	if path, editing := a.diffEditing(); editing && a.unsavedFile(path) {
		a.diffTabs.setKept(path, true)
	}
	a.syncConflictEdits()
}

// syncFileEdit leaves the editor when the chosen file changed, or when the
// new choice no longer has working-tree text to edit, writing what was typed
// first. Staging the file while its editor shows counts as such a change: the
// editor's text is no longer what the pane would show.
func (a *app) syncFileEdit(file repository.File) {
	if !a.fileEditing {
		return
	}
	if a.fileEditKey == file.Path && file.Unstaged && !file.Deleted {
		return
	}
	if a.location.IsRemote() {
		if a.code.remoteFileEdit.closing {
			return
		}
		a.code.remoteFileEdit.closing = true
		a.saveRemoteFileEdits(func(ok bool) {
			a.code.remoteFileEdit.closing = false
			if ok {
				a.resetFileEdit()
			}
		})
		return
	}
	a.saveFileEdits()
	a.resetFileEdit()
}

// fileEditPane draws the selected file as an editor. Its text is written to
// the working tree as the user types, so the diff the pane returns to shows
// the change without a save step.
func (a *app) fileEditPane() {
	type pane struct {
		loading, binary bool
		key, err        string
		preview         *mediaPreview
		editor          *editor.State
	}
	ui.DynamicOn(live(func() pane {
		return pane{a.fileEditLoading, a.fileEditBinary, a.fileEditKey, a.fileEditError, a.fileEditPreview, a.fileEditState}
	}), func(view pane) {
		switch {
		case view.loading:
			loadingPane("Loading file", "Loading file…")
		case view.binary:
			binaryFileView(view.key, view.preview, func() {
				navButton(tr("Close")).OnClick(handler(a.closeFileEdit))
			})
		case view.err != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(tr("The file could not be read.")).Style(s.FontWeight(s.Bold))
				ui.Text(view.err).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				navButton(tr("Try again")).OnClick(handler(a.requestFileEdit))
			})
		case view.editor == nil:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No textual file")).Style(s.TextColor(s.Palette.TextMuted))
			})
		default:
			saveError := live(func() string { return a.fileEditSaveError })
			ui.DynamicOn(saveError, func(err string) {
				if err == "" {
					ui.Text(tr("Changes are saved to the file as you type.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				} else {
					ui.Text(trf("Could not save the file: %s", err)).Style(s.TextColor(s.Palette.Danger), smallText(1))
				}
			})
			a.followPanelTheme(&view.editor.Theme, view.editor.Refresh)
			a.keyboardPane("file-editor", editor.View(view.editor).Style(s.Grow(1)))
		}
	})
}
