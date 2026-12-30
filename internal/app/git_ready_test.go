package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshkeys"
)

// quietGitReady is a computer with nothing on it, which no test can change.
func quietGitReady() gitReadyReads {
	return gitReadyReads{
		search:       func(context.Context) repository.GitSearch { return repository.GitSearch{} },
		author:       func(context.Context) (gitidentity.Author, error) { return gitidentity.Author{}, nil },
		repositories: func(context.Context, []string) []gitidentity.RepositoryAuthor { return nil },
		explain: func(context.Context, gitidentity.Set, string) (gitidentity.Explanation, error) {
			return gitidentity.Explanation{}, gitidentity.ErrNotRepository
		},
		installer: func() (repository.GitInstaller, bool) { return repository.GitInstaller{}, false },
		install:   func(context.Context, repository.GitInstaller) error { return errors.New("not in a test") },
		gitHub:    func(context.Context, string) repository.GitHubSignIn { return repository.GitHubSignIn{} },
		signIn: func(context.Context, string, bool, func(repository.GitHubCode)) error {
			return errors.New("not in a test")
		},
		readKey:    func(string) (sshkeys.Key, error) { return sshkeys.Key{}, sshkeys.ErrNotKey },
		keys:       func([]string, []string) ([]sshkeys.Key, error) { return nil, nil },
		keysFolder: func() string { return "" },
		generate:   func(string, string, string) (sshkeys.Key, error) { return sshkeys.Key{}, errors.New("not in a test") },
		try:        func(context.Context, string, string, string) sshkeys.Result { return sshkeys.Result{} },
		fullName:   func() string { return "" },
	}
}

var (
	readyGit = repository.GitInfo{Installed: true, VersionKnown: true, Version: repository.GitVersionInfo{Major: 2, Minor: 51}, Path: "/usr/local/bin/git"}
	winget   = repository.GitInstaller{Command: []string{"winget", "install", "--id", "Git.Git"}, Run: true}
)

type gitReadyHarness struct {
	*testing.T
	a       *app
	tt      *ui.Tester
	updated *updates
}

func newGitReadyHarness(t *testing.T, width, height float32, change func(*gitReadyReads, *app)) *gitReadyHarness {
	t.Helper()
	(&fakeHost{}).use(t)
	reads, home, save := gitReady, gitReadyOnHome, saveDefaultAuthor
	t.Cleanup(func() { gitReady, gitReadyOnHome, saveDefaultAuthor = reads, home, save })
	gitReady, gitReadyOnHome = quietGitReady(), true
	h := &gitReadyHarness{T: t, a: newApp(nil), updated: newUpdates()}
	h.a.pathUserData, h.a.state = t.TempDir(), stateEmpty
	h.a.detectGit, h.a.update = nil, h.updated.update
	change(&gitReady, h.a)
	h.tt = ui.NewTester(h.a.view, width, height)
	t.Cleanup(h.tt.Close)
	h.tt.Frame()
	h.wait("the look at the machine", func() bool { return h.a.gitReady.read })
	return h
}

func (h *gitReadyHarness) wait(what string, done func() bool) {
	h.Helper()
	h.updated.pump(h.T, h.tt, what, done)
	redraw()
	h.tt.Frame()
	h.tt.Frame()
}

func (h *gitReadyHarness) click(label string) {
	h.Helper()
	if err := h.tt.Click(label); err != nil {
		h.Fatalf("%v: %q", err, h.tt.Texts())
	}
	redraw()
	h.tt.Frame()
}

func (h *gitReadyHarness) has(text string) {
	h.Helper()
	if !h.tt.HasText(text) {
		h.Fatalf("no %q in %q", text, h.tt.Texts())
	}
}

