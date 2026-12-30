package app

import "testing"

// Features that began as page buttons stay reachable from the palette.
func TestPaletteListsPageOnlyFeatures(t *testing.T) {
	have := map[commandID]commandSpec{}
	for _, spec := range staticCommandSpecs() {
		have[spec.ID] = spec
	}
	for _, id := range []commandID{
		"app/check-updates", "command-log/notifications", "command-log/clear", "diff/fullscreen", "diff/zen",
		"terminal/new", "terminal/search", "code/search-in-files", "code/go-to-symbol", "code/go-to-workspace-symbol", "tags/fetch",
		"branches/force-push-lease", "branches/backup", "branches/delete-stale", "branches/move-commits",
		"history/export-patches", "history/rebase-plan", "history/filter-reflog", "changes/discard-unstaged",
		"terminal/split-right", "terminal/split-below", "terminal/maximize", "terminal/close-all",
		"requests/new", "requests/push-for-review", "requests/merge", "requests/approve", "requests/ready", "requests/draft",
		"requests/close", "requests/reopen", "requests/check-log", "requests/rerun-failed", "requests/rerun-all", "issues/new",
		"repository/open-folder", "repository/clone", "repository/open-remote",
	} {
		spec, ok := have[id]
		if !ok {
			t.Errorf("command %q is missing from the palette", id)
			continue
		}
		if spec.Run == nil || spec.Resolve == nil {
			t.Errorf("command %q has no Run or Resolve", id)
		}
		// With no window or workspace the command is unavailable, never a crash.
		if state := spec.Resolve(commandContext{}); state.Enabled {
			t.Errorf("command %q is enabled without a workspace", id)
		}
	}
}
