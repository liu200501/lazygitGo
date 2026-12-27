package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	notices "github.com/FleetingEcho/lazygitGo"
)

func (a *app) closeLicenses() { a.settingsUI.licensesOpen = false }

// licensesModal shows the licenses of the work of others in the app, over
// Settings. They are not translated: the text of a license is what holds.
func (a *app) licensesModal() {
	a.settingsFormModal(func() bool { return a.settingsUI.licensesOpen }, func() string { return "Open source licenses" }, a.closeLicenses, func() {
		a.readMarkdownSized(strings.ReplaceAll(notices.ThirdParty, "\r\n", "\n"), issueRules{}, hostedReading{},
			ui.Untrack(ui.Current().Theme).FontSize, commitTextLineHeight)
	})
}
