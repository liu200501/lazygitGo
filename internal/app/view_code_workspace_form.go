package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) codeWorkspaceFolderModal() {
	a.actionDialog(func() bool { return a.code.workspaceFormOpen }, 460, "Change workspace folder", a.cancelCodeWorkspaceFolderForm,
		func(_, _ ui.Element) {
			a.dialogHeader(folderOpenIcon, tr("Change workspace folder"), func() string { return a.snapshot.Root },
				"Close", a.cancelCodeWorkspaceFolderForm)
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(tr("Workspace folder")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				input := textInput(bind(&a.code.searchFolderDraft))
				input.Placeholder(tr("Repository root"))
				input.OnSubmit(handler(a.submitCodeWorkspaceFolderForm))
				recordedField(input.Element).Label(tr("Workspace folder")).AutoFocus()
			})
			ui.DynamicOn(live(func() string { return a.code.workspaceFormError }), func(failed string) {
				if failed != "" {
					ui.Text(failed).Style(s.TextColor(s.Palette.Danger), smallText(1))
					return
				}
				mutedNote(tr("Enter a repository-relative folder, or leave it empty to use the repository root."))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				navButton(tr("Browse")).OnClick(handler(a.browseCodeSearchFolder))
				ui.Spacer()
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.cancelCodeWorkspaceFolderForm))
				navPrimaryButton(tr("Open")).Label(tr("Open folder")).OnClick(handler(a.submitCodeWorkspaceFolderForm))
			})
		})
}
