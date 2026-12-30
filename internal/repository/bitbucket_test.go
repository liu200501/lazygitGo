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

func TestResolveBitbucketTarget(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		env     []string
		remotes []string
		cloud   bool
		apiRoot string
		owner   string
		slug    string
	}{
		{name: "cloud ssh remote", remotes: []string{"git@bitbucket.org:team/app.git"},
			cloud: true, apiRoot: "https://api.bitbucket.org/2.0/", owner: "team", slug: "app"},
		{name: "cloud https remote with user", remotes: []string{"https://ada@bitbucket.org/team/app.git"},
			cloud: true, apiRoot: "https://api.bitbucket.org/2.0/", owner: "team", slug: "app"},
		{name: "data center ssh remote", remotes: []string{"ssh://git@git.example.com:7999/prj/app.git"},
			apiRoot: "https://git.example.com/", owner: "prj", slug: "app"},
		{name: "data center http remote with context path", remotes: []string{"https://git.example.com/bitbucket/scm/prj/app.git"},
			apiRoot: "https://git.example.com/bitbucket/", owner: "prj", slug: "app"},
		{name: "data center personal repository", remotes: []string{"ssh://git@git.example.com:7999/~jdoe/app.git"},
			apiRoot: "https://git.example.com/", owner: "~jdoe", slug: "app"},
		{name: "configured server and project win", env: []string{"BITBUCKET_URL=https://bb.corp", "BITBUCKET_REPO=projects/KEY/repos/svc/browse"},
			remotes: []string{"git@alias:other/thing.git"}, apiRoot: "https://bb.corp/", owner: "KEY", slug: "svc"},
		{name: "configured server keeps a remote's context path", env: []string{"BITBUCKET_URL=https://git.example.com"},
			remotes: []string{"https://git.example.com/bb/scm/prj/app.git"}, apiRoot: "https://git.example.com/bb/", owner: "prj", slug: "app"},
		{name: "remote on the configured server wins", env: []string{"BITBUCKET_URL=https://git.example.com"},
			remotes: []string{"git@github.com:me/fork.git", "ssh://git@git.example.com:7999/prj/app.git"}, apiRoot: "https://git.example.com/", owner: "prj", slug: "app"},
		{name: "configured cloud", env: []string{"BITBUCKET_URL=https://bitbucket.org", "BITBUCKET_REPO=team/app"},
			cloud: true, apiRoot: "https://api.bitbucket.org/2.0/", owner: "team", slug: "app"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveBitbucketTarget(test.env, test.remotes)
			if got.cloud != test.cloud || got.apiRoot != test.apiRoot || got.owner != test.owner || got.slug != test.slug {
				t.Fatalf("target = %+v", got)
			}
		})
	}
}

func TestBitbucketProviderFromRemote(t *testing.T) {
	t.Parallel()
	if got := pullRequestProviderForHost("bitbucket.org"); got != PullRequestBitbucket {
		t.Fatalf("provider = %q", got)
	}
	if got := pullRequestProviderForHost("bitbucket.corp.example"); got != PullRequestBitbucket {
		t.Fatalf("provider = %q", got)
	}
}

