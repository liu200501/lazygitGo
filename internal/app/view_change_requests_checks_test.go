package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

type checksSession struct {
	fakeSession
	mu     sync.Mutex
	posts  []string
	noLogs bool
	log    string
}

func (*checksSession) PullRequestTool(context.Context) (string, error) { return "gh", nil }

func (s *checksSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	all := strings.Join(args, " ")
	const run = "https://github.com/octo/project/actions/runs/7/job/"
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case strings.Contains(all, "/rerun"):
		s.posts = append(s.posts, args[len(args)-1])
		return "", nil
	case strings.HasPrefix(all, "pr list"):
		return `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://github.com/octo/project/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}]`, nil
	case strings.Contains(all, "/logs"):
		if s.noLogs {
			return "", errors.New("gh: Not Found (HTTP 404)")
		}
		return s.log, nil
	case strings.Contains(all, "check-runs"):
		return `{"check_runs":[
			{"name":"lint","status":"completed","conclusion":"success","html_url":"` + run + `71","app":{"name":"GitHub Actions","slug":"github-actions"}},
			{"name":"unit tests","status":"completed","conclusion":"failure","html_url":"` + run + `70","app":{"name":"GitHub Actions","slug":"github-actions"}},
			{"name":"coverage","status":"completed","conclusion":"failure","html_url":"https://ci.example.com/9","app":{"name":"Other CI","slug":"other"}}]}`, nil
	case len(args) > 1 && args[1] == "repos/{owner}/{repo}/pulls/42":
		return `{"body":"Details","mergeable_state":"clean","head":{"sha":"abcdef"}}`, nil
	}
	return `[]`, nil
}

func (s *checksSession) posted() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.posts...)
}

func openChecks(t *testing.T, session *checksSession, mayRerun bool) *harness {
	t.Helper()
	h := menuTestApp(t)
	session.fakeSession = fakeSession{snapshot: repository.Snapshot{Branch: "feature"}}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the checks", func() bool {
		return h.app.changeRequests.detail != nil && !h.app.changeRequests.standingPending
	})
	if len(h.app.changeRequests.detail.Checks) != 3 {
		t.Fatalf("checks = %+v", h.app.changeRequests.detail.Checks)
	}
	h.app.changeRequests.standing = &forge.Standing{CanRerun: mayRerun}
	h.app.changeRequests.tab = 3
	h.refresh()
	return h
}

func TestCheckLogOpensAtTheFirstError(t *testing.T) {
	session := &checksSession{log: strings.Repeat("2026-12-24T03:29:27.3037890Z step output\n", 200) +
		"2026-12-24T03:29:28.3Z ##[error]Tests failed\n" + strings.Repeat("2026-12-24T03:29:29.3Z cleaning up\n", 60) + "2026-12-24T03:29:30.3Z ##[error]Exit code 1\n"}
	h := openChecks(t, session, false)
	if h.tester.HasText("Re-run failed") {
		t.Error("a reader without write access is offered a re-run")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "checks-readonly", h.tester)
	}
	if err := h.tester.Click("unit tests"); err != nil {
		t.Fatal(err)
	}
	st := &h.app.changeRequests.checkLog
	h.waitFor(t, "the log", func() bool { return st.view != nil })
	h.refresh()
	if len(st.log.Errors) != 2 || st.log.Errors[0] != 200 || !h.tester.HasText("Error 1 of 2") {
		t.Fatalf("errors = %v; %q", st.log.Errors, h.texts())
	}
	if first, _ := editorSelectedLines(st.view); first != 201 {
		t.Errorf("the log opens at line %d", first)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "check-log", h.tester)
	}
	if err := h.tester.Click("Next error"); err != nil {
		t.Fatal(err)
	}
	if first, _ := editorSelectedLines(st.view); first != 262 {
		t.Errorf("the next error is at line %d", first)
	}
	if err := h.tester.Click("Copy the log"); err != nil {
		t.Fatal(err)
	}
	if clip := h.tester.Clipboard(); !strings.Contains(clip, "Error: Tests failed") || strings.Contains(clip, "2026-12-24") {
		t.Errorf("copied %q", shorten(clip, 80))
	}
	if err := h.tester.Click("Find in the log"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for range 2 {
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
	}
	if st.open {
		t.Error("Escape does not close the log")
	}
}

func TestMissingCheckLogLeadsToTheBrowser(t *testing.T) {
	session := &checksSession{noLogs: true}
	h := openChecks(t, session, true)
	var opened string
	h.app.openExternalURL = func(address string) { opened = address }
	h.app.openCheckLog(h.app.changeRequests.detail.Checks[1])
	h.waitFor(t, "the answer", func() bool { return h.app.changeRequests.checkLog.problem != "" })
	h.refresh()
	if !h.tester.HasText("The server has no log of this check. It may have been deleted, or not be written yet.") || h.tester.HasText("Git action failed") {
		t.Fatalf("a missing log shows %q", h.texts())
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "check-log-missing", h.tester)
	}
	if err := h.tester.Click("Open check in browser"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(opened, "https://") {
		t.Errorf("the browser opened %q", opened)
	}
}

func TestRerunFailedChecksAsksFirst(t *testing.T) {
	pauses := rerunRereadPauses
	rerunRereadPauses = []time.Duration{time.Millisecond}
	t.Cleanup(func() { rerunRereadPauses = pauses })
	session := &checksSession{}
	h := openChecks(t, session, true)
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "checks", h.tester)
	}
	if err := h.tester.Click("Re-run failed"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if len(session.posted()) != 0 || h.app.confirm == nil {
		t.Fatalf("no question before the re-run; sent %q", session.posted())
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "checks-confirm", h.tester)
	}
	if err := h.tester.Click("Re-run"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the re-run", func() bool { return len(session.posted()) == 1 && !h.app.changeRequests.rerunBusy })
	if got := session.posted()[0]; got != "repos/{owner}/{repo}/actions/runs/7/rerun-failed-jobs" {
		t.Errorf("sent %q", got)
	}
	h.refresh()
	if !h.tester.HasText("The checks are running again") {
		t.Errorf("nothing says the checks run again: %q", h.texts())
	}
}

func TestQueuedAgainMarksWhatWasStarted(t *testing.T) {
	const all = forge.CheckLog | forge.CheckRerun | forge.CheckRerunFailed | forge.CheckRerunAll
	checks := []forge.Check{
		{Name: "a", Status: "completed", Conclusion: "failure", Run: "1", Job: "1", Actions: all},
		{Name: "b", Status: "completed", Conclusion: "success", Run: "1", Job: "2", Actions: all},
		{Name: "c", Status: "completed", Conclusion: "failure"},
	}
	for action, want := range map[forge.CheckActions]string{forge.CheckRerunFailed: "a", forge.CheckRerunAll: "ab"} {
		got := ""
		for _, check := range queuedAgain(checks, checks, action) {
			if check.Status == "queued" && check.Actions == 0 {
				got += check.Name
			}
		}
		if got != want {
			t.Errorf("action %d queued %q, want %q", action, got, want)
		}
	}
	if checks[0].Status != "completed" {
		t.Error("the checks held were changed")
	}
}
