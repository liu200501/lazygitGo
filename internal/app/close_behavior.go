package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// closeBehaviorSetting lets the user choose what the window's close button does:
	// keep lazygitGo running in the tray, or quit. The stored flag is the quit
	// choice, so existing settings files keep the tray behavior.
)

func (a *app) closeBehaviorSetting() {
	keep := func() bool { return !a.settings.QuitOnClose }
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(tr("Closing the window")).Style(s.FontWeight(s.Bold))
		settingsSwitch("Keep running in the tray when the window is closed",
			"Turn this off to quit lazygitGo when you click the close button.",
			bindFunc(keep, func(on bool) {
				a.settings.QuitOnClose = !on
				a.settingsChanged()
			}))
		ui.Text(live(func() string {
			switch {
			case !keep():
				return tr("The close button quits lazygitGo.")
			case !trayReady:
				return tr("This system has no tray, so the close button always quits.")
			}
			return tr("The close button hides the window. Open it again from the tray icon, or choose Quit there.")
		})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MaxWidth(480))
	})
}
