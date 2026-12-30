package app

import (
	"context"
	"net"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// awayAgent stands in for Claude Code: at work, then with a question, then at
// its prompt, with a key between them.
const awayAgent = `#!/bin/sh
printf '\033]0;\342\240\213 busy\007working\n'
read -r line
printf '\033]0;ask\007\033[2J\033[H Do you want to proceed?\n \342\235\257 1. Yes\n   2. No\n\n Esc to cancel\n'
read -r line
printf '\033]0;rest\007\033[2J\033[Hat rest\n'
read -r line
`

// These run against systems named in the environment:
//
//	LAZYGITGO_LIVE_WSL=Ubuntu
//	LAZYGITGO_LIVE_CONTAINER=podman/name
//	LAZYGITGO_LIVE_SSH=user@127.0.0.1:2222 with LAZYGITGO_LIVE_SSH_KEY=file
func TestLiveAwayAgents(t *testing.T) {
	follow := func(t *testing.T, s *shell, page *tab, wait func(string, func() bool), file string) {
		t.Helper()
		a := page.app
		a.openTerminal()
		wait("the shell", func() bool {
			return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].pane.Text() != ""
		})
		pane := a.term.sessions[0].pane
		entry := func() agentEntry { s.readTerminals(); return s.terminals.shellEntries()[0] }
		wait("the shell to be found there", func() bool { return entry().run.Away })
		if run := entry().run; run.Program != "" || run.ID != "" {
			t.Fatalf("at the prompt: %+v", run)
		}
		began := time.Now()
		pane.Send([]byte(file + "\r"))
		wait("the agent", func() bool { return entry().run.ID == "claude" })
		t.Logf("found after %v", time.Since(began).Round(100*time.Millisecond))
		state := func(want agents.State) func() bool {
			return func() bool {
				e := entry()
				status := s.terminals.status[e.pid]
				return status != nil && status.state == want
			}
		}
		wait("its work", state(agents.Working))
		pane.Send([]byte("\r"))
		wait("its question", state(agents.Waiting))
		pane.Send([]byte("\r"))
		wait("its rest", state(agents.Idle))
		pane.Send([]byte("\r"))
		wait("its end", func() bool { return entry().run.ID == "" && len(s.terminals.agentEntries()) == 0 })
		pane.Send([]byte("sleep 5\r"))
		wait("a command", func() bool { return entry().run.Program == "sleep" })
		wait("its end", func() bool { return entry().run.Program == "" })
	}

	t.Run("wsl", func(t *testing.T) {
		distro := os.Getenv("LAZYGITGO_LIVE_WSL")
		if distro == "" {
			t.Skip("no WSL named")
		}
		share := `\\wsl.localhost\` + distro + `\tmp\` + livePrefix + strconv.Itoa(os.Getpid())
		if err := os.MkdirAll(filepath.Join(share, "cli"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(share) })
		if err := os.WriteFile(filepath.Join(share, "claude"), []byte(awayAgent), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := repository.WorkspaceShell(t.Context(), share, "chmod +x claude").Run(); err != nil {
			t.Fatal(err)
		}
		for _, keep := range []bool{true, false} {
			t.Run("kept "+strconv.FormatBool(keep), func(t *testing.T) {
				data, _ := keptTerminalFolders(t)
				s, tt, updated := newShellTester(t, repository.Snapshot{})
				t.Cleanup(s.shutdown)
				s.pathUserData, s.settings.KeepTerminals = data, keep
				s.pushSettings(s.activeApp())
				openShellRepo(t, s, tt, updated, share)
				follow(t, s, s.activeTab(), func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }, "./claude")
			})
		}
		t.Run("commands", func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(share, "cli", "claude"), []byte("#!/bin/sh\n"+fakeAgentScript), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := repository.WorkspaceShell(t.Context(), share, "chmod +x cli/claude").Run(); err != nil {
				t.Fatal(err)
			}
			data, _ := keptTerminalFolders(t)
			testTerminalCommands(t, data, share, []string{"wsl.exe", "-d", distro, "--cd", path.Join("/tmp", filepath.Base(share))}, "./cli/claude")
		})
		t.Run("from a shell of Windows", func(t *testing.T) {
			data, root := keptTerminalFolders(t)
			s, tt, updated := newShellTester(t, repository.Snapshot{})
			t.Cleanup(s.shutdown)
			s.pathUserData, s.settings.KeepTerminals = data, true
			s.pushSettings(s.activeApp())
			openShellRepo(t, s, tt, updated, root)
			a := s.activeApp()
			wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
			a.openTerminal()
			wait("the shell", func() bool {
				return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].pane.Text() != ""
			})
			pane := a.term.sessions[0].pane
			run := func() agents.Running { s.readTerminals(); return s.terminals.shellEntries()[0].run }
			pane.Send([]byte("wsl\r"))
			wait("WSL", func() bool { return run().Away })
			_, inside, _ := repository.WSLLocation(share)
			pane.Send([]byte(path.Join(inside, "claude") + "\r"))
			wait("the agent", func() bool { return run().ID == "claude" })
			pane.Send([]byte("\r\r\r"))
			wait("its end", func() bool { return run().ID == "" })
			pane.Send([]byte("exit\r"))
			wait("the shell of Windows", func() bool { return !run().Away })
		})
	})

	remote := func(t *testing.T, connect func(context.Context) (*sshworkspace.Client, error)) {
		client, err := connect(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		dir := "/tmp/" + livePrefix + strconv.Itoa(os.Getpid())
		if result, err := client.Run(t.Context(), "/", "mkdir", "-p", dir); err != nil {
			t.Fatalf("%v: %s", err, result.Output)
		}
		t.Cleanup(func() { _, _ = client.Run(context.Background(), "/", "rm", "-r", dir) })
		if err := client.WriteFileAtomic(dir+"/claude", []byte(awayAgent), 0o755); err != nil {
			t.Fatal(err)
		}
		_, local := keptTerminalFolders(t)
		s, tt, updated := newShellTester(t, repository.Snapshot{})
		t.Cleanup(s.shutdown)
		openShellRepo(t, s, tt, updated, local)
		a := s.activeApp()
		a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "live", Root: dir}
		a.snapshot.Root, a.session = dir, &liveMachineSession{client: client}
		follow(t, s, s.activeTab(), func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }, "./claude")
	}
	connector := func(t *testing.T) *sshworkspace.Connector {
		made, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), filepath.Join(t.TempDir(), "known_hosts"),
			func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	t.Run("container", func(t *testing.T) {
		engine, name, ok := strings.Cut(os.Getenv("LAZYGITGO_LIVE_CONTAINER"), "/")
		if !ok {
			t.Skip("no container named")
		}
		remote(t, func(ctx context.Context) (*sshworkspace.Client, error) {
			return connector(t).Connect(ctx, sshworkspace.ContainerProfile(engine, name))
		})
	})
	t.Run("ssh", func(t *testing.T) {
		user, address, ok := strings.Cut(os.Getenv("LAZYGITGO_LIVE_SSH"), "@")
		if !ok {
			t.Skip("no host named")
		}
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			t.Fatal(err)
		}
		number, _ := strconv.Atoi(port)
		remote(t, func(ctx context.Context) (*sshworkspace.Client, error) {
			return connector(t).Connect(ctx, sshworkspace.Profile{ID: "live", Name: "live", Host: host, Port: number, Username: user,
				AuthMode: sshworkspace.AuthKey, PrivateKeyPath: os.Getenv("LAZYGITGO_LIVE_SSH_KEY")})
		})
	})
}
