package app

import (
	"net/url"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

func TestGerritRequestLinks(t *testing.T) {
	item := forge.ChangeRequest{
		Provider: forge.Gerrit, Number: 42, PatchSet: 2, TargetBranch: "main",
		URL: "https://review.example.com/gerrit/c/platform%2Ftools/+/42",
	}
	wantQuery := "project:platform/tools branch:main status:open"
	if got, want := requestBranchURL(item, "main", false), "https://review.example.com/gerrit/q/"+url.QueryEscape(wantQuery); got != want {
		t.Errorf("branch URL = %q, want %q", got, want)
	}
	if got := requestBranchURL(item, "source", true); got != "" {
		t.Errorf("source branch URL = %q", got)
	}
	if got, want := requestFileURL(item, "dir/a file.go"), item.URL+"/2/dir/a%20file.go"; got != want {
		t.Errorf("file URL = %q, want %q", got, want)
	}
	if got, want := requestCommitURL(item, "abc"), "https://review.example.com/gerrit/q/"+url.QueryEscape("commit:abc"); got != want {
		t.Errorf("commit URL = %q, want %q", got, want)
	}
	if requestSectionURL(item, "changes") != item.URL || requestSectionURL(item, "commits") != item.URL {
		t.Error("Gerrit sections should link to the change, not GitHub paths")
	}
	if newChangeRequestURL([]forge.ChangeRequest{item}) != "" || issuesURL([]forge.ChangeRequest{item}) != "" {
		t.Fatal("Gerrit has no GitHub-style new-request or issue links")
	}
	if changeRequestKind(forge.Gerrit) != "Change" || changeRequestProviderName(forge.Gerrit) != "Gerrit" {
		t.Fatal("provider naming is incorrect")
	}
	if hostingProviderIcon("Gerrit") != gerritIcon {
		t.Fatal("Gerrit has the wrong provider icon")
	}
}

func TestGerritFilterChoicesAndLabels(t *testing.T) {
	choices := changeRequestSortChoices(forge.Gerrit)
	if len(choices) != 1 || choices[0].field != forge.SortUpdated {
		t.Fatalf("sort choices = %#v", choices)
	}
	if got := changeRequestFilterTitle(forge.Gerrit); got != "Filter changes" {
		t.Fatalf("filter title = %q", got)
	}
}

func TestGerritHostingTransferRoundTrip(t *testing.T) {
	data, err := encodeHostingTransfer(hostingTransferItem{
		Name: "Review", Provider: hostingProviderGerrit, URL: "https://review.example.com/gerrit",
		Username: "alice", Project: "platform/tools", Token: "http-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	imported, err := parseHostingTransfer(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported) != 1 {
		t.Fatalf("imports = %#v", imported)
	}
	account := imported[0].account
	if account.Provider != hostingProviderGerrit || account.URL != "https://review.example.com/gerrit" || account.Username != "alice" || account.Project != "platform/tools" {
		t.Errorf("account = %#v", account)
	}
	if imported[0].token != "http-secret" {
		t.Errorf("token = %q", imported[0].token)
	}
}

func TestGerritLookupsDoNotReuseGitHubURLs(t *testing.T) {
	item := forge.ChangeRequest{Provider: forge.Gerrit, URL: "https://review.example.com/c/platform%2Ftools/+/42", PatchSet: 3}
	for _, got := range []string{requestBranchURL(item, "main", false), requestCommitURL(item, "abc"), requestFileURL(item, "file.go")} {
		if strings.Contains(got, "/tree/") || strings.Contains(got, "/commit/") || strings.Contains(got, "#diff-") {
			t.Errorf("fabricated provider URL = %q", got)
		}
	}
}
