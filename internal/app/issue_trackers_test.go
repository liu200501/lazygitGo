package app

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestTrackerFromAddress(t *testing.T) {
	for address, want := range map[string]issueTracker{
		"https://tracker.example.com/view?id=1234":                            {Link: "https://tracker.example.com/view?id={id}"},
		"https://tracker.example.com/view.php?project=7&id=1234&tab=2#c9":     {Link: "https://tracker.example.com/view.php?project=7&id={id}&tab=2"},
		"https://jira.example.com/browse/ABC-123":                             {Link: "https://jira.example.com/browse/{id}", ListURL: "https://jira.example.com/browse/ABC", Keys: []string{"ABC"}},
		"https://jira.example.com/projects/ABC/boards/1?selectedIssue=ABC-12": {Link: "https://jira.example.com/projects/ABC/boards/1?selectedIssue={id}", Keys: []string{"ABC"}},
		"https://git.example.com/team/app/-/issues/77":                        {Link: "https://git.example.com/team/app/-/issues/{id}", ListURL: "https://git.example.com/team/app/-/issues"},
		"https://x.example.com/v2/issues/77-fix-2024-crash?from=mail":         {Link: "https://x.example.com/v2/issues/{id}", ListURL: "https://x.example.com/v2/issues"},
		"https://x.example.com:8443/issue-77.html":                            {Link: "https://x.example.com:8443/issue-{id}.html"},
		"https://x.example.com/#/ticket/77":                                   {Link: "https://x.example.com/#/ticket/{id}"},
	} {
		got, ok := trackerFromAddress(address)
		if !ok || got.Link != want.Link || got.ListURL != want.ListURL || !slices.Equal(got.Keys, want.Keys) {
			t.Errorf("%s = %+v, %v", address, got, ok)
		}
	}
	for _, address := range []string{"", "nope", "https://x.example.com/issues", "javascript:alert(1)", "https://me:pw@x.example.com/1"} {
		if got, ok := trackerFromAddress(address); ok {
			t.Errorf("%q = %+v", address, got)
		}
	}
}

