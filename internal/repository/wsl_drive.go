package repository

import (
	"path/filepath"
	"strings"

	"github.com/FleetingEcho/flit/wsl"
)

// CanonicalWorkspacePath names a folder the way the app recognises it. A drive
// letter that stands for a WSL folder, as cmd's pushd and "net use" make, has
// Git run on Windows, so it is named by its share; a Windows folder reached
// through a distribution is named by its drive. Other paths are unchanged.
func CanonicalWorkspacePath(path string) string {
	if len(path) >= 2 && path[1] == ':' {
		if share, ok := mappedShare(path[:2]); ok {
			if _, _, inside := wsl.ParsePath(share); inside {
				path = filepath.Join(share, path[2:]+string(filepath.Separator))
			}
		}
	}
	if windows, ok := windowsDrivePath(path); ok {
		return windows
	}
	return path
}

// windowsDrivePath is the drive path of a folder under /mnt in a distribution,
// where WSL mounts Windows' drives.
func windowsDrivePath(path string) (string, bool) {
	_, linux, ok := WSLLocation(path)
	rest, mounted := strings.CutPrefix(linux, "/mnt/")
	if !ok || !mounted {
		return "", false
	}
	drive, below, _ := strings.Cut(rest, "/")
	if len(drive) != 1 || drive[0] < 'a' || drive[0] > 'z' || !driveExists(drive) {
		return "", false
	}
	return strings.ToUpper(drive) + `:\` + filepath.FromSlash(below), true
}
