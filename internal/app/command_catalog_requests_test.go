package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
)

func paletteSpec(t *testing.T, id commandID) commandSpec {
	t.Helper()
	for _, spec := range staticCommandSpecs() {
		if spec.ID == id {
			return spec
		}
	}
	t.Fatalf("the palette has no %q", id)
	return commandSpec{}
}

func TestPaletteActsOnTheChosenRequest(t *testing.T) {
	h, session := actionTestApp(t)
	ctx := commandContext{App: h.app}
	h.app.changeRequests.standing.Offers = append(h.app.changeRequests.standing.Offers, forge.Offer{Kind: forge.ActionApprove})
	for id, title := range map[commandID]string{
		"requests/merge": "", "requests/close": "Close request", "requests/draft": "Convert to draft", "requests/approve": "Approve pull request",
	} {
		spec := paletteSpec(t, id)
		if state := spec.resolve(ctx); !state.Enabled {
			t.Fatalf("%s is off: %q", id, state.DisabledReason)
		}
		before := len(session.recorded())
		spec.Run(ctx)
		if h.app.confirm == nil || title != "" && h.app.confirm.title != title {
			t.Fatalf("%s did not ask first: %+v", id, h.app.confirm)
		}
		if len(session.recorded()) != before {
			t.Fatalf("%s reached the server before the answer", id)
		}
		h.app.cancelConfirm()
	}
	if state := paletteSpec(t, "requests/reopen").resolve(ctx); state.Enabled || state.DisabledReason == "" {
		t.Fatalf("an open request can be reopened: %+v", state)
	}
	// A request that is not on screen is not acted on.
	h.app.setWorkspaceTab(sectionChanges)
	state := paletteSpec(t, "requests/merge").resolve(ctx)
	if state.Enabled || state.FixID != "workspace/pull-requests" {
		t.Fatalf("merge off the page: %+v", state)
	}
	paletteSpec(t, state.FixID)
	paletteSpec(t, "workspace/issues")
}

func TestPaletteReadsAndRerunsChecks(t *testing.T) {
	h := openChecks(t, &checksSession{log: "2026-12-24T03:29:28.3Z ##[error]Tests failed\n"}, true)
	ctx := commandContext{App: h.app}
	rerun := paletteSpec(t, "requests/rerun-failed")
	if state := rerun.resolve(ctx); !state.Enabled {
		t.Fatalf("re-run is off: %q", state.DisabledReason)
	}
	rerun.Run(ctx)
	if h.app.confirm == nil || h.app.confirm.title != "Re-run failed checks" {
		t.Fatalf("re-run did not ask: %+v", h.app.confirm)
	}
	h.app.cancelConfirm()
	paletteSpec(t, "requests/check-log").Run(ctx)
	if log := &h.app.changeRequests.checkLog; !log.open || !log.check.Failed() {
		t.Fatalf("the failed check's log did not open: %+v", log.check)
	}
	h.app.changeRequests.standing.CanRerun = false
	if rerun.resolve(ctx).Enabled {
		t.Fatal("a reader can re-run checks")
	}
}

func TestPaletteOpensANewIssue(t *testing.T) {
	h, _ := actionTestApp(t)
	ctx := commandContext{App: h.app}
	spec := paletteSpec(t, "issues/new")
	h.app.issues = issuesUIState{}
	if state := spec.resolve(ctx); state.Enabled || state.FixID != "workspace/issues" {
		t.Fatalf("before the page was read: %+v", state)
	}
	h.app.issues.loaded = true
	if state := spec.resolve(ctx); !state.Enabled {
		t.Fatalf("off: %q", state.DisabledReason)
	}
	spec.Run(ctx)
	if h.app.workspaceTab != sectionIssues || !h.app.issues.creating {
		t.Fatal("the form did not open")
	}
	h.app.issues.readOnly, h.app.issues.loading = forge.HintGiteaNoIssues, false
	if spec.resolve(ctx).Enabled {
		t.Fatal("a reader can write issues")
	}
}

