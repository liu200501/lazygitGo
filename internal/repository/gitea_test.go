package repository

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveGiteaTarget(t *testing.T) {
	tests := []struct {
		name               string
		env                []string
		remotes            []string
		root, owner, name_ string
	}{
		{name: "ssh remote", remotes: []string{"git@git.example.com:team/app.git"},
			root: "https://git.example.com", owner: "team", name_: "app"},
		{name: "ssh remote with port", remotes: []string{"ssh://git@git.example.com:2222/team/app.git"},
			root: "https://git.example.com", owner: "team", name_: "app"},
		{name: "http remote under a sub-path", remotes: []string{"http://example.com/gitea/team/app.git"},
			root: "http://example.com/gitea", owner: "team", name_: "app"},
		{name: "configured server keeps the remote's sub-path",
			env:     []string{"GITEA_URL=https://example.com"},
			remotes: []string{"https://example.com/gitea/team/app.git"},
			root:    "https://example.com/gitea", owner: "team", name_: "app"},
		{name: "configured server with a sub-path wins",
			env:     []string{"GITEA_URL=https://example.com/forge/"},
			remotes: []string{"git@example.com:team/app.git"},
			root:    "https://example.com/forge", owner: "team", name_: "app"},
		{name: "configured project wins over the remote",
			env:     []string{"GITEA_URL=https://codeberg.org", "GITEA_REPO=other/repo"},
			remotes: []string{"git@codeberg.org:team/app.git"},
			root:    "https://codeberg.org", owner: "other", name_: "repo"},
		{name: "remote on the configured server wins over an alias",
			env:     []string{"GITEA_URL=https://git.example.com"},
			remotes: []string{"git@mirror:team/app.git", "https://git.example.com/team/real.git"},
			root:    "https://git.example.com", owner: "team", name_: "real"},
		{name: "nothing configured", root: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveGiteaTarget(test.env, test.remotes)
			if got.root != test.root || got.owner != test.owner || got.name != test.name_ {
				t.Fatalf("target = %+v", got)
			}
		})
	}
	if got := resolveGiteaTarget([]string{"GITEA_TOKEN= tok "}, nil); got.token != "tok" {
		t.Fatalf("token = %q", got.token)
	}
}

func TestGiteaProviderFromRemote(t *testing.T) {
	for host, want := range map[string]PullRequestProvider{
		"codeberg.org":       PullRequestGitea,
		"gitea.example.com":  PullRequestGitea,
		"forgejo.corp.local": PullRequestGitea,
		"git.example.com":    "",
	} {
		if got := pullRequestProviderForHost(host); got != want {
			t.Fatalf("%s: provider = %q, want %q", host, got, want)
		}
	}
	if pullRequestTool(PullRequestGitea) != GiteaTool {
		t.Fatal("gitea provider does not use the built-in tool")
	}
}

func TestParseGiteaArguments(t *testing.T) {
	request, err := parseGiteaArguments([]string{"api", "--method", "post", "{repository}/issues/1/comments", "--body", `{"body":"hi"}`})
	if err != nil || request.method != "POST" || request.endpoint != "{repository}/issues/1/comments" || string(request.body) != `{"body":"hi"}` {
		t.Fatalf("request = %+v, %v", request, err)
	}
	for _, arguments := range [][]string{
		{"api"},
		{"pr", "list"},
		{"api", "--method", "DELETE", "{repository}/pulls/1"},
		{"api", "--method", "PUT", "{repository}/pulls/1", "--body", `{}`},
		{"api", "https://evil.example/api"},
		{"api", "//evil.example/api"},
		{"api", "--body", "not json", "user"},
		{"api", "--method", "GET", "user", "--body", `{}`},
		{"api", "user", "extra"},
		{"api", "--method"},
	} {
		if _, err := parseGiteaArguments(arguments); err == nil {
			t.Fatalf("%q was accepted", arguments)
		}
	}
}

func giteaTestServer(t *testing.T, status int, response string) (*httptest.Server, *[]recordedRequest) {
	t.Helper()
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, recordedRequest{
			method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization"), body: string(body),
		})
		if r.Method == "POST" && r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func TestRunGiteaIncludesTheTotal(t *testing.T) {
	for total, want := range map[string]string{"1735": "X-Total-Count: 1735\n\n[]", "": "\n[]"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if total != "" {
				w.Header().Set("X-Total-Count", total)
			}
			_, _ = io.WriteString(w, "[]")
		}))
		output, err := runGitea(context.Background(), giteaTarget{root: server.URL, owner: "o", name: "r"}, []string{"api", "--include", "{repository}/issues"})
		server.Close()
		if err != nil || output != want {
			t.Errorf("total %q gives %q, %v", total, output, err)
		}
	}
}

