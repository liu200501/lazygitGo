package sshworkspace

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/container"
)

// TestContainerLive runs against a real container:
// LAZYGITGO_TEST_CONTAINER=podman:name, with a repository in
// LAZYGITGO_TEST_CONTAINER_REPO. It also holds the connection to its speed
// targets.
func TestContainerLive(t *testing.T) {
	engine, name, ok := strings.Cut(os.Getenv("LAZYGITGO_TEST_CONTAINER"), ":")
	if !ok {
		t.Skip("set LAZYGITGO_TEST_CONTAINER=engine:name to test against a container")
	}
	repository := os.Getenv("LAZYGITGO_TEST_CONTAINER_REPO")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	running, err := container.List(ctx)
	if !slices.ContainsFunc(running, func(c container.Container) bool { return c.Name == name }) {
		t.Fatalf("%s is not listed: %v %v", name, running, err)
	}
	connector, err := NewConnector(NewMemorySecretStore(), t.TempDir()+"/known_hosts", nil)
	if err != nil {
		t.Fatal(err)
	}
	connect := func() (*Client, time.Duration) {
		start := time.Now()
		client, err := connector.Connect(ctx, ContainerProfile(engine, name))
		if err != nil {
			t.Fatal(err)
		}
		return client, time.Since(start)
	}
	first, took := connect()
	t.Logf("first connect %v", took)
	_ = first.Close()
	client, took := connect()
	defer client.Close()
	t.Logf("connect with the helper in place %v", took)
	if took > 2*time.Second {
		t.Errorf("connecting took %v", took)
	}

	start := time.Now()
	const times = 30
	for range times {
		if result, err := client.Run(ctx, repository, "git", "status", "--porcelain"); err != nil {
			t.Fatalf("git status: %s %v", result.Output, err)
		}
	}
	average := time.Since(start) / times
	t.Logf("git status %v", average)
	if average > 25*time.Millisecond {
		t.Errorf("git status takes %v", average)
	}
	start = time.Now()
	var group sync.WaitGroup
	for range 60 {
		group.Go(func() {
			if result, err := client.Run(ctx, repository, "git", "log", "-n", "50", "--oneline"); err != nil {
				t.Errorf("parallel: %s %v", result.Output, err)
			}
		})
	}
	group.Wait()
	t.Logf("60 logs at once %v", time.Since(start))

	const size = 200 << 20
	start = time.Now()
	written := &counter{}
	if _, err := client.RunStreaming(ctx, ExecOptions{Stdout: written}, "head", "-c", "209715200", "/dev/zero"); err != nil || written.n != size {
		t.Fatalf("stream: %d %v", written.n, err)
	}
	rate := float64(size>>20) / time.Since(start).Seconds()
	t.Logf("stream %.0f MB/s", rate)
	if rate < 150 {
		t.Errorf("stream is %.0f MB/s", rate)
	}

	const marker = "sleep 4242"
	stop, stopNow := context.WithTimeout(ctx, 500*time.Millisecond)
	defer stopNow()
	_, _ = client.Run(stop, "", "sh", "-c", marker)
	time.Sleep(300 * time.Millisecond)
	if result, _ := client.Run(ctx, "", "sh", "-c", "ps | grep '[s]leep 4242' || true"); len(result.Output) != 0 {
		t.Errorf("a canceled command still runs: %s", result.Output)
	}
	if err := client.WriteFileAtomic("/tmp/lazygitgo-live-test", []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := client.ReadFile("/tmp/lazygitgo-live-test"); err != nil || string(data) != "hello" {
		t.Errorf("file: %q %v", data, err)
	}
	_ = client.Remove("/tmp/lazygitgo-live-test")
	terminal, err := client.OpenTerminal(ctx, TerminalOptions{Columns: 80, Rows: 24, Command: "echo in-terminal; tty"})
	if err != nil {
		t.Fatal(err)
	}
	output, _ := io.ReadAll(terminal)
	_ = terminal.Close()
	if !strings.Contains(string(output), "in-terminal") || !strings.Contains(string(output), "/dev/pts/") {
		t.Errorf("terminal: %q", output)
	}
}

type counter struct{ n int }

func (c *counter) Write(p []byte) (int, error) { c.n += len(p); return len(p), nil }
