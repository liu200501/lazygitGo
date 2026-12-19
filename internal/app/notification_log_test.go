package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestNotificationLogIsScopedToWorkspaceAndCopiesFullError(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	s.activateTab(first)
	frame := func() {
		redraw()
		tt.Frame()
		finishFrames(tt)
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	frame()
	description := strings.Repeat("Connection attempt failed. ", 16) +
		"Verify the host key at https://alice:private-token@example.test/repo."
	first.app.notify("error", "Connection failed", description)
	frame()
	if !tt.HasText("Connection failed") || len(first.app.activeToasts) != 1 {
		t.Fatal("the notification was not displayed in the originating tab")
	}

	click("second")
	if s.activeTab() != second || tt.HasText("Connection failed") || len(first.app.activeToasts) != 0 {
		t.Fatal("the previous tab's notification stayed on screen")
	}
	second.app.notify("success", "Fetched branches", "")
	frame()
	tt.Advance(5 * time.Second)
	if tt.HasText("Fetched branches") {
		t.Fatal("the normal notification timeout stopped working")
	}

	second.app.openCommandLog()
	frame()
	tabLabel := commandLogTabTitle(tt, "Notifications")
	click(tabLabel)
	if tab, found := tt.AccessByRole(ui.RoleTab, tabLabel); !found || !tab.Selected {
		t.Fatal("Notifications did not become the selected tab")
	}
	if tt.HasText("Connection failed") || !tt.HasText("Fetched branches") || tabLabel != "Notifications (1)" {
		t.Fatalf("the second workspace's history or count is incorrect: %q", tt.Texts())
	}
	if tt.HasText("Clear log") || tt.HasText("Search commands") {
		t.Fatal("command-specific controls are displayed in the notifications tab")
	}
	click("Copy notifications")
	if copy := tt.Clipboard(); !strings.Contains(copy, "second · Fetched branches") ||
		strings.Contains(copy, "Connection failed") {
		t.Fatalf("copy all included notifications from another workspace: %q", copy)
	}

	click("Done")
	click("first")
	first.app.openCommandLog()
	frame()
	click(commandLogTabTitle(tt, "Notifications"))
	if !tt.HasText("Connection failed") || tt.HasText("Fetched branches") {
		t.Fatalf("the first workspace's dismissed notification did not stay in its own history: %q", tt.Texts())
	}
	click("Search notifications")
	tt.Type("host key")
	frame()
	if tt.HasText("Fetched branches") || !tt.HasText("Connection failed") {
		t.Fatalf("search did not match the full notification text: %q", tt.Texts())
	}
	click("Copy notification")
	copy := tt.Clipboard()
	if !strings.Contains(copy, "Verify the host key") || !strings.Contains(copy, "[redacted]") ||
		strings.Contains(copy, "private-token") || strings.Contains(copy, "Fetched branches") {
		t.Fatalf("single copy lost details or exposed credentials: %q", copy)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "command-log-notifications", tt)
	}
	requireClean(t, tt)
}

func TestSwitchingCommandLogTabsDismissesExistingNotifications(t *testing.T) {
	h := menuTestApp(t)
	h.app.openCommandLog()
	h.refresh()
	h.app.notifyToast(appToast{title: "Still looking up refs", timeout: -1})
	h.refresh()
	if !h.tester.HasText("Still looking up refs") {
		t.Fatal("the progress notification was never shown")
	}
	if err := h.tester.Click(commandLogTabTitle(h.tester, "Shortcuts")); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.commandLogKeys || h.tester.HasText("Still looking up refs") {
		t.Fatal("switching the command log tab did not dismiss the notification")
	}
	if len(h.app.notificationRecords()) != 1 {
		t.Fatal("dismissing a notification discarded its history")
	}
}

func TestSwitchingEditorTabsDismissesExistingNotifications(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"one.txt": "one", "two.txt": "two"})
	openRealCodeDocument(t, h, "one.txt")
	openRealCodeDocument(t, h, "two.txt")
	h.app.notifyToast(appToast{title: "Editor notification", timeout: -1})
	h.refresh()
	if !h.tester.HasText("Editor notification") {
		t.Fatal("the notification was never shown")
	}
	if err := h.tester.Click("Editor tab one.txt"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.code.active != "one.txt" || h.tester.HasText("Editor notification") {
		t.Fatal("switching files did not dismiss the previous tab's notification")
	}
}

func TestNotificationHistoryKeepsMostRecentRecords(t *testing.T) {
	var history notificationHistory
	for i := range notificationHistoryLimit + 2 {
		history.record(time.Unix(int64(i), 0), "", appToast{title: fmt.Sprint(i)}, 0)
	}
	if len(history.records) != notificationHistoryLimit || history.records[0].title != "2" {
		t.Fatal("the history did not retain the most recent notifications")
	}
}
