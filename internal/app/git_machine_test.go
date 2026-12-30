package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/gitmachine"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

const machineProbe = "system=Debian GNU/Linux 12\nuser=root\nuid=0\nmanager=apt-get\n"

// newMachineHarness has a folder of a container open, where answer is what its
// shell says to each script.
func newMachineHarness(t *testing.T, change func(*gitReadyReads, *app), answer func(args []string) (stdout, stderr string, code int)) *gitReadyHarness {
	t.Helper()
	own := loadGitIdentities
	loadGitIdentities = func(context.Context) (gitidentity.Set, error) {
		return gitidentity.Set{Identities: []gitidentity.Identity{{Default: true, Name: "Ada Lovelace", Email: "ada@example.com"}, {Label: "Work", Name: "Ada Lovelace", Email: "ada@work.example"}}}, nil
	}
	t.Cleanup(func() { loadGitIdentities = own })
	client := newRemoteTestClient()
	client.runStreaming = func(_ context.Context, options sshworkspace.ExecOptions, name string, args ...string) (sshworkspace.ExecResult, error) {
		if name != "sh" {
			return sshworkspace.ExecResult{ExitCode: -1}, errors.New("not in a test")
		}
		stdout, stderr, code := answer(args)
		_, _ = options.Stdout.Write([]byte(stdout))
		_, _ = options.Stderr.Write([]byte(stderr))
		if code != 0 {
			return sshworkspace.ExecResult{ExitCode: code}, errors.New("failed")
		}
		return sshworkspace.ExecResult{}, nil
	}
	return newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, a *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
		reads.author = func(context.Context) (gitidentity.Author, error) {
			return gitidentity.Author{Name: "Ada Lovelace", Email: "ada@example.com"}, nil
		}
		a.location = workspace.Location{Kind: workspace.SSH, ProfileID: sshworkspace.ContainerProfile("docker", "api").ID, Root: "/srv/api"}
		a.path, a.snapshot.Root = a.location.String(), "/srv/api"
		a.plainRemote = &plainRemoteFolder{client: client, root: "/srv/api"}
		if change != nil {
			change(reads, a)
		}
	})
}

func (h *gitReadyHarness) openThere(tab gitReadyTab) {
	h.Helper()
	h.a.openMachineGitReady(tab)
	h.wait("the machine", func() bool { return !h.a.gitReady.there.reading && !h.a.gitReady.reading })
}

func TestMachineSetupTellsHowToInstallGit(t *testing.T) {
	h := newMachineHarness(t, nil, func([]string) (string, string, int) { return machineProbe, "", 0 })
	h.a.state = stateReady
	h.openThere(gitReadyGit)
	h.has("Put it in a terminal")
	h.has("This computer")
	h.has("Docker · api")
	h.has("Git is not installed")
	h.has("apt-get update && apt-get install git")
	h.has("What you install is gone when the container is recreated. Add Git to its image to keep it.")
	h.click("Identity")
	h.has("Install Git on Docker · api first. The name and email are kept in its configuration.")
	// The tabs of the two machines differ, and going back finds a like one.
	h.click("Push")
	h.click("This computer")
	if h.a.gitReady.tab != gitReadyKeys || h.a.gitReady.there.chosen {
		t.Fatalf("tab %d", h.a.gitReady.tab)
	}
	h.has("SSH keys")
	h.has("Git hosting")
	h.click("Docker · api")
	if h.a.gitReady.tab != gitReadyPush {
		t.Fatalf("tab %d", h.a.gitReady.tab)
	}
}

func TestMachineSetupSetsTheAuthorThereAfterAsking(t *testing.T) {
	var saved []string
	refuse := true
	h := newMachineHarness(t, nil, func(args []string) (string, string, int) {
		probe := machineProbe + "git=/usr/bin/git\nversion=git version 2.43.0\n"
		if len(args) == 2 {
			if len(saved) == 2 {
				probe += "name=" + saved[0] + "\nemail=" + saved[1] + "\n"
			}
			return probe, "", 0
		}
		if refuse {
			return "", "error: could not lock config file /root/.gitconfig: Read-only file system\n", 255
		}
		saved = args[3:]
		return "", "", 0
	})
	h.openThere(gitReadyIdentity)
	h.has("No name and email yet")
	there := &h.a.gitReady.there
	if there.name != "Ada Lovelace" || there.email != "ada@example.com" {
		t.Fatalf("not filled from this computer: %q %q", there.name, there.email)
	}
	h.click("Use ada@work.example")
	there.email = "nobody"
	h.click("Save there…")
	h.has("That does not look like an email address.")
	there.email = "ada@work.example"
	h.click("Save there…")
	if saved != nil || h.a.confirm == nil {
		t.Fatal("wrote without asking")
	}
	h.a.acceptConfirm()
	h.wait("the refusal", func() bool { return there.formError != "" })
	if !strings.Contains(there.formError, "Read-only file system") {
		t.Fatalf("error %q", there.formError)
	}
	refuse = false
	h.click("Save there…")
	h.a.acceptConfirm()
	h.wait("the author", func() bool { return there.state.Email != "" })
	h.has("Ada Lovelace <ada@work.example>")
	if !h.a.gitReady.open {
		t.Fatal("the setup closed")
	}
}

