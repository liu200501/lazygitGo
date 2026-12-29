package app

import (
	"errors"
	"os"
	"testing"
	"time"
)

// What was shown is taken back once the user is in the window, so that a dock
// stops counting it on the icon.
func TestNotificationsAreTakenBackInTheWindow(t *testing.T) {
	type timer struct {
		after time.Duration
		run   func()
	}
	var timers []timer
	original := scheduleNoticeClear
	scheduleNoticeClear = func(after time.Duration, run func()) { timers = append(timers, timer{after, run}) }
	counted := noticesCountOnIcon
	noticesCountOnIcon = true
	t.Cleanup(func() { scheduleNoticeClear, noticesCountOnIcon = original, counted })
	s, _, updated, notifier := noticeShell(t)
	show := func(id string) {
		t.Helper()
		s.notices.show(desktopNotice{id: id, title: id})
		settleNotices(t, s, updated)
	}
	// fire ends the only wait there is, which should be of after.
	fire := func(after time.Duration) {
		t.Helper()
		if len(timers) != 1 || timers[0].after != after {
			t.Fatalf("waits are %v, want one of %v", timers, after)
		}
		run := timers[0].run
		timers = nil
		run()
		updated.flushPending()
	}
	cleared := func(want int) {
		t.Helper()
		if notifier.cleared != want {
			t.Fatalf("taken back %d times, want %d", notifier.cleared, want)
		}
	}

	// Nothing was shown: nothing to take back.
	s.setWindowActivity(windowForeground)
	s.setWindowActivity(windowBackground)
	if len(timers) != 0 {
		t.Fatal("a wait began with no notification shown")
	}

	// In the background they stay, until the user comes.
	show("a")
	show("b")
	if len(timers) != 0 {
		t.Fatal("notifications go while the user is elsewhere")
	}
	s.setWindowActivity(windowForeground)
	fire(noticeSeenAfter)
	cleared(1)

	// One shown while the window is in front stays for a while.
	show("c")
	fire(noticeStaysFor)
	cleared(2)

	// Gone again before the wait is over: they stay for the next time.
	show("d")
	s.setWindowActivity(windowBackground)
	fire(noticeStaysFor)
	cleared(2)
	s.setWindowActivity(windowForeground)
	fire(noticeSeenAfter)
	cleared(3)

	// Of two waits only the last counts.
	show("e")
	show("f")
	if len(timers) != 2 {
		t.Fatalf("%d waits, want 2", len(timers))
	}
	timers[0].run()
	updated.flushPending()
	cleared(3)
	timers = timers[1:]
	fire(noticeStaysFor)
	cleared(4)

	// One the system refused leaves nothing behind.
	notifier.err = errors.New("no")
	show("g")
	if len(timers) != 0 {
		t.Fatal("a wait began for a notification that was not shown")
	}
}

// The command log keeps what the system was given, in every repository, and
// clearing it there takes it back from the system.
func TestSystemNotificationsStayInTheLogUntilCleared(t *testing.T) {
	s, tt, updated, notifier := noticeShell(t)
	first := s.activeApp()
	frame := func() {
		redraw()
		tt.Frame()
		finishFrames(tt)
	}
	open := func(a *app) {
		t.Helper()
		a.openCommandLog()
		frame()
		if err := tt.Click(commandLogTabTitle(tt, "Notifications")); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	first.notify("success", "Fetched branches", "")
	frame()
	s.notices.show(desktopNotice{id: "a", title: "Claude is done", body: "project · token https://alice:private-token@example.test/repo"})
	settleNotices(t, s, updated)
	notifier.err = errors.New("no")
	s.notices.show(desktopNotice{id: "b", title: "Refused by the system"})
	settleNotices(t, s, updated)

	open(first)
	if got := commandLogTabTitle(tt, "Notifications"); got != "Notifications (2)" {
		t.Errorf("the tab says %q", got)
	}
	if !tt.HasText("Fetched branches") || !tt.HasText("Claude is done") || !tt.HasExactText("System notification") ||
		tt.HasText("Refused by the system") || tt.HasText("private-token") {
		t.Fatalf("the log shows %q", tt.Texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "system-notifications-in-log", tt)
	}
	first.closeCommandLog()

	// Another repository's log has it as well.
	second := readyShellTab(s, nativePath("/work/second"))
	s.activateTab(second)
	frame()
	open(second.app)
	if !tt.HasText("Claude is done") || tt.HasText("Fetched branches") {
		t.Fatalf("the other repository's log shows %q", tt.Texts())
	}
	if err := tt.Click("Clear notifications"); err != nil {
		t.Fatal(err)
	}
	frame()
	if notifier.cleared != 1 || s.notices.left || tt.HasText("Claude is done") || !tt.HasText("No notifications yet.") {
		t.Fatalf("taken back %d times, shows %q", notifier.cleared, tt.Texts())
	}
	if records := first.notificationRecords(); len(records) != 1 || records[0].title != "Fetched branches" {
		t.Fatalf("the first repository's own notifications are %v", records)
	}
}
