package app

import (
	"runtime"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestSSHIsSuggestedOnlyForRepositoriesInWSL(t *testing.T) {
	const share = `\\wsl.localhost\Ubuntu\home\me\repo`
	h := menuTestApp(t)
	offered := func() bool { return hasToastTitle(h.app.pendingToasts, "This repository is inside WSL") }
	ask := func(path string, location workspace.Location, hidden bool) bool {
		h.app.pendingToasts, h.app.wslNoticeShown = nil, false
		h.app.path, h.app.location, h.app.settings.WSLNoticeHidden = path, location, hidden
		h.app.suggestSSHForWSL()
		return offered()
	}
	local := workspace.Location{}
	if got, want := ask(share, local, false), runtime.GOOS == "windows"; got != want {
		t.Fatalf("a WSL repository was offered SSH = %v, want %v", got, want)
	}
	if ask(t.TempDir(), local, false) {
		t.Error("an ordinary folder was offered SSH")
	}
	if ask(share, local, true) {
		t.Error("the notice returned after it was hidden")
	}
	if ask(share, workspace.Location{Kind: workspace.SSH, ProfileID: "wsl", Root: "/home/me/repo"}, false) {
		t.Error("an SSH workspace was offered SSH")
	}
	h.app.hideWSLNotice()
	if !h.app.settings.WSLNoticeHidden {
		t.Error("hiding the notice was not remembered")
	}
}
