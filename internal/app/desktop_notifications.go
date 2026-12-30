package app

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The system's notifications tell of what happens while the user is elsewhere:
// a long action that ended, a review asked for, checks that came to a result.
// What happens in the window itself is told by a toast (notifications.go).

const (
	// longOperation is how long an action takes before its end is announced:
	// the user waits for a shorter one.
	longOperation = 10 * time.Second
	// maxNoticesWaiting bounds those handed to the system at once. The first
	// waits for the user to allow notifications, and the others with it.
	maxNoticesWaiting = 8
	// noticeTextLimit bounds a line of a notification, in characters.
	noticeTextLimit = 140
	// noticeMemoryLimit bounds what is remembered of notifications shown.
	noticeMemoryLimit = 1000
)

// The kinds of notifications. An ID is a kind, a colon and what it is about, so
// that a click still finds its way after the app was started again.
const (
	noticeOperation   = "operation"
	noticeClone       = "clone"
	noticeReview      = "review"
	noticeChecks      = "checks"
	noticeInbox       = "inbox"
	noticeTerminal    = "terminal"
	noticeCommandKind = "command"
	noticeTest        = "test"
)

// desktopNotice is one notification. A later one with its ID replaces it.
type desktopNotice struct {
	id, title, body, group string
	// key names the event. The same event is not shown again; "" always is.
	key string
}

// desktopNotifier hands notifications to the system.
type desktopNotifier interface {
	Supported() bool
	// Show may wait for the user to allow notifications, so it is not for the
	// UI goroutine.
	Show(context.Context, desktopNotice) error
	// Clear takes back those shown.
	Clear()
}

type systemNotifier struct{}

func (systemNotifier) Supported() bool { return mygo.NotificationsSupported() }

func (systemNotifier) Show(ctx context.Context, notice desktopNotice) error {
	body := notice.body
	if runtime.GOOS == "linux" {
		// The desktop reads a body as markup, and a title from a server may
		// have some in it.
		body = strings.NewReplacer("<", "‹", ">", "›").Replace(body)
	}
	return mygo.NewNotification(mygo.NotificationOptions{ID: notice.id, Title: notice.title, Body: body, Group: notice.group}).ShowContext(ctx)
}

// noticeStatus is what the settings say of the system's answer.
type noticeStatus uint8

const (
	noticeStatusNone noticeStatus = iota
	noticeStatusWaiting
	noticeStatusShown
	noticeStatusDenied
	noticeStatusFailed
)

// noticePlace is where a click on an action's notification leads, apart from
// its repository.
type noticePlace uint8

const (
	noticePlaceRepository noticePlace = iota
	noticePlaceLog
	noticePlaceChanges
)

// desktopNotices is the window's notifications. Only the UI thread touches it,
// and every tab shares it.
type desktopNotices struct {
	notifier desktopNotifier
	post     func(func())
	ctx      context.Context
	stop     context.CancelFunc

	// status is the system's last answer, test whether it was to a test.
	status  noticeStatus
	test    bool
	waiting int
	shown   map[string]string
	places  map[string]noticePlace
	// requests are those told of, by address, for the click.
	requests map[string]forge.InboxItem
	watch    requestWatch
	// left says some were shown since they were last cleared, and clearing
	// counts the times they were to be. told is called after each is shown.
	left     bool
	clearing uint64
	// history is what was shown, for the command log's Notifications.
	history notificationHistory
	told    func()
}

func newDesktopNotices(post func(func())) *desktopNotices {
	ctx, cancel := context.WithCancel(context.Background())
	return &desktopNotices{post: post, ctx: ctx, stop: cancel,
		shown: map[string]string{}, places: map[string]noticePlace{}, requests: map[string]forge.InboxItem{}}
}

// supported says whether this system, and this build, can show notifications.
func (n *desktopNotices) supported() bool {
	return n != nil && n.notifier != nil && n.notifier.Supported()
}

// close gives up what still waits, and the reading of requests.
func (n *desktopNotices) close() {
	n.watch.reset()
	n.stop()
}

