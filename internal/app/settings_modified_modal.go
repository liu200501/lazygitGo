package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// settingsModifiedModal lists the settings that differ from the defaults; a
// row takes the user to its setting.
func (a *app) settingsModifiedModal() {
	modalOverlay(func() bool { return a.settingsUI.modifiedOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		closeCard := func() { a.settingsUI.modifiedOpen = false }
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("settings/modified-close", "Escape", tr("Close modified settings")), closeCard)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Modified settings"))
			panel.Style(s.Width(620), s.Height(520), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)),
				s.Padding(22), s.Gap(14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.OnPressOutside(handler(closeCard))
			panel.Children(func() {
				matches := settingsSearchMatchesChanged("", a.jjMode(), settingsChangedLabels(a.settings))
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Modified settings")).Style(s.FontSize(21), s.FontWeight(s.Bold))
					pillBadge(strconv.Itoa(len(matches)))
					ui.Box().Style(s.Grow(1))
					iconButton("Close modified settings", "Close this list", closeIcon, nil, closeCard)
				})
				ui.Text(tr("Settings that differ from the defaults. Choose one to go to it.")).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				if len(matches) == 0 {
					listSearchEmpty("No settings differ from the defaults")
					return
				}
				settingsOptionList(matches, func(option settingsSearchOption) {
					closeCard()
					a.chooseSettingsSearchResult(option)
				})
			})
		})
	})
}