func TestParseBitbucketArguments(t *testing.T) {
	t.Parallel()
	request, err := parseBitbucketArguments([]string{"api", "{repository}/pullrequests?q=1"})
	if err != nil || request.method != "GET" || request.endpoint != "{repository}/pullrequests?q=1" || request.body != nil {
		t.Fatalf("request = %+v, %v", request, err)
	}
	for _, bad := range [][]string{
		{"pr", "list"}, {"api"}, {"api", "https://evil.example/x"}, {"api", "//evil.example/x"}, {"api", "a", "b"},
		{"api", "--method", "POST", "x"}, {"api", "--body", "{}", "x"}, {"api", "--method"},
		{"api", "--method", "POST", "{repository}/pipelines/", "--body", "{"},
	} {
		if _, err := parseBitbucketArguments(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

// What the client changes is listed: a wrong address must not cost a branch, a
// repository or a setting.
func TestBitbucketWritesOnlyWhatIsListed(t *testing.T) {
	t.Parallel()
	const pull, cloud = "{repository}/pull-requests/7", "{repository}/pullrequests/7"
	const projects = "projects/{owner}/repos/{slug}"
	for _, allowed := range [][2]string{
		{"POST", "{repository}"}, {"POST", "{repository}/pipelines/"}, {"POST", "{repository}/pull-requests"}, {"POST", "{repository}/pullrequests"},
		{"POST", pull + "/comments"}, {"POST", pull + "/comments/3/apply-suggestion"}, {"POST", cloud + "/comments/3/resolve"},
		{"POST", pull + "/merge?version=2"}, {"POST", pull + "/decline?version=2"}, {"POST", pull + "/reopen?version=2"},
		{"POST", cloud + "/approve"}, {"POST", cloud + "/request-changes"}, {"POST", "rest/git/latest/" + projects + "/pull-requests/7/rebase"},
		{"PUT", pull}, {"PUT", pull + "/comments/3"}, {"PUT", pull + "/participants/jdoe"}, {"PUT", pull + "/review"},
		{"DELETE", pull + "/comments/3?version=0"}, {"DELETE", cloud + "/comments/3/resolve"}, {"DELETE", cloud + "/approve"},
		{"DELETE", pull + "/auto-merge"}, {"DELETE", "rest/branch-utils/latest/" + projects + "/branches"},
	} {
		if _, err := parseBitbucketArguments([]string{"api", "--method", allowed[0], allowed[1]}); err != nil {
			t.Errorf("%v: %v", allowed, err)
		}
	}
	for _, refused := range [][2]string{
		{"DELETE", "{repository}"}, {"DELETE", pull}, {"PUT", "{repository}"}, {"POST", "{repository}/settings/hooks"},
		{"DELETE", "{repository}/pipelines/"}, {"DELETE", pull + "/comments/3/../../.."}, {"PATCH", pull},
		{"POST", "rest/api/1.0/admin/users"}, {"DELETE", "rest/branch-utils/latest/projects/OTHER/repos/{slug}/branches"},
		{"PUT", pull + "/participants/a/b"}, {"POST", pull + "/merge?version=2/../../x"},
	} {
		if _, err := parseBitbucketArguments([]string{"api", "--method", refused[0], refused[1]}); err == nil {
			t.Errorf("%v was accepted", refused)
		}
	}
}

type recordedRequest struct {
	method, path, query, auth, body, contentType, token string
}

func bitbucketTestServer(t *testing.T, status int, response string) (*httptest.Server, *[]recordedRequest) {
	t.Helper()
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, recordedRequest{
			method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization"), body: string(body),
			contentType: r.Header.Get("Content-Type"), token: r.Header.Get("X-Atlassian-Token"),
		})
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func TestRunBitbucketDataCenterRequest(t *testing.T) {
	t.Parallel()
	server, requests := bitbucketTestServer(t, http.StatusOK, `{"ok":true}`)
	target := bitbucketTarget{apiRoot: server.URL + "/bb/", owner: "PRJ", slug: "my app", token: "abc123"}
	output, err := runBitbucket(context.Background(), target, []string{"api", "{repository}/pull-requests/3/activities?limit=1"})
	if err != nil || output != `{"ok":true}` {
		t.Fatalf("output = %q, %v", output, err)
	}
	got := (*requests)[0]
	if got.method != "GET" || got.path != "/bb/rest/api/1.0/projects/PRJ/repos/my app/pull-requests/3/activities" || got.query != "limit=1" ||
		got.auth != "Bearer abc123" || got.body != "" {
		t.Fatalf("request = %+v", got)
	}
}

func TestRunBitbucketCloudBasicAuthentication(t *testing.T) {
	t.Parallel()
	server, requests := bitbucketTestServer(t, http.StatusOK, `{}`)
	target := bitbucketTarget{cloud: true, apiRoot: server.URL + "/2.0/", owner: "team", slug: "app", token: "ada@example.com:secret"}
	if _, err := runBitbucket(context.Background(), target, []string{"api", "{repository}/pullrequests"}); err != nil {
		t.Fatal(err)
	}
	got := (*requests)[0]
	if got.path != "/2.0/repositories/team/app/pullrequests" || got.auth != "Basic "+basicCredentials("ada@example.com", "secret") {
		t.Fatalf("request = %+v", got)
	}
}

func TestRunBitbucketErrors(t *testing.T) {
	t.Parallel()
	t.Run("rejected token is a setup problem", func(t *testing.T) {
		server, _ := bitbucketTestServer(t, http.StatusUnauthorized, `{"errors":[{"message":"Authentication failed. Please check your credentials and try again."}]}`)
		_, err := runBitbucket(context.Background(), bitbucketTarget{apiRoot: server.URL + "/", owner: "P", slug: "r", token: "bad"}, []string{"api", "{repository}"})
		if !errors.Is(err, ErrPullRequestSetup) || !strings.Contains(err.Error(), "Authentication failed") || !strings.Contains(err.Error(), "bitbucket") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("anonymous forbidden is a setup problem", func(t *testing.T) {
		server, _ := bitbucketTestServer(t, http.StatusForbidden, `{"type":"error","error":{"message":"Access denied"}}`)
		_, err := runBitbucket(context.Background(), bitbucketTarget{cloud: true, apiRoot: server.URL + "/", owner: "t", slug: "r"}, []string{"api", "{repository}"})
		if !errors.Is(err, ErrPullRequestSetup) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("anonymous not found hints at a token", func(t *testing.T) {
		server, _ := bitbucketTestServer(t, http.StatusNotFound, `{"type":"error","error":{"message":"Repository team/app not found"}}`)
		_, err := runBitbucket(context.Background(), bitbucketTarget{cloud: true, apiRoot: server.URL + "/", owner: "t", slug: "r"}, []string{"api", "{repository}"})
		if err == nil || errors.Is(err, ErrPullRequestSetup) || !strings.Contains(err.Error(), "not found") || !strings.Contains(err.Error(), "private") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("server error keeps the message", func(t *testing.T) {
		server, _ := bitbucketTestServer(t, http.StatusConflict, `{"errors":[{"message":"The pull request has been updated"}]}`)
		_, err := runBitbucket(context.Background(), bitbucketTarget{apiRoot: server.URL + "/", owner: "P", slug: "r", token: "t"}, []string{"api", "{repository}"})
		if err == nil || errors.Is(err, ErrPullRequestSetup) || err.Error() != "bitbucket: The pull request has been updated (HTTP 409)" {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("unknown repository", func(t *testing.T) {
		_, err := runBitbucket(context.Background(), bitbucketTarget{apiRoot: "https://unused.invalid/"}, []string{"api", "{repository}"})
		if !errors.Is(err, ErrPullRequestSetup) {
			t.Fatalf("err = %v", err)
		}
	})
}

// Data Center names the account in the headers of its answers. The page that
// says it as text answers an access token with nothing on newer servers.
func TestCheckBitbucketAccess(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ header, page, want string }{
		"named in the header":           {"jdoe", "", "jdoe"},
		"escaped":                       {"j%40doe", "", "j@doe"},
		"a proxy that drops the header": {"", "jdoe\n", "jdoe"},
		"neither says":                  {"", "", ""},
		"a sign-in page":                {"", "<html>\n", ""},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/rest/api/1.0/application-properties":
				if c.header != "" {
					w.Header().Set("X-AUSERNAME", c.header)
				}
				_, _ = io.WriteString(w, `{"version":"11.0.0"}`)
			case "/plugins/servlet/applinks/whoami":
				_, _ = io.WriteString(w, c.page)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		user, err := checkBitbucketAccess(context.Background(), []string{"BITBUCKET_URL=" + server.URL, "BITBUCKET_TOKEN=tok"})
		if user != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: user = %q, %v", name, user, err)
		}
		if _, err := checkBitbucketAccess(context.Background(), []string{"BITBUCKET_URL=" + server.URL}); !errors.Is(err, ErrPullRequestSetup) {
			t.Errorf("%s: missing token err = %v", name, err)
		}
		server.Close()
	}
}

// rewriteTransport sends every request to the test server, keeping the path,
// so a Cloud session (api.bitbucket.org) can be exercised offline.
type rewriteTransport struct{ target string }

func (r rewriteTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	parsed, _ := http.NewRequest(http.MethodGet, r.target, nil)
	clone.URL.Scheme, clone.URL.Host, clone.Host = parsed.URL.Scheme, parsed.URL.Host, parsed.URL.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func TestBitbucketCloudSessionActions(t *testing.T) {
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, recordedRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization"), body: string(body)})
		switch {
		case r.Method == "GET" && r.URL.Path == "/2.0/repositories/team/app/pullrequests":
			_, _ = io.WriteString(w, `{"values":[{"id":9,"links":{"html":{"href":"https://bitbucket.org/team/app/pull-requests/9"}}}]}`)
		case r.URL.Path == "/2.0/repositories/team/app":
			_, _ = io.WriteString(w, `{"full_name":"team/app"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	previous := bitbucketHTTPClient
	bitbucketHTTPClient = &http.Client{Transport: rewriteTransport{target: server.URL}}
	t.Cleanup(func() { bitbucketHTTPClient = previous })

	_, session, calls := newHostingSession(t, "git@bitbucket.org:team/app.git")
	session.(*gitSession).SetHostingEnvironment(PullRequestBitbucket, []string{"BITBUCKET_URL=https://bitbucket.org", "BITBUCKET_TOKEN=ada@example.com:secret"})
	ctx := context.Background()
	tool, err := session.PullRequestTool(ctx)
	if err != nil || tool != BitbucketCloudTool {
		t.Fatalf("tool = %q, %v", tool, err)
	}
	if err := session.CheckPullRequestReady(ctx); err != nil {
		t.Fatal(err)
	}
	link, err := session.OpenPullRequest(ctx, "topic")
	if err != nil || link != "https://bitbucket.org/team/app/pull-requests/9" {
		t.Fatalf("open = %q, %v", link, err)
	}
	for _, request := range requests {
		if request.method != "GET" || request.auth != "Basic "+basicCredentials("ada@example.com", "secret") {
			t.Fatalf("request = %+v", request)
		}
	}
	link, err = session.OpenPullRequest(ctx, "topic")
	if err != nil || link != "https://bitbucket.org/team/app/pull-requests/9" {
		t.Fatalf("open = %q, %v", link, err)
	}
	if q := requests[len(requests)-1].query; !strings.Contains(q, "source.branch.name") {
		t.Fatalf("open query = %q", q)
	}
	if len(*calls) != 0 {
		t.Fatalf("an external CLI ran: %+v", *calls)
	}
}

func TestBitbucketDataCenterSessionUsesConfiguredServer(t *testing.T) {
	server, requests := bitbucketTestServer(t, http.StatusOK, `{"values":[{"id":4,"links":{"self":[{"href":"https://git.example.com/projects/PRJ/repos/app/pull-requests/4"}]}}]}`)
	_, session, _ := newHostingSession(t, "ssh://git@git.example.com:7999/prj/app.git")
	session.(*gitSession).SetHostingEnvironment(PullRequestBitbucket, []string{"BITBUCKET_URL=" + server.URL, "BITBUCKET_REPO=PRJ/app", "BITBUCKET_TOKEN=tok"})
	tool, _ := session.PullRequestTool(context.Background())
	if tool != BitbucketServerTool {
		t.Fatalf("tool = %q", tool)
	}
	link, err := session.OpenPullRequest(context.Background(), "topic")
	if err != nil || link != "https://git.example.com/projects/PRJ/repos/app/pull-requests/4" {
		t.Fatalf("open = %q, %v", link, err)
	}
	got := (*requests)[0]
	if got.path != "/rest/api/1.0/projects/PRJ/repos/app/pull-requests" || !strings.Contains(got.query, "at=refs%2Fheads%2Ftopic") ||
		!strings.Contains(got.query, "direction=OUTGOING") || got.auth != "Bearer tok" {
		t.Fatalf("request = %+v", got)
	}
}

func TestBitbucketSendsAWrite(t *testing.T) {
	t.Parallel()
	server, requests := bitbucketTestServer(t, http.StatusCreated, `{}`)
	cloud := bitbucketTarget{cloud: true, apiRoot: server.URL + "/2.0/", owner: "team", slug: "app", token: "t"}
	dataCenter := bitbucketTarget{apiRoot: server.URL + "/", owner: "P", slug: "r", token: "t"}
	for _, c := range []struct {
		target bitbucketTarget
		args   []string
		path   string
	}{
		{cloud, []string{"api", "--method", "POST", "{repository}/pipelines/", "--body", `{"target":{}}`}, "/2.0/repositories/team/app/pipelines/"},
		{dataCenter, []string{"api", "--method", "POST", "{repository}/pull-requests/3/merge?version=1", "--body", `{}`}, "/rest/api/1.0/projects/P/repos/r/pull-requests/3/merge"},
		{dataCenter, []string{"api", "--method", "DELETE", "rest/branch-utils/latest/projects/{owner}/repos/{slug}/branches", "--body", `{"name":"x"}`}, "/rest/branch-utils/latest/projects/P/repos/r/branches"},
		// Data Center refuses a write without a type, though it has no body.
		{dataCenter, []string{"api", "--method", "DELETE", "{repository}/pull-requests/3/auto-merge"}, "/rest/api/1.0/projects/P/repos/r/pull-requests/3/auto-merge"},
	} {
		if _, err := runBitbucket(context.Background(), c.target, c.args); err != nil {
			t.Fatal(err)
		}
		got := (*requests)[len(*requests)-1]
		body := ""
		if c.args[len(c.args)-2] == "--body" {
			body = c.args[len(c.args)-1]
		}
		if got.method != c.args[2] || got.path != c.path || got.body != body || got.contentType != "application/json" || got.token != "no-check" {
			t.Errorf("%q: request = %+v", c.args, got)
		}
	}
}

func TestBitbucketRefusals(t *testing.T) {
	t.Parallel()
	server := bitbucketTarget{apiRoot: "https://git.example.com/", token: "t"}
	cloud := bitbucketTarget{cloud: true, token: "t"}
	for name, c := range map[string]struct {
		target     bitbucketTarget
		status     int
		body, want string
		setup      bool
	}{
		"an account without the right": {server, 401, `{"errors":[{"message":"You are not permitted to access this resource","exceptionName":"com.atlassian.bitbucket.AuthorisationException"}]}`,
			"bitbucket: You are not permitted to access this resource (HTTP 403)", false},
		"basic authentication switched off": {server, 403, `{"message":"Basic Authentication has been disabled on this instance."}`,
			"Enter the HTTP access token alone", true},
		"a merge check": {server, 409, `{"errors":[{"message":"A merge check failed.","vetoes":[{"summaryMessage":"Not enough approvals","detailedMessage":"You need 1 more approval"}]}]}`,
			"bitbucket: A merge check failed.; You need 1 more approval (HTTP 409)", false},
		"a token without the scope": {cloud, 403, `{"type":"error","error":{"message":"Your credentials lack one or more required privilege scopes.","detail":{"granted":["account"],"required":["pullrequest:write"]}}}`,
			"required privilege scopes.: it needs pullrequest:write (HTTP 403)", false},
	} {
		_, err := bitbucketRefusal(c.target, c.status, []byte(c.body))
		if err == nil || !strings.Contains(err.Error(), c.want) || errors.Is(err, ErrPullRequestSetup) != c.setup {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
