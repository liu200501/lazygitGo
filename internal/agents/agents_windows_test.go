package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Git Bash starts an agent in the place of the script that calls it, as npm's
// do, and the agent is found all the same.
func TestFindInGitBash(t *testing.T) {
	bash := ""
	if git, err := exec.LookPath("git.exe"); err == nil {
		for folder := filepath.Dir(git); bash == "" && filepath.Dir(folder) != folder; folder = filepath.Dir(folder) {
			if path := filepath.Join(folder, "usr", "bin", "bash.exe"); isFile(path) {
				bash = path
			}
		}
	}
	if bash == "" {
		t.Skip("no Git Bash")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "codex.exe"), data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "shim"), []byte("#!/bin/sh\nexec ./codex.exe one two\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(bash, "-c", "/usr/bin/sh ./shim; echo over")
	command.Dir = folder
	command.Env = append(os.Environ(), "AGENTS_TEST_WAIT=1", MarkerVariable+"=test-"+filepath.Base(folder))
	// Its end would end the stand-in, which may be before it is looked for.
	if _, err := command.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	var agent int
	t.Cleanup(func() {
		if process, err := os.FindProcess(agent); agent != 0 && err == nil {
			_ = process.Kill()
			_, _ = process.Wait()
		}
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if got := Find([]int{command.Process.Pid})[command.Process.Pid]; got.ID == "codex" {
			agent = got.PID
			break
		}
	}
	if agent == 0 {
		t.Fatal("not found")
	}
	if got := terminalMarker(agent); got != "test-"+filepath.Base(folder) {
		t.Errorf("its mark is %q", got)
	}
	bare := search{processes: Processes(), arguments: arguments, startedAfter: startedAfter}.find([]int{command.Process.Pid})
	t.Logf("by the process tree alone: %+v", bare)
	if got := terminalMarker(os.Getpid()); got != os.Getenv(MarkerVariable) {
		t.Errorf("this process has %q", got)
	}
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
