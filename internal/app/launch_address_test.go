package app

import (
	"runtime"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestLaunchContainerAddresses(t *testing.T) {
	for arg, want := range map[string]string{
		"docker://my-box/work/project":  "ssh://container.docker.my-box/work/project",
		"podman://dev_1.a/srv/a b/":     "ssh://container.podman.dev_1.a/srv/a%20b",
		"docker://my-box":               "ssh://container.docker.my-box/",
		"ssh://container.docker.x/work": "ssh://container.docker.x/work",
	} {
		got := launchPathFrom(t.TempDir(), []string{arg})
		if got != want {
			t.Errorf("%q opens %q, want %q", arg, got, want)
			continue
		}
		location, err := workspace.Parse(got)
		if err != nil {
			t.Errorf("%q: %v", got, err)
		} else if _, ok := sshworkspace.ContainerProfileFromID(location.ProfileID); !ok {
			t.Errorf("%q names no container", got)
		}
	}
	for _, arg := range []string{"docker:///work", "docker://bad name/work", "ftp://host/path"} {
		if got, ok := launchAddress(arg); ok {
			t.Errorf("%q became %q", arg, got)
		}
	}
}

func TestLaunchWSLAddresses(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("WSL is only on Windows")
	}
	got, ok := launchAddress("wsl://Ubuntu/home/me/project")
	if want := `\\wsl.localhost\Ubuntu\home\me\project`; !ok || got != want {
		t.Errorf("wsl address = %q, want %q", got, want)
	}
	got, ok = wslArgument(`\\wsl.localhost\Ubuntu\home\me`, "/srv/project")
	if want := `\\wsl.localhost\Ubuntu\srv\project`; !ok || got != want {
		t.Errorf("Linux path = %q, want %q", got, want)
	}
	if got, ok := wslArgument(`C:\work`, "/srv/project"); ok {
		t.Errorf("a path outside WSL became %q", got)
	}
}
