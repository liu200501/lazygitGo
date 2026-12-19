package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestGiteaHostingEnvironment(t *testing.T) {
	account := hostingAccount{Provider: hostingProviderGitea, URL: "https://gitea.example.com"}
	if got := hostingEnvironment(account, "tok", "team/app"); !slices.Equal(got, []string{
		"GITEA_URL=https://gitea.example.com", "GITEA_REPO=team/app", "GITEA_TOKEN=tok",
	}) {
		t.Fatalf("environment = %q", got)
	}
	if got := hostingLoginEnvironment(account, ""); !slices.Equal(got, []string{"GITEA_URL=https://gitea.example.com"}) {
		t.Fatalf("login environment = %q", got)
	}
	if hostingProviderName(hostingProviderGitea) != "Gitea" || hostingProviderForName("Gitea") != hostingProviderGitea ||
		hostingProviderIcon("Gitea") != giteaIcon {
		t.Fatal("Gitea is not a named provider")
	}
	if string(repository.PullRequestGitea) != hostingProviderGitea {
		t.Fatal("the app and the repository name Gitea differently")
	}
	accounts := normalizeHostingAccounts([]hostingAccount{{Provider: "Gitea", URL: "https://gitea.example.com", Name: "Home"}})
	if len(accounts) != 1 || accounts[0].Provider != hostingProviderGitea {
		t.Fatalf("accounts = %+v", accounts)
	}
	if got := defaultHostingIssuesURL(hostingProviderGitea, "https://gitea.example.com/team/app.git"); got != "https://gitea.example.com/team/app/issues" {
		t.Fatalf("issues = %q", got)
	}
}

func TestGiteaRequestLinks(t *testing.T) {
	item := forge.ChangeRequest{Provider: forge.Gitea, Number: 7, URL: "https://example.com/gitea/team/app/pulls/7"}
	if base, ok := giteaRequestBase(item.URL); !ok || base != "https://example.com/gitea/team/app" {
		t.Fatalf("base = %q", base)
	}
	for got, want := range map[string]string{
		requestBranchURL(item, "feature/x", false): "https://example.com/gitea/team/app/src/branch/feature/x",
		requestCommitURL(item, "abc"):              "https://example.com/gitea/team/app/commit/abc",
		requestSectionURL(item, "commits"):         "https://example.com/gitea/team/app/pulls/7/commits",
		requestSectionURL(item, "changes"):         "https://example.com/gitea/team/app/pulls/7/files",
		requestFileURL(item, "notes.txt"):          "https://example.com/gitea/team/app/pulls/7/files#diff-83348d283c1ba0b3b4d55fdc04c39a165b933125",
		changeRequestProviderName(forge.Gitea):     "Gitea",
		requestNumberText(item):                    "#7",
	} {
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	fork := item
	fork.CrossRepo, fork.SourceRepoURL = true, "https://example.com/gitea/grace/app"
	if got := requestBranchURL(fork, "topic", true); got != "https://example.com/gitea/grace/app/src/branch/topic" {
		t.Fatalf("fork branch = %q", got)
	}
	fork.SourceRepoURL = ""
	if got := requestBranchURL(fork, "topic", true); got != "" {
		t.Fatalf("unknown fork branch = %q", got)
	}
	if got := requestCheckoutCommand(forge.ChangeRequest{Provider: forge.Gitea, SourceBranch: "topic"}); got != "git fetch origin topic && git switch topic" {
		t.Fatalf("checkout = %q", got)
	}
}

func TestGiteaNewPullRequestAndIssuesPages(t *testing.T) {
	items := []forge.ChangeRequest{{Provider: forge.Gitea, Number: 7, URL: "https://git.example.com/team/app/pulls/7"}}
	if got := newChangeRequestURL(items); got != "https://git.example.com/team/app/compare" {
		t.Fatalf("new request page = %q", got)
	}
	if got := issuesURL(items); got != "https://git.example.com/team/app/issues" {
		t.Fatalf("issues page = %q", got)
	}
	if got := defaultNewChangeRequestURL(hostingProviderGitea, "https://codeberg.org/team/app"); got != "https://codeberg.org/team/app/compare" {
		t.Fatalf("default new request page = %q", got)
	}
	if got := defaultNewChangeRequestURL(hostingProviderGitea, ""); got != "" {
		t.Fatalf("default new request page without a project = %q", got)
	}
}
