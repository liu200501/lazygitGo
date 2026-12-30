package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestSSHConnectionBadgeNamesTheProfile(t *testing.T) {
	a := &app{}
	a.settings.SSHProfiles = []sshworkspace.Profile{{ID: "wsl", Name: "WSL Ubuntu", Host: "localhost", Username: "me"}}
	if badge, target := a.sshConnectionBadge(); badge != "" || target != "" {
		t.Fatalf("a local workspace has the badge %q %q", badge, target)
	}
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "wsl", Root: "/home/me/repo"}
	if badge, target := a.sshConnectionBadge(); badge != "SSH · WSL Ubuntu" || target != "me@localhost:22" {
		t.Fatalf("badge = %q %q", badge, target)
	}
	a.settings.SSHProfiles = nil
	if badge, target := a.sshConnectionBadge(); badge != "SSH" || target == "" {
		t.Fatalf("badge without its profile = %q %q", badge, target)
	}
}
