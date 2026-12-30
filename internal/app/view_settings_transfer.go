package app

import (
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsTransferSettings is the group of Settings that moves them to another
// computer.
func (a *app) settingsTransferSettings() {
	ui.Column().Style(s.Height(10), s.NoShrink(true)) // apart from the group above
	settingsGroupInfo(importIcon, "Export and import settings", "One file with your themes, shortcuts, hooks, commands and preferences, for another computer", []string{
		tr("Passwords, tokens and passphrases are never exported: they stay in the system keychain. Paths, places of programs and settings of single repositories belong to this computer and stay here too."),
		trf("Before an import, the settings are copied to the folder %s.", filepath.Join(a.dataDir(), settingsBackupDir)),
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		iconTextButton("Export settings…", "Save the settings to a file, without passwords and tokens", exportIcon, false, a.confirmExportSettings)
		iconTextButton("Import settings…", "Choose a file, see what it changes and pick what to take over", importIcon, false, a.importSettings)
		ui.Show(live(func() bool { return lastSettingsImport != nil }), func() {
			iconTextButton("Undo the import", "Put back the settings the last import changed", revertIcon, false,
				func() { a.undoSettingsImport(lastSettingsImport) })
		})
	})
}

// openSettingsTransfer opens Settings at the group, which run then acts on.
func (a *app) openSettingsTransfer(run func(*app)) {
	a.openSettingsSection(settingsPageCache)
	seekSetting("Export and import settings")
	run(a)
}

// settingsImportModal shows what a file would change, over Settings.
func (a *app) settingsImportModal() {
	modalOverlay(func() bool { return a.settingsUI.transfer.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("settings/import-close", "Escape", tr("Close the import")), a.closeSettingsImport)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Import settings"))
			panel.Style(s.Width(760), s.Height(680), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)),
				s.Padding(20), s.Gap(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(tr("Import settings")).Style(s.FontSize(18), s.FontWeight(s.Bold))
						settingsNote(a.settingsImportOrigin(), 1)
					})
					iconButton("Close the import", "Escape", closeIcon, nil, a.closeSettingsImport)
				})
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(2, 10, 8, 2), s.NoShrink(true)).Children(a.settingsImportSections)
				})
				ui.Show(live(func() bool { return a.settingsUI.transfer.err != "" }), func() {
					ui.Text(live(func() string { return a.settingsUI.transfer.err })).Style(s.TextColor(s.Palette.Danger), s.NoShrink(true))
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
					settingsNote(tr("A copy of the current settings is saved first, and the import can be undone."), 1).Style(s.Grow(1), s.MinWidth(0))
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeSettingsImport))
					navPrimaryButton(tr("Import")).Label(tr("Import the ticked settings")).
						Disabled(live(func() bool { return len(a.settingsUI.transfer.chosen()) == 0 })).
						OnClick(handler(a.applySettingsImport))
				})
			})
		})
	})
}

// settingsImportOrigin names the file and what it says of itself.
func (a *app) settingsImportOrigin() string {
	state := &a.settingsUI.transfer
	parts := []string{visibleText(state.file)}
	if in := state.in; in != nil {
		if in.app != "" {
			parts = append(parts, "lazygitGo "+visibleText(shorten(in.app, 30)))
		}
		if !in.exported.IsZero() {
			parts = append(parts, in.exported.Local().Format(time.DateTime))
		}
	}
	return strings.Join(parts, " · ")
}

func (a *app) settingsImportSections() {
	state := &a.settingsUI.transfer
	if state.in == nil {
		return
	}
	for _, note := range state.in.notes {
		ui.Text(note).Style(s.Width(s.Fill), s.TextColor(s.Palette.Warning), smallText(1))
	}
	if len(state.sections) == 0 {
		settingsNote(tr("There is nothing to import in this file."), 0)
	}
	for i := range state.sections {
		a.settingsImportSectionCard(i)
	}
}

func (a *app) settingsImportSectionCard(index int) {
	section := a.settingsUI.transfer.sections[index]
	title := tr(section.title)
	folded := func() bool { return a.settingsUI.transfer.folded[section.id] }
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), settingsCard(0.45, 2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ticked := bindFunc(func() bool {
				trackUI()
				sections := a.settingsUI.transfer.sections
				return index < len(sections) && sections[index].on
			}, func(on bool) {
				if index < len(a.settingsUI.transfer.sections) {
					a.settingsUI.transfer.sections[index].on = on
				}
			})
			recordedInput(ui.Checkbox(ticked, title)).Label(trf("Import: %s", title)).Disabled(len(section.items) == 0)
			if len(section.items) == 0 {
				settingsNote(tr("Same as here"), 1)
				return
			}
			if len(section.items) == 1 {
				pillBadge(tr("1 change"))
			} else {
				pillBadge(trf("%d changes", len(section.items)))
			}
			ui.Spacer()
			if section.runs || section.weaker {
				return // these are always shown
			}
			button := compactTextButton(navButton("")).Label(trf("Show or hide the changes: %s", title)).OnClick(handler(func() {
				if folds := a.settingsUI.transfer.folded; folds != nil {
					folds[section.id] = !folds[section.id]
				}
			}))
			button.Children(func() {
				ui.Icon(live(func() *ui.SVG {
					if folded() {
						return chevronRightIcon
					}
					return chevronDownIcon
				})).Style(s.FontSize(14))
			})
		})
		if len(section.items) == 0 {
			return
		}
		if section.runs {
			ui.Text(tr("This runs programs on your computer. Read it, and tick it only if you trust where the file comes from.")).
				Style(s.Width(s.Fill), s.TextColor(s.Palette.Warning), smallText(1))
		}
		if section.weaker {
			ui.Text(tr("The marked changes take a safeguard away.")).Style(s.Width(s.Fill), s.TextColor(s.Palette.Warning), smallText(1))
		}
		ui.Show(live(func() bool { return !folded() }), func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(2, 0, 0, 24)).Children(func() {
				for _, item := range section.items {
					a.settingsImportItemRow(item)
				}
			})
		})
	})
}

func (a *app) settingsImportItemRow(item settingsImportItem) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Text(item.title).Style(s.FontWeight(s.Bold), smallText(1))
			detail := ui.Text(item.detail).Style(s.MinWidth(0), s.TextColor(s.Palette.TextMuted), smallText(1))
			if item.weaker {
				detail.Style(s.TextColor(s.Palette.Warning))
				pillBadge(tr("Less safe"))
			}
		})
		for _, command := range item.commands {
			ui.Text(command).Selectable().Style(s.Width(s.Fill), s.Font("monospace"), smallText(1), s.Padding(4, 6),
				s.Background(s.Palette.Surface), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
		}
	})
}
