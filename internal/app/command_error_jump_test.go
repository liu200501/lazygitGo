package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestClickingStatusErrorOpensAndScrollsToFailedCommand(t *testing.T) {
	h := menuTestApp(t)
	h.app.attachRepositoryCommandLog(&repository.CommandLog{})
	const command = "git push origin main:refs/heads/main --force-with-lease"
	h.app.beginRepositoryAction("", func(context.Context, repository.Session) error {
		done := h.app.commandLog.Begin(command)
		done("example diagnostic output", false)
		return errors.New("fatal: push failed for this test")
	}, nil)
	h.waitFor(t, "the action's failed status", func() bool {
		return h.app.actionError != "" && !h.app.actionBusy
	})
	var expectedID uint64
	for _, entry := range h.app.commandLog.Entries() {
		if entry.Command == command {
			expectedID = entry.ID()
		}
	}
	if expectedID == 0 {
		t.Fatal("the failed command has no stable identity")
	}
	if h.app.actionFailure == nil || h.app.actionFailure.id != expectedID || h.app.actionFailure.log != h.app.commandLog {
		t.Fatalf("failure is not linked to its exact log record: expected=%d target=%+v", expectedID, h.app.actionFailure)
	}
	target := *h.app.actionFailure
	for range 35 { // Close this region only via Scrolling.
		done := h.app.commandLog.Begin(fmt.Sprintf("git status %d", len(h.app.commandLog.Entries())))
		done("", false)
	}
	h.refresh()
	if err := h.tester.Click(statusErrorLine(h.app.actionError)); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.commandLogOpen {
		t.Fatal("clicking the error text did not open the command log")
	}
	if !h.tester.HasText("$ " + command) {
		t.Fatalf("targeted failed command is not visible after navigation: %q", h.texts())
	}
	// Clicking the error shows the failed commands alone: the newer successful
	// ones are filtered out, so the failed one is in view without scrolling.
	if h.app.commandLogStatus != commandLogStatusFailed {
		t.Fatalf("the log is not filtered to failures: %q", h.app.commandLogStatus)
	}
	if h.tester.HasText("git status 1") {
		t.Fatalf("a succeeded command is still listed: %q", h.texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "status-error-command-log", h.tester)
	}

	// A new command cannot inherit the failed entry's identity after clearing.
	h.app.commandLog.Clear()
	h.app.commandLog.Begin("git status")("", false)
	h.app.openFailedCommand(&target)
	h.refresh()
	if h.app.commandLogReveal != nil || h.tester.HasText("$ "+command) {
		t.Fatal("an evicted or reused command ID selected a different row")
	}
}

// The failed command can be far below the first page of the log, behind a
// hundred newer refresh commands, as it is after a long session.
func TestClickingStatusErrorFindsAFailedCommandFarBelowTheFirstPage(t *testing.T) {
	h := menuTestApp(t)
	h.app.attachRepositoryCommandLog(&repository.CommandLog{})
	const command = "git clean -fd"
	h.app.beginRepositoryAction("", func(context.Context, repository.Session) error {
		done := h.app.commandLog.Begin(command)
		done("warning: could not open directory", false)
		return errors.New("clean: permission denied")
	}, nil)
	h.waitFor(t, "the action's failed status", func() bool { return h.app.actionError != "" && !h.app.actionBusy })
	for range 180 {
		done := h.app.commandLog.Begin(fmt.Sprintf("git status %d", len(h.app.commandLog.Entries())))
		done("", false)
	}
	h.refresh()
	if err := h.tester.Click(statusErrorLine(h.app.actionError)); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		h.refresh()
	}
	if !h.tester.HasText("$ " + command) {
		t.Fatalf("the failed command is not visible: %q", h.texts())
	}
}
