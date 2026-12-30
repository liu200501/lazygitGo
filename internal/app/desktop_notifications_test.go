package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// fakeNotifier keeps what it was given in place of the system.
type fakeNotifier struct {
	mu      sync.Mutex
	missing bool
	err     error
	shown   []desktopNotice
	// hold keeps Show waiting, as the system's question does.
	hold chan struct{}
	// cleared counts the times they were taken back.
	cleared int
}

func (n *fakeNotifier) Clear() { n.cleared++ }

func (n *fakeNotifier) Supported() bool { return !n.missing }

func (n *fakeNotifier) Show(ctx context.Context, notice desktopNotice) error {
	if n.hold != nil {
		select {
		case <-n.hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.shown = append(n.shown, notice)
	return n.err
}

// take returns the titles and bodies shown since the last call, sorted.
func (n *fakeNotifier) take() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var lines []string
	for _, notice := range n.shown {
		lines = append(lines, notice.title+" | "+notice.body)
	}
	n.shown = nil
	slices.Sort(lines)
	return lines
}

// noticeShell is a window in the background with a repository open.
func noticeShell(t *testing.T) (*shell, *ui.Tester, *updates, *fakeNotifier) {
	t.Helper()
	s, tt, updated := newShellTester(t, repository.Snapshot{Branch: "main"})
	notifier := &fakeNotifier{}
	s.notices.notifier = notifier
	t.Cleanup(s.notices.close)
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))
	s.windowActivity = windowBackground
	return s, tt, updated, notifier
}

