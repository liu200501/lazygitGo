package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// sectionKeys are the digit shortcuts that switch sections, in the order of
// workspaceSections: 1 to 9, then 0 for the last.
var sectionKeys = []ui.Key{
	ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5,
	ui.Key6, ui.Key7, ui.Key8, ui.Key9, ui.Key0,
}

// registerTerminalModalShortcuts keeps the terminal toggle in the active
// dialog's focus scope. MyGo deliberately suspends window shortcuts built
// behind a Modal, so the root registrations alone cannot provide a global
// toggle while a dialog is open.
func (a *app) registerPaletteModalShortcuts(panel ui.Element) {
	a.registerFullscreenKeys(panel)
	if a.paletteBlocked() || a.showCommandPalette == nil || a.showFileSearch == nil {
		return
	}
	a.onElementShortcut(panel, ui.Cmd|ui.Shift, ui.KeyP, shortcut("commands/palette-maximized", cmdShortcutChord()+"+Shift+P", tr("Open Command Palette")), a.showCommandPalette)
	a.onElementShortcut(panel, ui.Cmd, ui.KeyP, shortcut("commands/find-file-maximized", cmdShortcutChord()+"+P", tr("Search files")), a.showFileSearch)
}

func (a *app) registerTerminalModalShortcuts(back ui.Element) {
	if a.state != stateReady {
		return
	}
	a.onElementShortcut(back, ui.Ctrl, ui.KeyBackquote, shortcut("terminal/modal-toggle", "Ctrl+`", tr("Toggle terminal")), a.toggleTerminal)
	a.onElementShortcut(back, ui.Ctrl|ui.Shift, ui.KeyBackquote, shortcut("terminal/modal-toggle-shifted", "Ctrl+~", tr("Toggle terminal")), a.toggleTerminal)
}

// registerShortcuts installs the page's action shortcuts and the terminal's
// window-wide exception. The app view is nested in the tabbed shell, so the
// terminal must use OnWindowShortcut rather than the app container's scope.
//
// While a form is open its ordinary action shortcuts stay unregistered so
// text input and type-ahead receive those keys. The terminal toggle is the
// exception: it is registered before every modal and preference early return.
// registerShortcuts installs the page's keys for as long as the page lasts.
func (a *app) registerShortcuts() {
	a.keyWindow = ui.Current()
	addWindowKeys(pageKeysRank, func(def shortcutDefinition, run func()) {
		a.invokeShortcut(def, shortcutCallback(run))
	}, a.pageKeys)
}

// emptyPickerPathFocused says the folder path field of Home has the keyboard
// and nothing in it: it starts focused, and no path begins with "?".
func (a *app) emptyPickerPathFocused() bool {
	return a.state != stateReady && strings.TrimSpace(a.path) == "" &&
		a.pickerPathFocus.Valid() && a.pickerPathFocus.Focused()
}

// helpKeyFromText opens the shortcut help on "?" from the two text fields that
// hold the keyboard without the user typing in them: Home's empty folder path
// and a field a click on plain space focused. A window shortcut of a key that
// types steps aside while a field takes text, so these go by an ancestor's key.
func (a *app) helpKeyFromText(event ui.KeyEvent) bool {
	if !a.textFocused() {
		// Some keyboard setups report "?" with no key of its own, only the
		// place it was struck: Shift on the key of "/". The shortcut waits for
		// the key it names, so it is answered here by that place.
		if event.Key == ui.KeyUnknown && !event.Repeat && a.state == stateReady && !a.modalOpen() {
			for _, b := range a.keysOf("global/shortcuts-page") {
				if b.mods == event.Mods && b.key == event.Physical {
					// Opened from a key handler outside the shortcut table, the
					// list needs the repaint a shortcut's handler asks for.
					handler(a.openCurrentKeybindings)()
					return true
				}
			}
		}
		return false
	}
	bound := false
	for _, b := range a.keysOf("global/shortcuts-page") {
		if b.mods == event.Mods && b.key == event.Key {
			bound = true
		}
	}
	if !bound {
		return false
	}
	switch {
	case a.emptyPickerPathFocused():
		a.openCurrentKeybindings()
	case a.blankFocus.Valid() && a.blankFocus.FocusWithin():
		a.blankFocus = ui.Element{}
		a.openCurrentKeybindings()
	default:
		return false
	}
	return true
}

