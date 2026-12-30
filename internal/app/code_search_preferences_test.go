package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestFlitPreferenceDefaultsOnAndNormalizesDisabledRoots(t *testing.T) {
	root := cacheTestRepository(t, t.TempDir(), "repo")
	a := newApp(nil)
	a.snapshot.Root = root
	if !a.flitCodeSearchEnabled() {
		t.Fatal("a repository with no stored preference must enable Flit by default")
	}
	disabled := normalizeFlitDisabledRepositories([]string{root, root, ""})
	if len(disabled) != 1 || disabled[0] != root {
		t.Fatalf("normalized disabled roots = %v, want only %q", disabled, root)
	}
	// Search needs the index: an opt-out saved by an earlier version is ignored.
	a.settings.FlitDisabledRepositories = disabled
	if !a.flitCodeSearchEnabled() {
		t.Fatal("an old opt-out still disables the index")
	}
}

func TestFlitPreferenceCancelsSameRepositoryBuildersAcrossTabs(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{})
	const shared = "/work/shared-flit-repo"
	first := readyShellTab(s, shared)
	second := readyShellTab(s, shared)
	unrelated := readyShellTab(s, "/work/unrelated-flit-repo")
	root := first.app.currentFlitRepositoryRoot()
	s.activeApp().settings.FlitDisabledRepositories = []string{root}

	firstCancelled, secondCancelled, unrelatedCancelled := 0, 0, 0
	first.app.code.searchIndex.cancel = func() { firstCancelled++ }
	second.app.code.searchIndex.cancel = func() { secondCancelled++ }
	unrelated.app.code.searchIndex.cancel = func() { unrelatedCancelled++ }

	s.activeApp().onFlitPreferenceChanged(root)
	if firstCancelled != 1 || secondCancelled != 1 || unrelatedCancelled != 0 {
		t.Fatalf("builder cancellation across tabs = same(%d,%d), unrelated %d", firstCancelled, secondCancelled, unrelatedCancelled)
	}
	for _, tab := range []*tab{first, second} {
		if len(tab.app.settings.FlitDisabledRepositories) != 1 || tab.app.settings.FlitDisabledRepositories[0] != root {
			t.Errorf("same-repository tab did not receive disabled preference: %+v", tab.app.settings.FlitDisabledRepositories)
		}
	}
}
