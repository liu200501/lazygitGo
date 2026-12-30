// Package datadir resolves the per-user directory that holds the app's data.
package datadir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DataDirEnvironment names the environment variable used as the data
// directory fallback. Installed hooks and existing setups may depend on the
// variable's name, so keep it stable.
const DataDirEnvironment = "LAZYGITGO_AGENT_DATA_DIR"

// DataDirectoryName is the per-user directory, under the user config
// directory, that holds the app's data.
const DataDirectoryName = "lazygitGo"

// ResolveDataDir applies the explicit, environment, then per-user default
// precedence. The desktop app and any command-line tools must be configured
// with this same directory to share data.
func ResolveDataDir(explicit string) (string, error) {
	dir := strings.TrimSpace(explicit)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv(DataDirEnvironment))
	}
	if dir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("resolve user config directory: %w", err)
		}
		if strings.TrimSpace(configDir) == "" {
			return "", errors.New("user config directory is empty; set --data-dir or " + DataDirEnvironment)
		}
		dir = filepath.Join(configDir, DataDirectoryName)
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve data directory: %w", err)
	}
	return filepath.Clean(absolute), nil
}
