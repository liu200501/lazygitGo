//go:build darwin || linux

package termhost

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Closing a terminal ends its jobs, also those a hangup does not end, and leaves
// alone what the user took off it.
func TestKillEndsTheJobsOfAShell(t *testing.T) {
	store := testStore(t)
	for _, test := range []struct {
		name, line string
		stays      bool
	}{
		{"foreground", `sh -c 'trap "" HUP; echo $$ >FILE; sleep 30; :'`, false},
		{"background", `sh -c 'trap "" HUP; echo $$ >FILE; sleep 30; :' &`, false},
		{"shell's own group", `set +m; sh -c 'trap "" HUP; echo $$ >FILE; sleep 30; :' &`, false},
		{"nohup", `nohup sh -c 'echo $$ >FILE; exec sleep 30' >/dev/null 2>&1 &`, true},
		{"disown", `sh -c 'echo $$ >FILE; exec sleep 30' & disown`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			conn, err := store.Open(context.Background(), "root", os.TempDir(), []string{"bash", "--norc", "--noprofile", "-i"})
			w := show(t, conn, err)
			file := filepath.Join(t.TempDir(), "pid")
			w.Send([]byte(strings.ReplaceAll(test.line, "FILE", file) + "\r"))
			pid := 0
			until(t, "the job to start", func() bool {
				data, _ := os.ReadFile(file)
				pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
				return pid != 0 && strings.HasSuffix(string(data), "\n")
			})
			defer func() { _ = unix.Kill(pid, unix.SIGKILL) }()
			alive := func() bool { return unix.Kill(pid, 0) == nil }
			w.Close()
			if err := store.Kill(context.Background(), conn.Ref); err != nil {
				t.Fatal(err)
			}
			if !test.stays {
				until(t, "the job to end", func() bool { return !alive() })
				return
			}
			time.Sleep(stopWait + 500*time.Millisecond)
			if !alive() {
				t.Error("the job ended with the terminal")
			}
		})
	}
}

// A host of some 250 shells has descriptors that libc's select does not take.
func TestShellWithHighDescriptors(t *testing.T) {
	p, err := startPseudoTerminal(launch{command: []string{"/bin/sh", "-c", "read line; echo got $line"}, size: size{80, 24, 8, 16}, env: []string{"TERM=dumb"}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	shell := p.(*unixPTY)
	high, err := unix.FcntlInt(uintptr(shell.master), unix.F_DUPFD_CLOEXEC, 1500)
	if err != nil {
		t.Skip(err)
	}
	unix.Close(shell.master)
	shell.master = high
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _ = p.Write([]byte("typed\r"))
	}()
	var out strings.Builder
	buf := make([]byte, 100)
	for {
		n, err := p.Read(buf)
		out.Write(buf[:n])
		if err != nil {
			break
		}
	}
	if !strings.Contains(out.String(), "got typed") {
		t.Errorf("output = %q", out.String())
	}
}
