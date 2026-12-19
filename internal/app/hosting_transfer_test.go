package app

import (
	"strings"
	"testing"
)

func TestHostingTransferRoundTripsWithoutAToken(t *testing.T) {
	item := hostingTransferItem{
		Name: "Corp GitLab", Provider: hostingProviderGitLab, URL: "https://gitlab.corp.example.com",
		Aliases: []string{"git.example.com"}, Project: "team/app", IssuesURL: "https://x.example.com/issues",
		IssueLink: "https://x.example.com/view?id={id}", Token: "glpat-secret",
		WebAddresses: map[string]string{"origin": "https://gitlab.corp.example.com/team/app"},
	}
	data, err := encodeHostingTransfer(item)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"name"`, `"provider"`, `"url"`, `"project"`, `"aliases"`, `"issuesURL"`, `"issueLink"`, `"webAddresses"`, `"token"`, "glpat-secret"} {
		if !strings.Contains(string(data), field) {
			t.Fatalf("the file lacks %s:\n%s", field, data)
		}
	}
	back, err := parseHostingTransfer(data)
	if err != nil || len(back) != 1 {
		t.Fatalf("parse = %v, %v", back, err)
	}
	got := back[0]
	if got.account.ID != "" || got.account.Name != item.Name || got.account.URL != item.URL || got.account.Project != "team/app" ||
		len(got.account.Aliases) != 1 || got.token != "glpat-secret" || got.webAddresses["origin"] != item.WebAddresses["origin"] {
		t.Fatalf("round trip changed it: %+v", got)
	}
	empty, _ := encodeHostingTransfer(hostingTransferItem{Name: "n", Provider: "gitlab", URL: "https://x.example.com"})
	for _, field := range []string{`"project": ""`, `"aliases": []`, `"issuesURL": ""`, `"issueLink": ""`, `"webAddresses": {}`, `"token": ""`} {
		if !strings.Contains(string(empty), field) {
			t.Fatalf("an empty field must still be in the file (%s):\n%s", field, empty)
		}
	}
}

func TestParseHostingTransferRejectsBadFiles(t *testing.T) {
	for name, body := range map[string]string{
		"empty":         "",
		"not json":      "{nope",
		"unknown field": `{"provider":"gitlab","url":"https://x.example.com","password":"abc"}`,
		"bad web":       `{"provider":"gitlab","url":"https://x.example.com","webAddresses":{"origin":"ftp://x"}}`,
		"bad token":     `{"provider":"gitlab","url":"https://x.example.com","token":"a\nb"}`,
		"bad provider":  `{"provider":"svn","url":"https://x.example.com"}`,
		"no url":        `{"provider":"gitlab"}`,
		"bad scheme":    `{"provider":"gitlab","url":"ftp://x.example.com"}`,
		"bad project":   `{"provider":"gitlab","url":"https://x.example.com","project":"a b"}`,
		"wrong format":  `{"format":"other","provider":"gitlab","url":"https://x.example.com"}`,
		"newer version": `{"version":99,"provider":"gitlab","url":"https://x.example.com"}`,
		"trailing":      `{"provider":"gitlab","url":"https://x.example.com"} {}`,
		"mixed":         `{"provider":"gitlab","url":"https://x.example.com","configurations":[{"provider":"gitlab","url":"https://y.example.com"}]}`,
		"too large":     `{"provider":"gitlab","url":"https://x.example.com","issueLink":"` + strings.Repeat("a", hostingTransferLimit) + `"}`,
	} {
		if accounts, err := parseHostingTransfer([]byte(body)); err == nil {
			t.Errorf("%s: accepted %+v", name, accounts)
		}
	}
}

func TestParseHostingTransferAcceptsAListAndNormalises(t *testing.T) {
	accounts, err := parseHostingTransfer([]byte(`{"configurations":[
		{"provider":"GitHub","url":"GitHub.com","name":"  Me  "},
		{"provider":"gitlab","url":"https://gitlab.example.com/","aliases":["ssh://git@git.example.com:22/x"]}]}`))
	if err != nil || len(accounts) != 2 {
		t.Fatalf("parse = %v, %v", accounts, err)
	}
	if accounts[0].account.Provider != hostingProviderGitHub || accounts[0].account.URL != "https://github.com" || accounts[0].account.Name != "Me" {
		t.Fatalf("first not normalised: %+v", accounts[0])
	}
	if len(accounts[1].account.Aliases) != 1 || accounts[1].account.Aliases[0] != "git.example.com" {
		t.Fatalf("aliases not normalised: %+v", accounts[1])
	}
}

func TestAddImportedHostingProfilesCreatesNewItemsAndAppliesThem(t *testing.T) {
	a := &app{}
	a.settings.HostingAccounts = []hostingAccount{{ID: "old", Name: "Corp GitLab", Provider: hostingProviderGitLab, URL: "https://gitlab.example.com"}}
	a.hostingAccess.repoKey = "repo-key"
	a.hostingAccess.open = true
	keychain := &fakeSSHKeychain{}
	a.sshSecretBackend = keychain
	a.addImportedHostingProfiles([]hostingImport{{
		account: hostingAccount{Name: "Corp GitLab", Provider: hostingProviderGitLab, URL: "https://gitlab.example.com", Project: "g/p"},
		token:   "glpat-imported", webAddresses: map[string]string{"origin": "https://gitlab.example.com/g/p"},
	}})
	if len(a.settings.HostingAccounts) != 2 {
		t.Fatalf("want a new item, have %d", len(a.settings.HostingAccounts))
	}
	added := a.settings.HostingAccounts[1]
	if added.ID == "" || added.ID == "old" || added.Name == "Corp GitLab" {
		t.Fatalf("new item must have its own ID and a unique name: %+v", added)
	}
	binding := a.settings.HostingBindings["repo-key"]
	if binding.ProfileID != added.ID || binding.Project != "g/p" {
		t.Fatalf("import was not applied to the repository: %+v", binding)
	}
	if token, found, _ := a.hostingToken(added); !found || token != "glpat-imported" {
		t.Fatalf("the imported token must be in the keychain: %q %v", token, found)
	}
	if a.settings.RemoteWebURLs["repo-key"]["origin"] != "https://gitlab.example.com/g/p" {
		t.Fatalf("web address not applied: %+v", a.settings.RemoteWebURLs)
	}
}

func TestHostingHostsRelated(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"gitlab.corp.example.com", "git.example.com", true},
		{"gitlab.corp.example.com", "example.com", true},
		{"gitlab.corp.example.com", "gitlab.corp.example.com", true},
		{"github.com", "gitlab.com", false},
		{"github.com", "api.github.com", true},
		{"10.0.0.1", "10.0.0.2", false},
		{"", "example.com", false},
	} {
		if got := hostingHostsRelated(c.a, c.b); got != c.want {
			t.Errorf("related(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}
