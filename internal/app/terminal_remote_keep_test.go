package app

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// What a shell wrote before comes first, whole and without the mark after it,
// however it is cut up, and nothing is written to the shell until then.
func TestRemoteTerminalGivesWhatWasBefore(t *testing.T) {
	for _, before := range []string{"", "old output", strings.Repeat("x", 100_000)} {
		for _, cut := range []func(io.Reader) io.Reader{iotest.OneByteReader, iotest.HalfReader, func(r io.Reader) io.Reader { return r }} {
			var wrote bytes.Buffer
			said := before + sshworkspace.KeeperReady + "new"
			head := min(len(said), 5)
			c := &remoteTerminalConn{source: cut(strings.NewReader(said[head:])), sink: &wrote, rest: []byte(said[:head])}
			c.past.Store(true)
			var got []byte
			buffer := make([]byte, 700)
			for {
				if c.past.Load() {
					_, _ = c.Write([]byte("too early"))
				}
				n, err := c.Read(buffer)
				got = append(got, buffer[:n]...)
				if err != nil {
					break
				}
			}
			if string(got) != before+"new" {
				t.Errorf("%d bytes before: read %d, %.40q", len(before), len(got), got)
			}
			_, _ = c.Write([]byte("\x1b[?62;c"))
			_, _ = c.Write([]byte("ls\r"))
			if wrote.String() != "ls\r" {
				t.Errorf("the shell got %q", wrote.String())
			}
		}
	}
}

// Against a real host (see TestLiveAwayAgents): the shell is the same after the
// connection was lost, after its tab was closed, and gone once it is closed.
func TestLiveRemoteTerminalOutlastsItsConnection(t *testing.T) {
	user, address, ok := strings.Cut(os.Getenv("LAZYGITGO_LIVE_SSH"), "@")
	if !ok {
		t.Skip("no host named")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	number, _ := strconv.Atoi(port)
	connector, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), filepath.Join(t.TempDir(), "known_hosts"),
		func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	connect := func() *sshworkspace.Client {
		client, err := connector.Connect(t.Context(), sshworkspace.Profile{ID: "live", Name: "live", Host: host, Port: number, Username: user,
			AuthMode: sshworkspace.AuthKey, PrivateKeyPath: os.Getenv("LAZYGITGO_LIVE_SSH_KEY")})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		return client
	}
	data, local := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	s.pushSettings(s.activeApp())
	openShellRepo(t, s, tt, updated, local)
	a := s.activeApp()
	client := connect()
	a.location, a.snapshot.Root = workspace.Location{Kind: workspace.SSH, ProfileID: "live", Root: "/tmp"}, "/tmp"
	a.session = &liveMachineSession{client: client}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	says := func(text string) func() bool {
		return func() bool {
			return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].ended == "" && strings.Contains(a.term.sessions[0].pane.Text(), text)
		}
	}
	a.openTerminal()
	wait("the shell", func() bool { return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil })
	id := a.term.sessions[0].remoteID
	if id == "" || a.terminalUse(a.terminalEndsWithTab).total != 0 {
		t.Fatal("the shell is not kept")
	}
	a.term.sessions[0].pane.Send([]byte("X=still; (sleep 1; echo wh''ile-away) & echo rea''dy\r"))
	wait("its answer", says("ready"))

	first := a.term.sessions[0].pane
	_ = client.Close()
	wait("the loss", func() bool { return a.term.sessions[0].ended != "" })
	client = connect()
	a.session = &liveMachineSession{client: client}
	began := time.Now()
	wait("the shell again", func() bool { return a.term.sessions[0].pane != first && says("while-away")() })
	t.Logf("back after %v", time.Since(began).Round(100*time.Millisecond))
	a.term.sessions[0].pane.Send([]byte("echo $X-he''re; pwd\r"))
	wait("the same shell", says("still-here"))
	if text := a.term.sessions[0].pane.Text(); strings.Contains(text, "62;") || a.term.sessions[0].remoteID != id {
		t.Errorf("after coming back: %q", text)
	}

	a.resetTerminal()
	if len(a.term.sessions) != 0 {
		t.Fatal("the tab did not close")
	}
	a.restoreKeptTerminals()
	wait("the shell of the closed tab", says("still-here"))
	a.term.sessions[0].pane.Send([]byte("echo $X-res''tored\r"))
	wait("the same shell", says("still-restored"))

	// The agent's conversation goes on in a new shell, and is not typed into the old one.
	const conversation = "0b1d5b0c-5d0c-4c39-9a1b-111111111111"
	a.term.sessions[0].agent = agentNote{Agent: "claude", Conversation: conversation}
	a.saveKeptTerminals()
	a.resetTerminal()
	a.restoreKeptTerminals()
	wait("the shell once more", says("still-restored"))
	if session := &a.term.sessions[0]; session.sentInput != "" || session.pendingInput != "" || session.agent.Conversation != conversation {
		t.Errorf("typed into the old shell: %q, %q, %+v", session.sentInput, session.pendingInput, session.agent)
	}
	a.resetTerminal()
	// As after the host started again.
	for _, command := range []string{"pkill -9 -f '[" + id[:1] + "]" + id[1:] + "'; true", "rm -f /tmp/lazygitgo-$(id -u)/" + id + "*"} {
		if _, err := client.Run(context.Background(), "/", "sh", "-c", command); err != nil {
			t.Fatal(err)
		}
	}
	a.restoreKeptTerminals()
	wait("the conversation in a new shell", func() bool {
		return len(a.term.sessions) == 1 && strings.Contains(a.term.sessions[0].sentInput, conversation)
	})
	wait("the new shell to show it", says(conversation))
	id = a.term.sessions[0].remoteID

	a.closeTerminalAt(0)
	gone := func() bool {
		result, err := client.Run(context.Background(), "/", "sh", "-c", "ls /tmp/lazygitgo-$(id -u)")
		return err == nil && !strings.Contains(string(result.Output), id)
	}
	wait("its end", gone)
}
