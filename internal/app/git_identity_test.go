package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// identityHarness opens a repository under a home folder and a global Git
// configuration made for the test. The real ones are never read or written.
func identityHarness(t *testing.T, remote string) (*harness, string) {
	t.Helper()
	home := t.TempDir()
	config := filepath.Join(home, ".gitconfig")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if err := os.WriteFile(config, []byte("[user]\n\tname = Ada\n\temail = ada@home.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := loadGitIdentities
	loadGitIdentities = gitidentity.Load
	t.Cleanup(func() { loadGitIdentities = previous })
	dir := filepath.Join(home, "code", "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "a.txt")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 860)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "the author", func() bool { return a.userBanner.read && a.identity.loaded })
	h.tester.Frame()
	return h, dir
}

// openIdentity opens the repository's identity and waits for the identities it reads
// again, which must not go on after the test.
func (h *harness) openIdentity(t *testing.T) {
	t.Helper()
	h.app.identity.loaded = false
	h.app.openIdentity()
	h.waitFor(t, "the identities to be read again", func() bool { return h.app.identity.loaded })
}

func (h *harness) identityShot(t *testing.T, name string) {
	t.Helper()
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.finishFrames()
		saveScreenshot(t, shots, "identity-"+name, h.tester)
	}
}

func gitEmailIn(t *testing.T, dir string) string {
	t.Helper()
	command := exec.Command("git", "config", "user.email")
	command.Dir = dir
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(output))
}

func TestAnIdentityIsAddedReviewedAndUsed(t *testing.T) {
	h, dir := identityHarness(t, "git@gitlab.com:team/app.git")
	a := h.app
	config := filepath.Join(os.Getenv("HOME"), ".gitconfig")
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	a.openSettingsSection(settingsPageIdentities)
	h.refresh()
	h.clickButton(t, "Add identity")
	h.tester.Frame()
	a.identity.draft.Label, a.identity.draft.Email = "Work", "ada@work.example"
	a.identity.ruleKind, a.identity.ruleText = gitidentity.Remote, "https://gitlab.com/team/app.git"
	h.refresh()
	h.identityShot(t, "form")
	h.clickButton(t, "Save")
	h.waitFor(t, "the review", func() bool { return a.confirm != nil || a.identity.formError != "" })
	if a.identity.formError != "" {
		t.Fatal(a.identity.formError)
	}
	h.tester.Frame()
	h.identityShot(t, "review")
	if now, _ := os.ReadFile(config); string(now) != string(before) {
		t.Fatal("wrote before the user agreed")
	}
	if !a.identity.formOpen {
		t.Fatal("the review closed the form under it")
	}
	a.acceptConfirm()
	h.waitFor(t, "the new author", func() bool { return a.userBanner.email == "ada@work.example" })
	h.waitFor(t, "the identities", func() bool { return len(a.identity.set.Identities) == 2 })
	h.tester.Frame()
	h.identityShot(t, "settings")
	if a.identity.formOpen || gitEmailIn(t, dir) != "ada@work.example" {
		t.Fatal("the identity is not in use")
	}
	if copies, _ := os.ReadDir(filepath.Join(a.pathUserData, "git-config-backups")); len(copies) != 1 {
		t.Fatalf("%d backups of one file", len(copies))
	}
	a.closeSettings()
	h.openIdentity(t)
	h.refresh()
	h.identityShot(t, "repository")
	if want := "Work, by your rule for gitlab.com/team"; !h.tester.HasText(want) {
		t.Fatalf("no %q: %q", want, h.texts())
	}
}

func TestTheCommitBoxWarnsOfTheWrongIdentity(t *testing.T) {
	h, dir := identityHarness(t, "git@gitlab.com:team/app.git")
	a := h.app
	h.openSection(t, sectionChanges)
	if a.identity.warning.kind != identityFine {
		t.Fatalf("warns without a reason: %+v", a.identity.warning)
	}
	work := gitidentity.Identity{Label: "Work", File: "/none", Name: "Ada", Email: "ada@work.example",
		Rules: []gitidentity.Rule{{Kind: gitidentity.Remote, Value: "gitlab.com"}}}
	know := func() {
		a.identity.set.Identities = append(a.identity.set.Identities[:1:1], work)
		a.judgeIdentity()
		h.refresh()
		h.tester.Frame()
	}
	know()
	h.identityShot(t, "warning")
	if want := "You are committing as ada@home.example, but Work is for gitlab.com."; !h.tester.HasText(want) {
		t.Fatalf("no %q: %q", want, h.texts())
	}
	a.commitSummary = "still possible"
	if !a.canCommit() {
		t.Fatal("the warning blocks the commit")
	}

	h.clickButton(t, "Keep this identity here")
	h.waitFor(t, "the warning to go", func() bool { return a.identity.warning.kind == identityFine && !a.actionBusy })
	if gitEmailIn(t, dir) != "ada@home.example" {
		t.Fatal("keeping the identity changed it")
	}

	runGitIn(t, dir, "config", "--local", "--unset-all", acceptedAuthorTestKey)
	a.loadUserIdentity()
	h.waitFor(t, "the warning", func() bool { return a.identity.warning.kind == identityWrong })
	know()
	h.clickButton(t, "Use Work")
	h.waitFor(t, "the other identity", func() bool { return a.userBanner.email == "ada@work.example" && !a.actionBusy })
	if gitEmailIn(t, dir) != "ada@work.example" || a.identity.warning.kind != identityFine {
		t.Fatalf("not switched: %+v", a.identity.warning)
	}

	h.openIdentity(t)
	h.waitFor(t, "the identities", func() bool { return len(a.identity.set.Identities) == 1 })
	h.tester.Frame()
	h.clickButton(t, "Follow my rules")
	h.waitFor(t, "the rules", func() bool { return a.userBanner.email == "ada@home.example" && !a.actionBusy })
}

const acceptedAuthorTestKey = "lazygitgo.acceptedauthor"

func TestARepositoryWithoutAnAuthorSaysSo(t *testing.T) {
	t.Setenv("EMAIL", "")
	t.Setenv("GIT_AUTHOR_EMAIL", "")
	h, _ := identityHarness(t, "git@gitlab.com:team/app.git")
	if err := os.WriteFile(os.Getenv("GIT_CONFIG_GLOBAL"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.app.loadUserIdentity()
	h.waitFor(t, "the warning", func() bool { return h.app.identity.warning.kind == identityMissing })
	h.openSection(t, sectionChanges)
	h.tester.Frame()
	h.clickButton(t, "Choose identity")
	h.tester.Frame()
	h.identityShot(t, "missing")
	if !h.app.identity.open {
		t.Fatal("the dialog did not open")
	}
}

func TestChangedLines(t *testing.T) {
	for _, test := range []struct{ before, after, want string }{
		{"", "a\nb\n", "+a +b"},
		{"a\nb\n", "", "-a -b"},
		{"a\nb\nc\n", "a\nx\nc\n", "-b +x"},
		{"a\nb\nc\nd\n", "a\nc\nd\nb\n", "-b +b"},
		{"a\n", "a\n", ""},
	} {
		if got := strings.Join(changedLines(test.before, test.after), " "); got != test.want {
			t.Errorf("%q to %q gives %q, not %q", test.before, test.after, got, test.want)
		}
	}
}
