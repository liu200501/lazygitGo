package sshworkspace

import (
	"context"
	"strings"
	"testing"
)

func TestOpenCancelableContainsPanic(t *testing.T) {
	_, err := openCancelable(context.Background(), func() (int, error) {
		panic("open panic")
	}, func(int) {})
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("openCancelable error = %v, want the contained open panic", err)
	}
}