func TestRunGiteaRequest(t *testing.T) {
	server, requests := giteaTestServer(t, http.StatusOK, `{"ok":true}`)
	target := giteaTarget{root: server.URL + "/gitea", owner: "team", name: "my app", token: "abc123"}
	output, err := runGitea(context.Background(), target, []string{"api", "{repository}/pulls?state=open&limit=50"})
	if err != nil || output != `{"ok":true}` {
		t.Fatalf("output = %q, %v", output, err)
	}
	got := (*requests)[0]
	if got.method != "GET" || got.path != "/gitea/api/v1/repos/team/my app/pulls" || got.query != "state=open&limit=50" ||
		got.auth != "token abc123" || got.body != "" {
		t.Fatalf("request = %+v", got)
	}
	if _, err := runGitea(context.Background(), target, []string{"api", "--method", "POST", "{repository}/issues/3/comments", "--body", `{"body":"hi"}`}); err != nil {
		t.Fatal(err)
	}
	got = (*requests)[1]
	if got.method != "POST" || got.path != "/gitea/api/v1/repos/team/my app/issues/3/comments" || got.body != `{"body":"hi"}` {
		t.Fatalf("request = %+v", got)
	}
}

func TestRunGiteaErrors(t *testing.T) {
	run := func(t *testing.T, status int, response, token string) error {
		server, _ := giteaTestServer(t, status, response)
		_, err := runGitea(context.Background(), giteaTarget{root: server.URL, owner: "o", name: "r", token: token}, []string{"api", "{repository}"})
		return err
	}
	t.Run("rejected token is a setup problem", func(t *testing.T) {
		err := run(t, http.StatusUnauthorized, `{"message":"user does not exist","url":"https://git.example.com/api/swagger"}`, "bad")
		if !errors.Is(err, ErrPullRequestSetup) || !strings.Contains(err.Error(), "user does not exist") || !strings.Contains(err.Error(), "Gitea access token") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("anonymous forbidden is a setup problem", func(t *testing.T) {
		if err := run(t, http.StatusForbidden, `{"message":"forbidden"}`, ""); !errors.Is(err, ErrPullRequestSetup) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("token without a scope names it", func(t *testing.T) {
		err := run(t, http.StatusForbidden, `{"message":"token does not have at least one of required scope(s), required=[write:issue]"}`, "tok")
		if errors.Is(err, ErrPullRequestSetup) || !strings.Contains(err.Error(), "write:issue") || !strings.Contains(err.Error(), "HTTP 403") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("anonymous not found hints at a private repository", func(t *testing.T) {
		if err := run(t, http.StatusNotFound, `{"message":"GetRepositoryByName"}`, ""); err == nil || !strings.Contains(err.Error(), "private") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("unsupported request on an older server", func(t *testing.T) {
		if err := run(t, http.StatusMethodNotAllowed, ``, "tok"); err == nil || !strings.Contains(err.Error(), "does not support") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("validation errors are listed", func(t *testing.T) {
		err := run(t, http.StatusUnprocessableEntity, `{"message":"","errors":["approve your own pull is not allowed"]}`, "tok")
		if err == nil || !strings.Contains(err.Error(), "approve your own pull is not allowed") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("no server", func(t *testing.T) {
		_, err := runGitea(context.Background(), giteaTarget{}, []string{"api", "user"})
		if !errors.Is(err, ErrPullRequestSetup) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("no repository", func(t *testing.T) {
		_, err := runGitea(context.Background(), giteaTarget{root: "https://git.example.com"}, []string{"api", "{repository}/pulls"})
		if !errors.Is(err, ErrPullRequestSetup) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestCheckGiteaAccess(t *testing.T) {
	server, requests := giteaTestServer(t, http.StatusOK, `{"id":1,"login":"ada","full_name":"Ada Lovelace"}`)
	user, err := CheckHostingAccess(context.Background(), PullRequestGitea, []string{"GITEA_URL=" + server.URL, "GITEA_TOKEN=tok"})
	if err != nil || user != "ada" {
		t.Fatalf("user = %q, %v", user, err)
	}
	if got := (*requests)[0]; got.path != "/api/v1/user" || got.auth != "token tok" {
		t.Fatalf("request = %+v", got)
	}
	if _, err := checkGiteaAccess(context.Background(), []string{"GITEA_URL=" + server.URL}); !errors.Is(err, ErrPullRequestSetup) {
		t.Fatalf("missing token: %v", err)
	}
	if _, err := checkGiteaAccess(context.Background(), []string{"GITEA_TOKEN=tok"}); !errors.Is(err, ErrPullRequestSetup) {
		t.Fatalf("missing server: %v", err)
	}
}

func TestGiteaSessionActions(t *testing.T) {
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, recordedRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization")})
		switch {
		case r.URL.Path == "/api/v1/repos/team/app/pulls" && r.URL.Query().Get("page") == "1":
			pulls := make([]string, 0, 50)
			for i := 0; i < 50; i++ {
				pulls = append(pulls, `{"html_url":"https://git.example.com/team/app/pulls/1","head":{"ref":"other"}}`)
			}
			_, _ = io.WriteString(w, "["+strings.Join(pulls, ",")+"]")
		case r.URL.Path == "/api/v1/repos/team/app/pulls" && r.URL.Query().Get("page") == "2":
			// A fork's branch of the same name comes first; this repository's request wins.
			_, _ = io.WriteString(w, `[{"html_url":"https://git.example.com/team/app/pulls/8","head":{"ref":"topic","repo":{"full_name":"grace/app"}},"base":{"repo":{"full_name":"team/app"}}},`+
				`{"html_url":"https://git.example.com/team/app/pulls/9","head":{"ref":"topic","repo":{"full_name":"team/app"}},"base":{"repo":{"full_name":"team/app"}}},`+
				`{"html_url":"https://git.example.com/team/app/pulls/10","head":{"ref":"forked","repo":{"full_name":"grace/app"}},"base":{"repo":{"full_name":"team/app"}}}]`)
		case r.URL.Path == "/api/v1/repos/team/app":
			_, _ = io.WriteString(w, `{"full_name":"team/app"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	previous := giteaHTTPClient
	giteaHTTPClient = &http.Client{Transport: rewriteTransport{target: server.URL}}
	t.Cleanup(func() { giteaHTTPClient = previous })

	_, session, calls := newHostingSession(t, "git@git.example.com:team/app.git")
	session.(*gitSession).SetHostingEnvironment(PullRequestGitea, []string{"GITEA_URL=https://git.example.com", "GITEA_TOKEN=secret"})
	ctx := context.Background()
	tool, err := session.PullRequestTool(ctx)
	if err != nil || tool != GiteaTool {
		t.Fatalf("tool = %q, %v", tool, err)
	}
	if err := session.CheckPullRequestReady(ctx); err != nil {
		t.Fatal(err)
	}
	link, err := session.OpenPullRequest(ctx, "topic")
	if err != nil || link != "https://git.example.com/team/app/pulls/9" {
		t.Fatalf("open = %q, %v", link, err)
	}
	if link, err := session.OpenPullRequest(ctx, "forked"); err != nil || link != "https://git.example.com/team/app/pulls/10" {
		t.Fatalf("fork-only request = %q, %v", link, err)
	}
	if _, err := session.OpenPullRequest(ctx, "missing"); !errors.Is(err, ErrPullRequestMissing) {
		t.Fatalf("missing branch: %v", err)
	}
	for _, request := range requests {
		if request.method != "GET" || request.auth != "token secret" {
			t.Fatalf("request = %+v", request)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("an external CLI ran: %+v", *calls)
	}
}

func TestGiteaTokenIsRedactedFromTheCommandLog(t *testing.T) {
	server, _ := giteaTestServer(t, http.StatusBadRequest, `{"message":"bad token secret-value"}`)
	_, session, _ := newHostingSession(t, "git@git.example.com:team/app.git")
	session.(*gitSession).SetHostingEnvironment(PullRequestGitea, []string{"GITEA_URL=" + server.URL, "GITEA_TOKEN=secret-value"})
	_, err := session.(*gitSession).RunHostingCommand(context.Background(), GiteaTool, []string{"api", "{repository}"})
	if err == nil || strings.Contains(err.Error(), "secret-value") || !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("err = %v", err)
	}
}
