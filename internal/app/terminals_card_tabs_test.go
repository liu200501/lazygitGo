package app

import (
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// The card has the stash, the requests and the issues too, each in a list of the
// card's own width, and stays open as they are turned to.
func TestTerminalsCardHasStashRequestsAndIssues(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	c.setOpen(true)
	wait("the card", a.cardFocused)
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}}}
	a.snapshot.Stashes = []repository.Stash{{Name: "half of the parser", Hash: "abc123"}}
	now := time.Now()
	a.changeRequests.items, a.changeRequests.loaded = []forge.ChangeRequest{
		{Provider: forge.GitHub, Number: 21, State: forge.StateOpen, Title: "Backport the SSH fix", Author: "chaud", SourceBranch: "fix/ssh", TargetBranch: "main", UpdatedAt: now},
	}, true
	a.issues.items, a.issues.loaded = []forge.Issue{{Number: 7, Title: "The window forgets its place", State: "open", Author: "octo", UpdatedAt: now}}, true
	redraw()
	tt.Frame()
	width := a.changeRequests.listWidth
	for _, page := range []struct {
		name, text string
		section    int
	}{{"Stash", "half of the parser", sectionStash}, {"Pull Request", "Backport the SSH fix", sectionPullRequests}, {"Issues", "The window forgets its place", sectionIssues}} {
		if err := tt.Click("Show " + page.name); err != nil {
			t.Fatalf("%v: %q", err, tt.Texts())
		}
		wait(page.name, func() bool { return a.workspaceTab == page.section && tt.HasText(page.text) })
		if !s.activeTab().isTerminals() || a.onCard != c {
			t.Fatalf("%s left the card", page.name)
		}
		cardShot(t, tt, "card-"+page.name)
	}
	if a.requestsListWidth() != &c.listW || a.issuesListWidth() != &c.listW || a.changeRequests.listWidth != width {
		t.Error("the lists in the card have the width of the page's")
	}
	c.setZoom(true)
	wait("the enlarged card", func() bool { return tt.HasText("Worktrees") })
	cardShot(t, tt, "card-all-tabs")
	c.setZoom(false)

	// Hidden for the repository, or in another tracker, there is no tab.
	a.hideIssuesOf(hostingBindingKey(a.remoteWebRepositoryKey()), true)
	if a.cardOffers(sectionIssues) {
		t.Error("the hidden issues are offered")
	}
}

// The tabs are the user's: hidden, and in their order.
func TestTerminalsCardTabsAreChosen(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	c.setOpen(true)
	wait("the card", a.cardFocused)
	page := s.activeApp()
	if got := a.cardTabsShown(); !slices.Equal(got, cardSections) {
		t.Fatalf("at first the tabs are %v", got)
	}
	page.openSettingsSection(settingsPageTerminal)
	wait("the settings", func() bool { return tt.HasText("Tabs of the folder panel") })
	cardShot(t, tt, "card-tab-settings")
	chip := func(name string) ui.Rect {
		t.Helper()
		// The settings are above the card, which has a button of the same name.
		found, ok := tt.Find("Show " + name)
		if !ok {
			t.Fatalf("no %s in the settings", name)
		}
		return found
	}
	middle := func(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }
	if first, second := chip("Changes"), chip("Editor"); first.Y != second.Y || first.W > 200 {
		t.Errorf("the chips are not beside each other: %+v, %+v", first, second)
	}
	// The card is on Changes, and turns from it as it is hidden.
	tt.ClickAt(middle(chip("Changes")))
	wait("Changes to go", func() bool {
		return a.settings.cardTabHidden(sectionChanges) && a.workspaceTab == sectionCode && !slices.Contains(a.cardTabsShown(), sectionChanges)
	})
	from, to := middle(chip("Issues")), middle(chip("Editor"))
	tt.Press(from, 0)
	tt.MoveTo(ui.Point{X: from.X + 10, Y: from.Y})
	tt.MoveTo(to)
	tt.Release(to)
	wait("the order", func() bool { return a.settings.cardTabs()[1] == sectionIssues })
	saved := loadAppSettings(page.pathUserData)
	if !slices.Equal(saved.CardTabOrder, a.settings.CardTabOrder) || !slices.Equal(saved.CardTabsHidden, []string{"changes"}) {
		t.Errorf("saved %v without %v", saved.CardTabOrder, saved.CardTabsHidden)
	}
	cardShot(t, tt, "card-tab-settings-changed")
	page.closeSettings()
	// What leads to a hidden tab shows it for as long.
	a.setWorkspaceTab(sectionChanges)
	if !slices.Contains(a.cardTabsShown(), sectionChanges) {
		t.Error("the tab on show is not in the bar")
	}
	c.show(sectionCode)
	if slices.Contains(a.cardTabsShown(), sectionChanges) {
		t.Error("the hidden tab stayed")
	}
	// The last tab cannot be hidden, and unknown ones do no harm.
	set := appSettings{CardTabOrder: []string{"tags", "issues", "issues", "?"}}
	if got := set.cardTabs(); len(got) != len(cardSections) || got[0] != sectionIssues {
		t.Errorf("tabs = %v", got)
	}
}