func TestHomeTakesANewComputerToItsFirstCommit(t *testing.T) {
	installed, author := false, gitidentity.Author{}
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch {
			if installed {
				return repository.GitSearch{Current: readyGit}
			}
			return repository.GitSearch{}
		}
		reads.author = func(context.Context) (gitidentity.Author, error) { return author, nil }
		reads.installer = func() (repository.GitInstaller, bool) { return winget, true }
		reads.install = func(context.Context, repository.GitInstaller) error { installed = true; return nil }
	})
	h.has("Git is not installed")
	h.has("Check again")
	h.click("Install Git")
	if installed || h.a.confirm == nil || !strings.Contains(h.a.confirm.badges[0].value, "winget install") {
		t.Fatalf("did not show the command first: %+v", h.a.confirm)
	}
	h.a.acceptConfirm()
	h.wait("Git", func() bool { return h.a.gitReady.usable() })
	h.has("Git is ready")

	h.a.gitReady.name = "Ada Lovelace"
	h.click("Save name and email")
	h.has("Enter a name and an email.")
	h.a.gitReady.email = "ada at home"
	h.click("Save name and email")
	h.has("That does not look like an email address.")
	h.a.gitReady.email = " ada@example.com "
	saveDefaultAuthor = func(_ context.Context, name, email, _ string) error {
		author = gitidentity.Author{Name: name, Email: email}
		return nil
	}
	h.click("Save name and email")
	h.wait("the author", func() bool { return h.a.gitReady.author.Email == "ada@example.com" })
	h.has("Git knows who you are")
	h.has("Connect an account (optional)")
	h.click("Done")
	if h.tt.HasText("Get started with Git") {
		t.Fatal("the card stays when all is done")
	}
	h.has("Git 2.51.0")
	h.click("Git setup")
	if !h.a.gitReady.open || !h.a.modalOpen() {
		t.Fatal("the header does not open the setup")
	}
}

func TestTheEmailOnHomeCanBeHidden(t *testing.T) {
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
		reads.author = func(context.Context) (gitidentity.Author, error) {
			return gitidentity.Author{Name: "Ada", Email: "ada@example.com"}, nil
		}
	})
	h.has("ada@example.com")
	chip, _ := h.tt.Find("Git setup")
	h.tt.MoveTo(ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2})
	h.tt.Frame()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "home-email-hover", h.tt)
	}
	before, _ := h.tt.Find("Hide email on Home")
	if before.X < chip.X || before.X+before.W > chip.X+chip.W || before.Y < chip.Y || before.Y+before.H > chip.Y+chip.H {
		t.Fatalf("the button is not inside the chip: %+v, %+v", before, chip)
	}
	h.click("Hide email on Home")
	if h.tt.HasText("ada@example.com") || !h.tt.HasText("Git 2.51.0") {
		t.Fatalf("hiding the email: %q", h.tt.Texts())
	}
	if !loadAppSettings(h.a.dataDir()).HideHomeEmail {
		t.Fatal("hiding the email was not saved")
	}
	if after, ok := h.tt.Find("Show email on Home"); !ok || after.X != before.X {
		t.Fatalf("the button moved from under the pointer: %+v, %+v", before, after)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "home-email-hidden", h.tt)
	}
	h.click("Show email on Home")
	h.has("ada@example.com")
}

func TestHomeAsksNothingOfAComputerThatIsReady(t *testing.T) {
	for name, change := range map[string]func(*gitReadyReads){
		"a default": func(reads *gitReadyReads) {
			reads.author = func(context.Context) (gitidentity.Author, error) {
				return gitidentity.Author{Name: "Ada", Email: "a@b.c"}, nil
			}
		},
		"only rules": func(*gitReadyReads) {
			loadGitIdentities = func(context.Context) (gitidentity.Set, error) {
				return gitidentity.Set{Identities: []gitidentity.Identity{{Default: true}, {Label: "Work", Name: "A", Email: "a@b.c",
					Rules: []gitidentity.Rule{{Kind: gitidentity.Folder, Value: "~/work/"}}}}}, nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			load := loadGitIdentities
			t.Cleanup(func() { loadGitIdentities = load })
			h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
				reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
				change(reads)
			})
			if h.a.showGitReadyCard() {
				t.Fatal("the card shows")
			}
		})
	}
}

