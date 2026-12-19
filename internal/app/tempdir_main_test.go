package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMain gives the tests temporary folders under their real path. On macOS
// the temporary folder is reached through a link (/var is /private/var), and
// Git, like the app, reports a repository by its real path: a test comparing
// that with the t.TempDir it made would otherwise never see them match.
func TestMain(m *testing.M) {
	if real, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		_ = os.Setenv("TMPDIR", real)
	}
	pinGitLineEndings()
	detachStandardHandles()
	spinnerAfter = func(time.Duration, func()) {}
	// Panes switch at once unless a test asks for the slide.
	paneCollapseDuration = 0
	os.Exit(m.Run())
}
