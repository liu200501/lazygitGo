package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangeRequestFailureUsesNotificationAndRefresh(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "glab",
		err:         errors.New("glab: not logged in"),
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request failure", func() bool {
		return h.app.changeRequests.loaded && h.app.changeRequests.err != ""
	})
	h.refresh()

	const guidance = "Check your Git setup, then click Refresh to try again."
	if !h.tester.HasText("Git action failed") || !h.tester.HasText("glab: not logged in") {
		t.Fatalf("failure did not produce an error notification: %q", h.texts())
	}
	if !h.tester.HasText("Sign in to view pull requests") || !h.tester.HasText(guidance) || h.tester.HasText("Retry") {
		t.Fatalf("error pane did not explain the sign-in problem: %q", h.texts())
	}
	if _, ok := h.tester.Find("Git setup"); !ok {
		t.Fatalf("error pane has no host configuration action: %q", h.texts())
	}

	before := len(session.recorded())
	session.err = nil
	session.output = `[{"iid":7,"title":"Ready","state":"opened","web_url":"https://gitlab.example.com/group/project/-/merge_requests/7","source_branch":"feature","target_branch":"main"}]`
	if err := h.tester.Click("Refresh pull requests"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the refreshed pull request list", func() bool {
		return h.app.changeRequests.err == "" && len(h.app.changeRequests.items) == 1
	})
	if len(session.recorded()) <= before {
		t.Fatal("Refresh did not retry the host request")
	}
}

func TestEmptyGitHubPullRequestListKeepsToolbarLinks(t *testing.T) {
	h := menuTestApp(t)
	snapshot := repository.Snapshot{
		Branch: "feature",
		Remotes: []repository.Remote{
			{Name: "backup", URLs: []string{"https://github.com/octo/backup.git"}},
			{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}},
		},
	}
	h.app.snapshot = snapshot
	h.app.session = &changeRequestListSession{fakeSession: fakeSession{snapshot: snapshot}, tool: "gh", output: `[]`}
	h.app.state = stateReady
	var opened string
	h.app.openExternalURL = func(address string) { opened = address }
	// The sidebar names its page the same as the button.
	h.app.setSectionVisible(sectionIssues, false)
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the empty pull request list", func() bool { return h.app.changeRequests.loaded })
	h.refresh()
	if !h.tester.HasText("No open pull requests") || !h.tester.HasText("github.com/octo/project") {
		t.Fatalf("expected the empty state, got %q", h.texts())
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "pr-empty", h.tester)
	}
	if err := h.tester.Click("Issues"); err != nil {
		t.Fatal(err)
	}
	if want := "https://github.com/octo/project/issues"; opened != want {
		t.Errorf("Issues opened %q, want %q", opened, want)
	}
	// A token that only reads gets the form as well, which says so and leads to
	// the server's page.
	h.app.changeRequests.readOnly = forge.HintGitHubReadOnly
	h.refresh()
	if err := h.tester.Click("New pull request"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.newRequest.open {
		t.Fatal("New pull request did not open the form")
	}
	if err := h.tester.Click("Open on the web"); err != nil {
		t.Fatal(err)
	}
	if want := "https://github.com/octo/project/compare"; opened != want {
		t.Errorf("the form's page is %q, want %q", opened, want)
	}
	h.app.newRequest.open = false
	h.refresh()
	h.app.changeRequests.search = "no matches"
	h.app.chooseChangeRequestFilter()
	h.waitFor(t, "the filtered result", func() bool { return !h.app.changeRequests.loading })
	if !h.tester.HasText("No matching pull requests") {
		t.Fatalf("expected the filtered empty state, got %q", h.texts())
	}
}

