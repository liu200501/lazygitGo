package app

import (
	"context"
	"path/filepath"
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
	// Wide enough for every tab, which scroll in a narrower card.
	tt.Resize(1600, 800)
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
	set := appSettings{CardTabOrder: []string{"overview", "issues", "issues", "?"}}
	if got := set.cardTabs(); len(got) != len(cardSections) || got[0] != sectionIssues {
		t.Errorf("tabs = %v", got)
	}
}

// The card fetches, pulls, pushes and refreshes as the header of the
// repository's own tab does, unless the buttons are hidden there.
func TestTerminalsCardHasTheRepositoryButtons(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	c.setOpen(true)
	wait("the card", a.cardFocused)
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}}}
	redraw()
	tt.Frame()
	tt.Frame()
	var right float32
	for _, name := range []string{"Keep this folder here", "Show Changes", "Fetch", "Pull", "Push", "Refresh", "Open in its own tab", "Hide the folder panel"} {
		at, ok := tt.Find(name)
		if !ok || at.W == 0 || name != "Refresh" && at.X <= right {
			t.Errorf("%s is at %+v, after %v", name, at, right)
		}
		if name != "Refresh" {
			right = at.X
		}
	}
	bar, _ := tt.Find("Hide the folder panel")
	cardShot(t, tt, "card-buttons")
	if err := tt.Click("Copy repository path"); err != nil {
		t.Fatal(err)
	}
	wait("the notification", func() bool { return tt.HasText("Copied repository path") })
	// It comes under the bar, whose buttons stay in reach.
	for range 30 {
		tt.Advance(20 * time.Millisecond)
	}
	tt.Frame()
	if at, _ := tt.Find("Copied repository path"); at.Y < bar.Y+bar.H+4 {
		t.Errorf("the notification at %+v covers the bar at %+v", at, bar)
	}
	cardShot(t, tt, "card-copied")
	if tt.Clipboard() != a.snapshot.Root {
		t.Errorf("copied %q", tt.Clipboard())
	}
	a.settings.HiddenHeaderActions = []string{"fetch", "pull", "push"}
	redraw()
	tt.Frame()
	if _, ok := tt.Find("Fetch"); ok {
		t.Error("a hidden button is there")
	}
}

// The bottom of the card says of the checkout what the header of the
// repository's own tab does.
func TestTerminalsCardTellsOfTheCheckout(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	tt.Resize(1600, 800)
	c.setOpen(true)
	terminalsWait(t, tt, updated, "the card", a.cardFocused)
	// Whole texts: the name of the temporary folder has digits of its own.
	says := func(text string) bool { return slices.Contains(tt.Texts(), text) }
	show := func(change func()) {
		change()
		redraw()
		tt.Frame()
		tt.Frame()
	}
	main := filepath.Join(filepath.Dir(a.snapshot.Root), "project")
	show(func() {
		a.snapshot.Branch, a.snapshot.Operation = "topic/buttons", "rebasing"
		a.snapshot.HeadBranch = &repository.Branch{Name: "topic/buttons", Head: true, UpstreamRemote: "origin", UpstreamBranch: "topic/buttons", Ahead: "37", Behind: "58"}
		a.snapshot.Worktrees = []repository.Worktree{{Path: main, Main: true}, {Path: a.snapshot.Root, Current: true}}
	})
	owner := "Main worktree: " + a.openedMainWorktreePath()
	if at, ok := tt.Find(owner); !ok || at.Y < 700 {
		t.Errorf("no badge of the worktree at the bottom: %+v", at)
	}
	for _, text := range []string{"topic/buttons", "2 changed", "37", "58", "REBASING"} {
		if !says(text) {
			t.Errorf("no %q: %q", text, tt.Texts())
		}
	}
	cardShot(t, tt, "card-checkout")
	// A narrow card shortens the path and the branch, and keeps its buttons.
	show(func() { tt.Resize(1280, 800) })
	if at, ok := tt.Find("Command log"); !ok || at.X+at.W > 1280 {
		t.Errorf("the buttons are pushed out: %+v", at)
	}
	cardShot(t, tt, "card-checkout-narrow")
	// In step with its upstream, in the main worktree, there is only the branch.
	show(func() {
		a.snapshot.Operation, a.snapshot.Worktrees, a.snapshot.Files = "", nil, nil
		a.snapshot.HeadBranch.Ahead, a.snapshot.HeadBranch.Behind = "0", "0"
	})
	if _, ok := tt.Find(owner); ok || says("37") || says("58") || says("REBASING") || !says("topic/buttons") || !says("Clean") {
		t.Errorf("still told: %q", tt.Texts())
	}
	show(func() {
		a.snapshot.Branch, a.snapshot.HeadBranch, a.snapshot.Head = "(no branch)", nil, "0123456789abcdef"
	})
	if !says("detached 0123456") {
		t.Errorf("a detached HEAD: %q", tt.Texts())
	}
}

// Work that goes on is told at the top of the card, with the line that runs along
// the header of the repository's own tab.
func TestTerminalsCardTellsOfRunningWork(t *testing.T) {
	pass := slowSpinnerClock(t)
	s, tt, updated, repo := cardShell(t)
	c, a := &s.terminals.card, repo.app
	tt.Resize(1600, 800)
	c.setOpen(true)
	terminalsWait(t, tt, updated, "the card", a.cardFocused)
	button, _ := tt.Find("Open in its own tab")
	quiet := lineUnder(tt, button)
	release := make(chan struct{})
	a.beginRepositoryActionMessage(tr("Fetched"), "", func(context.Context, repository.Session) error {
		<-release
		return nil
	}, nil)
	redraw()
	tt.Frame()
	pass(spinnerDelay)
	redraw()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Repository header: " + a.workingText()); !ok {
		t.Errorf("the card does not name the work: %q", tt.Texts())
	}
	// The line is along the lower edge of the bar, under its buttons too.
	differ := 0
	for i, value := range lineUnder(tt, button) {
		if i%4 == 0 && value != quiet[i] {
			differ++
		}
	}
	if differ < 500 {
		t.Errorf("the line is over %d of the bar's 550 points", differ)
	}
	cardShot(t, tt, "card-working")
	close(release)
	terminalsWait(t, tt, updated, "the work to end", func() bool { return !a.actionBusy })
	pass(spinnerMinShown)
	redraw()
	tt.Frame()
	tt.Frame()
	if !slices.Equal(lineUnder(tt, button), quiet) {
		t.Error("the line stays after the work")
	}
}

// lineUnder is the picture of the lower edge of the bar a button is in, across
// the card as far as the notifications.
func lineUnder(tt *ui.Tester, button ui.Rect) []byte {
	picture := tt.Image()
	y := int(button.Y+button.H) + 3
	return slices.Clone(picture.Pix[picture.PixOffset(850, y):picture.PixOffset(1400, y)])
}
