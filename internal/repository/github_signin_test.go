package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeGH puts a gh on the app's own list that does what the script says.
func fakeGH(t *testing.T, posix, windows string) string {
	t.Helper()
	dir := t.TempDir()
	name, script := "gh", "#!/bin/sh\n"+posix
	if runtime.GOOS == "windows" {
		name, script = "gh.cmd", "@echo off\r\n"+strings.ReplaceAll(windows, "\n", "\r\n")
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := configuredHostingToolPaths()
	SetHostingToolPaths([]string{path})
	t.Cleanup(func() { SetHostingToolPaths(previous) })
	return dir
}

func TestSignInGitHubTellsTheCodeAndSetsGitUp(t *testing.T) {
	t.Setenv("GH_TOKEN", "from-the-environment")
	dir := fakeGH(t, `echo "$* [$GH_TOKEN]" >> "$(dirname "$0")/calls"
[ "$2" = login ] || exit 0
echo "! First copy your one-time code: AB12-CD34" >&2
echo "Open this URL to continue in your web browser: https://github.com/login/device" >&2
echo "Logged in as ada" >&2
`, `echo %* [%GH_TOKEN%]>> "%~dp0calls"
if not "%2"=="login" exit /b 0
echo ! First copy your one-time code: AB12-CD34 1>&2
echo Open this URL to continue in your web browser: https://github.com/login/device 1>&2
`)
	codes := make(chan GitHubCode, 4)
	if err := SignInGitHub(context.Background(), "github.com", true, func(code GitHubCode) { codes <- code }); err != nil {
		t.Fatal(err)
	}
	if code := <-codes; code != (GitHubCode{"AB12-CD34", "https://github.com/login/device"}) || len(codes) != 0 {
		t.Fatalf("code = %+v", code)
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if text := string(calls); !strings.Contains(text, "auth login --hostname github.com") || !strings.Contains(text, "auth setup-git --hostname github.com") ||
		strings.Contains(text, "from-the-environment") {
		t.Fatalf("calls:\n%s", text)
	}
}

func TestSignInGitHubFailuresAreTold(t *testing.T) {
	fakeGH(t, "echo 'failed to authenticate via web browser: This device_code has expired.' >&2\nexit 1\n",
		"echo failed to authenticate via web browser: This device_code has expired. 1>&2\nexit /b 1\n")
	none := func(GitHubCode) { t.Error("a code was told") }
	if err := SignInGitHub(context.Background(), "github.com", false, none); !errors.Is(err, ErrSignInExpired) {
		t.Fatalf("err = %v", err)
	}
	for _, host := range []string{"", "--insecure-storage", "a b"} {
		if err := SignInGitHub(context.Background(), host, false, none); err == nil {
			t.Errorf("%q was taken for a server", host)
		}
	}
}

func TestSignInGitHubCanBeGivenUp(t *testing.T) {
	fakeGH(t, "echo 'code: AB12-CD34' >&2\nexec sleep 20\n", "echo code: AB12-CD34 1>&2\nping -n 20 127.0.0.1 >nul\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := time.Now()
	if err := SignInGitHub(ctx, "github.com", false, func(GitHubCode) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Fatalf("giving up took %v", took)
	}
}

func TestReadGitHubSignIn(t *testing.T) {
	fakeGH(t, "case \"$1\" in auth) echo secret ;; config) echo ada ;; esac\n",
		"if \"%1\"==\"auth\" echo secret\nif \"%1\"==\"config\" echo ada\n")
	if got := ReadGitHubSignIn(context.Background(), "github.com"); got != (GitHubSignIn{true, true, "ada"}) {
		t.Fatalf("sign-in = %+v", got)
	}
	fakeGH(t, "exit 1\n", "exit /b 1\n")
	if got := ReadGitHubSignIn(context.Background(), "github.com"); got != (GitHubSignIn{Tool: true}) {
		t.Fatalf("sign-in = %+v", got)
	}
}

func TestGitInstallerFitsTheSystem(t *testing.T) {
	only := func(names ...string) func(string) bool {
		return func(name string) bool { return slices.Contains(names, name) }
	}
	for _, test := range []struct {
		goos string
		has  func(string) bool
		want string
		run  bool
	}{
		{"windows", only("winget"), "winget install --id Git.Git", true}, {"windows", only(), "", false},
		{"darwin", only(), "xcode-select --install", true},
		{"linux", only("dnf"), "sudo dnf install git", false}, {"linux", only(), "", false},
	} {
		got, ok := gitInstallerFor(test.goos, test.has)
		if ok != (test.want != "") || !strings.Contains(got.String(), test.want) || got.Run != test.run {
			t.Errorf("%s: %+v, %v", test.goos, got, ok)
		}
	}
}
