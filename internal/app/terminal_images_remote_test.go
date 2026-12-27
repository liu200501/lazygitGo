package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
)

type fakeFileHost struct {
	folder string
	fails  error
	sent   []string
}

func (h *fakeFileHost) Run(context.Context, string, string, ...string) (sshworkspace.ExecResult, error) {
	return sshworkspace.ExecResult{Output: []byte(h.folder)}, h.fails
}

func (h *fakeFileHost) UploadFile(_ context.Context, local, remote string, mode os.FileMode, _ sshworkspace.ProgressFunc) error {
	if mode != 0o600 {
		return errors.New("others can read it")
	}
	h.sent = append(h.sent, remote)
	return nil
}

func TestFilesAreSentToTheHostOfATerminal(t *testing.T) {
	host := &fakeFileHost{folder: "/home/me/.cache/lazygitGo/sent-files/sent-1"}
	sent, err := sendFiles(t.Context(), host, []string{"/a/x.png", "/b/x.png", "/b/it's\n1.png"})
	want := []string{host.folder + "/x.png", host.folder + "/2-x.png", host.folder + "/it's_1.png"}
	if err != nil || !slices.Equal(sent, want) || !slices.Equal(host.sent, want) {
		t.Errorf("sent %q, %v", sent, err)
	}
	for _, folder := range []string{"", "a/b", "/a\n/b"} {
		if sent, err := sendFiles(t.Context(), &fakeFileHost{folder: folder}, []string{"/a/x.png"}); err == nil {
			t.Errorf("sent into %q: %q", folder, sent)
		}
	}
	if _, err := sendFiles(t.Context(), &fakeFileHost{folder: "no space", fails: errors.New("exit 1")}, []string{"/a"}); err == nil || !strings.Contains(err.Error(), "no space") {
		t.Errorf("the host's reason is lost: %v", err)
	}

	folder := t.TempDir()
	large := filepath.Join(folder, "large")
	if err := errors.Join(os.WriteFile(large, nil, 0o600), os.Truncate(large, sentFilesLimit+1)); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{folder, large, filepath.Join(folder, "gone")} {
		if _, err := sentFilesSize([]string{file}); err == nil {
			t.Errorf("%s would be sent", file)
		}
	}
}

func TestProgramReadsTheClipboardItself(t *testing.T) {
	ours, theirs := net.Pipe()
	defer ours.Close()
	pane, err := terminal.New(terminal.Options{Conn: theirs})
	if err != nil {
		t.Skip(err)
	}
	defer pane.Close()
	if readsClipboardItself(pane) {
		t.Error("a shell does not")
	}
	pane.Feed([]byte("\x1b[?5522h"))
	if !readsClipboardItself(pane) {
		t.Error("a program that asks for it does")
	}
	pane.Feed([]byte("\x1b[?5522l"))
	if readsClipboardItself(pane) {
		t.Error("one that no longer asks for it does not")
	}
}

// It runs against the host that TestLiveAwayAgents names, or its container.
func TestLiveImageIsSentToTheHost(t *testing.T) {
	var profile sshworkspace.Profile
	if engine, name, ok := strings.Cut(os.Getenv("LAZYGITGO_LIVE_CONTAINER"), "/"); ok {
		profile = sshworkspace.ContainerProfile(engine, name)
	} else if user, address, ok := strings.Cut(os.Getenv("LAZYGITGO_LIVE_SSH"), "@"); ok {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			t.Fatal(err)
		}
		number, _ := strconv.Atoi(port)
		profile = sshworkspace.Profile{ID: "live", Name: "live", Host: host, Port: number, Username: user,
			AuthMode: sshworkspace.AuthKey, PrivateKeyPath: os.Getenv("LAZYGITGO_LIVE_SSH_KEY")}
	} else {
		t.Skip("no host named")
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
	t.Cleanup(func() { _ = client.Close() })

	_, local := keptTerminalFolders(t)
	images := t.TempDir()
	original := pastedImagesFolder
	pastedImagesFolder = func() (string, error) { return images, nil }
	t.Cleanup(func() { pastedImagesFolder = original })
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	openShellRepo(t, s, tt, updated, local)
	a := s.activeApp()
	a.location, a.snapshot.Root = workspace.Location{Kind: workspace.SSH, ProfileID: "live", Root: "/tmp"}, "/tmp"
	a.session = &liveMachineSession{client: client}
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	a.openTerminal()
	wait("the shell", func() bool {
		return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].pane.Text() != ""
	})
	session := func() *terminalSessionState { return &a.term.sessions[0] }
	pane := session().pane
	shows := func(text string) func() bool {
		return func() bool { return strings.Contains(strings.ReplaceAll(pane.Text(), "\n", ""), text) }
	}
	sentTo := func(before map[string]bool) map[string]bool {
		result, err := client.Run(context.Background(), "/", "sh", "-c", `ls -d "${XDG_CACHE_HOME:-$HOME/.cache}"/lazygitGo/sent-files/sent-* 2>/dev/null || true`)
		if err != nil {
			t.Fatal(err)
		}
		made := map[string]bool{}
		for line := range strings.Lines(string(result.Output)) {
			if line = strings.TrimSpace(line); !before[line] && path.IsAbs(line) {
				made[line] = true
			}
		}
		return made
	}
	before := sentTo(nil)
	t.Cleanup(func() {
		for folder := range sentTo(before) {
			_ = client.RemoveAll(folder)
		}
	})

	pane.Send([]byte("cat "))
	if !a.pasteIntoRemoteTerminal(session(), transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, []byte("a-pasted-picture"))))) {
		t.Fatal("the image was not taken")
	}
	wait("its path", shows("sent-files/sent-"))
	pane.Send([]byte("\r"))
	wait("what is in it", shows("a-pasted-picture"))

	dropped := filepath.Join(t.TempDir(), "it's a $file.png")
	if err := os.WriteFile(dropped, []byte("a-dropped-picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	pane.Send([]byte("\rcat "))
	a.sendTerminalFiles(session(), []string{dropped})
	wait("its path", shows(`it\'s\ a\ \$file.png`))
	pane.Send([]byte("\r"))
	wait("what is in it", shows("a-dropped-picture"))
	if made := sentTo(before); len(made) != 2 {
		t.Errorf("folders on the host: %v", made)
	}
}
