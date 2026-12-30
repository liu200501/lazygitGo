package forge_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// The live routes read real servers from repositories on other machines, by each
// of the ways there are. LAZYGITGO_LIVE_ROUTES names a JSON file of them:
//
//	[{"name": "ssh gitea", "machine": "ssh:127.0.0.1:2222", "key": "/path/id", "user": "ada", "root": "/srv/api",
//	  "provider": "gitea", "env": ["GITEA_URL=http://gitea:3000", "GITEA_TOKEN=..."],
//	  "want": {"through": "ada", "here": "!did not answer", "machine": "ada"}, "write": true}]
//
// machine is ssh:host:port, docker:container, podman:container or wsl:name, whose
// root is then the folder's address on Windows. want has, for each way to try, who
// the server says is signed in, or after a "!" a part of the failure. A way that
// works then lists the requests, and with write comments on one.
type liveRoute struct {
	Name     string                             `json:"name"`
	Machine  string                             `json:"machine"`
	Key      string                             `json:"key"`
	User     string                             `json:"user"`
	Root     string                             `json:"root"`
	Provider repository.PullRequestProvider     `json:"provider"`
	Env      []string                           `json:"env"`
	Want     map[repository.HostingRoute]string `json:"want"`
	Write    bool                               `json:"write"`
	Empty    bool                               `json:"empty"`
}

type routedSession interface {
	forge.CommandRunner
	SetHostingEnvironment(repository.PullRequestProvider, []string)
	SetHostingRoute(repository.HostingRoute)
	HostingTransport() http.RoundTripper
	CheckHostingAccess(context.Context, repository.HostingRoute, repository.PullRequestProvider, []string) (string, error)
	Close() error
}

func (r liveRoute) open(t *testing.T) routedSession {
	kind, name, _ := strings.Cut(r.Machine, ":")
	if kind == "wsl" {
		session, err := (repository.Opener{}).Open(t.Context(), r.Root)
		if err != nil {
			t.Fatal(err)
		}
		return session.(routedSession)
	}
	profile := sshworkspace.ContainerProfile(kind, name)
	if kind == "ssh" {
		at := strings.LastIndex(name, ":")
		port := 0
		for _, digit := range name[at+1:] {
			port = port*10 + int(digit-'0')
		}
		profile = sshworkspace.Profile{ID: "live", Name: "Live", Host: name[:at], Username: r.User, Port: port, AuthMode: sshworkspace.AuthKey, PrivateKeyPath: r.Key}
	}
	connector, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), filepath.Join(t.TempDir(), "known_hosts"),
		func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	client, err := connector.Connect(t.Context(), profile)
	if err != nil {
		t.Fatal(err)
	}
	session, err := repository.OpenSSHWorkspace(t.Context(), client, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: r.Root}, client)
	if err != nil {
		t.Fatal(err)
	}
	return session.(routedSession)
}

func TestLiveRoutes(t *testing.T) {
	path := os.Getenv("LAZYGITGO_LIVE_ROUTES")
	if path == "" {
		t.Skip("set LAZYGITGO_LIVE_ROUTES to a list of repositories on other machines")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var routes []liveRoute
	if err := json.Unmarshal(data, &routes); err != nil {
		t.Fatal(err)
	}
	for _, r := range routes {
		t.Run(strings.ReplaceAll(r.Name, " ", "/"), func(t *testing.T) {
			session := r.open(t)
			defer session.Close()
			for _, route := range []repository.HostingRoute{repository.HostingRouteThrough, repository.HostingRouteHere, repository.HostingRouteMachine} {
				if want, asked := r.Want[route]; asked {
					t.Run(string(route), func(t *testing.T) { r.try(t, session, route, want) })
				}
			}
		})
	}
}

func (r liveRoute) try(t *testing.T, session routedSession, route repository.HostingRoute, want string) {
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	start := time.Now()
	session.SetHostingRoute(route)
	session.SetHostingEnvironment(r.Provider, r.Env)
	who, err := session.CheckHostingAccess(ctx, route, r.Provider, r.Env)
	client := forge.NewCLIClient(session)
	list, listErr := client.Search(ctx, forge.Query{State: forge.FilterOpen}, 10)
	if part, fails := strings.CutPrefix(want, "!"); fails {
		explained := forge.Explain(err)
		if err == nil || !strings.Contains(strings.ToLower(explained.Error()), strings.ToLower(part)) {
			t.Errorf("signed in as %q, %v; want %q", who, explained, part)
		}
		if listErr == nil {
			t.Errorf("listed %d requests all the same", len(list))
		}
		t.Logf("%v refused as it should be: %v", time.Since(start).Round(time.Millisecond), explained)
		t.Logf("the page says: %v", forge.ExplainList(listErr))
		return
	}
	// A public repository can be read without a sign-in.
	if want != "-" && (err != nil || who != want) {
		t.Fatalf("signed in as %q, %v; want %q", who, err, want)
	}
	if listErr != nil {
		t.Fatalf("list: %v", listErr)
	}
	if len(list) == 0 {
		if !r.Empty {
			t.Fatal("no requests")
		}
		return
	}
	first := list[0]
	t.Logf("%v signed in as %q, %d requests, first %q", time.Since(start).Round(time.Millisecond), who, len(list), first.Title)
	detail, err := client.Get(ctx, first)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	t.Logf("read it: head %.8s", detail.HeadSHA)
	if !r.Write {
		return
	}
	body := "By way of " + string(route) + " " + time.Now().Format(time.RFC3339Nano)
	if err := client.Mutate(ctx, first, forge.Mutation{Kind: forge.MutationComment, Body: body, HeadSHA: detail.HeadSHA}); err != nil {
		t.Fatalf("comment: %v", err)
	}
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(time.Second) {
		detail, err = client.Get(ctx, first)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(detail.Discussions, func(said forge.Discussion) bool { return strings.Contains(said.Body, body) }) {
			t.Log("wrote a comment and read it back")
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the comment is not there")
		}
	}
}
