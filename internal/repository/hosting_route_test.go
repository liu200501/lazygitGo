package repository

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// machineReaching is a connection to a machine from which address is at, a name
// this computer does not know. An empty one lets nothing be forwarded.
func machineReaching(t *testing.T, address, at string) *sshworkspace.Client {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for next := range channels {
			var asked struct {
				Host       string
				Port       uint32
				OriginHost string
				OriginPort uint32
			}
			switch _ = ssh.Unmarshal(next.ExtraData(), &asked); {
			case next.ChannelType() == "session":
				// The client opens SFTP on one, which these tests have no use for.
				if channel, in, err := next.Accept(); err == nil {
					go func() {
						for request := range in {
							_ = request.Reply(request.Type == "subsystem", nil)
						}
					}()
					go func() {
						server, err := sftp.NewServer(channel)
						if err == nil {
							_ = server.Serve()
						}
						_ = channel.Close()
					}()
				}
				continue
			case address == "":
				_ = next.Reject(ssh.Prohibited, "administratively prohibited")
				continue
			case asked.Host != address:
				_ = next.Reject(ssh.ConnectionFailed, "lookup "+asked.Host+": no such host")
				continue
			}
			there, err := net.Dial("tcp", at)
			if err != nil {
				_ = next.Reject(ssh.ConnectionFailed, err.Error())
				continue
			}
			channel, in, err := next.Accept()
			if err != nil {
				_ = there.Close()
				continue
			}
			go ssh.DiscardRequests(in)
			go func() { _, _ = io.Copy(there, channel); _ = there.(*net.TCPConn).CloseWrite() }()
			go func() { _, _ = io.Copy(channel, there); _ = channel.Close(); _ = there.Close() }()
		}
	}()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client, err := sshworkspace.NewStreamClient(context.Background(), conn, sshworkspace.Profile{ID: "there"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func giteaNamed(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token secret" || r.Header.Get("Proxy-Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"login":"ada at `+r.Host+`"}`)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestSavedAccessGoesOutFromTheMachine(t *testing.T) {
	server := giteaNamed(t)
	// Were it used, this computer's proxy would get the token instead.
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	session := &gitSession{sshClient: machineReaching(t, "gitea.internal", server.Listener.Addr().String())}
	defer session.Close()
	env := []string{"GITEA_URL=http://gitea.internal:3000", "GITEA_TOKEN=secret"}
	user, err := session.CheckHostingAccess(t.Context(), HostingRouteThrough, PullRequestGitea, env)
	if err != nil || user != "ada at gitea.internal:3000" {
		t.Fatalf("through the machine = %q, %v", user, err)
	}
	env[0] = "GITEA_URL=http://elsewhere.internal:3000"
	if _, err = session.CheckHostingAccess(t.Context(), HostingRouteThrough, PullRequestGitea, env); !errors.Is(err, sshworkspace.ErrNotReachedFromThere) && (err == nil || !strings.Contains(err.Error(), sshworkspace.ErrNotReachedFromThere.Error())) {
		t.Errorf("a name the machine does not know = %v", err)
	}
}

func TestForwardingRefusedByTheServerIsSaid(t *testing.T) {
	session := &gitSession{sshClient: machineReaching(t, "", "")}
	defer session.Close()
	_, err := session.CheckHostingAccess(t.Context(), HostingRouteThrough, PullRequestGitea,
		[]string{"GITEA_URL=http://gitea.internal:3000", "GITEA_TOKEN=secret"})
	if err == nil || !strings.Contains(err.Error(), sshworkspace.ErrForwardingRefused.Error()) {
		t.Fatalf("refused forwarding = %v", err)
	}
}

func TestToolsGetAProxyOfTheirOwn(t *testing.T) {
	plain := giteaNamed(t)
	sealed := httptest.NewTLSServer(plain.Config.Handler)
	t.Cleanup(sealed.Close)
	get := func(proxy, address string, client http.Client) (*http.Response, error) {
		at, err := url.Parse(proxy)
		if err != nil {
			t.Fatal(err)
		}
		transport := &http.Transport{Proxy: http.ProxyURL(at)}
		if known, ok := client.Transport.(*http.Transport); ok && known.TLSClientConfig != nil {
			transport.TLSClientConfig = known.TLSClientConfig.Clone()
			transport.TLSClientConfig.ServerName = "example.com"
		}
		t.Cleanup(transport.CloseIdleConnections)
		request, _ := http.NewRequest(http.MethodGet, address, nil)
		request.Header.Set("Authorization", "token secret")
		return (&http.Client{Transport: transport}).Do(request)
	}
	for name, server := range map[string]*httptest.Server{"http": plain, "https": sealed} {
		t.Run(name, func(t *testing.T) {
			session := &gitSession{sshClient: machineReaching(t, "git.internal", server.Listener.Addr().String())}
			defer session.Close()
			ctx, err := session.routedTool(t.Context(), []string{"GITLAB_HOST=git.internal"})
			if err != nil {
				t.Fatal(err)
			}
			proxy := ctx.Value(hostingProxyKey{}).(string)
			response, err := get(proxy, name+"://git.internal/api", *server.Client())
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "ada at git.internal") {
				t.Errorf("answer = %d %s", response.StatusCode, body)
			}
			// Another program of this computer has no password for it.
			at, _ := url.Parse(proxy)
			at.User = nil
			if response, err := get(at.String(), name+"://git.internal/api", *server.Client()); err == nil {
				_ = response.Body.Close()
				if response.StatusCode != http.StatusProxyAuthRequired {
					t.Errorf("without the password = %d", response.StatusCode)
				}
			}
			_ = session.Close()
			if response, err := get(proxy, name+"://git.internal/api", *server.Client()); err == nil {
				_ = response.Body.Close()
				t.Error("the proxy outlived its repository")
			}
		})
	}
	t.Run("refused", func(t *testing.T) {
		session := &gitSession{sshClient: machineReaching(t, "", "")}
		defer session.Close()
		ctx, err := session.routedTool(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = get(ctx.Value(hostingProxyKey{}).(string), "https://git.internal/api", http.Client{})
		if err == nil || !strings.Contains(err.Error(), sshworkspace.ErrForwardingRefused.Error()) {
			t.Errorf("what gh would show = %v", err)
		}
	})
	if _, err := new(gitSession).routedTool(t.Context(), []string{"GITLAB_REPO=http://localhost:8080/a/b"}); !errors.Is(err, errLoopbackThroughTool) {
		t.Errorf("localhost = %v", err)
	}
}

func TestProxiedEnvironmentAndSecrets(t *testing.T) {
	got := proxiedEnvironment([]string{"PATH=p", "https_proxy=x", "NO_PROXY=*", "ALL_PROXY=y"}, "http://u:p@h")
	if want := []string{"PATH=p", "HTTPS_PROXY=http://u:p@h", "HTTP_PROXY=http://u:p@h"}; !slices.Equal(got, want) {
		t.Errorf("environment = %v", got)
	}
	got = withoutSecrets([]string{"GH_HOST=h", "GH_ENTERPRISE_TOKEN=t", "GITLAB_TOKEN=t", "GH_REPO=a/b"})
	if want := []string{"GH_HOST=h", "GH_REPO=a/b"}; !slices.Equal(got, want) {
		t.Errorf("told to the machine = %v", got)
	}
}
