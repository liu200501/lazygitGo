package app

import (
	"testing"
)

// waitForUpdates runs pending UI updates until cond holds or the test fails.
func waitForUpdates(t *testing.T, updated *updates, what string, cond func() bool) {
	t.Helper()
	for range 20 {
		if cond() {
			return
		}
		updated.waitForUpdate(t)
	}
	if !cond() {
		t.Fatalf("timed out waiting for %s", what)
	}
}
