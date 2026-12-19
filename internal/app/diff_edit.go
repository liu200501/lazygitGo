package app

// Editing a file where its changes are marked, on the Changes page only. The
// text typed into belongs to the Editor's own document of the file, so what
// the Editor does for unsaved work holds here too: nothing is written until the
// user saves, closing asks first, quitting asks, a change another program made
// on disk is not overwritten silently, and a crash does not lose the text.

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type diffEditState struct {
	// on holds the files opened for editing. A file with unsaved text shows as
	// being edited whether or not it is here, so the text is never out of sight.
	on map[string]bool
	// diff compares the document of path with base, the index's text of it.
	// baseKey names the read of the file's diff that base was taken after.
	diff    *editor.DiffState
	path    string
	base    string
	based   bool
	baseKey string
	err     string
	token   uint64
	// focus asks the next viewer mounted to take the keyboard.
	focus bool
	// locked is the file whose diff was clicked, as if to type in it, though it
	// cannot be edited (lockedDiff says why).
	locked string
}

// lockedDiff says why the diff on screen cannot be typed into, for the cases
// the user is told about.
func lockedDiff(change changeRow) (title, advice string, locked bool) {
	switch file := change.diffFile(); {
	case file.HasMergeConflicts:
		return "", "", false
	case file.Deleted:
		return "This file has been deleted", "", true
	case file.Staged && !file.Unstaged:
		if change.file.Unstaged {
			return "These changes are staged", "Unstage them to edit, or edit the file under Changes.", true
		}
		return "This file is staged", "Unstage it, then edit.", true
	}
	return "", "", false
}

// diffEditable says the change has working-tree text to type into: not the
// staged side, a deleted file or a conflict, which its own pane resolves.
func diffEditable(change changeRow) bool {
	file := change.diffFile()
	return file.Unstaged && !file.Deleted && !file.HasMergeConflicts
}

// diffEditing is the file the Changes page is editing, if the one chosen is.
func (a *app) diffEditing() (string, bool) {
	if a.workspaceTab != sectionChanges {
		return "", false
	}
	change, ok := a.selectedChange()
	if !ok || !diffEditable(change) {
		return "", false
	}
	path := change.file.Path
	return path, a.diffEdit.on[path] || a.unsavedFile(path)
}

// unsavedFile says the file has typed text that is not on disk.
func (a *app) unsavedFile(path string) bool {
	return codeDocumentModified(a.code.documents[path])
}

// diffEditAvailable says the diff on screen can be edited. A file with no text
// diff (binary, too large, only its mode changed) cannot.
func (a *app) diffEditAvailable(path string) bool {
	if _, ok := a.session.(repository.IndexTextSession); !ok {
		return false
	}
	change, ok := a.selectedChange()
	return ok && change.file.Path == path && diffEditable(change) && a.diffState != nil
}

func (a *app) startDiffEdit() {
	change, ok := a.selectedChange()
	if !ok || !a.diffEditAvailable(change.file.Path) {
		return
	}
	path := change.file.Path
	if a.diffEdit.on == nil {
		a.diffEdit.on = map[string]bool{}
	}
	a.diffEdit.on[path] = true
	a.diffEdit.focus = true
	a.adoptDiffViewer(path)
	// The document gets a tab in the Editor, where unsaved work is looked for.
	a.openCodeFile(path, 0)
}

// adoptDiffViewer makes the diff on screen the editor, so the caret and the
// scroll stay where the user clicked: its new text becomes the document's
// buffer. It can only when that text is exactly what the file holds; otherwise
// (a remote file, other line endings) a viewer is made once the file is read.
func (a *app) adoptDiffViewer(path string) {
	diff := a.diffState
	if a.location.IsRemote() || diff == nil || a.diffWhole == "" || a.diffOptions.IgnoreWhitespace {
		return
	}
	document := a.code.documents[path]
	if codeDocumentModified(document) || document != nil && (document.loading || document.readOnly) {
		return
	}
	content, err := readWorkingFile(a.workingFilePath(path))
	if err != nil || diff.New.String() != string(content) || diff.New.Modified() {
		return
	}
	if document == nil {
		if a.code.documents == nil {
			a.code.documents = make(map[string]*codeDocument)
		}
		document = &codeDocument{path: path, blameEnabled: true, state: newCodeEditorState(path, nil)}
		a.code.documents[path] = document
	}
	if document.state == nil {
		document.state = newCodeEditorState(path, nil)
	}
	document.state.Buffer = diff.New
	document.loaded, document.binary, document.loadError = true, false, ""
	document.localStamp, document.localStampKnown = stampLocalFile(content), true
	a.configureGoLanguageDocument(document)
	a.configureCodeBlame(document)
	// Staging lines goes by the patch, which typing leaves behind.
	diff.Editable = true
	diff.LineSelection, diff.OnLineSelection = false, nil
	diff.Annotations, diff.RenderAnnotation = nil, nil
	a.diffEdit.diff, a.diffEdit.path = diff, path
	a.diffEdit.base, a.diffEdit.based, a.diffEdit.err = diff.Old.String(), true, ""
	a.diffEdit.baseKey = path + "\x00" + a.diffPatch
	a.diffEdit.token++
}

