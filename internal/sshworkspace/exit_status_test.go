package sshworkspace

import (
	"context"
	"io"
	"testing"

	"golang.org/x/crypto/ssh"
)

// A shell that ended says how; one whose channel just went away does not.
func TestTerminalExitStatus(t *testing.T) {
	for _, sent := range []bool{true, false} {
		client, channels := newCancellationTestClient(t)
		go func() {
			channel, requests, err := (<-channels).Accept()
			if err != nil {
				return
			}
			_ = serveTerminalSetup(channel, requests)
			if sent {
				_ = channel.CloseWrite()
				_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{3}))
			}
			_ = channel.Close()
		}()
		terminal, err := client.OpenTerminal(context.Background(), TerminalOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.ReadAll(terminal)
		_ = terminal.Close()
		if code, ok := terminal.ExitStatus(); ok != sent || sent && code != 3 {
			t.Fatalf("status sent %v: got %d, %v", sent, code, ok)
		}
	}
}