// textFocused reports whether the focus is where typing goes.
func (a *app) textFocused() bool { return a.keyWindow != nil && a.keyWindow.FocusTakesText() }

// pageKeys is the page's table of window shortcuts: its actions and the
// terminal's toggle, as the state and the focus have them now.
func (a *app) pageKeys(bind keyBinder) {
	// A shell overlay owns every ordinary application binding, including the
	// otherwise window-wide terminal toggle. The overlay installs its own keys.
	if a.shellOverlayOpen != nil && a.shellOverlayOpen() {
		return
	}
	if card := a.cardKeysApp(); card != nil {
		card.onCard.cardKeys(bind)
		return
	}
	if a.state == stateReady {
		// Ctrl+` works regardless of focus, terminal ownership, open forms or
		// the general shortcuts switch. Also accept the shifted physical key,
		// commonly written Ctrl+~, rather than making the user release Shift.
		bind(ui.Ctrl, ui.KeyBackquote, shortcut("terminal/toggle", "Ctrl+`", tr("Toggle terminal")), a.toggleTerminal)
		bind(ui.Ctrl|ui.Shift, ui.KeyBackquote, shortcut("terminal/toggle-shifted", "Ctrl+~", tr("Toggle terminal")), a.toggleTerminal)
	}
	// An open question owns Escape, whether or not the shortcuts themselves
	// are switched on. Its modal owns Enter, ahead of the focused button.
	if target := a.terminalsTarget(); target != nil && target.confirm != nil {
		bind(0, ui.KeyEscape, shortcut("confirmation/cancel", "Escape", tr("Cancel")), target.cancelConfirm)
		return
	}
	if a.confirm != nil {
		bind(0, ui.KeyEscape, shortcut("confirmation/cancel", "Escape", tr("Cancel")), a.cancelConfirm)
		return
	}
	// An open shortcut list owns Escape: it is how the dialog is dismissed,
	// whether or not the shortcuts themselves are switched on.
	if a.keybindingsOpen {
		// While a key is being recorded Escape only cancels the recording.
		if a.keyEdit.idle() {
			bind(0, ui.KeyEscape, shortcut("keybindings/close", "Escape", tr("Close a dialog or cancel the current step")), a.closeKeybindings)
		}
		return
	}
	if a.commandLogOpen {
		bind(0, ui.KeyEscape, shortcut("command-log/close", "Escape", tr("Close command log")), a.closeCommandLog)
		return
	}
	if a.commandPromptOpen {
		bind(0, ui.KeyEscape, shortcut("command-prompt/close", "Escape", tr("Close a dialog or cancel the current step")), a.closeCommandPrompt)
		return
	}
	if a.settingsUI.open {
		if !a.keyEdit.idle() {
			return // Escape ends the recording of a key.
		}
		bind(0, ui.KeyEscape, shortcut("settings/close", "Escape", tr("Close settings")), a.closeSettings)
		return
	}
	if a.patchPreviewOpen {
		bind(0, ui.KeyEscape, shortcut("patch-preview/close", "Escape", tr("Close a dialog or cancel the current step")), a.discardPatchPreview)
		return
	}
	if a.customPatch.open {
		bind(0, ui.KeyEscape, shortcut("history/custom-patch-close", "Escape", tr("Close a dialog or cancel the current step")), func() {
			if a.customPatch.previewOpen {
				a.backToCustomPatchBuilder()
			} else {
				a.closeCustomPatchBuilder()
			}
		})
		return
	}
	if a.diffFullscreen {
		bind(0, ui.KeyEscape, shortcut("diff/close-fullscreen", "Escape", tr("Close a dialog or cancel the current step")), a.closeDiffFullscreen)
		return
	}
	if a.commitAttribute.open {
		bind(0, ui.KeyEscape, shortcut("history/attribute-cancel", "Escape", tr("Close a dialog or cancel the current step")), a.closeCommitAttributeForm)
		return
	}
	if a.showCommitRewordForm {
		bind(0, ui.KeyEscape, shortcut("history/reword-cancel", "Escape", tr("Close a dialog or cancel the current step")), a.closeCommitRewordForm)
		return
	}
	if a.showCommitTagForm || a.showCommitBranchForm {
		bind(0, ui.KeyEscape, shortcut("commit-form/close-tag-branch", "Escape", tr("Close a dialog or cancel the current step")), func() {
			a.showCommitTagForm, a.showCommitBranchForm = false, false
		})
		return
	}
	if a.branchFullscreen {
		bind(0, ui.KeyEscape, shortcut("branches/close-fullscreen", "Escape", tr("Close a dialog or cancel the current step")), a.escapeBranchFullscreen)
		if !a.settings.DisableShortcuts {
			a.onGlobalKey(bind, "global/pane-next", func() { a.cycleKeyboardPane(1) })
			a.onGlobalKey(bind, "global/pane-previous", func() { a.cycleKeyboardPane(-1) })
		}
		return
	}
	if a.cloneOpen {
		bind(0, ui.KeyEscape, shortcut("clone/close-form", "Escape", tr("Close a dialog or cancel the current step")), a.closeCloneForm)
		return
	}
	if a.state == stateCloning {
		bind(0, ui.KeyEscape, shortcut("clone/cancel", "Escape", tr("Cancel cloning or close the clone form")), a.cancelCloneOperation)
		if !a.textFocused() {
			a.onGlobalKey(bind, "global/shortcuts-page", a.openCurrentKeybindings)
		}
		if !a.settings.DisableShortcuts {
			a.onGlobalKey(bind, "global/shortcuts-all", a.openKeybindings)
		}
		return
	}
	if a.state == stateLoading {
		bind(0, ui.KeyEscape, shortcut("repository/cancel-loading", "Escape", tr("Close a dialog or cancel the current step")), a.cancelLoading)
		return
	}
	if a.homeIsCleared() {
		// Ahead of navigation/back, and the other keys stay as they are.
		bind(0, ui.KeyEscape, shortcut("picker/restore", "Escape", tr("Bring Home back")), func() { a.homeCleared = false })
	}
	if a.showCommitPattern {
		bind(0, ui.KeyEscape, shortcut("changes/cancel-commit-pattern", "Escape", tr("Cancel")), func() { a.showCommitPattern = false })
		return
	}
	if a.showCommitForm {
		if !a.settings.DisableShortcuts {
			bind(ui.Ctrl, ui.KeyEnter, shortcut("changes/commit-staged", "Ctrl+Enter", tr("Commit the staged changes")), a.commitFromForm)
		}
		bind(0, ui.KeyEscape, shortcut("changes/cancel-commit", "Escape", tr("Cancel")), func() { a.showCommitForm = false })
		return
	}
	// Picking a range of lines is a mode of the Changes page: Escape is how it
	// is left, the same as its Cancel button.
	if a.lineSelectMode {
		a.registerAppKeys(bind)
		a.onGlobalKey(bind, "global/pane-next", func() { a.cycleKeyboardPane(1) })
		a.onGlobalKey(bind, "global/pane-previous", func() { a.cycleKeyboardPane(-1) })
		bind(0, ui.KeyEscape, shortcut("diff/stop-line-selection", "Escape", tr("Close a dialog or cancel the current step")), a.stopLineSelection)
		return
	}
	if keys := a.terminalKeysApp(); keys != nil {
		// The terminal owns the keyboard while it has focus, so a nested
		// application in the shell (lazygit, vim, a pager) receives the
		// letters and Escape. Only the window's terminal toggle (window scope,
		// registered above), the terminal's own search, and the keys a shell
		// has no use for stay registered.
		a.registerAppKeys(func(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
			if terminalSpares(boundKey{mods, key}) {
				bind(mods, key, def, run)
			}
		})
		bind(terminalSearchMods(), ui.KeyF, shortcut("terminal/search", terminalSearchChord(), tr("Search the active terminal")), keys.openTerminalSearch)
		if keys == a && a.workspaceTab == sectionTerminal && !a.settings.DisableShortcuts && !a.dialogOpen(false, true) && !a.editorOnlyWorkspace() {
			// Walking through the sections does not end at this one.
			a.onGlobalKey(bind, "global/section-next", func() { a.cycleWorkspaceSection(1) })
			a.onGlobalKey(bind, "global/section-previous", func() { a.cycleWorkspaceSection(-1) })
		}
		keys.terminalTabKeys(bind)
		keys.splitKeys(bind)
		if a.terminals != nil {
			a.terminals.card.shortcuts(a, bind)
		}
		if active := keys.activeTerminal(); active != nil && active.searchOpen {
			bind(0, ui.KeyEscape, shortcut("terminal/search-close", "Escape", tr("Close a dialog or cancel the current step")), keys.closeActiveTerminalSearch)
			bind(0, ui.KeyF3, shortcut("terminal/search-next", "F3", tr("Move to the next / previous quick-search result")), func() { keys.navigateTerminalSearch(1) })
			bind(ui.Shift, ui.KeyF3, shortcut("terminal/search-previous", "Shift+F3", tr("Move to the next / previous quick-search result")), func() { keys.navigateTerminalSearch(-1) })
		}
		return
	}
	if path, editing := a.diffEditing(); editing && a.state == stateReady && a.diffEditorFocused() {
		// As with the terminal, the editor owns the keyboard while it has the
		// focus: no letter, arrow or custom command reaches the page. Only what
		// acts on the text being edited stays, with the window's own keys.
		a.registerAppKeys(bind)
		a.bindDiffEditSave(bind)
		bind(ui.Cmd|ui.Alt, ui.KeyC, shortcut("changes/copy-line-reference", cmdShortcutChord()+"+Alt+C", tr(copyLineReferenceLabel)), func() {
			a.copyChangeLineReference(uiServices{a.keyWindow})
		})
		bind(0, ui.KeyEscape, shortcut("changes/close-edit", "Escape", tr("Close a dialog or cancel the current step")), func() { a.finishDiffEdit(path) })
		return
	}
	if a.state == stateReady && a.typingInLockedDiff() {
		// A click into a diff reads as wanting to type there. This one cannot
		// be edited, so the keys only say why, rather than run page shortcuts.
		a.registerAppKeys(bind)
		bind(0, ui.KeyEscape, shortcut("changes/leave-locked-diff", "Escape", tr("Close a dialog or cancel the current step")), a.leaveLockedDiff)
		return
	}
	// Custom commands are registered before the Code save shortcuts too.
	// The switch disables both the defaults and user-defined bindings.
	// The arrow keys between panes do not depend on the shortcuts switch.
	if a.state == stateReady && !a.anyFormOpen() {
		a.registerPaneRecoveryKeys(bind)
	}
	// The shortcut reference remains a recovery route to the setting even
	// while ordinary application shortcuts are off. Text inputs keep "?" as
	// text; F1 opens the list from them. The exceptions are Home's folder path
	// while it is still empty (it starts focused, and no path begins with "?")
	// and a field that only holds the focus because a click on plain space
	// chose a keyboard starting point.
	if !a.textFocused() {
		a.onGlobalKey(bind, "global/shortcuts-page", a.openCurrentKeybindings)
	} else if a.emptyPickerPathFocused() {
		a.onGlobalKey(bind, "global/shortcuts-page", a.openCurrentKeybindings)
	} else if a.blankFocus.Valid() && a.blankFocus.FocusWithin() {
		// A click on plain space may put the keyboard starting point in a
		// text field without the user choosing to type there. Keep ? as the
		// shortcut help until they actually type or move the focus.
		a.onGlobalKey(bind, "global/shortcuts-page", func() {
			a.blankFocus = ui.Element{}
			a.openCurrentKeybindings()
		})
	}
	if a.settings.DisableShortcuts {
		return
	}
	a.registerCustomCommandKeys(bind)

	if (a.workspaceTab == sectionCode || a.workspaceTab == sectionChanges) && a.state == stateReady {
		bind(ui.Cmd|ui.Alt, ui.KeyC, shortcut("global/copy-line-reference", cmdShortcutChord()+"+Alt+C", tr(copyLineReferenceLabel)), func() {
			if a.workspaceTab == sectionCode {
				a.copyDocumentLineReference(uiServices{a.keyWindow}, a.activeCodeDocument())
				return
			}
			a.copyChangeLineReference(uiServices{a.keyWindow})
		})
	}

	// Saving the edited diff works with the focus elsewhere on the page too.
	if _, editing := a.diffEditing(); editing && a.state == stateReady {
		a.bindDiffEditSave(bind)
	}

	// Saving belongs to editing, including while the file explorer has focus.
	if a.workspaceTab == sectionCode && a.state == stateReady {
		bind(ui.Cmd, ui.KeyS, shortcut("code/save-active", cmdShortcutChord()+"+S", tr("Save")), func() { a.saveCodeDocumentByUser(a.activeCodeDocument()) })
		if ui.Cmd != ui.Ctrl {
			bind(ui.Ctrl, ui.KeyS, shortcut("code/save-active-control", "Ctrl+S", tr("Save")), func() { a.saveCodeDocumentByUser(a.activeCodeDocument()) })
		}
		bind(ui.Cmd|ui.Shift, ui.KeyS, shortcut("code/save-all", cmdShortcutChord()+"+Shift+S", tr("Save")), a.saveCodeEdits)
	}
	// Preferences and the complete shortcut reference are reachable while the
	// switch is on; "?" retains its separate always-available registration.
	a.onGlobalKey(bind, "global/settings", a.openSettings)
	a.onGlobalKey(bind, "global/shortcuts-all", a.openKeybindings)
	if !a.editorOnlyWorkspace() {
		a.onGlobalKey(bind, "global/command-log", a.openCommandLog)
	}
	a.onGlobalKey(bind, "global/pane-next", func() { a.cycleKeyboardPane(1) })
	a.onGlobalKey(bind, "global/pane-previous", func() { a.cycleKeyboardPane(-1) })
	a.onGlobalKey(bind, "global/jump-anywhere", a.openKeyboardJump)
	if !a.textFocused() {
		a.onGlobalKey(bind, "global/jump", a.openKeyboardJump)
	}
	// Back is the window's Escape, as the terminal toggle is the window's
	// Ctrl+`: in the page's own scope it would be in the focus chain, and
	// take the key ahead of an open menu or popover, which then could not
	// be closed with Escape.
	bind(0, ui.KeyEscape, shortcut("navigation/back", "Escape", tr("Close a dialog or cancel the current step")), func() { a.keyboardBack() })
	if (a.state == stateEmpty || a.state == stateError) && !a.textFocused() {
		bind(0, ui.KeyC, shortcut("picker/clone", "C", tr("Clone a remote repository")), a.openCloneForm)
	}
	if a.state != stateReady {
		return
	}
	if a.anyFormOpen() {
		return
	}
	// The pane's editor owns the keyboard while it shows: the letters it
	// takes are text, not section switches or actions on the chosen file.
	if a.fileEditing || (a.workspaceTab == sectionChanges && a.conflictState != nil && (a.conflictStageTab == 3 || a.conflictResolverActive())) {
		if a.fileEditing {
			bind(0, ui.KeyEscape, shortcut("editor/close-file-edit", "Escape", tr("Close a dialog or cancel the current step")), a.closeFileEdit)
		} else {
			// Conflict choices use modified keys so typing in the marker editor
			// stays ordinary text. Navigation and undo match the toolbar exactly.
			bind(0, ui.KeyF7, shortcut("conflicts/next", "F7", tr("Move to the next / previous conflict")), func() { a.moveConflictSelection(1) })
			bind(ui.Shift, ui.KeyF7, shortcut("conflicts/previous", "Shift+F7", tr("Move to the next / previous conflict")), func() { a.moveConflictSelection(-1) })
			bind(ui.Alt, ui.Key1, shortcut("conflicts/keep-current", "Alt+1", tr("Keep the current / ancestor conflict hunk")), func() { a.resolveConflictSide(conflictCurrent) })
			bind(ui.Alt, ui.Key2, shortcut("conflicts/keep-ancestor", "Alt+2", tr("Keep the current / ancestor conflict hunk")), func() { a.resolveConflictSide(conflictBase) })
			bind(ui.Alt, ui.Key3, shortcut("conflicts/keep-incoming", "Alt+3", tr("Keep the incoming conflict hunk / both hunks")), func() { a.resolveConflictSide(conflictIncoming) })
			bind(ui.Alt, ui.Key4, shortcut("conflicts/keep-both", "Alt+4", tr("Keep the incoming conflict hunk / both hunks")), func() { a.resolveConflictSide(conflictBoth) })
			// While Result has no unsaved manual text, conventional undo applies
			// to the hunk resolutions too. A dirty editor keeps its native text
			// undo until that buffer is saved, so the two histories do not race.
			// The resolver's picks are edits of the buffer its own editor undoes.
			if !a.conflictResolverActive() && (a.conflictView == nil || a.conflictView.Buffer == nil || !a.conflictView.Buffer.Modified()) {
				bind(ui.Cmd, ui.KeyZ, shortcut("conflicts/undo-command", cmdShortcutChord()+"+Z", tr("Undo the last conflict resolution")), a.confirmUndoConflictResolution)
				if ui.Cmd != ui.Ctrl {
					bind(ui.Ctrl, ui.KeyZ, shortcut("conflicts/undo-control", "Ctrl+Z", tr("Undo the last conflict resolution")), a.confirmUndoConflictResolution)
				}
			}
			bind(ui.Alt, ui.KeyZ, shortcut("conflicts/undo-resolution", "Alt+Z", tr("Undo the last conflict resolution")), a.confirmUndoConflictResolution)
		}
		// The Result editor of a conflict owns the letters only while it has the
		// focus. With the focus anywhere else, as after the page opens on a
		// merge, the digits and the other keys must keep working.
		if a.fileEditing || a.textFocused() {
			if !a.editorOnlyWorkspace() {
				a.onGlobalKey(bind, "global/refresh", a.beginRefresh)
			}
			return
		}
	}

	// Custom bindings take precedence not just over Git commands but also F5,
	// Ctrl+L, section digits and navigation globals registered below.
	if !a.editorOnlyWorkspace() {
		a.onGlobalKey(bind, "global/refresh", a.beginRefresh)
	}
	if a.workspaceTab == sectionCode {
		if a.shellOverlayOpen == nil {
			bind(ui.Cmd, ui.KeyP, shortcut("code/quick-open", cmdShortcutChord()+"+P", tr("Search files")), a.focusCodeQuickOpen)
		}
		bind(ui.Cmd|ui.Shift, ui.KeyF, shortcut("code/search", cmdShortcutChord()+"+Shift+F", tr("Search files")), a.focusCodeSearch)
		bind(ui.Cmd|ui.Shift, ui.KeyH, shortcut("code/replace", cmdShortcutChord()+"+Shift+H", tr("Search files")), a.focusCodeReplace)
		bind(ui.Cmd, ui.KeyN, shortcut("code/new-file", cmdShortcutChord()+"+N", tr("New untitled file")), a.newUntitledCodeFile)
		bind(ui.Cmd, ui.KeyW, shortcut("code/close-file", cmdShortcutChord()+"+W", tr("Close the active tab")), func() {
			// An empty column has no tab to close, only itself.
			if a.code.active == "" {
				a.closeCodeColumn(a.code.id)
				return
			}
			a.closeCodeFile(a.code.active)
		})
		// Closing the last tab leaves no editor to hear the key.
		for _, key := range resolveEditorShortcutOverrides(a.settings.EditorKeyBindings).byID[editorShortcutReopenTabID] {
			bind(key.Mods, key.Key, shortcut("code/reopen-tab", editorShortcutDisplay(key), tr("Reopen Closed Tab")), a.reopenClosedCodeTab)
		}
		bind(ui.Cmd, ui.KeyBackslash, shortcut("code/split-right", cmdShortcutChord()+"+\\", tr("Split the editor right")), func() {
			a.splitCodeRight()
			a.focusPane("code-editor")
		})
		bind(ui.Cmd|ui.Alt, ui.KeyBackslash, shortcut("code/split-down", cmdShortcutChord()+"+Alt+\\", tr("Split the editor down")), func() {
			a.splitCode(codeSideDown)
			a.focusPane("code-editor")
		})
	}
	a.onGlobalKey(bind, "global/search-next", func() { a.navigateActiveSearch(1) })
	a.onGlobalKey(bind, "global/search-previous", func() { a.navigateActiveSearch(-1) })
	if a.textFocused() {
		a.registerFrameKeys(withoutTypingKeys(bind))
		return
	}
	if !a.editorOnlyWorkspace() {
		bind(ui.Shift, ui.KeyW, shortcut("compare/open-shifted", "Shift+W", tr("Compare two refs")), a.openCompare)
		a.onGlobalKey(bind, "global/compare", a.openCompare)
		a.onGlobalKey(bind, "global/whitespace", a.toggleDiffWhitespace)
		a.onGlobalKey(bind, "global/context-lines", a.cycleDiffContext)
	}
	if a.workspaceTab == sectionChanges {
		bind(ui.Alt, ui.KeyJ, shortcut("changes/next-file", "Alt+J", tr("Go to the next changed file")), func() { a.changedFileNavigation(1) })
		bind(ui.Alt, ui.KeyK, shortcut("changes/previous-file", "Alt+K", tr("Go to the previous changed file")), func() { a.changedFileNavigation(-1) })
	}
	a.onGlobalKey(bind, "global/search", a.focusActiveSearch)
	if !a.editorOnlyWorkspace() {
		a.onGlobalKey(bind, "global/shell-prompt", a.openCommandPrompt)
		if a.canMutateGitWorkspace() {
			a.onGlobalKey(bind, "global/undo", a.confirmUndo)
			a.onGlobalKey(bind, "global/redo", a.confirmRedo)
		}
	}
	// The digits number the sections that show, so 1 is always the first
	// sidebar row even after some are hidden.
	visible := a.visibleSections()
	for i, key := range sectionKeys {
		if i >= len(visible) {
			break
		}
		tab := visible[i]
		bind(0, key, shortcut(fmt.Sprintf("workspace/open-section-%d", i+1), fmt.Sprintf("%d", (i+1)%10), trf("Switch to %s", tr(workspaceSections[tab]))), func() { a.openNavSection(tab) })
	}

	a.registerFrameKeys(bind)
	a.registerGitCommands(bind)
}

