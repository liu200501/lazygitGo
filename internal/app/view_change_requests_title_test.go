package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A number in a request's title opens the issue, as one in its description
// does, once the account says where issues are.
func TestChangeRequestTitleIssueNumbersAreLinks(t *testing.T) {
	a, _ := hostingProfileTestApp(hostingAccount{
		ID: "bound", Name: "Bound", Provider: hostingProviderGitHub, URL: "https://github.com",
	})
	a.settings.HostingBindings = map[string]hostingBinding{nativePath("/work/project"): {
		ProfileID: "bound", Project: "team/project", IssueLink: "https://github.com/team/project/issues/{id}",
	}}
	migrateIssueAddresses(&a.settings)
	if len(a.settings.IssueTrackers) != 0 {
		t.Fatalf("the host's own address became a tracker: %+v", a.settings.IssueTrackers)
	}
	a.session = &hostingBindingSession{}
	a.snapshot.Root = nativePath("/work/project")
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:team/project.git"}}}
	var opened []string
	a.openExternalURL = func(address string) { opened = append(opened, address) }
	const title = "Fix:#12345:crash on start (#678), step #1"
	tester := ui.NewTester(func() { a.requestTitle(title) }, 900, 120)
	t.Cleanup(tester.Close)
	// The links are parts of one line of text: Tab goes from one to the next,
	// and Enter opens it.
	for range 2 {
		tester.Key(0, ui.KeyTab)
		tester.Key(0, ui.KeyEnter)
		redraw()
		tester.Frame()
	}
	// A click at the number opens it too.
	line, ok := tester.Find(title)
	if !ok {
		t.Fatalf("the title is not shown whole: %q", tester.Texts())
	}
	tester.ClickAt(ui.Point{X: line.X + 45, Y: line.Y + line.H/2})
	redraw()
	tester.Frame()
	want := []string{"https://github.com/team/project/issues/12345", "https://github.com/team/project/issues/678"}
	if len(opened) != 3 || opened[0] != want[0] || opened[1] != want[1] || opened[2] != want[0] {
		t.Fatalf("opened %q, want %q", opened, want)
	}
	// A single digit is a step, not an issue, as in a description.
	if found := a.issueRules().find(title); len(found) != 2 {
		t.Fatalf("matches = %+v", found)
	}

	a.settings.HostingBindings = nil
	a.settings.HostingAccounts = nil
	if len(a.issueRules().find(title)) != 2 {
		t.Fatal("github.com needs a configuration for its issue links")
	}
	a.chooseIssues(hostingBindingKey(a.remoteWebRepositoryKey()), nil)
	plain := ui.NewTester(func() { a.requestTitle(title) }, 900, 120)
	t.Cleanup(plain.Close)
	if !plain.HasText(title) {
		t.Fatalf("without a template the title is not plain: %q", plain.Texts())
	}
}

// A request's title, a link in it or not, and its description can be selected
// and copied in the window: a click must leave the focus on the text.
func TestChangeRequestTextCanBeCopied(t *testing.T) {
	const pull = `{"id":12,"title":"Fix:#12345:crash on start","description":"Review description","state":"OPEN","links":{"html":{"href":"https://bitbucket.org/team/project/pull-requests/12"}}}`
	const base = "{repository}/pullrequests/12"
	h := menuTestApp(t)
	h.app.session = &bitbucketReviewSession{tool: repository.BitbucketCloudTool, responses: map[string]string{
		"{repository}/pullrequests": `{"values":[` + pull + `]}`, base: pull,
		base + "/diffstat": `{"values":[]}`, base + "/diff": "", base + "/commits": `{"values":[]}`,
		base + "/comments": `{"values":[]}`, base + "/statuses": `{"values":[]}`,
	}}
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the review", func() bool { return h.app.changeRequests.detail != nil })
	h.refresh()
	copied := func(from ui.Rect, x, y float32) string {
		h.tester.SetClipboard("")
		h.tester.Press(ui.Point{X: from.X + 1, Y: y}, 0)
		h.tester.MoveTo(ui.Point{X: from.X + 30, Y: y})
		h.tester.MoveTo(ui.Point{X: x, Y: y})
		h.tester.Release(ui.Point{X: x, Y: y})
		h.refresh()
		h.refresh()
		h.tester.Key(ui.Cmd, ui.KeyC)
		return h.tester.Clipboard()
	}
	written, ok := h.written("Review description")
	if !ok {
		t.Fatalf("no description: %q", h.tester.Texts())
	}
	description := written.Bounds
	if got := copied(description, description.X+description.W-1, description.Y+description.H/2); !strings.HasPrefix("Review description", got) || len(got) < 6 {
		t.Errorf("copied %q of the description", got)
	}
	// The header's title stands below the request's number; the list's card
	// shows it too.
	number, ok := h.tester.Find("PR #12")
	if !ok {
		t.Fatalf("no header: %q", h.tester.Texts())
	}
	if got := copied(number, number.X+500, number.Y+number.H+16); !strings.Contains(got, "crash on start") {
		t.Errorf("copied %q of the title", got)
	}
}

// In a narrow pane the buttons stand below the title and leave it its width.
func TestChangeRequestTitleKeepsItsWidth(t *testing.T) {
	h := menuTestApp(t)
	item := forge.ChangeRequest{Provider: forge.Gitea, Number: 12, Title: "Drop and paste test", State: forge.StateOpen,
		SourceBranch: "topic", TargetBranch: "main", URL: "https://git.example.com/o/r/pulls/12"}
	for _, width := range []float32{320, 370, 900} {
		tester := ui.NewTester(func() { ui.Column().Style(s.Width(s.Fill)).Children(func() { h.app.changeRequestHeader(item) }) }, width, 500)
		title, ok := tester.Find(item.Title)
		if !ok || title.H > 40 {
			t.Errorf("%v wide: title %+v, %v", width, title, ok)
		}
		if button, ok := tester.AccessNamed("Display options"); !ok || button.Bounds.X+button.Bounds.W > width+1 {
			t.Errorf("%v wide: last button %+v, %v", width, button, ok)
		}
	}
}
