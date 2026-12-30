//go:build !windows

package sshworkspace

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// keptShell is a connection to a shell that the keeper keeps on this computer.
type keptShell struct {
	terminal *os.File
	command  *exec.Cmd
	mu       sync.Mutex
	shown    bytes.Buffer
}

func attachKept(t *testing.T, script, id string) *keptShell {
	t.Helper()
	k := &keptShell{command: exec.Command("python3", "-I", "-c", script, "attach", id, os.TempDir(), "LAZYGITGO_TEST")}
	k.command.Env = append(os.Environ(), "SHELL=/bin/sh")
	terminal, err := pty.Start(k.command)
	if err != nil {
		t.Fatal(err)
	}
	k.terminal = terminal
	t.Cleanup(func() { terminal.Close(); _ = k.command.Process.Kill(); _ = k.command.Wait() })
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := terminal.Read(buf)
			k.mu.Lock()
			k.shown.Write(buf[:n])
			k.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return k
}

func (k *keptShell) waitFor(t *testing.T, text string) {
	t.Helper()
	var shown string
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		k.mu.Lock()
		shown = k.shown.String()
		k.mu.Unlock()
		if strings.Contains(shown, text) {
			return
		}
	}
	t.Fatalf("no %q in %q", text, shown)
}

func (k *keptShell) typeIn(t *testing.T, text string) {
	t.Helper()
	if _, err := k.terminal.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// A fault in the keeper costs the connection at most, and never the shell. One
// whose socket was removed makes it again.
func TestKeeperOutlivesFaults(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no Python 3")
	}
	script := strings.Replace(keeperLine, "LOOK = 30", "LOOK = 1", 1)
	script = strings.Replace(script, "STUCK = 15", "STUCK = 1", 1)
	script = strings.Replace(script, "            self.typed += body\n", "            self.typed += body\n            if b\"FAULT\" in body:\n                raise ValueError(\"made up\")\n", 1)
	if !strings.Contains(script, "made up") || !strings.Contains(script, "LOOK = 1\n") {
		t.Fatal("the script has changed")
	}
	id := fmt.Sprintf("keepertest%d", time.Now().UnixNano())
	folder := fmt.Sprintf("/tmp/lazygitgo-%d", os.Getuid())
	t.Cleanup(func() { _ = exec.Command("python3", "-I", "-c", script, "kill", id).Run() })
	first := attachKept(t, script, id)
	first.waitFor(t, "lazygitgo new")
	first.typeIn(t, "KEPT=alive; echo [$KEPT]\n")
	first.waitFor(t, "[alive]")
	first.typeIn(t, "# FAULT\n")
	if err := first.command.Wait(); err == nil {
		t.Error("the connection did not end with the fault")
	}
	log, err := os.ReadFile(filepath.Join(folder, "keeper.log"))
	if err != nil || !bytes.Contains(log, []byte(id)) || !bytes.Contains(log, []byte("made up")) {
		t.Errorf("the log says %q, %v", log, err)
	}

	second := attachKept(t, script, id)
	second.waitFor(t, "lazygitgo old")
	second.waitFor(t, "lazygitgo now")
	second.typeIn(t, "echo second[$KEPT]\n")
	second.waitFor(t, "second[alive]")

	socket := filepath.Join(folder, id)
	if err := os.Remove(socket); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(socket); err == nil {
			break
		} else if time.Now().After(end) {
			t.Fatal("the socket does not come back")
		}
	}
	third := attachKept(t, script, id)
	third.waitFor(t, "lazygitgo old")
	third.typeIn(t, "echo third[$KEPT]\n")
	third.waitFor(t, "third[alive]")
}