func TestPaletteOpensRepositoriesOnHome(t *testing.T) {
	asked := make(chan struct{}, 1)
	original := chooseRepositoryFolder
	chooseRepositoryFolder = func(mygo.OpenDialogOptions) ([]string, error) {
		asked <- struct{}{}
		return nil, nil
	}
	t.Cleanup(func() { chooseRepositoryFolder = original })
	for _, id := range []commandID{"repository/clone", "repository/open-remote", "repository/open-folder"} {
		s, tt, _ := newShellTester(t, repository.Snapshot{})
		page := readyShellTab(s, "/work/one")
		s.activate(s.indexOf(page))
		paletteSpec(t, id).Run(commandContext{Shell: s, App: page.app})
		tt.Frame()
		tt.Frame()
		home := s.activeTab()
		if !home.isHome() || s.indexOf(page) < 0 {
			t.Fatalf("%s did not go to Home and leave the repository open", id)
		}
		switch id {
		case "repository/clone":
			if !home.app.cloneOpen {
				t.Fatal("the clone form is not open")
			}
		case "repository/open-remote":
			if !home.app.ssh.workspaceOpen {
				t.Fatal("the remote dialog is not open")
			}
		default:
			<-asked
		}
	}
}

func TestPaletteSplitsAndClosesTerminals(t *testing.T) {
	h, peers, _ := monitoredTerminalTestApp(t)
	ctx := commandContext{App: h.app}
	paletteSpec(t, "terminal/split-right").Run(ctx)
	h.waitFor(t, "the split", func() bool { return len(h.app.term.sessions) == 2 && h.app.term.sessions[1].pane != nil })
	peer := <-peers
	t.Cleanup(func() { _ = peer.Close() })
	paletteSpec(t, "terminal/maximize").Run(ctx)
	if !h.app.term.panelMaximized {
		t.Fatal("not maximized")
	}
	paletteSpec(t, "terminal/close-all").Run(ctx)
	if h.app.confirm == nil || h.app.confirm.title != "Close all terminals" {
		t.Fatalf("closing all did not ask: %+v", h.app.confirm)
	}
	h.app.acceptConfirm()
	if len(h.app.term.sessions) != 0 || paletteSpec(t, "terminal/close-all").resolve(ctx).Enabled {
		t.Fatal("the terminals are still open")
	}
}

// Listing the commands must not announce the limit; only opening one does.
func TestPaletteListsNewTerminalQuietlyAtTheLimit(t *testing.T) {
	running := map[*terminal.Terminal]bool{}
	h := menuTestApp(t)
	h.app.term.panelOpen = true
	for range terminalSessionLimit {
		giveTerminal(t, h.app, running, false, false)
	}
	before := len(h.app.pendingToasts)
	if paletteSpec(t, "terminal/new").resolve(commandContext{App: h.app}).Enabled || len(h.app.pendingToasts) != before {
		t.Fatal("the limit was announced by listing the command")
	}
}

func TestPaletteStartsARequestTheWayTheServerTakesIt(t *testing.T) {
	h, _ := actionTestApp(t)
	ctx := commandContext{App: h.app}
	spec := paletteSpec(t, "requests/new")
	if state := spec.resolve(ctx); !state.Enabled {
		t.Fatalf("off: %q", state.DisabledReason)
	}
	// The form says by itself what a token that only reads cannot do, and it
	// opens before the page was read.
	h.app.changeRequests.readOnly = forge.HintGitHubReadOnly
	h.app.changeRequests.provider = ""
	if state := spec.resolve(ctx); !state.Enabled {
		t.Fatalf("off for a reader: %q", state.DisabledReason)
	}
	spec.Run(ctx)
	if !h.app.newRequest.open {
		t.Fatal("the form did not open")
	}
	h.app.changeRequests.provider = forge.Gerrit
	if spec.resolve(ctx).Enabled {
		t.Fatal("a Gerrit project has no request form")
	}
}