func TestLinkIssueNumbers(t *testing.T) {
	rules := issueRules{number: "https://t.test/{id}", keyed: "ABC\thttps://j.test/{id}\n"}
	for in, want := range map[string]string{
		"see #1234.":                 "see [#1234](https://t.test/1234).",
		"(#12) and step #1":          "([#12](https://t.test/12)) and step #1",
		"ABC-7, UTF-8, XABC-7":       "[ABC-7](https://j.test/ABC-7), UTF-8, XABC-7",
		"[fix #1234](https://a.b)":   "[fix #1234](https://a.b)",
		"https://a.b/ABC-7 `#1234`":  "https://a.b/ABC-7 `#1234`",
		"```\n#1234\n```\nfix/ABC-7": "```\n#1234\n```\nfix/ABC-7",
	} {
		if got := linkIssueNumbers(in, rules); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	if got := linkIssueNumbers("#1234 ABC-7", issueRules{}); got != "#1234 ABC-7" {
		t.Errorf("without rules = %q", got)
	}
}

// Old settings keep leading where they did; an address several repositories
// shared becomes one tracker, and the host's own becomes none.
func TestIssueAddressesMigrate(t *testing.T) {
	link := "https://tracker.example.com/view?id={id}"
	one, two, own, plain, mine := cleanRecentPath(nativePath("/work/one")), cleanRecentPath(nativePath("/work/two")), cleanRecentPath(nativePath("/work/own")),
		cleanRecentPath(nativePath("/work/plain")), cleanRecentPath(nativePath("/work/mine"))
	s := appSettings{
		HostingAccounts: []hostingAccount{
			{ID: "corp", Name: "Corp", Provider: hostingProviderGitLab, URL: "https://git.example.com"},
			{ID: "old", Name: "Old", Provider: hostingProviderGitLab, URL: "https://old.example.com", IssueLink: "https://default.example.com/"},
		},
		HostingBindings: map[string]hostingBinding{
			one: {ProfileID: "corp", Project: "team/one", IssueLink: link, IssuesURL: "https://git.example.com/team/one/-/issues"},
			two: {ProfileID: "corp", Project: "team/two", IssueLink: link, IssuesURL: "https://git.example.com/team/two/-/issues"},
			own: {ProfileID: "corp", Project: "team/own", IssueLink: "https://git.example.com/team/own/-/issues/{id}", IssuesURL: "https://git.example.com/team/own/-/issues"},
			// An address on the host of a project not known.
			plain: {ProfileID: "corp", IssueLink: "https://git.example.com/a/b/-/issues/{id}"},
			mine:  {ProfileID: "old", Project: "x/y"},
		},
	}
	s = normalizeSettings(s)
	check := func(s appSettings) {
		t.Helper()
		if len(s.IssueTrackers) != 3 {
			t.Fatalf("trackers = %+v", s.IssueTrackers)
		}
		shared := s.IssueChoices[one]
		if len(shared.Sources) != 1 || !slices.Equal(shared.Sources, s.IssueChoices[two].Sources) || shared.Group != "git.example.com/team" {
			t.Fatalf("one = %+v, two = %+v", shared, s.IssueChoices[two])
		}
		if at := issueTrackerIndex(s.IssueTrackers, shared.Sources[0]); s.IssueTrackers[at].Link != link || s.IssueTrackers[at].ListURL != "" || s.IssueTrackers[at].Name != "tracker.example.com" {
			t.Fatalf("shared tracker = %+v", s.IssueTrackers[at])
		}
		if _, chosen := s.IssueChoices[own]; chosen {
			t.Fatalf("the host's own issues became a choice: %+v", s.IssueChoices[own])
		}
		if got := s.IssueChoices[plain]; len(got.Sources) != 2 || !got.usesHost() {
			t.Fatalf("an address on the host = %+v", got)
		}
		if got := s.IssueChoices[mine]; !slices.Equal(got.Sources, []string{issueHostSource}) {
			t.Fatalf("a repository with no address under a default = %+v", got)
		}
		if s.HostingAccounts[1].Issues == nil || s.HostingAccounts[1].IssueLink != "" || s.HostingBindings[one].IssueLink != "" {
			t.Fatalf("left behind: %+v %+v", s.HostingAccounts[1], s.HostingBindings[one])
		}
	}
	check(s)
	check(normalizeSettings(s))
}

func issueSettingsApp(t *testing.T, repo string) *app {
	t.Helper()
	a, _ := hostingProfileTestApp(hostingAccount{ID: "a", Name: "A", Provider: hostingProviderGitLab, URL: "https://git.example.com"})
	a.settings.VisibleSections = normalizeVisibleSections([]string{"changes", "issues", "pull-requests"})
	useIssueRepository(a, repo)
	return a
}

func useIssueRepository(a *app, repo string) {
	a.session = &hostingBindingSession{}
	a.snapshot.Root = nativePath("/work/" + repo)
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@git.example.com:team/" + repo + ".git"}}}
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	bindings := map[string]hostingBinding{key: {ProfileID: "a", Project: "team/" + repo}}
	for path, binding := range a.settings.HostingBindings {
		bindings[path] = binding
	}
	a.settings.HostingBindings = bindings
}

// Two repositories of one server can have their issues in different places,
// and the Issues page is there only for the host's own.
func TestEveryRepositoryChoosesItsIssues(t *testing.T) {
	a := issueSettingsApp(t, "one")
	if got := a.issueRules().number; got != "https://git.example.com/team/one/-/issues/{id}" || !a.sectionVisible(sectionIssues) {
		t.Fatalf("by default #1234 leads to %q", got)
	}
	a.openHostingAccess()
	a.workspaceTab = sectionIssues
	a.addIssueTracker()
	a.setIssueSample("https://tracker.example.com/view?id=1234")
	a.saveIssueTracker()
	if a.issueTrackerEdit.open || a.issueTrackerEdit.err != "" {
		t.Fatalf("not saved: %+v", a.issueTrackerEdit)
	}
	if got := a.issueRules().number; got != "https://tracker.example.com/view?id={id}" {
		t.Fatalf("#1234 leads to %q", got)
	}
	if a.sectionVisible(sectionIssues) || a.workspaceTab != sectionChanges || a.requestIssuesURL() != "https://tracker.example.com/" {
		t.Fatalf("Issues page shown: %v, on page %d, button %q", a.sectionVisible(sectionIssues), a.workspaceTab, a.requestIssuesURL())
	}

	// Its neighbour is asked, not changed.
	useIssueRepository(a, "two")
	if !strings.Contains(a.issueRules().number, "team/two/-/issues") || !a.sectionVisible(sectionIssues) {
		t.Fatal("the other repository changed too")
	}
	choice, name, ok := a.suggestedIssues()
	if !ok || name != "tracker.example.com" {
		t.Fatalf("suggested %q, %v", name, ok)
	}
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	a.chooseIssues(key, []string{issueHostSource})
	if _, _, ok := a.suggestedIssues(); ok {
		t.Fatal("asked again after an answer")
	}

	// A keyed tracker works beside the host's numbers; a numbered one first.
	jira := adoptIssueTracker(&a.settings.IssueTrackers, issueTracker{Link: "https://jira.example.com/browse/{id}", Keys: []string{"ABC"}})
	a.toggleIssueSource(key, jira)
	rules := a.issueRules()
	if !strings.Contains(rules.number, "team/two") || !strings.Contains(rules.keyed, "ABC\thttps://jira") || !a.sectionVisible(sectionIssues) {
		t.Fatalf("rules = %+v", rules)
	}
	a.toggleIssueSource(key, choice.Sources[0])
	if got := a.issueSourcesOf(key); !slices.Equal(got, []string{choice.Sources[0], jira}) {
		t.Fatalf("sources = %v", got)
	}
	a.deleteIssueTracker(jira)
	a.deleteIssueTracker(choice.Sources[0])
	if _, chosen := a.issueChoice(); chosen || !a.sectionVisible(sectionIssues) {
		t.Fatalf("after deleting its trackers: %+v", a.settings.IssueChoices)
	}
	a.chooseIssues(key, nil)
	if !a.issueRules().none() || a.sectionVisible(sectionIssues) {
		t.Fatal("no source still links")
	}
}

// A tracker known only by the address of an issue still has a page to open.
func TestIssueTrackerPage(t *testing.T) {
	for link, want := range map[string]string{
		"https://jira.example.com/browse/{id}":             "https://jira.example.com/",
		"https://example.com/jira/browse/{id}":             "https://example.com/jira/",
		"https://example.com/bugs/view.php?id={id}":        "https://example.com/bugs/",
		"https://tracker.example.com?id={id}":              "https://tracker.example.com/",
		"https://example.com/team/issue/issue-{id}.html":   "https://example.com/team/",
		"https://example.com:8443/{id}":                    "https://example.com:8443/",
		"https://example.com/org/app/_workitems/edit/{id}": "https://example.com/org/app/_workitems/",
		"": "",
	} {
		if got := (issueTracker{Link: link}).page(); got != want {
			t.Errorf("%q opens %q, want %q", link, got, want)
		}
	}
	list := "https://jira.example.com/browse/ABC"
	if got := (issueTracker{Link: "https://jira.example.com/browse/{id}", ListURL: list}).page(); got != list {
		t.Errorf("the given page was not used: %q", got)
	}
}

// The Issues button follows the repository's choice.
func TestIssuesButtonOpensTheChosenTracker(t *testing.T) {
	h, _ := actionTestApp(t)
	a := h.app
	var opened string
	// The sidebar names its page the same as the button.
	a.setSectionVisible(sectionIssues, false)
	a.openExternalURL = func(address string) { opened = address }
	a.changeRequests.issuesURL = "https://github.com/octo/project/issues"
	click := func(want string) {
		t.Helper()
		h.refresh()
		h.refresh()
		if err := h.tester.Click("Issues"); err != nil {
			t.Fatalf("%v: %q", err, h.texts())
		}
		if opened != want {
			t.Fatalf("opened %q, want %q", opened, want)
		}
	}
	click("https://github.com/octo/project/issues")
	id := adoptIssueTracker(&a.settings.IssueTrackers, issueTracker{Name: "Bugs", Link: "https://bugs.example.com/view?id={id}"})
	a.chooseIssues(hostingBindingKey(a.remoteWebRepositoryKey()), []string{id})
	click("https://bugs.example.com/")
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "issues-button", h.tester)
	}
}

