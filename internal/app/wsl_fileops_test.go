package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestWSLFileOperations(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := repository.WSLLocation(root)
	in := func(line string) string {
		t.Helper()
		out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	t.Cleanup(func() { in("rm -rf ops-test") })
	in("mkdir ops-test")
	do := func(step string, kind codeFileOperationKind, source, destination string) {
		t.Helper()
		if err := performCodeFileOperation(root, kind, source, destination); err != nil {
			t.Errorf("%s: %v", step, err)
		}
	}
	do("new folder", codeFileCreateFolder, "", "ops-test/a b 中")
	do("new file", codeFileCreateFile, "", "ops-test/a b 中/file.txt")
	do("rename", codeFileRename, "ops-test/a b 中/file.txt", "ops-test/a b 中/new.txt")
	do("case rename", codeFileRename, "ops-test/a b 中/new.txt", "ops-test/a b 中/New.txt")
	do("move", codeFileMove, "ops-test/a b 中/New.txt", "ops-test/New.txt")
	do("delete file", codeFileDelete, "ops-test/New.txt", "ops-test/New.txt")
	in("echo x >'ops-test/a b 中/x' && ln -s x 'ops-test/a b 中/link' && ln -s /etc 'ops-test/a b 中/dirlink'")
	do("move folder with links", codeFileMove, "ops-test/a b 中", "ops-test/moved")
	if got := in("readlink ops-test/moved/link"); got != "x\n" {
		t.Errorf("link: %q", got)
	}
	do("delete folder with links", codeFileDelete, "ops-test/moved", "ops-test/moved")
	if got := in("ls -A ops-test; ls /etc/hostname"); got != "/etc/hostname\n" {
		t.Errorf("left: %q", got)
	}
	in("echo y >ops-test/listed")
	paths, err := listCodeFiles(root)
	if err != nil || !slices.Contains(paths, "ops-test/listed") {
		t.Error("not listed", err)
	}
	if _, err := os.ReadFile(filepath.Join(root, "ops-test", "listed")); err != nil {
		t.Error(err)
	}
}
