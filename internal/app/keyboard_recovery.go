package app

import "github.com/egoist/mygo/ui"

// registerPaneRecoveryKeys lets Right and Left work when the focus sits on
// nothing that uses them: after a click on blank space, or on the toolbar or
// status bar. Right enters the page and Left returns to the sidebar. A pane that
// has its own use for the arrows takes the key first, so this only answers for
// the rest.
func (a *app) registerPaneRecoveryKeys(bind keyBinder) {
	if a.textFocused() || a.modalOpen() || a.editorOnlyWorkspace() || a.terminalVisible() || a.fileEditing {
		return
	}
	switch a.focusedKeyboardPane() {
	case "", "toolbar", "status":
	default:
		return
	}
	bind(0, ui.KeyRight, shortcut("page/enter-from-nowhere", "Right", tr("Move into the page")), func() {
		a.layoutKeys()
		if pane := a.primaryKeyboardPane(); pane != "" && pane != "sidebar" {
			a.keyboardGo("", pane)
		}
	})
	bind(0, ui.KeyLeft, shortcut("page/back-from-nowhere", "Left", tr("Move to the workspace sidebar")), func() {
		if !a.navPaneCollapsed && !a.editorOnlyWorkspace() {
			a.layoutKeys()
			a.keyboardGo("", "sidebar")
		}
	})
}
