package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// homeGreeting is the greeting for the time of day.
func homeGreeting(now time.Time) string {
	switch hour := now.Hour(); {
	case hour >= 5 && hour < 12:
		return tr("Good morning")
	case hour >= 12 && hour < 18:
		return tr("Good afternoon")
	case hour >= 18 && hour < 23:
		return tr("Good evening")
	}
	return tr("Working late")
}

var (
	homeNameOnce  sync.Once
	homeNameValue string
	homeNameMu    sync.Mutex
)

// homeUserName is the first name to greet, read once and off the UI thread from
// the name Git is configured with. Without one it stays empty, and loaded runs
// when a name is there.
func homeUserName(loaded func()) string {
	homeNameOnce.Do(func() {
		go func() {
			defer recoverBackgroundLog()
			// Only what Git is configured with; without it the page has a plain title.
			name := firstWord(gitUserName())
			homeNameMu.Lock()
			homeNameValue = name
			homeNameMu.Unlock()
			if name != "" && loaded != nil {
				loaded()
			}
		}()
	})
	homeNameMu.Lock()
	defer homeNameMu.Unlock()
	return homeNameValue
}

// setHomeUserName greets by a name that was configured while the app runs.
func setHomeUserName(name string) {
	homeNameMu.Lock()
	homeNameValue = firstWord(name)
	homeNameMu.Unlock()
}

// gitUserName reads the name Git is configured with; tests replace it, so that
// no test depends on the machine's Git configuration or has a read finish in the
// middle of another test's window.
var gitUserName = gitConfiguredName

func gitConfiguredName() string {
	// macOS's placeholder for Git would open a window.
	if !repository.GitAvailable() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := executil.CommandContext(ctx, "git", "config", "--global", "user.name").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