func TestClosingTheGitCard(t *testing.T) {
	git := repository.GitInfo{}
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: git} }
	})
	h.click("Close Git setup")
	if h.a.settings.GitSetupHidden || h.a.showGitReadyCard() {
		t.Fatal("without Git, closing is for this run only")
	}
	h.a.gitReady.closed, git = false, readyGit
	h.a.readGitReady(true)
	h.wait("Git", func() bool { return h.a.gitReady.usable() })
	h.click("Close Git setup")
	if !loadAppSettings(h.a.pathUserData).GitSetupHidden {
		t.Fatal("asking for a name again was not put away for good")
	}
}

func TestGitPathIsCheckedBeforeItIsKept(t *testing.T) {
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch {
			return repository.GitSearch{Current: readyGit, Others: []repository.GitInfo{{Installed: true, Path: "/opt/git/bin/git"}}}
		}
	})
	h.a.openGitReady(gitReadyGit)
	h.wait("the dialog", func() bool { return !h.a.gitReady.reading })
	h.has("/opt/git/bin/git")
	h.a.useGit(filepath.Join(t.TempDir(), "nothing"))
	if h.a.settings.GitPath != "" || h.a.gitReady.pathError != "Not found" {
		t.Fatalf("path = %q, error = %q", h.a.settings.GitPath, h.a.gitReady.pathError)
	}
}

func TestGitHubSignInShowsTheCodeAndCanBeCancelled(t *testing.T) {
	ended := make(chan struct{})
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
		reads.gitHub = func(context.Context, string) repository.GitHubSignIn { return repository.GitHubSignIn{Tool: true} }
		reads.signIn = func(ctx context.Context, host string, _ bool, tell func(repository.GitHubCode)) error {
			tell(repository.GitHubCode{Code: "AB12-CD34", URL: "https://" + host + "/login/device"})
			<-ctx.Done()
			close(ended)
			return ctx.Err()
		}
	})
	h.a.openGitReady(gitReadyHosting)
	h.wait("the account", func() bool { return h.a.gitReady.gitHubRead })
	h.click("Browser sign-in")
	h.wait("the code", func() bool { return h.a.gitReady.code.Code != "" })
	h.has("AB12-CD34")
	var opened string
	h.a.openExternalURL = func(url string) { opened = url }
	h.click("Copy code and open GitHub")
	if opened != "https://github.com/login/device" {
		t.Fatalf("opened %q", opened)
	}
	h.click("Close Sign in to GitHub")
	<-ended
	if h.a.gitReady.signing != nil || h.a.gitReady.signInError != "" {
		t.Fatalf("closing left the sign-in: %q", h.a.gitReady.signInError)
	}
}

func TestAccessTokensAreInTheGitSetup(t *testing.T) {
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
	})
	h.a.openGitReady(gitReadyHosting)
	h.wait("the account", func() bool { return h.a.gitReady.gitHubRead })
	h.has("Connect your own Git server")
	h.click("Add a GitLab server")
	if state := &h.a.hostingAccess; !state.editing || state.provider != hostingProviderGitLab || state.url != "" {
		t.Fatalf("a GitLab server: editing %v, %q at %q", state.editing, state.provider, state.url)
	}
	h.click("Close editor and return to configurations")
	h.click("Add server")
	if !h.a.gitReady.open || !h.a.hostingAccess.editing {
		t.Fatalf("setup open = %v, editing = %v", h.a.gitReady.open, h.a.hostingAccess.editing)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "ready-token", h.tt)
	}
	// Leaving the editor keeps the setup, and leaving the setup forgets the rest.
	h.click("Close editor and return to configurations")
	if !h.a.gitReady.open || h.a.hostingAccess.editing {
		t.Fatal("the setup went with the editor")
	}
	h.tt.Key(0, ui.KeyEscape)
	redraw()
	h.tt.Frame()
	if h.a.gitReady.open || h.a.hostingAccess.open {
		t.Fatalf("after Escape: setup open = %v, tokens open = %v", h.a.gitReady.open, h.a.hostingAccess.open)
	}
}

