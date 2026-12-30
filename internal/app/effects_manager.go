package app

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The list of the background effects a user has added, which the Cache page of
// Settings opens: each can be looked at and changed, used, saved to a file and
// deleted there. Nothing else in the app deletes one, other than undoing the
// import that brought it.

// managedEffect is a row of the list.
type managedEffect struct {
	setting, name, fault string
	bytes                int64
	inUse                bool
}

func (a *app) managedEffects() []managedEffect {
	customEffects.Lock()
	defer customEffects.Unlock()
	var rows []managedEffect
	for _, effect := range readCustomEffects() {
		row := managedEffect{setting: customBackdropPrefix + effect.id, name: effect.name, bytes: int64(len(effect.source))}
		switch {
		case effect.halted:
			row.fault = tr("The app closed unexpectedly while this effect was showing, so it is off")
		case effect.fault != "" && effect.flash.asks():
			row.fault = effect.flash.reason()
		case effect.fault != "":
			row.fault = effect.fault
		}
		row.inUse = row.setting == a.settings.BackdropEffect
		rows = append(rows, row)
	}
	return rows
}

func (a *app) openEffectsManager() { a.effectsManagerOpen = true }

func (a *app) closeEffectsManager() {
	// The editor is over the list, and closes first.
	if !a.effectEditor.open {
		a.effectsManagerOpen = false
	}
}

func (a *app) effectsManagerModal() {
	const title = "Your background effects"
	a.hostingDialog(func() bool { return a.effectsManagerOpen }, 680, func() string { return title }, a.closeEffectsManager, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Icon(sparkIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(tr("Kept when the cache is cleared and when the app is updated")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			iconTextButton("Add", "Add your own effect, written by an AI assistant", sparkIcon, false, func() { a.openEffectEditor("") })
			iconButton("Close background effects", "Back to cache settings", closeIcon, nil, a.closeEffectsManager)
		})
		ui.DynamicOn(live(func() string {
			var key strings.Builder
			for _, row := range a.managedEffects() {
				key.WriteString(row.setting + "\x00" + row.name + "\x00" + row.fault + "\x00" + formatRemoteTransferBytes(row.bytes) + "\x00")
				if row.inUse {
					key.WriteString("used")
				}
				key.WriteByte('\n')
			}
			return key.String()
		}), func(string) {
			rows := a.managedEffects()
			if len(rows) == 0 {
				ui.Text(tr("You have not added a background effect yet.")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(18, 0))
				return
			}
			ui.ScrollView().Label(tr(title)).Style(s.Width(s.Fill), s.MaxHeight(420)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, row := range rows {
						a.managedEffectRow(row)
					}
				})
			})
		})
	})
}

func (a *app) managedEffectRow(row managedEffect) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(10, 12), s.NoShrink(true), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(row.name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0)).Tooltip(row.name)
			if row.fault != "" {
				ui.Text(row.fault).Style(s.TextColor(s.Palette.Warning), smallText(1), s.MaxLines(2))
			} else {
				ui.Text(formatRemoteTransferBytes(row.bytes)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
		})
		if row.inUse {
			ui.Text(tr("Shown now")).Style(s.TextColor(s.Palette.Accent), smallText(1), s.NoShrink(true))
		} else {
			iconButton("Show this effect", "Show this effect behind the window", commitIcon, nil, func() {
				a.settings.BackdropEffect = row.setting
				a.settingsChanged()
			}).Label(trf("Show %s behind the window", row.name))
		}
		iconButton("View or edit", "See the effect running beside its code, and change it", editIcon, nil,
			func() { a.openEffectEditor(row.setting) }).Label(trf("View or edit %s", row.name))
		iconButton("Save to a file", "Save a copy of this effect's code to a file", exportIcon, nil,
			func() { a.exportEffect(row.setting) }).Label(trf("Save %s to a file", row.name))
		iconButton("Delete", "Delete this background effect", trashIcon, nil,
			func() { a.confirmDeleteEffect(row.setting, row.name) }).Label(trf("Delete %s", row.name))
	})
}

// exportEffect saves an effect's code where the user chooses. It starts with the
// effect's name, as its file in the data directory does, and can be pasted into
// the dialog that adds one.
func (a *app) exportEffect(setting string) {
	effect, ok := customEffectNow(setting)
	if !ok {
		return
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save the background effect"),
		DefaultPath: cmp.Or(sanitizeOverviewFileName(effect.name), "background-effect") + customEffectFile,
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("Background effects"), Extensions: []string{strings.TrimPrefix(customEffectFile, ".")}}},
	}
	go func() {
		defer a.recoverBackground()
		path, err := chooseSavePath(opts)
		if err == nil && path != "" {
			err = os.WriteFile(filepath.Clean(path), []byte(customNameLine+effect.name+"\n"+effect.source), 0o644)
		}
		a.update(func() {
			switch {
			case err != nil:
				a.notify("error", "Could not save the background effect", safeError(err))
			case path != "":
				a.notifySaved("Background effect saved", path)
			}
		})
	}()
}
