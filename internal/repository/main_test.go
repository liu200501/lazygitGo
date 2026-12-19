package repository

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jesseduffield/lazygit/pkg/app/daemon"
	"github.com/sirupsen/logrus"
)

// Interactive-rebase commands invoke the test executable as Git's editor too.
// Handle the same short-lived instructions as lazygitGo's main function before the
// generated test main starts running the suite.
func TestMain(m *testing.M) {
	if daemon.InDaemonMode() {
		daemon.Handle(logrus.New().WithField("component", "git-editor-test"))
		os.Exit(0)
	}
	// Temporary folders under their real path: on macOS the temporary folder
	// is reached through a link (/var is /private/var), and Git reports a
	// repository by its real path, which a test compares with its t.TempDir.
	if real, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		_ = os.Setenv("TMPDIR", real)
	}
	pinGitLineEndings()
	detachStandardHandles()
	code := m.Run()
	cleanupConformanceRepo()
	os.Exit(code)
}
