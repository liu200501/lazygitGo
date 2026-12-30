package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/gitmachine"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

const livePrefix = "lazygitgo-live-"

func docker(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	command := exec.Command("docker", args...)
	command.Stdin = strings.NewReader(stdin)
	output, err := command.CombinedOutput()
	return strings.TrimSpace(string(output)), err
}

func mustDocker(t *testing.T, args ...string) string {
	t.Helper()
	output, err := docker(t, "", args...)
	if err != nil {
		t.Fatalf("docker %q: %v: %s", args, err, output)
	}
	return output
}

// liveContainer runs one that is removed with the test.
func liveContainer(t *testing.T, name string, args ...string) string {
	t.Helper()
	name = livePrefix + name
	_, _ = docker(t, "", "rm", "-f", "-v", name)
	mustDocker(t, append([]string{"run", "-d", "--init", "--name", name, "--network", livePrefix + "net"}, args...)...)
	t.Cleanup(func() { _, _ = docker(t, "", "rm", "-f", "-v", name) })
	return name
}

// liveGitea is a Git server of one's own with the accounts ada and bob, where ada
// owns the repositories api and private.
type liveGitea struct {
	*testing.T
	name, page, password string
}

func newLiveGitea(t *testing.T) *liveGitea {
	g := &liveGitea{T: t, password: rand.Text()}
	g.name = liveContainer(t, "gitea", "--network-alias", "gitea", "-p", "127.0.0.1::3000",
		"-e", "GITEA__security__INSTALL_LOCK=true", "-e", "GITEA__server__SSH_DOMAIN=gitea", "gitea/gitea:1.22")
	g.page = "http://" + strings.Fields(mustDocker(t, "port", g.name, "3000/tcp"))[0]
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(300 * time.Millisecond) {
		if response, err := http.Get(g.page + "/api/healthz"); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("Gitea does not start: ", mustDocker(t, "logs", "--tail", "20", g.name))
		}
	}
	for _, user := range []string{"ada", "bob"} {
		mustDocker(t, "exec", "-u", "git", g.name, "gitea", "admin", "user", "create", "--username", user, "--password", g.password,
			"--email", user+"@example.com", "--must-change-password=false")
	}
	g.call("ada", http.MethodPost, "/user/repos", map[string]any{"name": "api", "auto_init": true})
	g.call("ada", http.MethodPost, "/user/repos", map[string]any{"name": "private", "auto_init": true, "private": true})
	return g
}

func (g *liveGitea) call(user, method, path string, body any) map[string]any {
	g.Helper()
	content, _ := json.Marshal(body)
	request, _ := http.NewRequest(method, g.page+"/api/v1"+path, bytes.NewReader(content))
	request.SetBasicAuth(user, g.password)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		g.Fatal(err)
	}
	defer response.Body.Close()
	answer, _ := io.ReadAll(response.Body)
	if response.StatusCode >= 300 {
		g.Fatalf("%s %s: %s %s", method, path, response.Status, answer)
	}
	var result map[string]any
	_ = json.Unmarshal(answer, &result)
	return result
}

type liveMachine struct {
	*gitReadyHarness
	client *sshworkspace.Client
	gitea  *liveGitea
}

type liveMachineSession struct {
	fakeSession
	client *sshworkspace.Client
}

func (s *liveMachineSession) SSHClient() *sshworkspace.Client { return s.client }

// newLiveMachine has a folder of the machine open through a real connection.
func newLiveMachine(t *testing.T, gitea *liveGitea, profile sshworkspace.Profile) *liveMachine {
	connector, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), filepath.Join(t.TempDir(), "known_hosts"),
		func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	client, err := connector.Connect(t.Context(), profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	own := loadGitIdentities
	loadGitIdentities = func(context.Context) (gitidentity.Set, error) {
		return gitidentity.Set{Identities: []gitidentity.Identity{{Default: true, Name: "Ada O'Neil 李", Email: "ada@example.com"}}}, nil
	}
	t.Cleanup(func() { loadGitIdentities = own })
	h := newGitReadyHarness(t, 1280, 800, func(reads *gitReadyReads, a *app) {
		a.settings.SSHProfiles = append(a.settings.SSHProfiles, profile)
		reads.search = func(context.Context) repository.GitSearch { return repository.GitSearch{Current: readyGit} }
		reads.author = func(context.Context) (gitidentity.Author, error) {
			return gitidentity.Author{Name: "Ada O'Neil 李", Email: "ada@example.com"}, nil
		}
		a.location = workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: "/tmp"}
		a.path, a.snapshot.Root = a.location.String(), "/tmp"
		a.plainRemote = &plainRemoteFolder{client: client, root: "/tmp"}
	})
	return &liveMachine{gitReadyHarness: h, client: client, gitea: gitea}
}

