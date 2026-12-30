package repository

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWSLLinks(t *testing.T) {
	root := os.Getenv("TEST_WSL_REPO")
	if root == "" {
		t.Skip("set TEST_WSL_REPO to a WSL repository")
	}
	distro, dir, _ := WSLLocation(root)
	in := func(line string) {
		if out, err := hidden(exec.Command("wsl.exe", "--distribution", distro, "--cd", dir, "--exec", "sh", "-c", line)).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	t.Cleanup(func() { in("rm -rf lnk-test") })
	in("mkdir -p lnk-test/dir && cd lnk-test && echo hi >dir/f && ln -sfn dir dlink && ln -sf dir/f flink")
	base := filepath.Join(root, "lnk-test")
	for _, name := range []string{"flink", filepath.Join("dlink", "f")} {
		data, err := os.ReadFile(ResolveWSLLink(filepath.Join(base, name)))
		if err != nil || string(data) != "hi\n" {
			t.Fatalf("%s: %q %v", name, data, err)
		}
	}
	files := localSessionFiles{}
	info, err := files.Lstat(filepath.Join(base, "flink"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("lstat: %v %v", info.Mode(), err)
	}
	if target, err := files.Readlink(filepath.Join(base, "flink")); err != nil || target != "dir/f" {
		t.Fatalf("readlink: %q %v", target, err)
	}
}
