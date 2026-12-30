package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

type routedSession struct {
	hostingBindingSession
	route   repository.HostingRoute
	checked []string
	fail    error
}

func (r *routedSession) SetHostingRoute(route repository.HostingRoute) { r.route = route }

func (r *routedSession) CheckHostingAccess(_ context.Context, route repository.HostingRoute, provider repository.PullRequestProvider, env []string) (string, error) {
	r.checked = append(r.checked, string(route)+" "+string(provider)+" "+strings.Join(env, " "))
	return "ada", r.fail
}

// newRoutedHarness has a repository with remote open on an SSH server, and a
// saved configuration with a token for a private server.
func newRoutedHarness(t *testing.T, remote string, account hostingAccount) (*gitReadyHarness, *routedSession) {
	session := &routedSession{}
	h := newMachineHarness(t, func(_ *gitReadyReads, a *app) {
		profile := sshworkspace.Profile{ID: "build", Name: "build", Host: "build.example.com", Port: 22}
		a.settings.SSHProfiles = []sshworkspace.Profile{profile}
		a.location = workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: "/srv/api"}
		a.path = a.location.String()
		a.session = session
		a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{remote}}}
		a.settings.HostingAccounts = []hostingAccount{account}
		_ = a.sshSecrets().Set(hostingSecretRef(account), "secret-token")
	}, func([]string) (string, string, int) {
		return "git=/usr/bin/git\nversion=git version 2.47.1\nsystem=Debian\nuser=ada\n", "", 0
	})
	return h, session
}

func TestEachRepositoryChoosesHowItsServerIsReached(t *testing.T) {
	account := hostingAccount{ID: "lab", Name: "Company GitLab", Provider: hostingProviderGitLab, URL: "http://gitlab.internal"}
	h, session := newRoutedHarness(t, "http://gitlab.internal/team/api.git", account)
	h.a.applyHostingAccess(session)
	if session.route != repository.HostingRouteUsual {
		t.Fatalf("a repository nobody chose for takes %q", session.route)
	}
	h.openThere(gitReadyHosting)
	if h.a.gitReady.tab != gitReadyHosting || h.a.hostingRouteInUse() != repository.HostingRouteMachine {
		t.Fatalf("tab %v, way %q", h.a.gitReady.tab, h.a.hostingRouteInUse())
	}
	h.click("My saved configuration, from that machine")
	if session.route != repository.HostingRouteThrough || !strings.Contains(strings.Join(session.env, " "), "GITLAB_TOKEN=secret-token") {
		t.Fatalf("through: %q %v", session.route, session.env)
	}
	if !h.tt.HasText("This server speaks HTTP, not HTTPS") {
		t.Error("nothing warns that the machine can read the token")
	}
	h.click("Check the access")
	h.wait("the check", func() bool { return h.a.gitReady.there.route.done })
	if len(session.checked) != 1 || !strings.HasPrefix(session.checked[0], "through gitlab ") || !h.tt.HasText("Signed in as ada") {
		t.Errorf("checked %v", session.checked)
	}
	session.fail = errors.New("glab: gitlab.internal:80: forwarding is not allowed by the SSH server")
	h.click("Check the access")
	h.wait("the refusal", func() bool { return h.a.gitReady.there.route.problem != "" })
	if !strings.HasPrefix(h.a.gitReady.there.route.problem, "The SSH server does not allow forwarding") {
		t.Errorf("problem = %q", h.a.gitReady.there.route.problem)
	}
	h.click("That machine's own sign-in")
	if session.route != repository.HostingRouteMachine || strings.Contains(strings.Join(session.env, " "), "secret-token") {
		t.Fatalf("own sign-in: %q %v", session.route, session.env)
	}
	saved := loadAppSettings(h.a.pathUserData)
	if saved.HostingRoutes["ssh://build/srv/api"] != repository.HostingRouteMachine {
		t.Errorf("saved %v", saved.HostingRoutes)
	}
	// The same folder of another machine has a choice of its own.
	h.a.location.ProfileID = "other"
	if route := h.a.chosenHostingRoute(); route != repository.HostingRouteUsual {
		t.Errorf("the other machine takes %q", route)
	}
	h.a.location = workspace.Location{}
	h.a.path, h.a.snapshot.Root = nativePath("/work/api"), nativePath("/work/api")
	if h.a.applyHostingAccess(session); session.route != repository.HostingRouteUsual || !strings.Contains(strings.Join(session.env, " "), "secret-token") {
		t.Errorf("a repository here: %q %v", session.route, session.env)
	}
}

