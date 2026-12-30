package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// externalOpenFiles receives paths opened by the OS (such as folders dropped on
// the macOS Dock icon) before and after the main window exists.
var externalOpenFiles = &externalOpenQueue{}

type externalOpenQueue struct {
	mu      sync.Mutex
	shell   *shell
	pending []string
}

func (q *externalOpenQueue) enqueue(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	q.mu.Lock()
	s := q.shell
	if s == nil {
		q.pending = append(q.pending, path)
		q.mu.Unlock()
		return
	}
	q.mu.Unlock()
	s.update(func() { s.openExternalPaths([]string{path}) })
}

func (q *externalOpenQueue) attach(s *shell) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shell = s
	if len(q.pending) == 0 {
		return nil
	}
	queued := append([]string(nil), q.pending...)
	q.pending = nil
	return queued
}

func (q *externalOpenQueue) detach(s *shell) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shell == s {
		q.shell = nil
	}
}

// resolveDroppedPaths filters a drag-and-drop or OS open-file batch down to
// unique folder paths. When no folder is present in the batch, it returns the
// first non-empty path so the existing non-folder dialog can explain why it
// cannot be opened as a workspace.
func resolveDroppedPaths(paths []string) []string {
	var dirs []string
	var fallback string
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		cleaned := filepath.Clean(p)
		if _, dup := seen[cleaned]; dup {
			continue
		}
		seen[cleaned] = struct{}{}
		if fallback == "" {
			fallback = cleaned
		}
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			dirs = append(dirs, cleaned)
		}
	}
	if len(dirs) > 0 {
		return dirs
	}
	if fallback != "" {
		return []string{fallback}
	}
	return nil
}

// openDroppedPaths opens each dropped folder in a new tab (or focuses its
// existing tab). Plain folders open in the Editor just like CLI launches.
func (s *shell) openDroppedPaths(paths []string) {
	for _, target := range resolveDroppedPaths(paths) {
		s.openTabWithPolicy(target, openAllowPlainEditor)
	}
}

// maxDroppedFiles bounds the files one drop opens: each is read into a tab of
// its own, and a whole folder's worth selected at once would read them all.
const maxDroppedFiles = 20

// dropPaths takes what was dropped on the window, on any page: files open in
// the Editor and everything else opens as a folder. A file dropped where no
// repository is open opens the folder that holds it first.
func (s *shell) dropPaths(paths []string) {
	var files, others []string
	for _, path := range paths {
		absolute, err := filepath.Abs(strings.TrimSpace(path))
		if info, statErr := os.Stat(absolute); err == nil && statErr == nil && info.Mode().IsRegular() {
			files = append(files, absolute)
		} else {
			others = append(others, path)
		}
	}
	if len(files) == 0 {
		s.openDroppedPaths(others)
		return
	}
	if a := s.activeApp(); a != nil && a.hasOpenDialog() {
		a.notify("warning", "Close the open dialog first", "Then drop the file again.")
		return
	}
	if len(files) > maxDroppedFiles {
		if a := s.activeApp(); a != nil {
			a.notifyTranslated("warning", tr("Too many files at once"),
				trf("Only the first %d of %d files were opened.", maxDroppedFiles, len(files)))
		}
		files = files[:maxDroppedFiles]
	}
	if i := s.dropTarget(files[0]); i >= 0 {
		s.activate(i)
		s.tabs[i].app.showDroppedFiles(files)
		s.openDroppedPaths(others)
		return
	}
	// No repository is ready: the files wait for the one being opened.
	if len(others) > 0 {
		s.openDroppedPaths(others)
	} else {
		s.openDroppedPaths([]string{filepath.Dir(files[0])})
	}
	if a := s.activeApp(); a != nil {
		if a.state == stateReady && a.snapshot.Root != "" {
			a.holdFirstCodeSearchIndex()
			a.showDroppedFiles(files)
		} else if a.state == stateLoading {
			a.filesToOpenOnReady = files
		}
	}
}

// dropTarget is the tab a dropped file opens in: the page in front, else one
// whose folder holds the file, else any open repository. -1 when there is none.
func (s *shell) dropTarget(file string) int {
	ready := func(a *app) bool { return a != nil && a.state == stateReady && a.snapshot.Root != "" }
	if ready(s.activeApp()) {
		return s.active
	}
	found := -1
	for i, t := range s.tabs {
		if !ready(t.app) {
			continue
		}
		if relative, err := filepath.Rel(t.app.snapshot.Root, file); err == nil && filepath.IsLocal(relative) && !t.app.location.IsRemote() {
			return i
		}
		if found < 0 {
			found = i
		}
	}
	return found
}

// openExternalPaths handles folders handed to the app by the OS (for example
// dropped on the macOS Dock icon), opening each in a tab and bringing the
// window forward.
func (s *shell) openExternalPaths(paths []string) {
	s.openDroppedPaths(paths)
	if s.window != nil {
		unhideApplication()
		s.window.Show()
		s.window.Focus()
	}
}

func (s *shell) fileDropOverlayView() {
	ui.DynamicOn(func() bool { trackUI(); return s.fileDragOver }, func(active bool) {
		if !active {
			return
		}
		ui.Box().PassThrough(true).Style(
			st.Position(st.Absolute), st.Left(0), st.Top(0), st.Right(0), st.Bottom(0),
			st.Padding(18), st.Align(st.Center), st.Justify(st.Center),
			themed(func(t *ui.Theme) st.Attr {
				return st.Background(t.Background.Alpha(0.72))
			}),
		).Children(func() {
			ui.Column().PassThrough(true).Style(
				st.Padding(20, 28), st.Gap(8), st.Align(st.Center), st.Justify(st.Center),
				st.Background(st.Palette.Surface), st.BorderWidth(2), st.BorderColor(st.Palette.Accent),
				themed(func(t *ui.Theme) st.Attr { return st.Radius(chromeRadius(t.Radius + 6)) }),
			).Children(func() {
				ui.Text(tr("Drop a file to open it, or a folder for a new tab")).
					Style(st.FontSize(15), st.FontWeight(st.Bold), st.TextColor(st.Palette.Text))
			})
		})
	})
}