func (m *liveMachine) sh(script string, args ...string) string {
	m.Helper()
	result, err := m.client.Run(m.Context(), "", "sh", append([]string{"-c", script, "sh"}, args...)...)
	if err != nil {
		m.Fatalf("%s: %v: %s", script, err, result.Output)
	}
	return strings.TrimSpace(string(result.Output))
}

func (m *liveMachine) shot(name string) {
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(m.T, dir, "live-"+strings.ReplaceAll(m.Name()[strings.Index(m.Name(), "/")+1:], "/", "-")+"-"+name, m.tt)
	}
}

// push checks the repository at /tmp/work through the window.
func (m *liveMachine) push(remote string, want gitmachine.Outcome) gitmachine.Push {
	m.Helper()
	if remote != "" {
		m.sh(`cd /tmp/work && { git remote remove origin 2>/dev/null; git remote add origin "$1"; }`, remote)
	}
	there := &m.a.gitReady.there
	there.pushed = nil
	start := time.Now()
	m.click("Check pushing")
	m.wait("the check", func() bool { return !there.checking })
	if there.pushed == nil {
		m.Fatalf("%s: %s", remote, there.pushError)
	}
	push := *there.pushed
	title, _ := machinePushText(push, there.machine)
	m.Logf("%v %-28s %s", time.Since(start).Round(time.Millisecond), remote, title)
	if push.Outcome != want {
		m.Errorf("%s: outcome %v, want %v\n%s", remote, push.Outcome, want, push.Detail)
	}
	m.has(title)
	return push
}

// setUp installs Git the way the window says and gives the machine an author.
func (m *liveMachine) setUp() {
	there := &m.a.gitReady.there
	m.a.state = stateReady
	m.openThere(gitReadyGit)
	m.has("Git is not installed")
	command, allowed := there.state.InstallCommand()
	m.Logf("%s, %s: %s", there.state.System, there.state.User, command)
	m.has(command)
	if there.inContainer() {
		m.has("What you install is gone when the container is recreated. Add Git to its image to keep it.")
	}
	m.shot("no-git")
	if !allowed {
		m.Fatalf("cannot run %q", command)
	}
	m.sh("yes | { " + command + "; }")
	m.click("Check again")
	m.wait("Git", func() bool { return !there.reading })
	m.has("Ready")

	m.click("Identity")
	m.has("No name and email yet")
	m.click("Save there…")
	m.a.acceptConfirm()
	m.wait("the author", func() bool { return !there.saving && !there.reading && there.state.Email != "" })
	m.has("Ada O'Neil 李 <ada@example.com>")
	if got := m.sh(`mkdir /tmp/work && cd /tmp/work && git init -q && git commit -q --allow-empty -m a && git log -1 --format='%an <%ae>'`); got != "Ada O'Neil 李 <ada@example.com>" {
		m.Fatalf("committed as %q", got)
	}
	m.shot("identity")
	m.a.session = &liveMachineSession{client: m.client}
	m.a.snapshot.Root = "/tmp/work"
	m.click("Git")
	m.click("Push")
}