func TestHostingChangeCancelsInFlightPullRequests(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		name := "switch project"
		if disabled {
			name = "turn hosting off"
		}
		t.Run(name, func(t *testing.T) {
			h := menuTestApp(t)
			h.app.sshSecretBackend = &fakeSSHKeychain{}
			session := &pendingHostingListSession{
				started: make(chan context.Context, 1), release: make(chan struct{}), responding: make(chan struct{}),
			}
			t.Cleanup(func() { close(session.release) })
			h.app.session = session
			h.app.setWorkspaceTab(sectionPullRequests)
			var old context.Context
			select {
			case old = <-session.started:
			case <-time.After(5 * time.Second):
				t.Fatal("original list request did not start")
			}
			h.app.settings.HostingAccounts = []hostingAccount{{ID: "profile", Provider: hostingProviderGitHub, URL: "https://github.com"}}
			h.app.settings.HostingBindings = map[string]hostingBinding{
				h.app.remoteWebRepositoryKey(): {ProfileID: "profile", Project: "octo/new", Disabled: disabled},
			}
			h.app.reloadChangeRequestsAfterAccessChange()
			if old.Err() != context.Canceled || len(h.app.changeRequests.items) != 0 {
				t.Fatalf("configuration change left the old read active: %v, %+v", old.Err(), h.app.changeRequests.items)
			}
			// Let the old transport finish while the replacement load is active.
			session.release <- struct{}{}
			<-session.responding
			if disabled {
				h.updates.flushPending()
				h.refresh()
				if session.lists.Load() != 1 || !h.tester.HasText("Git hosting is turned off") {
					t.Fatalf("hosting off started a new read or showed the wrong state: %q", h.texts())
				}
				return
			}
			h.waitFor(t, "the new project’s list", func() bool { return h.app.changeRequests.loaded })
			if len(h.app.changeRequests.items) != 1 || h.app.changeRequests.items[0].Number != 2 || !h.tester.HasText("github.com/octo/new") {
				t.Fatalf("new project was not published: %q", h.texts())
			}
		})
	}
}

func TestBitbucketCloudPullRequestRendersReview(t *testing.T) {
	const list = "{repository}/pullrequests"
	const base = list + "/12"
	const pull = `{"id":12,"title":"Update the project","description":"Review description","state":"OPEN",
		"source":{"branch":{"name":"feature"},"commit":{"hash":"abcdef"}},"destination":{"branch":{"name":"main"}},
		"author":{"nickname":"author"},"reviewers":[{"nickname":"reviewer"}],
		"links":{"html":{"href":"https://bitbucket.org/team/project/pull-requests/12"}}}`
	assertBitbucketReviewRenders(t, repository.BitbucketCloudTool, map[string]string{
		list:               `{"values":[` + pull + `]}`,
		base:               pull,
		base + "/diffstat": `{"values":[{"status":"modified","new":{"path":"review.txt"},"lines_added":1,"lines_removed":1}]}`,
		base + "/diff":     bitbucketReviewDiff,
		base + "/commits":  `{"values":[{"hash":"abcdef","message":"Update review file","author":{"raw":"author"}}]}`,
		base + "/comments": `{"values":[{"id":1,"content":{"raw":"Review comment"},"user":{"nickname":"reviewer"}}]}`,
		base + "/statuses": `{"values":[{"state":"FAILED","key":"ci","name":"Project build","description":"Tests failed"}]}`,
	})
}

func TestBitbucketDataCenterPullRequestRendersReview(t *testing.T) {
	const list = "{repository}/pull-requests"
	const base = list + "/12"
	const pull = `{"id":12,"title":"Update the project","description":"Review description",
		"state":"OPEN","fromRef":{"displayId":"feature","latestCommit":"abcdef"},"toRef":{"displayId":"main"},
		"author":{"user":{"name":"author"}},"reviewers":[{"user":{"name":"reviewer"},"approved":true}],
		"links":{"self":[{"href":"https://bitbucket.example.com/projects/PROJ/repos/project/pull-requests/12"}]}}`
	assertBitbucketReviewRenders(t, repository.BitbucketServerTool, map[string]string{
		list:                                   `{"values":[` + pull + `]}`,
		base:                                   pull,
		base + "/merge":                        `{"canMerge":true}`,
		base + "/changes":                      `{"values":[{"type":"MODIFY","path":{"toString":"review.txt"}}]}`,
		base + ".diff":                         bitbucketReviewDiff,
		base + "/commits":                      `{"values":[{"id":"abcdef","message":"Update review file","author":{"name":"author"}}]}`,
		base + "/activities":                   `{"isLastPage":true,"values":[{"action":"COMMENTED","comment":{"id":1,"text":"Review comment","author":{"name":"reviewer"}}}]}`,
		"rest/build-status/1.0/commits/abcdef": `{"values":[{"state":"FAILED","key":"ci","name":"Project build","description":"Tests failed"}]}`,
	})
}

