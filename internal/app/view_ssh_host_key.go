package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// sshHostKeyModal is shown only for a previously unknown key. Changed keys are
	// rejected by the transport and never reach this acceptance flow.
)

func (a *app) sshHostKeyModal() {
	ui.DynamicOn(live(func() bool { return a.ssh.hostKeyPrompt != nil }), func(waiting bool) {
		if !waiting {
			return
		}
		ui.Overlay(func() {
			back := modalBackdrop()
			modalEnter(back)
			a.registerTerminalModalShortcuts(back)
			refuse := handler(func() { a.respondSSHHostKey(false) })
			back.OverlayShortcut(0, ui.KeyEscape, refuse)
			back.Children(func() {
				panel := ui.Column().Role(ui.RoleDialog).Label(tr("Verify SSH host key"))
				panel.Style(s.Width(560), s.MaxWidth(s.Percent(92)), s.Padding(24), s.Gap(15), s.Background(s.Palette.Background),
					s.BorderWidth(1), s.BorderColor(s.Palette.Warning), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
				panel.OnPressOutside(safeEvent0(refuse))
				// Another host waiting takes the dialog's place.
				info := func() (address, fingerprint string) {
					trackUI()
					if prompt := a.ssh.hostKeyPrompt; prompt != nil {
						return prompt.info.Address, prompt.info.FingerprintSHA256
					}
					return "", ""
				}
				address := func() string { address, _ := info(); return address }
				fingerprint := func() string { _, fingerprint := info(); return fingerprint }
				panel.Children(func() {
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Width(38), s.Height(38), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Palette.Warning.Alpha(0.14))).Children(func() {
							ui.Icon(conflictIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Warning))
						})
						ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
							ui.Text(tr("Verify SSH host key")).Style(s.FontSize(19), s.FontWeight(s.Bold))
							ui.Text(tr("This host is not in your known hosts yet")).Style(s.TextColor(s.Palette.TextMuted))
						})
						iconButton("Close", "Escape", closeIcon, nil, func() { a.respondSSHHostKey(false) })
					})
					ui.Text(address).Tooltip(address).Style(s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Column().Style(s.Gap(5), s.Padding(12), s.Background(s.Palette.Surface), s.BorderWidth(1),
						s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
						ui.Text(tr("SHA-256 fingerprint")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
						ui.Text(fingerprint).Tooltip(fingerprint).Style(s.SingleLine(true))
					})
					ui.Text(tr("Verify this fingerprint through a trusted channel before connecting. A different key for a known host is always rejected.")).
						Style(s.TextColor(s.Palette.TextMuted))
					ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
						dialogSecondaryButton(tr("Cancel connection")).OnClick(safeEvent0(refuse))
						navPrimaryButton(tr("Trust")).Label(tr("Trust new host")).OnClick(handler(func() { a.respondSSHHostKey(true) }))
					})
				})
			})
		})
	})
}