// registerFrameKeys are the keys that act on the window around the page.
func (a *app) registerFrameKeys(bind keyBinder) {
	a.onGlobalKey(bind, "global/quit", quitApplication)
	a.onGlobalKey(bind, "global/toggle-list-pane", a.toggleListPane)
	a.onGlobalKey(bind, "global/toggle-sidebar", func() { a.navPaneCollapsed = !a.navPaneCollapsed })
	// Only ten sections have a digit; these reach every section in order.
	a.onGlobalKey(bind, "global/section-next", func() { a.cycleWorkspaceSection(1) })
	a.onGlobalKey(bind, "global/section-previous", func() { a.cycleWorkspaceSection(-1) })
}

// registerAppKeys are the keys that hold in every part of a page, also where
// typing or a mode of the page takes the others: Settings, the shortcut list,
// the command log and the ways to move the focus.
func (a *app) registerAppKeys(bind keyBinder) {
	if a.settings.DisableShortcuts || a.dialogOpen(false, true) {
		return
	}
	bind = withoutTypingKeys(bind)
	a.onGlobalKey(bind, "global/settings", a.openSettings)
	a.onGlobalKey(bind, "global/shortcuts-all", a.openKeybindings)
	if !a.editorOnlyWorkspace() {
		a.onGlobalKey(bind, "global/command-log", a.openCommandLog)
	}
	a.onGlobalKey(bind, "global/pane-next", func() { a.cycleKeyboardPane(1) })
	a.onGlobalKey(bind, "global/pane-previous", func() { a.cycleKeyboardPane(-1) })
	a.onGlobalKey(bind, "global/jump-anywhere", a.openKeyboardJump)
}

