package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestUserBannerShowsTheIdentityAndCanBeHidden(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Banner Test")
	runGitIn(t, dir, "config", "user.email", "banner@example.com")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "the identity", func() bool { return a.userBanner.email != "" })
	h.tester.Frame()
	for _, want := range []string{"Banner Test", "banner@example.com"} {
		if !h.tester.HasText(want) {
			t.Fatalf("the banner does not show %q: %q", want, h.texts())
		}
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "user-banner", h.tester)
	}

	// The hide button is at the banner's top right, and shows on hover.
	banner, ok := h.tester.Find("Show details for Banner Test <banner@example.com>")
	hide, found := h.tester.Find("Hide user banner")
	if !ok || !found || hide.Y >= banner.Y+banner.H/2 || hide.X <= banner.X+banner.W/2 {
		t.Fatalf("the hide button is not at the top right: banner %+v, button %+v", banner, hide)
	}
	h.tester.MoveTo(ui.Point{X: banner.X + banner.W/3, Y: banner.Y + banner.H/2})
	h.tester.Frame()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "user-banner-hover", h.tester)
	}

	searched := ""
	a.showContributors = func(query string) { searched = query }
	if err := h.tester.Click("Show details for Banner Test <banner@example.com>"); err != nil {
		t.Fatal(err)
	}
	h.clickButton(t, "My contributions")
	if searched != "banner@example.com" {
		t.Fatalf("clicking the banner searched contributors for %q", searched)
	}

	if err := h.tester.Click("Hide email in user banner"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if h.tester.HasText("banner@example.com") || !h.tester.HasText("Banner Test") {
		t.Fatalf("hiding the email: %q", h.texts())
	}
	if !loadAppSettings(a.dataDir()).HideUserBannerEmail {
		t.Fatal("hiding the email was not saved")
	}
	if err := h.tester.Click("Show details for Banner Test"); err != nil {
		t.Fatal(err)
	}
	h.clickButton(t, "My contributions")
	if searched != "Banner Test" {
		t.Fatalf("with the email hidden the search is %q", searched)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "user-banner-no-email", h.tester)
	}
	// The last click left the focus in the banner; the buttons still go.
	h.tester.MoveTo(ui.Point{X: 700, Y: 100})
	h.tester.Frame()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "user-banner-left", h.tester)
	}
	if err := h.tester.Click("Show email in user banner"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if !h.tester.HasText("banner@example.com") {
		t.Fatal("the email did not come back")
	}

	if err := h.tester.Click("Hide user banner"); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if !a.settings.HideUserBanner || h.tester.HasText("banner@example.com") {
		t.Fatal("the hide button left the banner")
	}
	if !loadAppSettings(a.dataDir()).HideUserBanner {
		t.Fatal("hiding the banner was not saved")
	}
}
