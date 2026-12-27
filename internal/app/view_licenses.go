package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	notices "github.com/FleetingEcho/lazygitGo"
)

func (a *app) closeLicenses() { a.settingsUI.licensesOpen = false }

// licensesModal shows the licenses of the work of others in the app, over
// Settings. They are not translated: the text of a license is what holds.
func (a *app) licensesModal() {
	a.settingsFormModal(func() bool { return a.settingsUI.licensesOpen }, func() string { return "Open source licenses" }, a.closeLicenses, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Text(strings.ReplaceAll(notices.ThirdParty, "\r\n", "\n")).Selectable().
				Style(s.Font("monospace"), smallText(1), s.Width(s.Fill))
		})
	})
}
