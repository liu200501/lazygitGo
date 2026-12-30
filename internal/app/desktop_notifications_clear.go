package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// Linux docks, such as Ubuntu's, count the notifications an app has left in the
// notification center on its icon. Nothing else takes them away, so they are
// taken back once the user is in the window. Windows and macOS count none on
// the icon, and keep theirs as a history.
const (
	// noticeSeenAfter is how long the window is in front before they go. A click
	// on one brings the window to the front too, and has to be answered first.
	noticeSeenAfter = time.Second
	// noticeStaysFor is how long one shown while the window is in front stays.
	noticeStaysFor = 10 * time.Second
)

// scheduleNoticeClear is replaced by tests.
var scheduleNoticeClear = func(delay time.Duration, run func()) { safeAfterFunc(delay, run) }

// noticesCountOnIcon is replaced by tests.
var noticesCountOnIcon = runtime.GOOS == "linux"

func (systemNotifier) Clear() { mygo.ClearNotifications() }

// takeBack removes what was shown from the notification center.
func (n *desktopNotices) takeBack() {
	n.left = false
	if n.supported() {
		n.notifier.Clear()
	}
}

// clearNoticesAfter takes back what was shown, if the window is in front then.
// A later call replaces the one before.
func (s *shell) clearNoticesAfter(delay time.Duration) {
	n := s.notices
	if n == nil || !n.left || !noticesCountOnIcon {
		return
	}
	n.clearing++
	turn := n.clearing
	scheduleNoticeClear(delay, func() {
		n.post(func() {
			if turn != n.clearing || !n.left || n.ctx.Err() != nil || s.activityNow() != windowForeground {
				return
			}
			n.takeBack()
		})
	})
}

// noticeShown is called once the system has a notification.
func (s *shell) noticeShown() {
	if s.activityNow() == windowForeground {
		s.clearNoticesAfter(noticeStaysFor)
	}
}