func TestAServerOutOfReachPointsToTheMachine(t *testing.T) {
	account := hostingAccount{ID: "tea", Name: "Tea", Provider: hostingProviderGitea, URL: "https://gitea.internal"}
	h, session := newRoutedHarness(t, "https://gitea.internal/team/api.git", account)
	session.fail = errors.New("gitea: dial tcp: lookup gitea.internal: no such host")
	h.openThere(gitReadyHosting)
	h.click("Check the access")
	h.wait("the failure", func() bool { return h.a.gitReady.there.route.problem != "" })
	h.has("This computer did not reach the server. If the repository's machine can, choose to connect from there")
	h.a.failChangeRequests(session.fail)
	if h.a.changeRequests.errRemedy != forge.HintNotFromHere {
		t.Errorf("remedy = %q", h.a.changeRequests.errRemedy)
	}
}

func TestOnlyToolsWithALoginRunThere(t *testing.T) {
	account := hostingAccount{ID: "tea", Name: "Tea", Provider: hostingProviderGitea, URL: "https://gitea.internal"}
	h, session := newRoutedHarness(t, "https://gitea.internal/team/api.git", account)
	h.openThere(gitReadyHosting)
	h.a.chooseHostingRoute(repository.HostingRouteMachine)
	h.a.settings.HostingRoutes = map[string]repository.HostingRoute{"ssh://build/srv/api": repository.HostingRouteMachine}
	h.a.applyHostingAccess(session)
	if session.route != repository.HostingRouteUsual || h.a.hostingRouteInUse() != repository.HostingRouteHere {
		t.Errorf("Gitea: %q, %q", session.route, h.a.hostingRouteInUse())
	}
}

func TestSettingsOfARemoteFolderMoveToItsMachine(t *testing.T) {
	account := hostingAccount{ID: "tea", Name: "Tea", Provider: hostingProviderGitea, URL: "https://gitea.internal"}
	h, _ := newRoutedHarness(t, "https://gitea.internal/team/api.git", account)
	old := cleanRecentPath("/srv/api")
	h.a.settings.HostingBindings = map[string]hostingBinding{old: {ProfileID: "tea", Project: "team/api"}}
	h.a.recentRepositories = nil
	if h.a.adoptRemoteRepositorySettings(); len(h.a.settings.HostingBindings) != 1 {
		t.Error("a machine never opened took the choice of another")
	}
	h.a.recentRepositories = []recentRepository{{Path: "ssh://build/srv/api"}}
	h.a.adoptRemoteRepositorySettings()
	if got := h.a.settings.HostingBindings["ssh://build/srv/api"]; got.ProfileID != "tea" {
		t.Errorf("bindings = %v", h.a.settings.HostingBindings)
	}
}

func TestMachineHostingScreenshots(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("set MYGO_SHOTS to a folder")
	}
	account := hostingAccount{ID: "lab", Name: "Company GitLab", Provider: hostingProviderGitLab, URL: "http://gitlab.internal"}
	for _, language := range []string{"en", "zh-Hans"} {
		h, _ := newRoutedHarness(t, "http://gitlab.internal/team/api.git", account)
		previous := currentLanguage
		currentLanguage, h.a.settings.Language = language, language
		t.Cleanup(func() { currentLanguage = previous })
		h.openThere(gitReadyHosting)
		saveScreenshot(t, dir, "machine-hosting-own-"+language, h.tt)
		h.a.chooseHostingRoute(repository.HostingRouteThrough)
		redraw()
		h.tt.Frame()
		h.tt.Frame()
		saveScreenshot(t, dir, "machine-hosting-through-"+language, h.tt)
		h.a.chooseGitMachine(false)
		redraw()
		h.tt.Frame()
		h.tt.Frame()
		saveScreenshot(t, dir, "machine-hosting-local-"+language, h.tt)
	}
}
