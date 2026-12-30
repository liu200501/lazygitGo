package datadir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDataDirPrecedence(t *testing.T) {
	t.Setenv(DataDirEnvironment, filepath.Join(t.TempDir(), "environment"))
	explicit := filepath.Join(t.TempDir(), "explicit")
	resolved, err := ResolveDataDir(explicit)
	if err != nil || resolved != explicit {
		t.Fatalf("explicit data dir = %q, %v; want %q", resolved, err, explicit)
	}
	resolved, err = ResolveDataDir("")
	if err != nil || resolved != os.Getenv(DataDirEnvironment) {
		t.Fatalf("environment data dir = %q, %v", resolved, err)
	}
}

func TestResolveDataDirUserDefault(t *testing.T) {
	t.Setenv(DataDirEnvironment, "")
	resolved, err := ResolveDataDir("")
	if err != nil {
		t.Fatalf("resolve default data dir: %v", err)
	}
	configDir, configErr := os.UserConfigDir()
	if configErr != nil {
		t.Fatalf("user config dir: %v", configErr)
	}
	if want := filepath.Clean(filepath.Join(configDir, DataDirectoryName)); resolved != want {
		t.Fatalf("default data dir = %q, want %q", resolved, want)
	}
}
