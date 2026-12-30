package sshpool

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

type fakeDialer struct {
	calls atomic.Int32
	dial  func(context.Context, sshworkspace.Profile) (*sshworkspace.Client, error)
}

func (d *fakeDialer) Connect(ctx context.Context, profile sshworkspace.Profile) (*sshworkspace.Client, error) {
	d.calls.Add(1)
	return d.dial(ctx, profile)
}

func testProfile(id string) sshworkspace.Profile {
	return sshworkspace.Profile{
		ID: id, Host: "example.test", Username: "git", AuthMode: sshworkspace.AuthAgent,
	}
}

func acquireResult(t *testing.T, manager *Manager, ctx context.Context, profile sshworkspace.Profile) <-chan error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		lease, err := manager.Acquire(ctx, profile)
		if lease != nil {
			defer lease.Close()
		}
		result <- err
	}()
	return result
}

func receive(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(time.Minute):
		t.Fatal("acquisition did not complete")
		return nil
	}
}

func TestManagerSharesOneConfiguration(t *testing.T) {
	dialer := &fakeDialer{dial: func(context.Context, sshworkspace.Profile) (*sshworkspace.Client, error) {
		return nil, nil
	}}
	manager := NewManager(dialer)
	defer manager.Close()
	profile := testProfile("one")
	first, err := manager.Acquire(context.Background(), profile)
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.Acquire(context.Background(), profile)
	if err != nil {
		t.Fatal(err)
	}
	if dialer.calls.Load() != 1 || first.entry != second.entry {
		t.Fatalf("calls=%d entries=%p/%p, want one shared connection", dialer.calls.Load(), first.entry, second.entry)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	refs := first.entry.refs
	manager.mu.Unlock()
	if refs != 1 {
		t.Fatalf("references after idempotent close = %d, want 1", refs)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	_, retained := manager.entries[profile]
	manager.mu.Unlock()
	if retained {
		t.Fatal("transport retained after final lease")
	}

	other := testProfile("one")
	other.Port = 2222
	otherLease, err := manager.Acquire(context.Background(), other)
	if err != nil {
		t.Fatal(err)
	}
	defer otherLease.Close()
	if dialer.calls.Load() != 2 {
		t.Fatalf("calls=%d, want two configurations to use different transports", dialer.calls.Load())
	}
}

func openSSHManager(t *testing.T) (*Manager, sshworkspace.Profile) {
	t.Helper()
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(connector)
	t.Cleanup(func() { _ = manager.Close() })
	return manager, server.Profile
}

func TestBrowserReleaseKeepsWorkspaceConnectedRealOpenSSH(t *testing.T) {
	manager, profile := openSSHManager(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	workspace, err := manager.Acquire(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}

	// Each folder listing briefly borrows the open workspace's connection.
	for range 2 {
		browser, err := manager.Acquire(ctx, profile)
		if err != nil {
			t.Fatal(err)
		}
		if browser.Client() != workspace.Client() {
			t.Fatal("browser did not share the workspace connection")
		}
		home, err := browser.Client().ResolvePath(ctx, "~")
		_ = browser.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := workspace.Client().Stat(home); err != nil {
			t.Errorf("workspace SFTP after browsing: %v", err)
		}
	}
	done := workspace.Client().Done()
	_ = workspace.Close()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("transport stayed open after the final lease closed")
	}
}

func TestManagerReplacesDisconnectedTransportRealOpenSSH(t *testing.T) {
	manager, profile := openSSHManager(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	old, err := manager.Acquire(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	// Lose the transport while the open tab still owns its lease.
	_ = old.Client().Close()
	select {
	case <-old.Client().Done():
	case <-ctx.Done():
		t.Fatal("SSH disconnect was not observed")
	}
	fresh, err := manager.Acquire(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	_ = old.Close()
	if _, err := fresh.Client().ResolvePath(ctx, "~"); err != nil {
		t.Fatal(err)
	}
	next, err := manager.Acquire(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if next.Client() != fresh.Client() {
		t.Fatal("releasing the stale lease evicted the new connection")
	}
}

func TestCanceledWaiterDoesNotCancelOthers(t *testing.T) {
	started := make(chan struct{})
	finish := make(chan struct{})
	dialer := &fakeDialer{dial: func(ctx context.Context, _ sshworkspace.Profile) (*sshworkspace.Client, error) {
		close(started)
		select {
		case <-finish:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	manager := NewManager(dialer)
	defer manager.Close()
	profile := testProfile("one")
	canceled, cancel := context.WithCancel(context.Background())
	first := acquireResult(t, manager, canceled, profile)
	second := acquireResult(t, manager, context.Background(), profile)
	<-started
	cancel()
	if err := receive(t, first); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled acquisition error = %v", err)
	}
	close(finish)
	if err := receive(t, second); err != nil {
		t.Fatalf("remaining acquisition failed: %v", err)
	}
}

func TestLastWaiterCancelsDial(t *testing.T) {
	started := make(chan struct{})
	dialCanceled := make(chan error, 1)
	dialer := &fakeDialer{dial: func(ctx context.Context, _ sshworkspace.Profile) (*sshworkspace.Client, error) {
		close(started)
		<-ctx.Done()
		dialCanceled <- ctx.Err()
		return nil, ctx.Err()
	}}
	manager := NewManager(dialer)
	defer manager.Close()
	ctx, cancel := context.WithCancel(context.Background())
	result := acquireResult(t, manager, ctx, testProfile("one"))
	<-started
	cancel()
	if err := receive(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("acquisition error = %v", err)
	}
	select {
	case err := <-dialCanceled:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("dial cancellation = %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("dial was not canceled")
	}
}

func TestManagerCloseDuringDial(t *testing.T) {
	started := make(chan struct{})
	dialer := &fakeDialer{dial: func(ctx context.Context, _ sshworkspace.Profile) (*sshworkspace.Client, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	manager := NewManager(dialer)
	result := acquireResult(t, manager, context.Background(), testProfile("one"))
	<-started
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	if err := receive(t, result); !errors.Is(err, ErrClosed) && !errors.Is(err, context.Canceled) {
		t.Fatalf("acquisition after close = %v", err)
	}
	if _, err := manager.Acquire(context.Background(), testProfile("one")); !errors.Is(err, ErrClosed) {
		t.Fatalf("new acquisition after close = %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestManagerConcurrentAcquisitionStress(t *testing.T) {
	dialer := &fakeDialer{dial: func(context.Context, sshworkspace.Profile) (*sshworkspace.Client, error) {
		return nil, nil
	}}
	manager := NewManager(dialer)
	profile := testProfile("one")
	var wait sync.WaitGroup
	for range 32 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for range 100 {
				lease, err := manager.Acquire(context.Background(), profile)
				if err != nil {
					t.Error(err)
					return
				}
				_ = lease.Close()
			}
		}()
	}
	wait.Wait()
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	remaining := len(manager.entries)
	manager.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("retained %d connections after stress test", remaining)
	}
}

func TestAcquireInsteadSharesOneSuccessorRealOpenSSH(t *testing.T) {
	manager, profile := openSSHManager(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	old, err := manager.Acquire(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := old.Client().Ping(ctx); err != nil {
		t.Fatalf("a live connection did not answer: %v", err)
	}
	first, err := manager.AcquireInstead(ctx, profile, old.Client())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := manager.AcquireInstead(ctx, profile, old.Client())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if first.Client() == old.Client() || second.Client() != first.Client() {
		t.Fatal("two users of one stale connection did not share its successor")
	}
	// What still runs on the old connection keeps it.
	if err := old.Client().Ping(ctx); err != nil {
		t.Fatalf("replacing a connection cut off its user: %v", err)
	}
	_ = first.Client().Close()
	if err := first.Client().Ping(ctx); err == nil {
		t.Fatal("a closed connection answered")
	}
}
