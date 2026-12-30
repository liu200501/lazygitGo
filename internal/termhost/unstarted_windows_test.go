package termhost

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const halfwayShell = "TERMHOST_TEST_HALFWAY_SHELL"

// TestHalfwayShell stands in for a shell that is closed as it starts a program:
// one made, and not yet let run. It starts another that does run.
func TestHalfwayShell(t *testing.T) {
	switch os.Getenv(halfwayShell) {
	case "":
		t.Skip("run by TestStoppedShellLeavesNothing")
	case "program":
		time.Sleep(time.Minute)
	}
	for _, flags := range []uint32{windows.CREATE_SUSPENDED, 0} {
		program := exec.Command(os.Args[0], "-test.run=^TestHalfwayShell$")
		program.Env = append(os.Environ(), halfwayShell+"=program")
		program.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := program.Start(); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Println("both are made")
	time.Sleep(time.Minute)
}

// A shell stopped while it starts a program leaves neither that nor its
// console.
func TestStoppedShellLeavesNothing(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	started, err := startPseudoTerminal(launch{command: []string{self, "-test.run=^TestHalfwayShell$"},
		env: append(os.Environ(), halfwayShell+"=shell"), size: size{80, 24, 8, 16}})
	if err != nil {
		t.Fatal(err)
	}
	p := started.(*conPTY)
	console := consoleProcess(p.console)
	if console == 0 {
		t.Fatal("the console's process is not known")
	}
	defer windows.CloseHandle(console)
	var said strings.Builder
	buf := make([]byte, 4096)
	for !strings.Contains(said.String(), "both are made") {
		n, err := p.Read(buf)
		if err != nil {
			t.Fatalf("%v: %q", err, said.String())
		}
		said.Write(buf[:n])
	}
	go func() {
		for {
			if _, err := p.Read(buf); err != nil {
				return
			}
		}
	}()
	programs := family(p.pid)
	if len(programs) < 3 {
		t.Fatalf("the shell has %d programs", len(programs)-1)
	}
	p.Stop()
	p.ExitCode()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		left := len(family(p.pid)) - 1
		event, _ := windows.WaitForSingleObject(console, 0)
		if left == 0 && event == windows.WAIT_OBJECT_0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d programs are left, and the console: %v", left, event != windows.WAIT_OBJECT_0)
		}
	}
}
