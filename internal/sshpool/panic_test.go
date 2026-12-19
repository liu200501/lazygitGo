package sshpool

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

type panicDialer struct{}

func (panicDialer) Connect(context.Context, sshworkspace.Profile) (*sshworkspace.Client, error) {
	panic("dial panic")
}

func TestAcquireContainsDialerPanic(t *testing.T) {
	manager := NewManager(panicDialer{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := manager.Acquire(ctx, sshworkspace.Profile{}); err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("Acquire error = %v, want the contained dial panic", err)
	}
}
