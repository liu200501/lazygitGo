package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"strings"
)

// unstagedTrackedFile is a file changed only in the working tree, so the
// Changes pane shows its unstaged diff and offers to stage a selection of it.
func unstagedTrackedFile() []repository.File {
	return []repository.File{{Path: "changed.txt", Status: " M", Unstaged: true, Tracked: true}}
}

// findCall is the first call the recorder holds that starts with prefix.
func findCall(calls *callRecorder, prefix string) string {
	for _, call := range calls.all() {
		if strings.HasPrefix(call, prefix) {
			return call
		}
	}
	return ""
}