// registerFullscreenKeys are the application's keys in a whole-window view. It
// is a layer of its own, which the window's shortcuts do not reach.
func (a *app) registerFullscreenKeys(panel ui.Element) {
	if a.settings.DisableShortcuts {
		return
	}
	bind := withoutTypingKeys(func(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
		a.onElementShortcut(panel, mods, key, def, run)
	})
	a.onGlobalKey(bind, "global/settings", a.openSettings)
	a.onGlobalKey(bind, "global/shortcuts-all", a.openKeybindings)
	if !a.editorOnlyWorkspace() {
		a.onGlobalKey(bind, "global/command-log", a.openCommandLog)
	}
}

// withoutTypingKeys leaves out the keys that type a character, which the user
// may have given an action, for a place that takes text.
func withoutTypingKeys(bind keyBinder) keyBinder {
	return func(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
		if mods&^ui.Shift != 0 || key >= ui.KeyF1 && key <= ui.KeyF12 {
			bind(mods, key, def, run)
		}
	}
}

// terminalSpares reports a key no shell or terminal application can receive:
// Ctrl with a mark that has no control character.
func terminalSpares(b boundKey) bool {
	switch b.key {
	case ui.KeyComma, ui.KeyPeriod, ui.KeySemicolon, ui.KeyQuote, ui.KeyEqual:
		return b.mods&(ui.Ctrl|ui.Super) != 0
	}
	return false
}

