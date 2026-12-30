package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestCopyAndExportUseTheClickedConfiguration(t *testing.T) {
	a, tester, _ := recentTester(t)
	a.settings.HostingAccounts = normalizeHostingAccounts([]hostingAccount{
		{ID: "first", Name: "First", Provider: hostingProviderGitHub, URL: "https://github.com"},
		{ID: "second", Name: "Second", Provider: hostingProviderGitLab, URL: "https://gitlab.example.com"},
	})
	keychain := &fakeSSHKeychain{}
	a.sshSecretBackend = keychain
	if err := keychain.Set(string(hostingSecretRef(a.settings.HostingAccounts[1])), []byte("glpat-second")); err != nil {
		t.Fatal(err)
	}
	a.openHostingAccess()
	// Opened from a repository, as in use: every card is itself a button.
	a.hostingAccess.repoKey = "repo-key"
	redraw()
	tester.Frame()
	if err := tester.Click("Copy configuration Second"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if a.confirm == nil || !strings.Contains(a.confirm.message, "Second") {
		t.Fatalf("the confirmation must name the clicked configuration: %+v", a.confirm)
	}
	if _, switched := a.settings.HostingBindings["repo-key"]; switched {
		t.Fatal("pressing Copy must not also switch the repository to that configuration")
	}
	a.acceptConfirm()
	redraw()
	tester.Frame()
	got := tester.Clipboard()
	if !strings.Contains(got, "gitlab.example.com") || strings.Contains(got, "github.com") || !strings.Contains(got, "glpat-second") {
		t.Fatalf("clipboard must hold the clicked configuration with its token: %q", got)
	}
}

func TestExportUsesTheClickedConfiguration(t *testing.T) {
	a, tester, _ := recentTester(t)
	a.settings.HostingAccounts = normalizeHostingAccounts([]hostingAccount{
		{ID: "first", Name: "First", Provider: hostingProviderGitHub, URL: "https://github.com"},
		{ID: "second", Name: "Second", Provider: hostingProviderGitLab, URL: "https://gitlab.example.com"},
	})
	target := filepath.Join(t.TempDir(), "out.json")
	old := chooseSavePath
	chooseSavePath = func(mygo.SaveDialogOptions) (string, error) { return target, nil }
	defer func() { chooseSavePath = old }()
	a.openHostingAccess()
	a.hostingAccess.repoKey = "repo-key"
	redraw()
	tester.Frame()
	if err := tester.Click("Export configuration Second"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if a.confirm == nil || !strings.Contains(a.confirm.message, "Second") {
		t.Fatalf("confirmation = %+v", a.confirm)
	}
	a.acceptConfirm()
	var data []byte
	for i := 0; i < 100 && len(data) == 0; i++ {
		data, _ = os.ReadFile(target)
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(string(data), "gitlab.example.com") || strings.Contains(string(data), "github.com") {
		t.Fatalf("exported = %q", data)
	}
}

func TestAddDialogJSONModeAddsAndAppliesAPastedConfiguration(t *testing.T) {
	a, tester, _ := recentTester(t)
	keychain := &fakeSSHKeychain{}
	a.sshSecretBackend = keychain
	a.openHostingAccess()
	a.hostingAccess.repoKey = "repo-key"
	a.beginHostingProfile()
	redraw()
	tester.Frame()
	if err := tester.Click("JSON"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if !a.hostingAccess.jsonMode {
		t.Fatal("the JSON tab did not switch the dialog to JSON mode")
	}
	a.hostingAccess.jsonText = `{"provider":"gitlab","url":"https://gitlab.example.com","token":"glpat-pasted","name":"Pasted"}`
	redraw()
	tester.Frame()
	if err := tester.Click("Apply"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if len(a.settings.HostingAccounts) != 1 || a.settings.HostingAccounts[0].Name != "Pasted" {
		t.Fatalf("accounts = %+v", a.settings.HostingAccounts)
	}
	added := a.settings.HostingAccounts[0]
	if a.settings.HostingBindings["repo-key"].ProfileID != added.ID || a.hostingAccess.editing {
		t.Fatalf("pasted configuration not applied or dialog still editing: %+v", a.hostingAccess)
	}
	if token, found, _ := a.hostingToken(added); !found || token != "glpat-pasted" {
		t.Fatalf("token = %q %v", token, found)
	}
	// A bad paste adds nothing and says why.
	a.beginHostingProfile()
	a.hostingAccess.jsonMode, a.hostingAccess.jsonText = true, `{"provider":"svn"}`
	a.applyHostingJSON()
	if len(a.settings.HostingAccounts) != 1 || a.hostingAccess.err == "" {
		t.Fatalf("a bad paste must add nothing: %+v err=%q", a.settings.HostingAccounts, a.hostingAccess.err)
	}
}

func TestAddDialogJSONModeEnablesApplyAsTheTextIsTyped(t *testing.T) {
	a, tester, _ := recentTester(t)
	a.sshSecretBackend = &fakeSSHKeychain{}
	a.openHostingAccess()
	a.beginHostingProfile()
	a.hostingAccess.jsonMode = true
	redraw()
	tester.Frame()
	if err := tester.Click("Configuration JSON"); err != nil {
		t.Fatal(err)
	}
	// No redraw() from here on: typing alone must bring Apply to life.
	tester.Type(`{"provider":"gitlab","url":"https://gitlab.example.com","name":"Typed"}`)
	tester.Frame()
	if err := tester.Click("Apply"); err != nil {
		t.Fatal(err)
	}
	if len(a.settings.HostingAccounts) != 1 || a.settings.HostingAccounts[0].Name != "Typed" {
		t.Fatalf("accounts = %+v err=%q", a.settings.HostingAccounts, a.hostingAccess.err)
	}
}
