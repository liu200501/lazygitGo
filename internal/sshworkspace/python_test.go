package sshworkspace

import (
	"context"
	"io"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// With SFTP already open, MaxSessions 2 leaves a single command channel.
func TestGitCommandWaitsForPythonProbeWhenServerLimitsSessions(t *testing.T) {
	client, channels := newCancellationTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client.StartPython3Probe()
	probe, probeRequests := acceptChannel(t, receiveNewChannel(t, channels))
	done := make(chan error, 1)
	go func() {
		_, err := client.Run(ctx, "", "git", "--version")
		done <- err
	}()
	if err := receiveNewChannel(t, channels).Reject(ssh.ConnectionFailed, "open failed"); err != nil {
		t.Fatal(err)
	}
	if err := serveExec(probe, probeRequests); err != nil {
		t.Fatal(err)
	}
	if err := receiveNewChannel(t, channels).Reject(ssh.ResourceShortage, "still closing"); err != nil {
		t.Fatal(err)
	}
	channel, requests := acceptChannel(t, receiveNewChannel(t, channels))
	if err := serveExec(channel, requests); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Git command after probe released its slot: %v", err)
	}
}

func TestPython3ProbeIsSharedByTheConnection(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		code         uint32
		want         bool
	}{
		{"supported", "lazygitgo-python3\n", 0, true},
		{"old or silent stub", "", 0, false},
		{"launcher message", "developer tools required\n", 1, false},
		{"missing", "", 127, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, channels := newCancellationTestClient(t)
			client.StartPython3Probe()
			client.StartPython3Probe()
			channel, requests := acceptChannel(t, receiveNewChannel(t, channels))
			cancelled, cancel := context.WithCancel(context.Background())
			cancel()
			if client.Python3Available(cancelled) {
				t.Fatal("cancelled caller waited for the shared probe")
			}
			req := <-requests
			if req.Type != "exec" {
				t.Fatalf("expected exec, got %q", req.Type)
			}
			if err := req.Reply(true, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(channel, tc.output); err != nil {
				t.Fatal(err)
			}
			if _, err := channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{tc.code})); err != nil {
				t.Fatal(err)
			}
			channel.Close()
			for range 2 {
				if got := client.Python3Available(context.Background()); got != tc.want {
					t.Fatalf("Python3Available = %v, want %v", got, tc.want)
				}
			}
			client.DisablePython3Helper()
			if client.Python3Available(context.Background()) {
				t.Fatal("helper failure was forgotten")
			}
		})
	}
}