// show hands a notification to the system without waiting for it.
func (n *desktopNotices) show(notice desktopNotice) {
	if n.ctx.Err() != nil || !n.supported() || n.waiting >= maxNoticesWaiting {
		return
	}
	if notice.key != "" && n.shown[notice.id] == notice.key {
		return
	}
	if len(n.shown) >= noticeMemoryLimit {
		clear(n.shown)
	}
	n.shown[notice.id] = notice.key
	n.waiting++
	test := notice.id == noticeTest
	if test {
		n.status, n.test = noticeStatusWaiting, true
	}
	notice.title, notice.body = noticeText(notice.title), noticeText(notice.body)
	notifier, ctx := n.notifier, n.ctx
	go func() {
		err := errors.New("the notification was not shown")
		// Last, so that one that fails badly still ends.
		defer func() {
			n.post(func() {
				n.waiting--
				if err == nil {
					n.left = true
					n.history.record(time.Now(), "", appToast{title: notice.title, description: notice.body}, 0)
					n.history.records[len(n.history.records)-1].system = true
					if n.told != nil {
						n.told()
					}
				}
				// Another's answer does not speak for the test under way.
				if n.status == noticeStatusWaiting && !test {
					return
				}
				n.test = test
				switch {
				case errors.Is(err, mygo.ErrNotificationsDenied):
					n.status = noticeStatusDenied
				case err != nil:
					n.status = noticeStatusFailed
				default:
					n.status = noticeStatusShown
				}
			})
		}()
		defer recoverBackgroundLog()
		err = notifier.Show(ctx, notice)
	}()
}

// noticeText makes one safe line of text that may come from a server or Git.
func noticeText(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		// The marks that turn the direction of text could disguise it.
		case unicode.IsControl(r), r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
			return -1
		}
		return r
	}, repository.RedactSecrets(text))
	return shorten(strings.Join(strings.Fields(text), " "), noticeTextLimit)
}

// errCommandFailed is a command of the user's own that failed.
var errCommandFailed = errors.New("the command failed")

// finishedOperation is an action, or a clone, that has ended.
type finishedOperation struct {
	// kind is that of its notification, "" for an action in a repository.
	kind string
	// message is what it says of itself when it succeeds, in the user's
	// language, "" for nothing. It never holds a command or its output.
	message string
	// failure is what it says when it fails, "" for the usual.
	failure string
	path    string
	took    time.Duration
	err     error
}

// currentSettings are the settings as last changed: those of the page on
// screen, which the others get when they are shown.
func (s *shell) currentSettings() *appSettings {
	if a := s.activeApp(); a != nil {
		return &a.settings
	}
	return &s.settings
}

// operationFinished notifies of a long action, unless the user is looking.
func (s *shell) operationFinished(a *app, op finishedOperation) {
	settings := s.currentSettings()
	if op.took < longOperation || settings.DesktopNotificationsOff || settings.NotifyOperationsOff {
		return
	}
	activity := s.windowActivity
	if s.window != nil {
		activity = nativeWindowActivity(s.window)
	}
	if activity == windowForeground {
		return
	}
	name := repoName(op.path)
	if op.kind == "" {
		op.kind = noticeOperation
	}
	if op.kind == noticeOperation {
		t := s.tabOf(a)
		if t == nil {
			return
		}
		op.path, name = t.path(), t.title()
	}
	notice := desktopNotice{id: op.kind + ":" + op.path, group: op.kind + ":" + op.path, body: name}
	place := noticePlaceRepository
	_, partial := repository.AsPartialStage(op.err)
	switch {
	case op.err != nil && op.failure != "":
		notice.title, place = op.failure, noticePlaceLog
	case pausedOnConflict(op.err):
		notice.title, place = tr("Paused on a conflict"), noticePlaceChanges
	case op.err != nil && !partial:
		notice.title, place = tr("Git action failed"), noticePlaceLog
		if doing := workingDescription(op.message); doing != "" && !strings.Contains(doing, "://") {
			notice.body += " · " + doing
		}
	default:
		notice.title = op.message
		if notice.title == "" || strings.Contains(notice.title, "://") {
			notice.title = tr("Action finished")
		}
	}
	s.notices.places[notice.id] = place
	s.notices.show(notice)
}