func TestSSHKeyIsMadeAndTried(t *testing.T) {
	var keys []sshkeys.Key
	var tries []string
	h := newGitReadyHarness(t, 1280, 900, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
		reads.keys = func([]string, []string) ([]sshkeys.Key, error) { return slices.Clone(keys), nil }
		reads.generate = func(name, comment, passphrase string) (sshkeys.Key, error) {
			key := sshkeys.Key{Path: "/home/ada/.ssh/" + name, Public: "ssh-ed25519 AAAA", Type: "ed25519", Found: name == "id_ed25519"}
			keys = append(keys, key)
			return key, nil
		}
		reads.try = func(_ context.Context, host, key, trust string) sshkeys.Result {
			tries = append(tries, trust)
			if trust == "" {
				return sshkeys.Result{Outcome: sshkeys.UnknownHost, Fingerprint: "SHA256:abc"}
			}
			return sshkeys.Result{Account: "ada"}
		}
	})
	h.a.openGitReady(gitReadyKeys)
	h.wait("the keys", func() bool { return h.a.gitReady.keysRead })
	h.has("No SSH key yet")
	reads := 0
	gitReady.keys = func([]string, []string) ([]sshkeys.Key, error) { reads++; return slices.Clone(keys), nil }
	gitReady.keysFolder = func() string { return "/home/ada/.ssh" }
	h.click("Refresh SSH keys")
	h.wait("the refresh", func() bool { return !h.a.gitReady.keysReading })
	open := openFolder
	t.Cleanup(func() { openFolder = open })
	var opened string
	openFolder = func(path string) { opened = path }
	h.click("Open the .ssh folder")
	if reads != 1 || opened != "/home/ada/.ssh" {
		t.Fatalf("reads = %d, opened %q", reads, opened)
	}
	h.click("New key")
	h.a.gitReady.passphrase = "one"
	h.click("Make key")
	h.has("The passphrases differ.")
	h.a.gitReady.repeated = "one"
	h.click("Make key")
	h.wait("the key", func() bool { return len(h.a.gitReady.keys) == 1 })
	if h.a.gitReady.passphrase != "" {
		t.Fatal("the passphrase is kept")
	}
	h.click("Test connection")
	h.wait("the answer", func() bool { return h.a.gitReady.tried != nil })
	h.has("SHA256:abc")
	h.click("It matches: trust and connect")
	h.wait("the connection", func() bool { return h.a.gitReady.tried != nil })
	h.has("Connected to github.com as ada.")
	if !slices.Equal(tries, []string{"", "SHA256:abc"}) {
		t.Fatalf("tries = %q", tries)
	}
	h.a.beginSSHKey()
	if h.a.gitReady.keyName != "id_ed25519_github" {
		t.Fatalf("second key = %q", h.a.gitReady.keyName)
	}
}

func TestSSHKeyFromAnotherFolderIsKeptInTheList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work key")
	h := newGitReadyHarness(t, 1280, 900, func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
		reads.readKey = func(chosen string) (sshkeys.Key, error) {
			if chosen != path {
				return sshkeys.Key{}, sshkeys.ErrPuTTY
			}
			return sshkeys.Key{Path: path}, nil
		}
		reads.keys = func(_, added []string) (keys []sshkeys.Key, _ error) {
			for _, path := range added {
				keys = append(keys, sshkeys.Key{Path: path, Type: "ed25519", Added: true})
			}
			return keys, nil
		}
	})
	choose := chooseRepositoryFolder
	t.Cleanup(func() { chooseRepositoryFolder = choose })
	chosen := "other.ppk"
	chooseRepositoryFolder = func(mygo.OpenDialogOptions) ([]string, error) { return []string{chosen}, nil }
	h.a.openGitReady(gitReadyKeys)
	h.wait("the keys", func() bool { return h.a.gitReady.keysRead })
	h.click("Add existing key…")
	h.wait("the refusal", func() bool { return h.a.gitReady.keysError != "" })
	chosen = path
	for range 2 {
		h.click("Add existing key…")
		h.wait("the key", func() bool { return h.a.gitReady.key == path && !h.a.gitReady.keysReading })
	}
	if kept := loadAppSettings(h.a.pathUserData).SSHKeyPaths; !slices.Equal(kept, []string{path}) {
		t.Fatalf("kept %q", kept)
	}
	h.click("Remove key work key from the list")
	h.wait("the removal", func() bool { return len(h.a.gitReady.keys) == 0 })
	if kept := loadAppSettings(h.a.pathUserData).SSHKeyPaths; len(kept) != 0 {
		t.Fatalf("still kept %q", kept)
	}
}

