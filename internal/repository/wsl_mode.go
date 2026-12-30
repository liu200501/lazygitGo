package repository

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/FleetingEcho/flit/wsl"
)

// wslFile runs one command on a file of a distribution.
func wslFile(distro string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wsl.StartTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", append([]string{"--distribution", distro, "--exec"}, args...)...)
	configureBackgroundCommand(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// KeepWSLMode remembers the permissions of a file inside WSL before it is
// replaced. Windows neither sees nor sets them, so a file written through the
// share would lose its executable bit. restore is called after the write; it
// does nothing for a new file or one outside WSL.
func KeepWSLMode(name string) (restore func() error) {
	keep := func() error { return nil }
	distro, path, ok := WSLLocation(name)
	if !ok {
		return keep
	}
	// Spare a new file the cost of asking the distribution.
	if _, err := os.Lstat(name); err != nil {
		return keep
	}
	mode, err := wslFile(distro, "stat", "-L", "-c", "%a", "--", path)
	if err != nil {
		return keep
	}
	return func() error {
		if _, err := wslFile(distro, "chmod", mode, "--", path); err != nil {
			return fmt.Errorf("the file was written, but its permissions %s could not be restored: %w", mode, err)
		}
		return nil
	}
}

// CopyWSLMode gives a copy the permissions of a file inside WSL, which copying
// through the share does not carry over.
func CopyWSLMode(source, destination string) error {
	from, sourcePath, ok := WSLLocation(source)
	to, destinationPath, also := WSLLocation(destination)
	if !ok || !also {
		return nil
	}
	mode, err := wslFile(from, "stat", "-L", "-c", "%a", "--", sourcePath)
	if err == nil {
		_, err = wslFile(to, "chmod", mode, "--", destinationPath)
	}
	if err != nil {
		return fmt.Errorf("the file was copied, but not its permissions: %w", err)
	}
	return nil
}