func (m *liveMachine) checkPushing() {
	const web, key = "http://gitea:3000/ada/api.git", "git@gitea:ada/api.git"
	refs := func() string {
		return mustDocker(m.T, "exec", "-u", "git", m.gitea.name, "git", "-C", "/data/git/repositories/ada/api.git", "for-each-ref")
	}
	before := refs()
	m.push("", gitmachine.NoRemote)

	m.push(web, gitmachine.NoCredentials)
	m.sh("git config --global credential.helper store")
	signIn := func(user, password string) {
		m.sh(`printf 'http://%s:%s@gitea:3000\n' "$1" "$2" > ~/.git-credentials`, user, password)
	}
	signIn("ada", "wrong")
	m.push(web, gitmachine.CredentialsRefused)
	signIn("bob", m.gitea.password)
	// Gitea takes the start of a push from everybody who can read, so the check
	// must not promise it; a private repository looks missing.
	if push := m.push(web, gitmachine.CanPush); push.Certain() {
		m.Error("the check is certain about Gitea")
	}
	m.push(strings.Replace(web, "api", "private", 1), gitmachine.NotFound)
	signIn("ada", m.gitea.password)
	m.push(web, gitmachine.CanPush)
	m.push("http://gitea:3000/ada/none.git", gitmachine.NotFound)
	m.push("https://nowhere.invalid/a.git", gitmachine.Unreachable)

	if m.sh("command -v ssh || true") == "" {
		m.push(key, gitmachine.NoSSH)
		if m.sh("command -v apk || true") != "" {
			m.sh("apk add openssh-client")
		} else {
			m.sh("microdnf install -y openssh-clients")
		}
	}
	unknown := m.push(key, gitmachine.UnknownHost)
	m.shot("unknown-host")
	if prints := mustDocker(m.T, "exec", m.gitea.name, "sh", "-c", "for f in /data/ssh/*.pub; do ssh-keygen -lf $f; done"); unknown.Fingerprint == "" || !strings.Contains(prints, unknown.Fingerprint) {
		m.Errorf("fingerprint %q is not in %s", unknown.Fingerprint, prints)
	}
	command := unknown.SignInCommand()
	m.has(command)
	m.sh(strings.Replace(command, "ssh ", "ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new ", 1) + " || true")
	m.push(key, gitmachine.NoKey)

	m.sh(`ssh-keygen -q -t ed25519 -N '' -f ~/.ssh/id_ed25519`)
	m.push(key, gitmachine.KeyRefused)
	public := m.sh("cat ~/.ssh/id_ed25519.pub")
	added := m.gitea.call("bob", http.MethodPost, "/user/keys", map[string]any{"title": m.Name(), "key": public})
	m.push(strings.Replace(key, "api", "private", 1), gitmachine.NoAccess)
	m.gitea.call("bob", http.MethodDelete, fmt.Sprint("/user/keys/", added["id"]), nil)
	m.gitea.call("ada", http.MethodPost, "/user/keys", map[string]any{"title": m.Name(), "key": public})
	m.push(key, gitmachine.CanPush)
	m.shot("can-push")
	m.push("git@gitea:ada/none.git", gitmachine.NotFound)

	m.sh("chmod 644 ~/.ssh/id_ed25519")
	m.push(key, gitmachine.KeyExposed)
	m.sh("chmod 600 ~/.ssh/id_ed25519 && ssh-keygen -q -p -P '' -N secret -f ~/.ssh/id_ed25519")
	m.push(key, gitmachine.KeyLocked)
	m.sh("ssh-keygen -q -p -P secret -N '' -f ~/.ssh/id_ed25519")
	// Another key under the same name.
	m.sh(`cp ~/.ssh/known_hosts /tmp/hosts && ssh-keygen -q -t ed25519 -N '' -f /tmp/other && printf 'gitea %s\n' "$(cut -d' ' -f1,2 /tmp/other.pub)" > ~/.ssh/known_hosts`)
	m.push(key, gitmachine.ChangedHost)
	m.sh("cp /tmp/hosts ~/.ssh/known_hosts")
	if m.a.gitReady.there.state.Root {
		m.sh("chown -R 1234 /tmp/work")
		m.push("", gitmachine.Untrusted)
	}
	if after := refs(); after != before {
		m.Errorf("a check changed the server:\n%s\n%s", before, after)
	}
}

// TestLiveGitMachines sets Git up on real machines through the window, with
// a Gitea of its own to push to. Run with LAZYGITGO_DOCKER_LIVE=1; it makes its
// containers and removes them.
// checkHosting reads the private repository's requests through the window by the
// ways of a saved configuration. This computer does not know the server's name.
func (m *liveMachine) checkHosting(profile sshworkspace.Profile) {
	m.Helper()
	m.gitea.call("ada", http.MethodPost, "/repos/ada/private/contents/n.txt", map[string]any{"content": "eA==", "message": "x", "new_branch": m.Name()})
	m.gitea.call("ada", http.MethodPost, "/repos/ada/private/pulls", map[string]any{"title": "From " + m.Name(), "head": m.Name(), "base": "main"})
	token := m.gitea.call("ada", http.MethodPost, "/users/ada/tokens", map[string]any{"name": m.Name(), "scopes": []string{"write:repository", "write:issue", "read:user"}})["sha1"].(string)
	m.sh(`rm -rf /tmp/hosted && git init -q /tmp/hosted && cd /tmp/hosted && git -c user.name=a -c user.email=a@b.c commit -q --allow-empty -m one && git remote add origin http://gitea:3000/ada/private.git`)
	session, err := repository.OpenSSHWorkspace(m.Context(), m.client, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: "/tmp/hosted"}, nil)
	if err != nil {
		m.Fatal(err)
	}
	m.Cleanup(func() { closeRepositorySession(session) })
	snapshot, err := session.Snapshot(m.Context())
	if err != nil {
		m.Fatal(err)
	}
	a := m.a
	account := hostingAccount{ID: "live", Name: "Our Gitea", Provider: hostingProviderGitea, URL: "http://gitea:3000"}
	a.settings.HostingAccounts = []hostingAccount{account}
	_ = a.sshSecrets().Set(hostingSecretRef(account), token)
	a.closeGitReady()
	a.session, a.snapshot = session, snapshot
	a.location.Root = "/tmp/hosted"
	a.path = a.location.String()
	a.applyHostingHints(session)
	m.openThere(gitReadyHosting)
	route := &a.gitReady.there.route
	m.click("Check the access")
	m.wait("the check from here", func() bool { return !route.busy })
	if !strings.HasPrefix(route.problem, tr(forge.HintNotFromHere)) {
		m.Fatalf("from this computer: %q, %q", route.who, route.problem)
	}
	m.shot("hosting-here")
	m.click("My saved configuration, from that machine")
	m.click("Check the access")
	m.wait("the check from there", func() bool { return !route.busy })
	if route.who != "ada" {
		m.Fatalf("from there: %q, %q", route.who, route.problem)
	}
	m.shot("hosting-through")
	a.closeGitReady()
	a.refreshChangeRequests()
	m.wait("the requests", func() bool { return !a.changeRequests.loading })
	if len(a.changeRequests.items) == 0 || a.changeRequests.err != "" {
		m.Fatalf("requests: %d, %s", len(a.changeRequests.items), a.changeRequests.err)
	}
	m.Logf("read %d requests of the private server, first %q", len(a.changeRequests.items), a.changeRequests.items[0].Title)
}