// settle runs updates until ready.
func settle(t *testing.T, updated *updates, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for updated.flushPending(); !ready(); updated.flushPending() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func settleNotices(t *testing.T, s *shell, updated *updates) {
	t.Helper()
	settle(t, updated, "the notifications", func() bool { return s.notices.waiting == 0 })
}

func TestLongOperationsNotify(t *testing.T) {
	s, _, updated, notifier := noticeShell(t)
	a := s.activeApp()
	long := longOperation + time.Second
	for _, test := range []struct {
		name  string
		setup func()
		op    finishedOperation
		want  string
	}{
		{"finished", nil, finishedOperation{message: "Pushed the branch", took: long}, "Pushed the branch | project"},
		{"no name", nil, finishedOperation{took: long}, "Action finished | project"},
		{"failed", nil, finishedOperation{message: "Pushed the branch", took: long, err: errors.New("fatal: https://me:secret@example.com/x.git refused")}, "Git action failed | project · Pushing the branch"},
		{"conflict", nil, finishedOperation{message: "Pulled the latest changes", took: long, err: errors.New("CONFLICT (content): x")}, "Paused on a conflict | project"},
		{"own command", nil, finishedOperation{took: long, err: errCommandFailed, failure: "Command failed"}, "Command failed | project"},
		{"address in the message", nil, finishedOperation{message: "Added https://me:secret@example.com/x.git", took: long}, "Action finished | project"},
		{"clone", nil, finishedOperation{kind: noticeClone, path: "/work/new", message: "Clone finished", took: long}, "Clone finished | new"},
		{"clone failed", nil, finishedOperation{kind: noticeClone, path: "/work/new", failure: "Clone failed", took: long, err: errors.New("fatal: token=abc")}, "Clone failed | new"},
		{"short", nil, finishedOperation{message: "Pushed the branch", took: longOperation - time.Millisecond}, ""},
		{"window in front", func() { s.windowActivity = windowForeground }, finishedOperation{took: long}, ""},
		{"window in the tray", func() { s.windowActivity = windowHidden }, finishedOperation{took: long}, "Action finished | project"},
		{"operations off", func() { a.settings.NotifyOperationsOff = true }, finishedOperation{took: long}, ""},
		{"all off", func() { a.settings.DesktopNotificationsOff = true }, finishedOperation{took: long}, ""},
		{"not supported", func() { notifier.missing = true }, finishedOperation{took: long}, ""},
	} {
		s.windowActivity, notifier.missing = windowBackground, false
		a.settings.NotifyOperationsOff, a.settings.DesktopNotificationsOff = false, false
		if test.setup != nil {
			test.setup()
		}
		s.operationFinished(a, test.op)
		settleNotices(t, s, updated)
		if got := strings.Join(notifier.take(), "\n"); got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

func TestNoticeText(t *testing.T) {
	for text, want := range map[string]string{
		"a\n\tb\x07":                       "a b",
		"safe\u202egnp.exe":                "safegnp.exe",
		"at https://me:secret@example.com": "at https://",
	} {
		if got := noticeText(text); !strings.HasPrefix(got, want) || strings.Contains(got, "secret") {
			t.Errorf("%q became %q", text, got)
		}
	}
	if got := []rune(noticeText(strings.Repeat("長", 500))); len(got) != noticeTextLimit {
		t.Errorf("%d characters", len(got))
	}
}

func TestDeniedNotificationsAreExplained(t *testing.T) {
	s, tt, updated, notifier := noticeShell(t)
	a := s.activeApp()
	a.openSettings()
	for _, option := range settingsSearchMatches("send test notification", false) {
		a.chooseSettingsSearchResult(option)
	}
	for range 3 {
		redraw()
		tt.Frame()
	}
	hostedShot(t, "notification-settings", tt)
	see := func(text string, want bool) {
		t.Helper()
		redraw()
		tt.Frame()
		if tt.HasText(text) != want {
			t.Errorf("%q shown: %v", text, !want)
		}
	}
	notifier.hold = make(chan struct{})
	notifier.err = fmt.Errorf("show: %w", mygo.ErrNotificationsDenied)
	if err := tt.Click("Send a test notification"); err != nil {
		t.Fatal(err)
	}
	see("Waiting for the system. It may ask you whether to allow notifications.", true)
	close(notifier.hold)
	settleNotices(t, s, updated)
	const denied = "The system does not allow notifications from lazygitGo. Allow them in the system's notification settings, then send a test."
	see(denied, true)
	hostedShot(t, "notification-settings-denied", tt)
	notifier.err = nil
	if err := tt.Click("Send a test notification"); err != nil {
		t.Fatal(err)
	}
	settleNotices(t, s, updated)
	see(denied, false)
	see("Sent. If you do not see it, check the system's notification settings and its Focus or Do Not Disturb.", true)
	notifier.missing = true
	see("Notifications cannot be shown here. On macOS they need the installed app.", true)
}

// All of it starts on, also for a file from before, and what was turned off
// stays off.
func TestNotificationSettingsDefaults(t *testing.T) {
	read := func(text string) []bool {
		t.Helper()
		settings := defaultSettings()
		if text != "" {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			settings = loadAppSettings(dir)
			if settings.FontSize != 17 {
				t.Fatal("the file was not read")
			}
			if err := saveAppSettings(dir, normalizeSettings(settings)); err != nil {
				t.Fatal(err)
			}
			settings = loadAppSettings(dir)
		}
		settings = normalizeSettings(settings)
		return []bool{settings.DesktopNotificationsOff, settings.NotifyOperationsOff, settings.NotifyReviewsOff, settings.NotifyChecksOff, settings.KeepAwakeOff}
	}
	for text, want := range map[string][]bool{
		"":                {false, false, false, false, false},
		`{"fontSize":17}`: {false, false, false, false, false},
		`{"fontSize":17,"desktopNotificationsOff":true,"notifyChecksOff":true,"keepAwakeOff":true}`: {true, false, false, true, true},
	} {
		if got := read(text); !slices.Equal(got, want) {
			t.Errorf("%q: off is %v, want %v", text, got, want)
		}
	}
}

func TestClosingTheWindowGivesUpNotifications(t *testing.T) {
	s, _, updated, notifier := noticeShell(t)
	notifier.hold = make(chan struct{})
	for range maxNoticesWaiting + 5 {
		s.notices.show(desktopNotice{id: "x", title: "x"})
	}
	if s.notices.waiting != maxNoticesWaiting {
		t.Fatalf("%d wait", s.notices.waiting)
	}
	s.notices.close()
	settleNotices(t, s, updated)
	s.notices.show(desktopNotice{id: "x", title: "x"})
	if s.notices.waiting != 0 || len(notifier.take()) != 0 {
		t.Fatal("shown after the window closed")
	}
}

func clickNotice(s *shell, tt *ui.Tester, id string) {
	s.request(func() { s.openNotification(id) })
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
}

func TestNotificationClickGoesToTheRepository(t *testing.T) {
	s, tt, updated, _ := noticeShell(t)
	first := s.activeTab()
	id := noticeOperation + ":" + first.path()
	s.showHome()
	clickNotice(s, tt, id)
	if s.activeTab() != first || first.app.commandLogOpen {
		t.Fatal("the click did not show the repository alone")
	}
	// One that failed shows the log as well.
	s.showHome()
	s.operationFinished(first.app, finishedOperation{took: time.Minute, err: errors.New("refused")})
	settleNotices(t, s, updated)
	clickNotice(s, tt, id)
	if s.activeTab() != first || !first.app.commandLogOpen {
		t.Fatal("the click did not show the log of the failure")
	}
	first.app.commandLogOpen = false
	// A closed tab opens again, without a log that is gone.
	path := first.path()
	s.closeTabConfirmed(first)
	settle(t, updated, "the tab to close", func() bool { return s.indexOf(first) < 0 })
	clickNotice(s, tt, id)
	again := s.activeTab()
	settle(t, updated, "the repository", func() bool { return again.app.state == stateReady })
	if again == first || again.path() != path || again.app.commandLogOpen {
		t.Fatalf("the click opened %q", again.path())
	}
	// Nonsense and unknown kinds do nothing.
	tabs := len(s.tabs)
	for _, odd := range []string{"", "operation:", "nope:x", "review:file:///etc/passwd", "checks:javascript:alert(1)"} {
		clickNotice(s, tt, odd)
	}
	if len(s.tabs) != tabs || s.activeTab() != again {
		t.Fatal("a strange notification led somewhere")
	}
}

func TestNotificationClickGoesToTheRequest(t *testing.T) {
	s, tt, updated, _ := noticeShell(t)
	folder := cleanRepoPath(t.TempDir())
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:octo/rocket.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	var browsed []string
	for _, tab := range s.tabs {
		tab.app.openExternalURL = func(address string) { browsed = append(browsed, address) }
	}
	s.activeApp().recentRepositories = []recentRepository{{Path: folder}}
	for _, item := range slices.Concat(inboxFixtures()[forge.InboxReview]) {
		s.requestNotice(noticeReview, "Review requested", item, "")
	}
	elsewhere := "https://github.com/team/website/pull/12"
	clickNotice(s, tt, noticeReview+":"+elsewhere)
	settle(t, updated, "the browser", func() bool { return len(browsed) == 1 })
	// Of an earlier run, so nothing is known of it but its address.
	earlier := "https://github.com/octo/rocket/pull/99"
	clickNotice(s, tt, noticeChecks+":"+earlier)
	if !slices.Equal(browsed, []string{elsewhere, earlier}) {
		t.Fatalf("the browser got %q", browsed)
	}
	clickNotice(s, tt, noticeReview+":https://github.com/octo/rocket/pull/7")
	settle(t, updated, "the repository's tab", func() bool { return filepath.Clean(s.activeTab().path()) == folder })
	if len(browsed) != 2 {
		t.Fatalf("the browser got %q", browsed)
	}
}

func TestClickThatStartsTheAppWaitsForTheWindow(t *testing.T) {
	was := appShell
	appShell = nil
	t.Cleanup(func() { appShell, clickedBeforeWindow = was, "" })
	s, tt, _, _ := noticeShell(t)
	repository := s.activeTab()
	s.showHome()
	onNotificationClick(noticeOperation + ":" + repository.path())
	s.openClickedNotification()
	redraw()
	tt.Frame()
	if s.activeTab() != repository || clickedBeforeWindow != "" {
		t.Fatal("the click was lost")
	}
}
