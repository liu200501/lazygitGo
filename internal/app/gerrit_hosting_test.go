package app

import (
	"slices"
	"testing"
)

func TestGerritHostingEnvironmentKeepsContextProjectAndCredentials(t *testing.T) {
	accounts := normalizeHostingAccounts([]hostingAccount{{
		ID: "gerrit-test", Name: "Gerrit", Provider: hostingProviderGerrit,
		URL: "HTTPS://REVIEW.EXAMPLE.COM/gerrit/?ignored=yes", Username: " alice ",
	}})
	if len(accounts) != 1 {
		t.Fatalf("normalized accounts = %#v", accounts)
	}
	account := accounts[0]
	if account.URL != "https://review.example.com/gerrit" || account.Username != "alice" {
		t.Fatalf("account = %#v", account)
	}
	environment := gerritEnvironment(account, "http-secret", "platform/tools")
	for _, expected := range []string{
		"GERRIT_URL=https://review.example.com/gerrit",
		"GERRIT_REPO=platform/tools", "GERRIT_USERNAME=alice", "GERRIT_TOKEN=http-secret",
	} {
		if !slices.Contains(environment, expected) {
			t.Errorf("environment %q does not contain %q", environment, expected)
		}
	}
	anonymous := gerritEnvironment(account, "", "platform/tools")
	if slices.ContainsFunc(anonymous, func(value string) bool {
		return value == "GERRIT_TOKEN=http-secret" || value == "GERRIT_USERNAME=alice"
	}) {
		t.Fatalf("anonymous environment has credentials: %q", anonymous)
	}
}

func TestGerritProviderDoesNotAffectOtherProfileUsernames(t *testing.T) {
	accounts := normalizeHostingAccounts([]hostingAccount{{
		Provider: hostingProviderGitLab, URL: "https://gitlab.example.com", Username: "unused",
	}})
	if len(accounts) != 1 || accounts[0].Username != "" {
		t.Fatalf("unrelated account was changed incorrectly: %#v", accounts)
	}
}

func TestGerritHostingDraftPreservesContextAndUsername(t *testing.T) {
	a := &app{hostingAccess: hostingAccessUIState{
		provider: hostingProviderGerrit, name: "Review", url: "review.example.com/gerrit",
		username: "alice", project: "platform/tools",
	}}
	account, err := a.hostingDraft()
	if err != nil {
		t.Fatal(err)
	}
	if account.URL != "https://review.example.com/gerrit" || account.Username != "alice" || account.Project != "platform/tools" {
		t.Fatalf("account = %#v", account)
	}
	if got := defaultHostingIssuesURL(hostingProviderGerrit, "https://review.example.com/platform/tools"); got != "" {
		t.Fatalf("issues URL = %q", got)
	}
}