func TestIssueTrackerDialog(t *testing.T) {
	a := issueSettingsApp(t, "one")
	tester := ui.NewTester(func() {
		a.gitReadyModal()
		a.issueTrackerEditorModal()
		a.issueSuggestion()
	}, 1000, 900)
	t.Cleanup(tester.Close)
	frame := func() {
		for range 3 {
			redraw()
			tester.Frame()
		}
	}
	shot := func(name string) {
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, name, tester)
		}
	}
	a.openHostingAccess()
	frame()
	if row, ok := tester.AccessByRole(ui.RoleCheckBox, "Use issues of This repository's Git host"); !ok || !row.Checked {
		t.Fatalf("the host is not the choice: %+v %v %q", row, ok, tester.Texts())
	}
	a.addIssueTracker()
	frame()
	tester.Key(0, ui.KeyEscape)
	frame()
	if a.issueTrackerEdit.open || !a.hostingAccess.open {
		t.Fatal("Escape did not close the tracker's dialog alone")
	}
	a.addIssueTracker()
	frame()
	tester.Type("https://jira.example.com/browse/ABC-123")
	frame()
	shot("tracker-editor")
	if !tester.HasText("ABC-123 → https://jira.example.com/browse/ABC-123") {
		t.Fatalf("no example: %q", tester.Texts())
	}
	if err := tester.Click("Save & use"); err != nil {
		t.Fatal(err)
	}
	frame()
	row, ok := tester.AccessByRole(ui.RoleCheckBox, "Use issues of jira.example.com")
	if !ok || !row.Checked || !a.hostingAccess.open {
		t.Fatalf("saved row = %+v %v %q", row, ok, tester.Texts())
	}
	shot("tracker-list")
	a.closeGitReady()
	useIssueRepository(a, "two")
	frame()
	shot("tracker-suggestion")
	if err := tester.Click("Use it here"); err != nil {
		t.Fatal(err)
	}
	frame()
	if tester.HasText("Use it here") || !strings.Contains(a.issueRules().keyed, "ABC\t") {
		t.Fatalf("the suggestion was not taken: %+v", a.settings.IssueChoices)
	}
}

