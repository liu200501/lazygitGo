package app

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestPackageUpdateOpensInstallDialog(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: "/work/project"})
	name := "lazygitgo_1.25.0_" + runtime.GOARCH + ".deb"
	release := packageRelease{
		Version: "1.25.0", DebName: name,
		DebURL: projectRepositoryURL + "/releases/download/v1.25.0/" + name, DebDigest: "sha256:" + strings.Repeat("a", 64),
	}
	installed := make(chan packageRelease, 1)
	restarted := false
	s.packageUpdate.install = func(_ context.Context, got packageRelease, installing func()) error {
		installed <- got
		installing()
		return nil
	}
	s.packageUpdate.restart = func() { restarted = true }
	watchPackageUpdates(s, func(context.Context) (*packageRelease, error) { return &release, nil })
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	if _, found := tt.Find("Software update"); found {
		t.Fatal("the background check opened a dialog")
	}
	if err := tt.Click("Update available"); err != nil {
		t.Fatal(err)
	}
	if _, found := tt.Find("Software update"); !found {
		t.Fatalf("no install dialog: %v", tt.Texts())
	}
	updated.waitForUpdate(t)
	redraw()
	tt.Frame()
	if err := tt.Click("Download and install"); err != nil {
		t.Fatal(err)
	}
	updated.waitForPending(t, 2)
	redraw()
	tt.Frame()
	if got := <-installed; got != release {
		t.Fatalf("installer received %+v, want %+v", got, release)
	}
	if err := tt.Click("Restart now"); err != nil {
		t.Fatal(err)
	}
	if !restarted || s.availableUpdate != "" {
		t.Fatalf("restart called=%v, advertised version=%q", restarted, s.availableUpdate)
	}
}
