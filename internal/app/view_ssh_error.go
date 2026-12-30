package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sshConnectErrorHint is a plain-language cause shown above the server's own
// message when the failure is one the user can act on.
func sshConnectErrorHint(message string) string {
	text := strings.ToLower(message)
	switch {
	case strings.Contains(text, "unable to authenticate"):
		return tr("The server refused the credentials. Check the user name and the password or key in this profile.")
	case strings.Contains(text, "host key"):
		return tr("The server's host key did not match the one trusted before.")
	case strings.Contains(text, "i/o timeout"), strings.Contains(text, "connection timed out"):
		return tr("The server did not answer. Check the address, the port and the network.")
	case strings.Contains(text, "connection refused"):
		return tr("The server refused the connection. Check that SSH is running on this port.")
	}
	return ""
}

func (a *app) closeSSHConnectError() { a.ssh.connectError = "" }

// sshConnectErrorModal shows why a remote connection failed, above the picker,
// instead of a line of red text that is cut off at the panel's edge.
func (a *app) sshConnectErrorModal() {
	modalOverlay(func() bool { return a.ssh.connectError != "" }, func() {
		muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1))
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeSSHConnectError))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Could not connect"))
			panel.Style(s.Width(520), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(80)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			pressOnBackdrop(back, panel, handler(a.closeSSHConnectError))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(tr("Could not connect")).Style(s.FontSize(17), s.FontWeight(s.Bold),
						s.TextColor(s.Palette.Danger), s.Grow(1))
					iconButton("Close error", "Escape", closeIcon, nil, a.closeSSHConnectError)
				})
				ui.Show(live(func() bool { return sshConnectErrorHint(a.ssh.connectError) != "" }), func() {
					ui.Text(live(func() string { return sshConnectErrorHint(a.ssh.connectError) }))
				})
				ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Text(live(func() string { return a.ssh.connectError })).Style(muted, s.Width(s.Fill))
				})
				ui.Row().Style(s.Justify(s.End)).Children(func() {
					navPrimaryButton(tr("OK")).Label(tr("Close error")).OnClick(handler(a.closeSSHConnectError))
				})
			})
		})
	})
}
