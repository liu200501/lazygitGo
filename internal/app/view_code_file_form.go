package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

import ()

// codeFileFormModal names a new file/folder or renames an existing entry. It
// stays open on an OS error so the chosen name is not lost.
func (a *app) codeFileFormModal() {
	cancel := func() {
		if !a.code.fileOperationBusy {
			a.cancelCodeFileForm()
		}
	}
	a.actionDialog(func() bool { return a.code.fileForm != codeFileFormNone }, 460, "", cancel, func(panel, _ ui.Element) {
		title, field, submit, icon := "New File", "File name", "Create", newFileIcon
		switch a.code.fileForm {
		case codeFileFormNewFolder:
			title, field, icon = "New Folder", "Folder name", newFolderIcon
		case codeFileFormRename:
			title, field, submit, icon = "Rename", "Name", "Rename", editIcon
		}
		panel.Label(tr(title))
		busy := live(func() bool { return a.code.fileOperationBusy })
		a.dialogHeader(icon, tr(title), func() string {
			if a.code.fileFormDirectory == "" {
				return tr("Repository root")
			}
			return a.code.fileFormDirectory
		}, "Close file form", cancel)
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(tr(field)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			input := ui.TextInput(bind(&a.code.fileFormName))
			input.Placeholder(tr(field))
			input.OnSubmit(handler(a.submitCodeFileForm))
			recordedField(input.Element).Label(tr(field)).AutoFocus()
		})
		ui.DynamicOn(live(func() string { return a.code.fileFormError }), func(failed string) {
			if failed != "" {
				ui.Text(failed).Style(s.TextColor(s.Palette.Danger))
				return
			}
			mutedNote(tr("Use a single name, without / or \\. Existing entries are never overwritten."))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(busy, func() {
				ui.Spinner().Label(tr("Working"))
				mutedNote(tr("Working…"))
			})
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).Disabled(busy).OnClick(handler(cancel))
			navPrimaryButton(tr(submit)).Disabled(busy).OnClick(handler(a.submitCodeFileForm))
		})
	})
}