func TestScannedFoldersAreLocalRepositories(t *testing.T) {
	got := scannedFolders([]recentRepository{{Path: "/a"}, {Path: "/a"}, {Path: "/plain", EditorOnly: true}, {Path: "ssh://host/x"}, {Path: `\\wsl.localhost\Ubuntu\x`}, {Path: "/b"}})
	if !slices.Equal(got, []string{"/a", "/b"}) {
		t.Fatalf("folders = %q", got)
	}
}

func TestSSHKeysPageFitsTheServer(t *testing.T) {
	for host, want := range map[string]string{"github.com": "https://github.com/settings/ssh/new", "gitlab.example.org": "https://gitlab.example.org/-/user_settings/ssh_keys",
		"git.example.org": "https://git.example.org", "-oProxyCommand=x": "", "": ""} {
		if got := sshKeysPage(host); got != want {
			t.Errorf("%q: %q", host, got)
		}
	}
}

// Run with MYGO_SHOTS set to a folder to look at the setup.
func TestGitReadyScreenshots(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("MYGO_SHOTS is not set")
	}
	recent := []recentRepository{{Path: "/work/lazygit", LastOpened: timeNow()}, {Path: "/work/site", LastOpened: timeNow()}}
	work := gitidentity.Identity{Label: "Work", Name: "Ada Lovelace", Email: "ada@work.example", Rules: []gitidentity.Rule{{Kind: gitidentity.Remote, Value: "gitlab.work.example"}}}
	home := gitidentity.Identity{Default: true, Name: "Ada Lovelace", Email: "ada@example.com"}
	load := loadGitIdentities
	loadGitIdentities = func(context.Context) (gitidentity.Set, error) {
		return gitidentity.Set{Identities: []gitidentity.Identity{home, work}}, nil
	}
	t.Cleanup(func() { loadGitIdentities = load })
	shot := func(name string, width, height float32, dark bool, language string, change func(*gitReadyReads, *app), then func(*gitReadyHarness)) {
		t.Run(name, func(t *testing.T) {
			h := newGitReadyHarness(t, width, height, func(reads *gitReadyReads, a *app) {
				a.settings.Theme, a.recentRepositories = "System", slices.Clone(recent)
				if language != "" {
					previous := currentLanguage
					currentLanguage, a.settings.Language = language, language
					t.Cleanup(func() { currentLanguage = previous })
				}
				reads.installer = func() (repository.GitInstaller, bool) { return winget, true }
				change(reads, a)
			})
			h.tt.SetDark(dark)
			if then != nil {
				then(h)
			}
			for range 6 {
				h.updated.flushPending()
				redraw()
				h.tt.Frame()
			}
			saveScreenshot(t, dir, "ready-"+name, h.tt)
		})
	}
	missing := func(*gitReadyReads, *app) {}
	with := func(reads *gitReadyReads, _ *app) {
		reads.search = func(context.Context) repository.GitSearch {
			return repository.GitSearch{Current: readyGit, Others: []repository.GitInfo{{Installed: true, VersionKnown: true, Version: repository.GitVersionInfo{Major: 2, Minor: 39}, Path: "/usr/bin/git"}}}
		}
	}
	nameless := func(reads *gitReadyReads, a *app) {
		with(reads, a)
		loadGitIdentities = func(context.Context) (gitidentity.Set, error) { return gitidentity.Set{}, nil }
	}
	ready := func(reads *gitReadyReads, a *app) {
		with(reads, a)
		loadGitIdentities = func(context.Context) (gitidentity.Set, error) {
			return gitidentity.Set{Identities: []gitidentity.Identity{home, work}}, nil
		}
		reads.author = func(context.Context) (gitidentity.Author, error) {
			return gitidentity.Author{Name: home.Name, Email: home.Email}, nil
		}
		reads.gitHub = func(context.Context, string) repository.GitHubSignIn { return repository.GitHubSignIn{Tool: true} }
		reads.keysFolder = func() string { return filepath.FromSlash("/h/.ssh") }
		reads.keys = func([]string, []string) ([]sshkeys.Key, error) {
			return []sshkeys.Key{{Path: "/h/.ssh/id_ed25519", Type: "ed25519", Comment: "ada@example.com", Found: true}, {Path: "/h/.ssh/id_work", Type: "ed25519", Comment: "ada@work.example"}, {Path: "/media/usb/id_backup", Added: true, Missing: true}}, nil
		}
	}
	open := func(tab gitReadyTab, more func(*gitReadyHarness)) func(*gitReadyHarness) {
		return func(h *gitReadyHarness) {
			h.a.openGitReady(tab)
			h.wait("the dialog", func() bool {
				return !h.a.gitReady.reading && !h.a.gitReady.scanning && (tab != gitReadyKeys || h.a.gitReady.keysRead) && (tab != gitReadyHosting || h.a.gitReady.gitHubRead)
			})
			if more != nil {
				more(h)
			}
		}
	}
	shot("missing-dark", 1280, 800, true, "", missing, nil)
	shot("missing-zh", 1280, 800, false, "zh-Hans", missing, nil)
	shot("missing-narrow", 640, 800, true, "", missing, nil)
	shot("name-light", 1280, 800, false, "", nameless, nil)
	shot("name-zh", 1280, 800, true, "zh-Hans", nameless, nil)
	shot("last-step", 1280, 800, true, "", ready, func(h *gitReadyHarness) { h.a.gitReady.asked = true })
	shot("chip", 1280, 800, true, "", ready, nil)
	shot("git", 1280, 800, true, "", ready, open(gitReadyGit, nil))
	shot("identity", 1280, 800, true, "", ready, open(gitReadyIdentity, func(h *gitReadyHarness) {
		h.a.gitReady.suggestions = []gitidentity.Suggestion{{Identity: gitidentity.Identity{Name: "Ada L", Email: "ada@club.example"}, Folders: []string{"/a", "/b", "/c"}, Added: []gitidentity.Rule{{Kind: gitidentity.Remote, Value: "github.com/club"}}}}
		h.a.gitReady.folder, h.a.gitReady.explained = "/work/site", true
		h.a.gitReady.explanation = gitidentity.Explanation{RepositoryAuthor: gitidentity.RepositoryAuthor{Author: gitidentity.Author{Name: work.Name, Email: work.Email}}, Identity: work, Known: true, ByRule: true, Rule: work.Rules[0]}
	}))
	shot("accounts-zh", 1280, 800, false, "zh-Hans", ready, open(gitReadyHosting, nil))
	shot("code", 1280, 800, true, "", ready, open(gitReadyHosting, func(h *gitReadyHarness) {
		h.a.gitReady.signing, h.a.gitReady.signOpen, h.a.gitReady.code = func() {}, true, repository.GitHubCode{Code: "AB12-CD34", URL: "https://github.com/login/device"}
	}))
	shot("keys", 1280, 800, true, "", ready, open(gitReadyKeys, func(h *gitReadyHarness) {
		h.a.gitReady.key = "/h/.ssh/id_work"
		h.a.gitReady.tried = &sshkeys.Result{Outcome: sshkeys.UnknownHost, Fingerprint: "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU"}
	}))
	shot("new-key-zh", 1280, 800, false, "zh-Hans", ready, open(gitReadyKeys, func(h *gitReadyHarness) { h.a.beginSSHKey(); h.a.gitReady.passphrase = "x" }))
}