// editOnClick starts editing when the new side's text is clicked, so typing
// there just works. A drag selects text to copy and the old side is only read.
func (a *app) editOnClick(view ui.Element, path string) {
	var from ui.Point
	var plain, clicked bool
	view.ObserveInput(func(event ui.InputEvent) {
		if event.Kind == ui.InputKeyDown && a.typingInLockedDiff() && typingKey(event) {
			change, _ := a.selectedChange()
			title, advice, _ := lockedDiff(change)
			description := path
			if advice != "" {
				description = path + "\n" + tr(advice)
			}
			a.notifyToast(appToast{id: "diff-locked", kind: "warning",
				title: title, description: description, timeout: 4 * time.Second})
			redraw()
		}
		if event.Button != 0 {
			return
		}
		switch event.Kind {
		case ui.InputPointerDown:
			from, plain, clicked = ui.Point{X: event.X, Y: event.Y}, event.Mods == 0, false
		case ui.InputPointerUp:
			dx, dy := event.X-from.X, event.Y-from.Y
			clicked = plain && !event.Canceled && dx*dx+dy*dy <= 16
			if clicked {
				redraw()
			}
		}
	})
	// The observer hears a click before the diff does. Which side it landed on,
	// and whether a button took it instead, is known once the frame is done.
	ui.AfterFrame(safeEvent0(func() {
		if a.diffEdit.locked != "" && !a.diffViewerFocused() {
			a.leaveLockedDiff()
		}
		if !clicked {
			return
		}
		clicked = false
		diff := a.diffState
		if diff == nil || a.hunkMode || a.lineSelectMode || !a.diffViewerFocused() {
			return
		}
		// A click on a line number picks lines to stage.
		if _, picked := diff.SelectedLines(); picked {
			return
		}
		if change, ok := a.selectedChange(); ok && change.file.Path == path {
			if _, _, locked := lockedDiff(change); locked {
				a.diffEdit.locked = path
				a.changed()
				redraw()
				return
			}
		}
		if a.diffEditAvailable(path) && diff.ActiveSide() == editor.DiffNew {
			a.startDiffEdit()
			redraw()
		}
	}))
}

func (a *app) diffViewerFocused() bool {
	pane := a.keyboardHandles["diff"]
	return pane != nil && pane.Valid() && pane.FocusWithin()
}

// typingInLockedDiff says the keys are meant as text for a diff that cannot be
// typed into.
func (a *app) typingInLockedDiff() bool {
	change, ok := a.selectedChange()
	if !ok || a.workspaceTab != sectionChanges || a.diffEdit.locked != change.file.Path || !a.diffViewerFocused() {
		return false
	}
	_, _, locked := lockedDiff(change)
	return locked
}

func (a *app) leaveLockedDiff() {
	a.diffEdit.locked = ""
	a.changed()
	redraw()
}

// typingKey says a key press would change text in an editor, as opposed to
// moving around it or running a command.
func typingKey(event ui.InputEvent) bool {
	if event.Mods&(ui.Cmd|ui.Ctrl) != 0 {
		return false
	}
	switch event.Key {
	case ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd,
		ui.KeyPageUp, ui.KeyPageDown, ui.KeyEscape, ui.KeyTab:
		return false
	case ui.KeyEnter, ui.KeyBackspace, ui.KeyDelete, ui.KeySpace:
		return true
	}
	return event.Key >= ui.KeyMinus && event.Key <= ui.KeyBackquote || event.Key >= ui.Key0 && event.Key <= ui.KeyZ
}

