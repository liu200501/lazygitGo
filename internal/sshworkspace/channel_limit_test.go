package sshworkspace

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestChannelLimitRetryUsesFreedTerminalSlotDuringFetch(t *testing.T) {
	client, channels := newCancellationTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	runGit := func(arg string) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := client.Run(ctx, "", "git", arg)
			done <- err
		}()
		return done
	}
	fetchDone := runGit("fetch")
	fetch, requests := acceptChannel(t, receiveNewChannel(t, channels))
	defer fetch.Close()
	if err := (<-requests).Reply(true, nil); err != nil {
		t.Fatal(err)
	}

	var term *Terminal
	var termErr error
	termReady := make(chan struct{})
	go func() {
		term, termErr = client.OpenTerminal(ctx, TerminalOptions{})
		close(termReady)
	}()
	terminalChannel, requests := acceptChannel(t, receiveNewChannel(t, channels))
	defer terminalChannel.Close()
	if err := serveTerminalSetup(terminalChannel, requests); err != nil {
		t.Fatal(err)
	}
	<-termReady
	if termErr != nil {
		t.Fatal(termErr)
	}
	defer term.Close()

	statusDone := runGit("status")
	if err := receiveNewChannel(t, channels).Reject(ssh.ConnectionFailed, "open failed"); err != nil {
		t.Fatal(err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	status, statusRequests := acceptChannel(t, receiveNewChannel(t, channels))
	defer status.Close()
	if _, err := fetch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{})); err != nil {
		t.Fatal(err)
	}
	fetch.Close()
	if err := <-fetchDone; err != nil {
		t.Fatalf("fetch: %v", err)
	}
	// The retried command now holds one slot. The slot freed by fetch must
	// be available to new commands for the rest of the retried command's life.
	diffDone := runGit("diff")
	diff, requests := acceptChannel(t, receiveNewChannel(t, channels))
	if err := serveExec(diff, requests); err != nil {
		t.Fatal(err)
	}
	if err := <-diffDone; err != nil {
		t.Fatal(err)
	}
	if err := serveExec(status, statusRequests); err != nil {
		t.Fatal(err)
	}
	if err := <-statusDone; err != nil {
		t.Fatal(err)
	}
}

func TestStalledChannelLimitRetry(t *testing.T) {
	for _, name := range []string{"retry deadline", "caller cancellation"} {
		t.Run(name, func(t *testing.T) {
			client, channels := newCancellationTestClient(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := client.RunStreaming(ctx, ExecOptions{}, "git", "status")
				done <- err
			}()
			if err := receiveNewChannel(t, channels).Reject(ssh.ResourceShortage, "all sessions occupied"); err != nil {
				t.Fatal(err)
			}
			// The server leaves the retry unanswered even after a session refusal.
			retry := receiveNewChannel(t, channels)
			if name == "caller cancellation" {
				cancel()
			}
			select {
			case err := <-done:
				var refused *ssh.OpenChannelError
				if name == "caller cancellation" {
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("expected caller cancellation, got %v", err)
					}
				} else if !errors.As(err, &refused) || refused.Reason != ssh.ResourceShortage || refused.Message != "all sessions occupied" {
					t.Fatalf("expected original channel refusal, got %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("stalled retry never returned")
			}
			channel, _ := acceptChannel(t, retry)
			waitForChannelClose(t, channel, "late retry")
		})
	}
}