// #7 in a description opens on the Issues page; a pull request's number, or
// one that is not there, opens in the browser.
func TestIssueLinkOpensInTheApp(t *testing.T) {
	h, _ := openIssuesHarness(t)
	var opened []string
	h.app.openExternalURL = func(address string) { opened = append(opened, address) }
	number := h.app.issues.items[0].Number
	h.app.setWorkspaceTab(sectionPullRequests)
	base := strings.TrimSuffix(h.app.issueRules().number, "{id}")
	if base == "" {
		t.Fatal("no link")
	}
	h.app.openRequestLink(base + strconv.Itoa(number))
	if h.app.workspaceTab != sectionIssues || len(opened) != 0 {
		t.Fatalf("on page %d, opened %q", h.app.workspaceTab, opened)
	}
	h.app.setWorkspaceTab(sectionPullRequests)
	h.app.openRequestLink(base + "98765")
	h.waitFor(t, "the browser", func() bool { return len(opened) == 1 })
	if h.app.workspaceTab != sectionPullRequests || opened[0] != base+"98765" {
		t.Fatalf("on page %d, opened %q", h.app.workspaceTab, opened)
	}
}

func TestHostingTransferCarriesTheTracker(t *testing.T) {
	a := issueSettingsApp(t, "one")
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	id := adoptIssueTracker(&a.settings.IssueTrackers, issueTracker{Name: "Jira", Link: "https://jira.example.com/browse/{id}", Keys: []string{"ABC"}})
	a.chooseIssues(key, []string{id})
	a.openHostingAccess()
	data, err := encodeHostingTransfer(a.hostingTransferFor(a.settings.HostingAccounts[0]))
	if err != nil {
		t.Fatal(err)
	}
	imports, err := parseHostingTransfer(data)
	if err != nil {
		t.Fatal(err)
	}
	b := issueSettingsApp(t, "one")
	b.openHostingAccess()
	b.addImportedHostingProfiles(imports)
	if rules := b.issueRules(); rules.keyed != "ABC\thttps://jira.example.com/browse/{id}\n" || b.settings.IssueTrackers[0].Name != "Jira" {
		t.Fatalf("imported = %+v %+v", rules, b.settings.IssueTrackers)
	}
}