// finishDiffEdit goes back to the plain diff, asking first about unsaved text.
func (a *app) finishDiffEdit(path string) {
	a.confirmCodeChanges([]string{path}, func() {
		a.revertUnsavedFile(path)
		delete(a.diffEdit.on, path)
		a.resetFileDiff()
		a.requestQuietRefresh()
	})
}

// revertUnsavedFile reads the file again when the user chose not to save it.
func (a *app) revertUnsavedFile(path string) {
	document := a.code.documents[path]
	if !codeDocumentModified(document) {
		return
	}
	if a.location.IsRemote() {
		a.removeCodeDocument(path)
		return
	}
	a.reloadCodeDocument(document)
}

func (a *app) saveDiffEdit() {
	path, ok := a.diffEditing()
	if !ok {
		return
	}
	a.saveCodeDocument(a.code.documents[path])
	if !a.unsavedFile(path) {
		// Saved text stays on screen until Done, and the file list catches up.
		if a.diffEdit.on == nil {
			a.diffEdit.on = map[string]bool{}
		}
		a.diffEdit.on[path] = true
		a.requestQuietRefresh()
	}
}

func (a *app) bindDiffEditSave(bind keyBinder) {
	bind(ui.Cmd, ui.KeyS, shortcut("changes/save-edit", cmdShortcutChord()+"+S", tr("Save")), a.saveDiffEdit)
	if ui.Cmd != ui.Ctrl {
		bind(ui.Ctrl, ui.KeyS, shortcut("changes/save-edit-control", "Ctrl+S", tr("Save")), a.saveDiffEdit)
	}
}

func (a *app) diffEditorFocused() bool {
	editorPane := a.keyboardHandles["diff-editor"]
	return editorPane != nil && editorPane.Valid() && editorPane.FocusWithin()
}

// beforeStaging runs a staging action, first asking about unsaved text in the
// files it takes: Git stages what is on disk, not what is on screen.
func (a *app) beforeStaging(files []repository.File, stage func()) {
	var dirty []*codeDocument
	var names []string
	for _, file := range files {
		if document := a.code.documents[file.Path]; codeDocumentModified(document) {
			dirty = append(dirty, document)
			names = append(names, file.Path)
		}
	}
	if len(dirty) == 0 {
		stage()
		return
	}
	a.askConfirm(confirmRequest{
		title: "Unsaved changes", message: "Save your changes before staging?",
		detail: strings.Join(names, "\n"), confirmLabel: "Save and stage", alternativeLabel: "Stage without them",
		alternative: stage,
		run: func() {
			if a.location.IsRemote() {
				a.saveRemoteCodeDocuments(dirty, func(ok bool) {
					if ok {
						stage()
					}
				})
				return
			}
			for _, document := range dirty {
				a.saveCodeDocument(document)
				if codeDocumentModified(document) {
					return
				}
			}
			stage()
		},
	})
}

// discardWarning adds to a discard question that unsaved text goes too: it was
// never on disk, so no recovery copy holds it.
func (a *app) discardWarning(files []repository.File, detail string) string {
	for _, file := range files {
		if a.unsavedFile(file.Path) {
			return tr(detail) + "\n" + tr("Your unsaved edits are discarded too, and cannot be restored.")
		}
	}
	return detail
}

// requestDiffEditBase reads the index's text of path again whenever the file's
// diff has been read again, since staging elsewhere moves what it is compared
// with.
func (a *app) requestDiffEditBase(path string) {
	reader, ok := a.session.(repository.IndexTextSession)
	if !ok {
		return
	}
	state := &a.diffEdit
	key := path + "\x00" + a.diffPatch
	if state.path == path && state.baseKey == key {
		return
	}
	if state.path != path {
		state.diff, state.base, state.based = nil, "", false
	}
	state.path, state.baseKey, state.err = path, key, ""
	state.token++
	token, generation := state.token, a.generation
	change, _ := a.selectedChange()
	untracked := !change.file.Tracked && !change.file.Staged
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		var text string
		var err error
		if !untracked {
			text, err = reader.IndexText(ctx, path)
		}
		a.update(func() {
			if token != state.token || generation != a.generation {
				return
			}
			if err != nil {
				state.err = safeError(err)
				return
			}
			if state.based && state.base == text {
				return
			}
			state.base, state.based, state.diff = text, true, nil
		})
	}()
}