// focusActiveSearch makes / the common keyboard entry to filtering. History
// and Graph use their structured Git-backed filter; every list panel focuses
// its local search without moving the current selection.
func (a *app) focusActiveSearch() {
	count := 1 // Changes always draws its search, even with a clean tree.
	switch a.workspaceTab {
	case sectionCode:
		if a.code.sidebar == codeSidebarSearch {
			a.focusCodeSearch()
		} else {
			a.focusCodeQuickOpen()
		}
		return
	case sectionHistory, sectionGraph:
		a.openCommitFilter(a.workspaceTab)
		return
	case sectionBranches:
		count = len(a.snapshot.Branches)
	case sectionStash:
		count = len(a.snapshot.Stashes)
	case sectionTags:
		count = len(a.snapshot.Tags)
	case sectionWorktrees:
		count = len(a.snapshot.Worktrees)
	case sectionSubmodules:
		count = len(a.snapshot.Submodules)
	case sectionReflog:
		count = len(a.snapshot.Reflog)
	case sectionJournal:
		count = len(a.journalEntries())
	case sectionCompare:
		count = len(a.compare.files)
	}
	if count == 0 {
		return
	}
	a.workspacePaneCollapsed[a.workspaceTab] = false
	a.sectionSearch[a.workspaceTab].Focus()
}

