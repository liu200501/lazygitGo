package repository

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

func useGerritTestServer(t *testing.T, handler http.Handler) (*httptest.Server, gerritTarget) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	previous := gerritHTTPClient
	gerritHTTPClient = server.Client()
	t.Cleanup(func() { gerritHTTPClient = previous })
	return server, gerritTarget{}
}

func writeGerritJSON(t *testing.T, w http.ResponseWriter, payload string) {
	t.Helper()
	_, _ = w.Write([]byte(")]}'\n" + payload))
}

func TestResolveGerritTargetUsesConfiguredProjectAndContext(t *testing.T) {
	target := resolveGerritTarget([]string{
		"GERRIT_URL=https://review.example.com/gerrit/",
		"GERRIT_USERNAME=alice",
		"GERRIT_TOKEN=http-secret",
	}, []string{"ssh://alice@review.example.com:29418/platform/tools.git"})
	if target.root != "https://review.example.com/gerrit" || target.project != "platform/tools" {
		t.Fatalf("target = %#v", target)
	}
	target = resolveGerritTarget([]string{
		"GERRIT_URL=https://review.example.com/gerrit",
	}, []string{"https://review.example.com/gerrit/platform/tools.git"})
	if target.project != "platform/tools" {
		t.Fatalf("HTTP project = %q", target.project)
	}
	if project := gerritRemoteProject("ssh://alice@review.example.com:29418/a/tools.git", target.root); project != "a/tools" {
		t.Fatalf("SSH project with a real a/ directory = %q", project)
	}
}

func TestRunGerritAuthenticationAndJSONPrefix(t *testing.T) {
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gerrit/a/changes/" {
			t.Errorf("path = %q", r.URL.Path)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "alice" || password != "http-secret" {
			t.Errorf("BasicAuth = %q, %q, %v", username, password, ok)
		}
		writeGerritJSON(t, w, `[{"_number":42}]`)
	}))
	target := gerritTarget{root: server.URL + "/gerrit", project: "platform/tools", username: "alice", token: "http-secret"}
	output, err := runGerrit(t.Context(), target, []string{"api", "changes/?q=project%3Aplatform%2Ftools"})
	if err != nil {
		t.Fatal(err)
	}
	if output != `[{"_number":42}]` {
		t.Fatalf("output = %q", output)
	}
}

func TestRunGerritAnonymousRawAndProjectEscaping(t *testing.T) {
	patch := []byte("diff --git a/file b/file\n")
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gerrit/changes/42/revisions/current/patch" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if _, _, ok := r.BasicAuth(); ok {
			t.Error("anonymous request carried authorization")
		}
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(patch)))
	}))
	target := gerritTarget{root: server.URL + "/gerrit", project: "platform/tools"}
	output, err := runGerrit(t.Context(), target, []string{"api", "--raw", "changes/42/revisions/current/patch"})
	if err != nil || output != base64.StdEncoding.EncodeToString(patch) {
		t.Fatalf("raw output = %q, %v", output, err)
	}
	expanded, err := target.expand("projects/{project}/commits/HEAD/files/file/content")
	if err != nil {
		t.Fatal(err)
	}
	if expanded != "projects/platform%2Ftools/commits/HEAD/files/file/content" {
		t.Fatalf("expanded = %q", expanded)
	}
}

func TestRunGerritRejectsHalfCredentials(t *testing.T) {
	_, err := runGerrit(t.Context(), gerritTarget{root: "https://review.example.com", token: "secret"}, []string{"api", "changes/"})
	if !errors.Is(err, ErrPullRequestSetup) || !strings.Contains(err.Error(), "both") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunGerritErrorDoesNotContainSecret(t *testing.T) {
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("invalid credentials"))
	}))
	target := gerritTarget{root: server.URL, username: "alice", token: "http-secret"}
	_, err := runGerrit(t.Context(), target, []string{"api", "accounts/self"})
	if !errors.Is(err, ErrPullRequestSetup) || strings.Contains(err.Error(), target.token) {
		t.Fatalf("error = %v", err)
	}
}

