package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// desktopNotificationSettings chooses what the system's notifications tell.
func (a *app) desktopNotificationSettings() {
	choice := func(label, tooltip string, get func() bool, set func(bool)) {
		settingsSwitch(label, tooltip, bindFunc(get, func(on bool) {
			set(on)
			a.settingsChanged()
		}))
	}
	settings := &a.settings
	on := func() bool { return !settings.DesktopNotificationsOff }
	revealSetting(ui.Text(tr("System notifications")).Style(s.FontWeight(s.Bold)), "System notifications")
	choice("Show system notifications", "Tell you of these in the system's notifications. A click goes to the repository or the request.",
		on, func(on bool) { settings.DesktopNotificationsOff = !on })
	ui.Show(live(on), func() {
		choice("When a long action finishes", "A clone, fetch, pull, push or other action that took over 10 seconds has ended or failed while you were in another app",
			func() bool { return !settings.NotifyOperationsOff }, func(on bool) { settings.NotifyOperationsOff = !on })
		choice("When my review is requested", "Somebody asks for your review of a pull request",
			func() bool { return !settings.NotifyReviewsOff }, func(on bool) { settings.NotifyReviewsOff = !on })
		choice("When the checks of my requests finish", "The checks of an open pull request of yours have passed or failed",
			func() bool { return !settings.NotifyChecksOff }, func(on bool) { settings.NotifyChecksOff = !on })
		settingsNote(tr("For pull requests, your GitHub, GitLab, Gitea and Forgejo accounts are read about every 5 minutes, also while the window is closed to the tray."), 1).
			Style(s.MaxWidth(480))
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			send := compactTextButton(navButton(tr("Send a test notification"))).OnClick(handler(a.sendTestNotification)).
				Disabled(live(func() bool { return !a.notificationsSupported() || a.notices.status == noticeStatusWaiting }))
			revealSetting(send, "Send a test notification")
		})
		message := live(func() string { return tr(a.notificationStatus()) })
		ui.Show(func() bool { return message() != "" }, func() {
			ui.Text(message).Style(smallText(1), s.MaxWidth(480), s.Dynamic(func() s.Attr {
				trackUI()
				if !a.notificationsSupported() || a.notices.status == noticeStatusDenied || a.notices.status == noticeStatusFailed {
					return s.TextColor(s.Palette.Warning)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
		})
	})
}

func (a *app) notificationsSupported() bool { return a.notices.supported() }

// notificationStatus is what keeps notifications from showing, or how the test
// went; "" for nothing to say. It is English UI text.
func (a *app) notificationStatus() string {
	if !a.notificationsSupported() {
		return "Notifications cannot be shown here. On macOS they need the installed app."
	}
	switch a.notices.status {
	case noticeStatusDenied:
		return "The system does not allow notifications from lazygitGo. Allow them in the system's notification settings, then send a test."
	case noticeStatusFailed:
		return "The system did not show the last notification. Check its notification settings, then send a test."
	case noticeStatusWaiting:
		return "Waiting for the system. It may ask you whether to allow notifications."
	}
	if (!a.settings.NotifyReviewsOff || !a.settings.NotifyChecksOff) && a.notices.watch.unconnected() {
		return "No account is signed in, so pull requests cannot be read. Add one in Git setup, or sign in with gh or glab."
	}
	if a.notices.status == noticeStatusShown && a.notices.test {
		return "Sent. If you do not see it, check the system's notification settings and its Focus or Do Not Disturb."
	}
	return ""
}