// Unticking the configuration switches Git hosting off for the repository: the
// list it had is dropped and nothing is read from whatever login gh or glab
// hold, until a configuration is applied again.
func TestPullRequestsAreNotLoadedWhenHostingIsSwitchedOff(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "glab",
		output:      `[{"iid":7,"title":"Ready","state":"opened","web_url":"https://gitlab.example.com/group/project/-/merge_requests/7","source_branch":"feature","target_branch":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request list", func() bool { return len(h.app.changeRequests.items) == 1 })

	key := h.app.remoteWebRepositoryKey()
	h.app.settings.HostingBindings = map[string]hostingBinding{hostingBindingKey(key): {Disabled: true}}
	before := len(session.recorded())
	h.app.pendingToasts = nil
	h.app.reloadChangeRequestsAfterAccessChange()
	// The notice is a notification with a way to the configuration modal, not
	// red text in the page.
	if len(h.app.pendingToasts) != 1 {
		t.Fatalf("toasts = %+v, want one error notification", h.app.pendingToasts)
	}
	toast := h.app.pendingToasts[0]
	if toast.kind != "error" || toast.title != "Git hosting is not applied" || toast.action != tr("Set up configuration") || toast.onAction == nil {
		t.Fatalf("notification = %+v, want an error with a Set up configuration action", toast)
	}
	toast.onAction()
	if !h.app.hostingAccess.open {
		t.Fatal("the notification's action did not open the Git hosting modal")
	}
	h.app.closeGitReady()
	h.refresh()

	if len(h.app.changeRequests.items) != 0 {
		t.Fatal("the old pull request list stayed after hosting was switched off")
	}
	if len(session.recorded()) != before {
		t.Fatalf("a pull request read ran with hosting switched off: %v", session.recorded()[before:])
	}
	// The message is drawn once, by the notification; the page itself adds no
	// red copy of it.
	copies := 0
	for _, text := range h.texts() {
		if text == tr(hostingNotAppliedMessage) {
			copies++
		}
	}
	if copies > 1 {
		t.Fatalf("the error is drawn %d times, want the notification only", copies)
	}
	if !h.tester.HasText(tr("Select a Git hosting configuration for this repository to see its pull requests.")) {
		t.Fatalf("the page does not guide the user to a configuration: %q", h.texts())
	}
	if _, ok := h.tester.Find(tr("Set up configuration")); !ok {
		t.Fatalf("the page has no way to set up a configuration: %q", h.texts())
	}

	// Opening the branch’s request stops at the same gate.
	h.app.pendingToasts = nil
	h.app.confirmOpenPullRequest()
	if len(h.app.pendingToasts) != 1 || h.app.pendingToasts[0].title != "Git hosting is not applied" {
		t.Fatalf("a pull request action did not explain itself: %+v", h.app.pendingToasts)
	}
	if h.app.prSetupBusy || h.app.confirm != nil {
		t.Fatal("the pull request action ran with hosting switched off")
	}
	if len(session.recorded()) != before {
		t.Fatalf("a pull request command ran with hosting switched off: %v", session.recorded()[before:])
	}

	// Applying a configuration again reads the list again.
	h.app.settings.HostingBindings = nil
	h.app.reloadChangeRequestsAfterAccessChange()
	h.waitFor(t, "the list after hosting is applied again", func() bool { return len(h.app.changeRequests.items) == 1 })
}