func TestLiveGitMachines(t *testing.T) {
	if os.Getenv("LAZYGITGO_DOCKER_LIVE") == "" {
		t.Skip("LAZYGITGO_DOCKER_LIVE is not set")
	}
	_, _ = docker(t, "", "network", "create", livePrefix+"net")
	t.Cleanup(func() { _, _ = docker(t, "", "network", "rm", livePrefix+"net") })
	gitea := newLiveGitea(t)
	for _, image := range []string{"debian:12-slim", "alpine:latest", "almalinux:9-minimal"} {
		t.Run(strings.FieldsFunc(image, func(r rune) bool { return r == ':' })[0], func(t *testing.T) {
			name := liveContainer(t, "machine", image, "sleep", "3600")
			profile := sshworkspace.ContainerProfile("docker", name)
			m := newLiveMachine(t, gitea, profile)
			m.setUp()
			m.checkPushing()
			m.checkHosting(profile)
		})
	}
	t.Run("no-right-to-install", func(t *testing.T) {
		name := liveContainer(t, "machine", "--user", "1000", "alpine:latest", "sleep", "3600")
		m := newLiveMachine(t, gitea, sshworkspace.ContainerProfile("docker", name))
		m.openThere(gitReadyGit)
		m.has("This account cannot install programs there. Give the command to an administrator, or run it as root.")
		// The container goes away while its workspace is open.
		mustDocker(t, "stop", "-t", "0", name)
		m.click("Check again")
		m.wait("the answer", func() bool { return !m.a.gitReady.there.reading })
		m.has("The connection to the container was lost.")
	})
	t.Run("ssh", func(t *testing.T) {
		const image = livePrefix + "sshd"
		if output, err := docker(t, `FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server sudo && mkdir -p /run/sshd \
 && useradd -m -s /bin/bash ada && echo 'ada ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/ada && install -d -o ada -m 700 /home/ada/.ssh
CMD ["/usr/sbin/sshd", "-D", "-e"]
`, "build", "-q", "-t", image, "-"); err != nil {
			t.Fatal(output)
		}
		name := liveContainer(t, "server", "-p", "127.0.0.1::22", image)
		public, private, _ := ed25519.GenerateKey(rand.Reader)
		block, err := ssh.MarshalPrivateKey(private, "")
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "id")
		if err := os.WriteFile(file, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
		signer, _ := ssh.NewPublicKey(public)
		if output, err := docker(t, string(ssh.MarshalAuthorizedKey(signer)), "exec", "-i", "-u", "ada", name, "sh", "-c", "cat > ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys"); err != nil {
			t.Fatal(output)
		}
		_, text, _ := net.SplitHostPort(strings.Fields(mustDocker(t, "port", name, "22/tcp"))[0])
		port, _ := strconv.Atoi(text)
		profile := sshworkspace.Profile{ID: "live", Name: "Live", Host: "127.0.0.1", Username: "ada", Port: port, AuthMode: sshworkspace.AuthKey, PrivateKeyPath: file}
		m := newLiveMachine(t, gitea, profile)
		m.setUp()
		m.checkPushing()
		m.checkHosting(profile)
	})
}