// diffEditViewer is the editable diff of path, made once the document and the
// text it is compared with are both read, and made again if either is replaced.
func (a *app) diffEditViewer(path string) *editor.DiffState {
	state := &a.diffEdit
	document := a.code.documents[path]
	if state.path != path || !state.based || document == nil || !document.loaded || document.binary ||
		document.state == nil || document.state.Buffer == nil {
		return nil
	}
	if state.diff != nil && state.diff.New == document.state.Buffer {
		return state.diff
	}
	old := editor.NewBuffer(state.base)
	old.SetLanguage(editor.LanguageFor(path))
	state.diff = &editor.DiffState{
		Old: old, New: document.state.Buffer, Editable: true,
		// The whole file shows, so a change can be made anywhere in it, and
		// undoing the last one does not leave nothing to look at.
		ExpandUnchanged: true,
		Layout:          a.diffLayout(), Wrap: a.diffWrap, Connectors: diffConnectors.Load(),
		Inline:     editor.DiffInlineWordAlt,
		Font:       selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight),
		LineHeight: float32(a.settings.DiffLineHeight),
	}
	if a.diffState != nil {
		// Start at the change being read.
		if current, _ := a.diffState.CurrentHunk(); current >= 0 && current < len(state.diff.Hunks()) {
			state.diff.GoToHunk(current)
		}
	}
	return state.diff
}

// diffEditPane draws the editable diff in place of the read-only one.
func (a *app) diffEditPane(path string) {
	if a.code.documents[path] == nil || a.code.tabColumn(path) < 0 {
		a.openCodeFile(path, 0)
	}
	ui.Watch(live(func() string { return a.diffPatch }), func(_, _ string) { a.requestDiffEditBase(path) })
	a.requestDiffEditBase(path)

	status := live(func() string {
		document := a.code.documents[path]
		switch {
		case document != nil && document.saveError != "":
			return trf("Could not save the file: %s", document.saveError)
		case a.unsavedFile(path):
			return trf("Unsaved changes. %s saves.", cmdShortcutChord()+"+S")
		}
		return tr("Saved.")
	})
	ui.Text(status).Style(s.Dynamic(func() s.Attr {
		trackUI()
		switch document := a.code.documents[path]; {
		case document != nil && document.saveError != "":
			return s.TextColor(s.Palette.Danger)
		case a.unsavedFile(path):
			return s.TextColor(s.Palette.Warning)
		}
		return s.TextColor(s.Palette.TextMuted)
	}), smallText(1))

	type shown struct {
		diff             *editor.DiffState
		err              string
		loading, notText bool
	}
	ui.DynamicOn(live(func() shown {
		document := a.code.documents[path]
		view := shown{diff: a.diffEditViewer(path), err: a.diffEdit.err}
		if document != nil {
			view.notText = document.binary
			if document.loadError != "" {
				view.err = document.loadError
			}
		}
		view.loading = view.diff == nil && view.err == "" && !view.notText
		return view
	}), func(view shown) {
		switch {
		case view.err != "":
			ui.Text(view.err).Style(s.TextColor(s.Palette.Danger))
		case view.notText:
			ui.Text(tr("This file is binary and cannot be edited here.")).Style(s.TextColor(s.Palette.TextMuted))
		case view.loading:
			loadingPane("Loading file", "Loading file…")
		default:
			a.hostDiffView(view.diff, nil, func() {
				view.diff.Theme = a.diffEditorTheme()
				shownUnsaved := false
				ui.AfterFrame(safeEvent0(func() {
					// Typing only changes the buffer: tell the status line, the
					// Save button and the tab's dot when it starts to differ
					// from the file, or no longer does.
					if unsaved := a.unsavedFile(path); unsaved != shownUnsaved {
						shownUnsaved = unsaved
						a.changed()
						redraw()
					}
					if a.diffEdit.focus {
						a.diffEdit.focus = false
						view.diff.Focus()
						redraw()
					}
					// With the last change typed away, folding would leave
					// nothing but a bar to look at.
					if !view.diff.ExpandUnchanged && !view.diff.Comparing() && len(view.diff.Hunks()) == 0 {
						view.diff.ExpandUnchanged = true
						view.diff.Refresh()
					}
				}))
				a.keyboardPane("diff-editor", editor.DiffView(view.diff).Style(s.Grow(1))).Label(tr("Edit in diff"))
			})
		}
	})
}
