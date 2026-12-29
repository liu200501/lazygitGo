package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jesseduffield/lazygit/pkg/app/daemon"
	"github.com/sirupsen/logrus"

	"github.com/FleetingEcho/lazygitGo/internal/gitidentity"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// useInstalledLanguageServers is for the tests of real language servers.
func useInstalledLanguageServers(t *testing.T) {
	t.Helper()
	original := connectLanguageServer
	connectLanguageServer = connectStdioLanguageServer
	t.Cleanup(func() { connectLanguageServer = original })
}

// TestMain gives the tests temporary folders under their real path. On macOS
// the temporary folder is reached through a link (/var is /private/var), and
// Git, like the app, reports a repository by its real path: a test comparing
// that with the t.TempDir it made would otherwise never see them match.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == standInName {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	// A rebase in a real repository runs this executable as Git's editor, as
	// main does; without this it would run the whole suite instead.
	termhost.IdleWait = 500 * time.Millisecond
	if code, handled := termhost.Run(os.Args[1:]); handled {
		os.Exit(code)
	}
	if daemon.InDaemonMode() {
		daemon.Handle(logrus.New().WithField("component", "git-editor-test"))
		os.Exit(0)
	}
	if real, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		_ = os.Setenv("TMPDIR", real)
	}
	pinGitLineEndings()
	terminalsStayByDefault = false
	detachStandardHandles()
	spinnerAfter = func(time.Duration, func()) {}
	// Panes switch at once unless a test asks for the slide.
	paneCollapseDuration = 0
	// Most tests open made-up paths through a fake opener.
	localFolderMissing = func(string) error { return nil }
	// The greeting's name read ends on its own goroutine and redraws: no test
	// wants it, and with -race it would touch another test's window.
	gitUserName = func() string { return "" }
	// Nor may one read the developer's own Git identities.
	loadGitIdentities = func(context.Context) (gitidentity.Set, error) { return gitidentity.Set{}, nil }
	// Nor may Home look for the machine's Git, accounts and keys.
	gitReadyOnHome = false
	gitReady = quietGitReady()
	// Nor may one make the machine sound.
	playAgentSound = func(agentNews, soundChoice) {}
	// Nor may one start the language servers installed on this machine: opening
	// a file would, and Windows keeps the folder a server runs in from being
	// deleted. See useInstalledLanguageServers.
	connectLanguageServer = func(launch languageServerLaunch) (languageServerConnection, error) {
		if launch.Remote == nil {
			return nil, errors.New("tests start no installed language server")
		}
		return connectStdioLanguageServer(launch)
	}
	code := m.Run()
	// The shells the tests closed end before this process does.
	awaitClosedTerminals()
	os.Exit(code)
}
