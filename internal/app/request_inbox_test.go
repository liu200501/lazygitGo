package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func inboxFixtures() map[forge.InboxKind][]forge.InboxItem {
	at := func(repository string, number int, title, author string) forge.InboxItem {
		return forge.InboxItem{Repository: repository, ChangeRequest: forge.ChangeRequest{Provider: forge.GitHub, Number: number, Title: title,
			State: forge.StateOpen, Author: author, URL: "https://github.com/" + repository + "/pull/" + strconv.Itoa(number), UpdatedAt: time.Now().Add(-time.Hour)}}
	}
	draft := at("team/website", 12, "Rework the landing page", "grace")
	draft.Draft = true
	return map[forge.InboxKind][]forge.InboxItem{
		forge.InboxReview:  {at("octo/rocket", 7, "Check the fuel before launch", "ada"), draft},
		forge.InboxCreated: {at("octo/notes", 3, "Add search", "octo")},
	}
}

func TestRequestInboxListsAndOpens(t *testing.T) {
	host := &fakeHost{inbox: inboxFixtures()}
	host.use(t)
	folder := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:Octo/rocket.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	h := cloneTestApp(t, fakeOpener{})
	h.app.recentRepositories = []recentRepository{{Path: folder}}
	var opened []string
	h.app.openRequestTab = func(path string, item forge.ChangeRequest) { opened = append(opened, path+requestNumberText(item)) }
	h.app.openRequestInbox()
	h.waitFor(t, "the inbox", func() bool { return !h.app.requestInbox.loading() && h.app.requestInbox.local != nil })
	h.refresh()
	for _, want := range []string{"Review requested (2)", "Created by you (1)", "Assigned to you (0)", "Rework the landing page", "Draft",
		"Works with GitHub, GitLab, Gitea and Forgejo. Bitbucket and Gerrit are not supported here yet: open the repository to see its requests."} {
		if !h.tester.HasText(want) {
			t.Errorf("the inbox lacks %q: %q", want, h.texts())
		}
	}
	hostedShot(t, "request-inbox", h.tester)
	h.app.requestInbox.query = "GRACE landing"
	h.refresh()
	if h.tester.HasText("Check the fuel before launch") {
		t.Error("the search left a request without its words")
	}
	// Not on this computer: the browser, and the inbox stays.
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%v: %q", err, h.texts())
		}
		h.refresh()
	}
	click("Open team/website #12")
	// No repository has been open yet, as on Home.
	if browsed := h.tester.OpenedURLs(); !slices.Equal(browsed, []string{"https://github.com/team/website/pull/12"}) || !h.app.requestInbox.open {
		t.Fatalf("browser got %v, inbox open %v", browsed, h.app.requestInbox.open)
	}
	h.app.requestInbox.query = ""
	h.refresh()
	click("Open octo/rocket #7")
	if !slices.Equal(opened, []string{folder + "#7"}) || h.app.requestInbox.open {
		t.Fatalf("opened %v, inbox open %v", opened, h.app.requestInbox.open)
	}
}

func TestRequestInboxSaysWhyItIsEmpty(t *testing.T) {
	host := &fakeHost{err: errors.New("gh: not signed in")}
	host.use(t)
	h := cloneTestApp(t, fakeOpener{})
	h.app.openRequestInbox()
	h.waitFor(t, "the failure", func() bool { return !h.app.requestInbox.loading() })
	h.refresh()
	if !h.tester.HasText("gh: not signed in") {
		t.Fatalf("no reason: %q", h.texts())
	}
	host.err = nil
	h.app.loadRequestInbox()
	h.waitFor(t, "the inbox", func() bool { return !h.app.requestInbox.loading() })
	h.refresh()
	if !h.tester.HasText("Nobody is waiting for your review") {
		t.Fatalf("the empty inbox says %q", h.texts())
	}
}

func TestShowRequestSelectsIt(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	cr.search = "something else"
	h.app.setWorkspaceTab(sectionHistory)
	h.app.showRequest(forge.ChangeRequest{Provider: forge.GitHub, Number: 99, Title: "From the inbox", State: forge.StateOpen, URL: "https://github.com/octo/project/pull/99"})
	h.waitFor(t, "the request", func() bool {
		return !cr.loading && cr.selected >= 0 && cr.selected < len(cr.items) && cr.items[cr.selected].Number == 99
	})
	if h.app.workspaceTab != sectionPullRequests || cr.search != "" {
		t.Fatalf("section %d, search %q", h.app.workspaceTab, cr.search)
	}
}

// With nothing connected the inbox says how to connect, not that it failed.
func TestRequestInboxWithoutAnAccount(t *testing.T) {
	missing := &repository.HostingToolMissingError{}
	for _, test := range []struct {
		name  string
		err   error
		setup string
		says  string
	}{
		{"not signed in", fmt.Errorf("%w: authenticate gh", repository.ErrPullRequestSetup), inboxNeedsSignIn, "Copy command"},
		{"no tool", fmt.Errorf("read: %w", missing), inboxNeedsTool, "Get gh"},
		{"no answer", fmt.Errorf("read: %w", context.DeadlineExceeded), "", "The server did not answer in time. Check the connection, then try again."},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &fakeHost{err: test.err}
			host.use(t)
			h := cloneTestApp(t, fakeOpener{})
			h.app.settings.HostingAccounts = []hostingAccount{{ID: "b", Provider: hostingProviderBitbucket, URL: "https://bitbucket.org"}}
			h.app.openRequestInbox()
			h.waitFor(t, "the answer", func() bool { return !h.app.requestInbox.loading() })
			h.refresh()
			if got := h.app.requestInbox.lists[0].setup; got != test.setup || !h.tester.HasText(test.says) {
				t.Fatalf("setup %q: %q", got, h.texts())
			}
			if !h.app.inboxLeavesOut() || !strings.Contains(strings.Join(h.texts(), "\n"), "Bitbucket and Gerrit are not supported here yet") {
				t.Errorf("the services it cannot read are not named: %q", h.texts())
			}
			hostedShot(t, "request-inbox-"+strings.ReplaceAll(test.name, " ", "-"), h.tester)
			if test.setup == inboxNeedsTool {
				// Trying again takes in what was installed since.
				looked, refresh := false, refreshToolPath
				refreshToolPath = func() { looked = true }
				h.app.loadRequestInbox()
				h.waitFor(t, "the look for the tool", func() bool { return !h.app.requestInbox.loading() })
				refreshToolPath = refresh
				if !looked {
					t.Error("trying again does not look for the tool")
				}
			}
			// Coming back from the settings reads it again.
			host.err = nil
			h.app.gitReady.open = true
			h.refresh()
			h.app.gitReady.open = false
			h.refresh()
			h.waitFor(t, "the second answer", func() bool { return !h.app.requestInbox.loading() && h.app.requestInbox.lists[0].err == "" })
		})
	}
	if _, setup := inboxProblem(missing); setup != inboxNeedsTool {
		t.Errorf("a missing tool is %q", setup)
	}
	for address, want := range map[string]string{"https://github.com": "gh auth login", "https://git.example.com": "gh auth login --hostname git.example.com"} {
		if got := inboxSignIn(hostingAccount{Provider: hostingProviderGitHub, URL: address}); got != want {
			t.Errorf("%s: %q", address, got)
		}
	}
}