// sendTestNotification shows one now, for the settings.
func (a *app) sendTestNotification() {
	if a.notices != nil {
		a.notices.show(desktopNotice{id: noticeTest, title: appName, body: tr("Notifications work. Click one to go to what it is about.")})
	}
}

// clickedBeforeWindow is a notification that started the app with its click,
// until the window can follow it.
var clickedBeforeWindow string

// onNotificationClick is called by the system, also for a notification of an
// earlier run.
func onNotificationClick(id string) {
	if appShell == nil {
		clickedBeforeWindow = id
		return
	}
	showMainWindow()
	appShell.request(func() { appShell.openNotification(id) })
}

// openClickedNotification follows the click that started the app.
func (s *shell) openClickedNotification() {
	if id := clickedBeforeWindow; id != "" {
		clickedBeforeWindow = ""
		s.request(func() { s.openNotification(id) })
	}
}

// openNotification goes to what a notification is about.
func (s *shell) openNotification(id string) {
	kind, about, _ := strings.Cut(id, ":")
	switch kind {
	case noticeOperation:
		s.openNotifiedRepository(about, s.notices.places[id])
	case noticeClone:
		if s.notices.places[id] != noticePlaceLog {
			s.openNotifiedRepository(about, noticePlaceRepository)
			return
		}
		// The form it was started from says why it failed.
		for _, t := range s.tabs {
			if t.app != nil && t.app.cloneOpen && t.app.cloneError != "" {
				s.activateTab(t)
				return
			}
		}
	case noticeTerminal:
		s.goToTerminal(about)
	case noticeReview, noticeChecks:
		s.openNotifiedRequest(about)
	case noticeInbox:
		if a := s.activeApp(); a != nil && !a.modalOpen() {
			a.openRequestInbox()
		}
	}
}

// openNotifiedRepository shows a repository, opening it again if its tab has
// been closed. Its command log is gone then, and what the log had with it.
func (s *shell) openNotifiedRepository(path string, place noticePlace) {
	if path == "" {
		return
	}
	t := s.tabForPath(path, nil)
	if t == nil {
		s.openTabWithPolicy(path, openAllowPlainEditor)
		return
	}
	s.activateTab(t)
	if a := t.app; a.state == stateReady && !a.modalOpen() {
		switch place {
		case noticePlaceLog:
			a.openGitCommandLog()
		case noticePlaceChanges:
			a.setWorkspaceTab(sectionChanges)
		}
	}
}

// openWebAddress opens the browser before a page has been drawn, which gives
// the app its own way. It is a seam for tests.
var openWebAddress = func(address string) { _ = mygo.Shell.OpenExternal(address) }

// openNotifiedRequest shows a request in its repository's tab, or in the
// browser when the repository is not on this computer.
func (s *shell) openNotifiedRequest(address string) {
	a := s.activeApp()
	if a == nil || !(strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://")) || !ui.SafeToOpen(address) {
		return
	}
	browse := func() {
		if a.openExternalURL != nil {
			a.openExternalURL(address)
		} else {
			openWebAddress(address)
		}
	}
	item, known := s.notices.requests[address]
	project := projectKey(forge.RequestProjectURL(address))
	if !known || project == "" {
		browse()
		return
	}
	var folders []string
	for _, t := range s.tabs {
		if t.repository() && !strings.Contains(t.path(), "://") {
			folders = append(folders, t.path())
		}
	}
	folders = append(folders, a.inboxLocalFolders()...)
	ctx := s.notices.ctx
	go func() {
		defer recoverBackgroundLog()
		folder := readLocalProjects(ctx, folders)[project]
		if ctx.Err() != nil {
			return
		}
		s.update(func() {
			if folder == "" {
				browse()
				return
			}
			s.openRequestTab(folder, item.ChangeRequest)
		})
	}()
}
