package repository

import (
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/FleetingEcho/flit/wsl"
)

func TestCanonicalWorkspacePath(t *testing.T) {
	for _, same := range []string{"", ".", `C:\work`, "/home/me", `\\server\share\x`, `\\wsl.localhost\Ubuntu\home\me`, `\\wsl.localhost\Ubuntu\mnt\wsl`} {
		if got := CanonicalWorkspacePath(same); got != same {
			t.Fatal(same, got)
		}
	}
	if runtime.GOOS != "windows" {
		return
	}
	if got := CanonicalWorkspacePath(`\\wsl.localhost\Ubuntu\mnt\c\Users`); got != `C:\Users` {
		t.Fatal(got)
	}
	share := os.Getenv("TEST_WSL_REPO")
	if share == "" {
		t.Skip("set TEST_WSL_REPO to try a mapped drive")
	}
	const drive = "Q:"
	if _, err := os.Stat(drive + `\`); err == nil {
		t.Skip(drive + " is in use")
	}
	distro, _, _ := wsl.ParsePath(share)
	if out, err := hidden(exec.Command("net", "use", drive, `\\wsl.localhost\`+distro, "/persistent:no")).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	defer hidden(exec.Command("net", "use", drive, "/delete", "/y")).Run()
	_, linux, _ := wsl.ParsePath(share)
	mapped := drive + linux
	if got := CanonicalWorkspacePath(mapped); got != share {
		t.Fatalf("%q became %q, want %q", mapped, got, share)
	}
}
