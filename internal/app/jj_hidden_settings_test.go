package app

import "testing"

// A jj repository never runs hooks and does not use Git's push review, fetch
// pruning, untracked filter or LFS, so the settings search leaves them out.
func TestSettingsSearchLeavesOutWhatJJDoesNotUse(t *testing.T) {
	for _, query := range []string{"hooks", "review commits", "prune", "untracked", "lfs"} {
		if len(settingsSearchMatches(query, false)) == 0 {
			t.Fatalf("%q finds nothing in a Git repository", query)
		}
		for _, match := range settingsSearchMatches(query, true) {
			if jjHidesSetting(match) {
				t.Errorf("%q still finds %q with a jj repository open", query, match.label)
			}
		}
	}
	if got := settingsSearchMatches("run hooks", true); len(got) != 0 {
		t.Errorf("hooks settings found in a jj repository: %v", got)
	}
}