func TestMachineSetupChecksPushing(t *testing.T) {
	stderr := "debug1: Server host key: ssh-ed25519 SHA256:abc\nHost key verification failed.\n"
	h := newMachineHarness(t, func(_ *gitReadyReads, a *app) {
		a.path, a.location = `\\wsl.localhost\Ubuntu\home\ada\api`, workspace.Location{}
	}, nil)
	if _, ok := h.a.gitMachine(); !ok {
		t.Skip("there is no WSL on this system")
	}
	calls := machineGit
	t.Cleanup(func() { machineGit = calls })
	machineGit.read = func(context.Context, gitmachine.Runner) (gitmachine.State, error) {
		return gitmachine.State{Git: "/usr/bin/git", User: "ada"}, nil
	}
	var root, tried string
	machineGit.push = func(_ context.Context, _ gitmachine.Runner, folder, remote string) (gitmachine.Push, error) {
		root, tried = folder, remote
		return gitmachine.CheckPush(context.Background(), func(context.Context, string, string, ...string) (string, string, int, error) {
			return "remote=origin\nchosen=origin\nurl=git@github.com:ada/api.git\ntried=push\n", stderr, 128, nil
		}, folder, remote)
	}
	h.openThere(gitReadyPush)
	h.has("Open a repository on that machine to check it.")
	h.a.closeGitReady()
	h.a.session = &fakeSession{}
	h.a.snapshot = repository.Snapshot{Root: h.a.path, Remotes: []repository.Remote{{Name: "origin"}, {Name: "fork"}}}
	h.openThere(gitReadyPush)
	h.click("fork")
	h.click("Check pushing")
	h.wait("the check", func() bool { return h.a.gitReady.there.pushed != nil })
	if root != "/home/ada/api" || tried != "fork" {
		t.Fatalf("checked %q %q", root, tried)
	}
	h.has("WSL · Ubuntu has never connected to github.com.")
	h.has("SHA256:abc")
	h.has("ssh -T git@github.com")
	h.click("As Git chooses")
	if h.a.gitReady.there.pushed != nil {
		t.Fatal("the answer for another remote stayed")
	}
	stderr = "ERROR: Permission to ada/api.git denied to bob.\n"
	h.click("Check pushing")
	h.wait("the check", func() bool { return h.a.gitReady.there.pushed != nil })
	h.has("The account used there may not push to this repository.")
}

func TestMachineSetupSaysWhatFailedAndReadsAgain(t *testing.T) {
	lost := true
	h := newMachineHarness(t, nil, func([]string) (string, string, int) {
		if lost {
			return "", "sh: out of memory", 2
		}
		return machineProbe, "", 0
	})
	h.openThere(gitReadyGit)
	h.has("Docker · api cannot be read")
	h.has("sh: out of memory")
	lost = false
	h.click("Check again")
	h.wait("the machine", func() bool { return h.a.gitReady.there.read })
	h.has("Git is not installed")
}

// Run with MYGO_SHOTS set to a folder to look at the machine's part of the setup.
func TestGitReadyMachineScreenshots(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("MYGO_SHOTS is not set")
	}
	calls := machineGit
	t.Cleanup(func() { machineGit = calls })
	shot := func(name string, dark bool, language string, tab gitReadyTab, state gitmachine.State, then func(*app)) {
		t.Run(name, func(t *testing.T) {
			machineGit.read = func(context.Context, gitmachine.Runner) (gitmachine.State, error) { return state, nil }
			h := newMachineHarness(t, func(_ *gitReadyReads, a *app) {
				a.settings.Theme = "System"
				if language != "" {
					previous := currentLanguage
					currentLanguage, a.settings.Language = language, language
					t.Cleanup(func() { currentLanguage = previous })
				}
			}, nil)
			h.tt.SetDark(dark)
			h.a.snapshot.Remotes = []repository.Remote{{Name: "origin"}, {Name: "fork"}}
			if tab == gitReadyPush {
				h.a.session = &fakeSession{}
			}
			h.a.openGitReady(tab)
			h.a.gitReady.there.read, h.a.gitReady.there.state, h.a.gitReady.there.chosen = true, state, true
			h.wait("this computer", func() bool { return !h.a.gitReady.reading })
			if then != nil {
				then(h.a)
			}
			for range 6 {
				h.updated.flushPending()
				redraw()
				h.tt.Frame()
			}
			saveScreenshot(t, dir, "ready-machine-"+name, h.tt)
		})
	}
	bare := func() gitmachine.State {
		state, _ := gitmachine.Read(context.Background(), func(context.Context, string, string, ...string) (string, string, int, error) {
			return machineProbe, "", 0, nil
		})
		return state
	}()
	with := bare
	with.Git, with.VersionKnown, with.Version = "/usr/bin/git", true, repository.GitVersionInfo{Major: 2, Minor: 43}
	shot("missing", true, "", gitReadyGit, bare, func(a *app) { a.state = stateReady })
	shot("missing-zh", false, "zh-Hans", gitReadyGit, bare, nil)
	shot("git", true, "", gitReadyGit, with, nil)
	shot("identity-zh", false, "zh-Hans", gitReadyIdentity, with, func(a *app) { a.gitReady.there.name, a.gitReady.there.email = "Ada Lovelace", "ada@example.com" })
	unknown := &gitmachine.Push{Outcome: gitmachine.UnknownHost, Remote: "origin", URL: "git@github.com:ada/api.git", Host: "github.com", User: "git", SSH: true, Fingerprint: "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU", Detail: "Host key verification failed.\nfatal: Could not read from remote repository."}
	shot("push", true, "", gitReadyPush, with, func(a *app) { a.gitReady.there.pushed = unknown })
	shot("push-zh", false, "zh-Hans", gitReadyPush, with, func(a *app) {
		a.gitReady.there.pushed = &gitmachine.Push{Outcome: gitmachine.CanPush, Remote: "origin", URL: "git@github.com:ada/api.git", Host: "github.com", SSH: true}
	})
}
