package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
)

func TestReleaseConfigUsesLazygitGoIdentity(t *testing.T) {
	data, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Name, Slug, Identifier, Version string
		Updates                         struct{ GitHub, PublicKey string }
		Windows                         struct{ DisplayName, InstallDirName string }
		Linux                           struct{ Command string }
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if config.Name != appName || config.Windows.DisplayName != appName {
		t.Errorf("packaged names = %q, %q; want %q", config.Name, config.Windows.DisplayName, appName)
	}
	if config.Slug != "lazygitgo" || config.Windows.InstallDirName != appName || config.Linux.Command != "lazygitgo" {
		t.Errorf("distribution slug, Windows installation directory and Linux command = %q, %q, %q",
			config.Slug, config.Windows.InstallDirName, config.Linux.Command)
	}
	if config.Identifier != "dev.lazygitgo.desktop" {
		t.Errorf("bundle identifier = %q, want dev.lazygitgo.desktop", config.Identifier)
	}
	if config.Updates.GitHub != "FleetingEcho/lazygitGo" ||
		config.Updates.PublicKey != "1rrogZ62wSzE01n1qmMjC5ZWdTf18oXbVz34aN/zShw=" {
		t.Error("the release must use the project's update feed and signing key")
	}
	// The READMEs show the version in a picture of the repository's own: one that
	// another site makes can take longer than GitHub waits for it.
	badge, err := os.ReadFile("../../docs/release.svg")
	if err != nil {
		t.Fatal(err)
	}
	want := "release: v" + config.Version
	if picture := string(badge); !strings.Contains(picture, `aria-label="`+want+`"`) || !strings.Contains(picture, "<title>"+want+"<") ||
		strings.Count(picture, ">v"+config.Version+"</text>") != 3 {
		t.Errorf("docs/release.svg does not name version %s of mygo.json everywhere: replace the old one in it", config.Version)
	}
}

func TestDefaultDataDirectoryIsNamedAfterTheApp(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses XDG directories to isolate MyGo's default paths")
	}
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv(datadir.DataDirEnvironment, "")
	oldName := mygo.App.Name()
	t.Cleanup(func() { mygo.App.SetName(oldName) })
	mygo.App.SetName(appName)
	want := filepath.Join(root, "config", appName)
	if dir, err := mygo.App.Path(mygo.PathUserData); err != nil || dir != want {
		t.Fatalf("desktop data path = %q (%v), want %q", dir, err, want)
	}
	if dir, err := datadir.ResolveDataDir(""); err != nil || dir != want {
		t.Fatalf("CLI data path = %q (%v), want %q", dir, err, want)
	}
}

// The app always has a version to show, even when it runs from `go run` and
// the build carried none.
func TestCurrentAppVersionIsNeverEmpty(t *testing.T) {
	if version := currentAppVersion(); strings.TrimSpace(version) == "" {
		t.Fatal("the running build has no version to show")
	}
	if fallback := appVersionFallback(); fallback == "" {
		t.Fatal("the fallback version is empty")
	}
	t.Setenv("APP_VERSION", "9.9.9-test")
	if got := appVersionFallback(); got != "9.9.9-test" {
		t.Fatalf("appVersionFallback() = %q, want %q", got, "9.9.9-test")
	}
}
