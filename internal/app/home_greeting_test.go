package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestHomeGreetingFollowsTheHour(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 18, h, 0, 0, 0, time.UTC) }
	for h, want := range map[int]string{6: "Good morning", 13: "Good afternoon", 20: "Good evening", 2: "Working late"} {
		if got := homeGreeting(at(h)); got != want {
			t.Errorf("hour %d: %q, want %q", h, got, want)
		}
	}
}

func TestGitConfiguredName(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is not installed")
	}
	config := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	if err := os.WriteFile(config, []byte("[user]\n\tname = Test User\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := gitConfiguredName(); got != "Test User" {
		t.Fatalf("Git username = %q, want Test User", got)
	}
}