func (a *app) checkoutSelectedBranch() {
	if folder, ok := a.branchFolderAt(a.selectedBranchRow); ok {
		a.setBranchFolderClosed(folder.name, !folder.closed)
		return
	}
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	if branch := a.snapshot.Branches[a.selectedBranch]; !branch.Head {
		a.checkoutByKey(branch.Name, func() { a.checkoutBranch(branch.Name) })
	}
}

// checkoutByKey checks out at once when nothing is uncommitted. Otherwise it
// asks first, as one key pressed by mistake would carry the changes along.
func (a *app) checkoutByKey(name string, run func()) {
	changed := 0
	for _, file := range a.snapshot.Files {
		if file.Tracked || file.Staged {
			changed++
		}
	}
	if changed == 0 {
		run()
		return
	}
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Checkout",
		message:      trf("Check out %s with uncommitted changes?", name),
		detail:       "This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout.",
		confirmLabel: "Checkout",
		run:          run,
	})
}

func (a *app) beginNewBranch() {
	a.openBranchForm("")
}

func (a *app) applySelectedStash() {
	if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
		return
	}
	a.applyStash(a.snapshot.Stashes[a.selectedStash])
}

func (a *app) beginPushSelectedTag() {
	if a.selectedTag < 0 || a.selectedTag >= len(a.snapshot.Tags) || len(a.snapshot.Remotes) == 0 {
		return
	}
	if a.tagRemote == "" {
		a.tagRemote = a.snapshot.Remotes[0].Name
	}
	a.showTagPushForm = true
}