func TestGerritSessionListUsesConfigAndRemoteProject(t *testing.T) {
	_, session, _ := newHostingSession(t, "ssh://alice@review.example.com:29418/platform/tools.git")
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gerrit/a/changes/" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		if query := r.URL.Query().Get("q"); !strings.Contains(query, `project:"platform/tools"`) || !strings.Contains(query, "status:open") {
			t.Errorf("query = %q", query)
		}
		writeGerritJSON(t, w, `[{"project":"platform/tools","branch":"main","change_id":"Itest","subject":"Fix","status":"NEW","_number":42,"current_revision_number":3,"owner":{"username":"alice"}}]`)
	}))
	session.(interface {
		SetHostingEnvironment(PullRequestProvider, []string)
	}).SetHostingEnvironment(PullRequestGerrit, []string{
		gerritURLVariable + "=" + server.URL + "/gerrit",
		gerritRepoVariable + "=platform/tools",
		gerritUsernameVariable + "=alice",
		gerritTokenVariable + "=http-secret",
	})
	tool, err := session.PullRequestTool(t.Context())
	if err != nil || tool != GerritTool {
		t.Fatalf("tool = %q, %v", tool, err)
	}
	items, err := forge.NewCLIClient(session.(forge.CommandRunner)).Search(t.Context(), forge.Query{State: forge.FilterOpen}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Provider != forge.Gerrit || items[0].PatchSet != 3 || items[0].SourceBranch != "" {
		t.Fatalf("items = %#v", items)
	}
	if want := server.URL + "/gerrit/c/platform%2Ftools/+/42"; items[0].URL != want {
		t.Errorf("URL = %q, want %q", items[0].URL, want)
	}
}

func TestGerritHeadChangeIDReadsOnlyTrailer(t *testing.T) {
	changeID := "I" + strings.Repeat("a", 40)
	if got := gerritHeadChangeID("Fix parser\n\nChange-Id: " + changeID + "\nSigned-off-by: Alice <alice@example.com>\n"); got != changeID {
		t.Fatalf("Change-Id = %q", got)
	}
	if got := gerritHeadChangeID("Fix parser\n\nDescription only."); got != "" {
		t.Fatalf("unexpected Change-Id = %q", got)
	}
}

func TestGerritOpenPullRequestUsesHEADChangeID(t *testing.T) {
	changeID := "I" + strings.Repeat("a", 40)
	dir, session, _ := newHostingSession(t, "ssh://alice@review.example.com:29418/platform/tools.git")
	runGit(t, dir, "commit", "--allow-empty", "-m", "Fix parser\n\nChange-Id: "+changeID+"\n")
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gerrit/a/changes/" || !strings.Contains(r.URL.Query().Get("q"), "change:"+changeID) {
			t.Errorf("request = %s", r.URL.String())
		}
		writeGerritJSON(t, w, `[{"project":"platform/tools","_number":42}]`)
	}))
	session.(interface {
		SetHostingEnvironment(PullRequestProvider, []string)
	}).SetHostingEnvironment(PullRequestGerrit, []string{
		gerritURLVariable + "=" + server.URL + "/gerrit",
		gerritRepoVariable + "=platform/tools",
		gerritUsernameVariable + "=alice",
		gerritTokenVariable + "=http-secret",
	})
	link, err := session.OpenPullRequest(t.Context(), "feature")
	if err != nil {
		t.Fatal(err)
	}
	if want := server.URL + "/gerrit/c/platform%2Ftools/+/42"; link != want {
		t.Fatalf("link = %q, want %q", link, want)
	}
}

func TestCheckGerritAccessRejectsNonGerritResponse(t *testing.T) {
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>sign in</html>"))
	}))
	if _, err := checkGerritAccess(t.Context(), []string{"GERRIT_URL=" + server.URL}); err == nil {
		t.Fatal("HTML login page was accepted as Gerrit")
	}
}

func TestCheckGerritAccessAnonymousAndAuthenticated(t *testing.T) {
	server, _ := useGerritTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/server/version":
			writeGerritJSON(t, w, `"3.10.0"`)
		case "/a/accounts/self":
			username, _, _ := r.BasicAuth()
			writeGerritJSON(t, w, `{"username":"`+username+`"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	identity, err := checkGerritAccess(t.Context(), []string{"GERRIT_URL=" + server.URL})
	if err != nil || identity != "anonymous" {
		t.Fatalf("anonymous identity = %q, %v", identity, err)
	}
	identity, err = checkGerritAccess(t.Context(), []string{"GERRIT_URL=" + server.URL, "GERRIT_USERNAME=alice", "GERRIT_TOKEN=http-secret"})
	if err != nil || identity != "alice" {
		t.Fatalf("authenticated identity = %q, %v", identity, err)
	}
}