func (a *app) openTagForm() {
	if !a.canFetchAndTag() {
		return
	}
	a.showTagForm = true
	a.tagRef = "HEAD"
	if a.jjMode() {
		a.tagRef = a.snapshot.HeadHash
	}
}

func (a *app) beginNewWorktree() {
	a.loadWorktreeSetup()
	a.showWorktreeForm = true
	a.worktreeOpenAfter = false
	a.worktreeBase = "HEAD"
}

func (a *app) updateSelectedSubmodule() {
	if a.selectedSubmodule < 0 || a.selectedSubmodule >= len(a.snapshot.Submodules) {
		return
	}
	submodule := a.snapshot.Submodules[a.selectedSubmodule]
	a.confirmAttention("Update", submodule.Path, "This updates submodule working trees to their recorded commits. Review local submodule changes before continuing.", func() {
		a.beginRepositoryActionMessage(trf("Updated %s", submodule.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return session.UpdateSubmodule(ctx, submodule.Path)
			}, nil)
	})
}

// cycleWorkspaceSection moves to the next or previous section that shows,
// wrapping around, for the sections beyond the ten that have a digit.
func (a *app) cycleWorkspaceSection(delta int) {
	visible := a.visibleSections()
	if len(visible) == 0 {
		return
	}
	current := a.workspaceTab
	if current == sectionHistory {
		current = sectionGraph
	}
	at := slices.Index(visible, current)
	if at < 0 {
		at = 0
	}
	a.openNavSection(visible[(at+delta+len(visible))%len(visible)])
}

// toggleListPane collapses or expands the list of the section on screen, as
// its collapse button does.
func (a *app) toggleListPane() {
	if a.workspaceTab == sectionChanges {
		a.filePaneCollapsed = !a.filePaneCollapsed
		return
	}
	if a.workspaceTab >= 0 && a.workspaceTab < len(a.workspacePaneCollapsed) {
		a.workspacePaneCollapsed[a.workspaceTab] = !a.workspacePaneCollapsed[a.workspaceTab]
	}
}
