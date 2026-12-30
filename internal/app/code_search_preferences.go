package app

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/FleetingEcho/flit"
)

// canonicalFlitRepositoryRoot identifies one local workspace when it exists
// and retains the absolute spelling when it has since been removed from disk.
// It is also the identity used to store a disabled Flit preference.
func canonicalFlitRepositoryRoot(root string) string {
	// An SSH workspace is named by its address, not by a path on this computer.
	if address := strings.TrimSpace(root); strings.HasPrefix(address, "ssh://") {
		return address
	}
	cleaned := cleanRepoPath(strings.TrimSpace(root))
	if cleaned == "" {
		return ""
	}
	if canonical, err := flit.ResolveRoot(cleaned); err == nil {
		return canonical
	}
	if absolute, err := filepath.Abs(cleaned); err == nil {
		return absolute
	}
	return filepath.Clean(cleaned)
}

func normalizeFlitDisabledRepositories(repositories []string) []string {
	seen := make(map[string]bool, len(repositories))
	out := make([]string, 0, len(repositories))
	for _, repository := range repositories {
		root := canonicalFlitRepositoryRoot(repository)
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		out = append(out, root)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func (a *app) currentFlitRepositoryRoot() string {
	if a.location.IsRemote() || a.snapshot.Root == "" {
		return ""
	}
	// The views ask every frame; resolving the links of the path is a system
	// call for each of its parts.
	if a.flitRootOf != a.snapshot.Root {
		a.flitRootOf, a.flitRoot = a.snapshot.Root, canonicalFlitRepositoryRoot(a.snapshot.Root)
	}
	return a.flitRoot
}

// flitCodeSearchEnabled says whether the open repository is indexed. Search
// needs the index, so every local repository has one; the per-repository
// opt-out of earlier versions is ignored.
func (a *app) flitCodeSearchEnabled() bool {
	return a.currentFlitRepositoryRoot() != ""
}

func (a *app) resetFlitBuildersFor(root string) {
	if a.onFlitPreferenceChanged != nil {
		a.onFlitPreferenceChanged(root)
		return
	}
	a.resetCodeSearchIndex()
}

func (a *app) enableFlit() {
	root := a.currentFlitRepositoryRoot()
	if root == "" || a.flitCodeSearchEnabled() {
		return
	}
	kept := make([]string, 0, len(a.settings.FlitDisabledRepositories))
	for _, disabled := range a.settings.FlitDisabledRepositories {
		if canonicalFlitRepositoryRoot(disabled) != root {
			kept = append(kept, disabled)
		}
	}
	a.settings.FlitDisabledRepositories = normalizeFlitDisabledRepositories(kept)
	a.settingsChanged()
	a.resetFlitBuildersFor(root)
	// Rebuilding is on demand and still respects the source-size budget.
	a.ensureCodeSearchIndex()
	a.notifyTranslated("success", "Flit enabled for this repository",
		"Its index will be rebuilt as needed. Code Search will use Flit when the index is ready.")
}

// codeSearchIndexKey names the open repository in the list of stopped ones: a
// local root, or an SSH workspace's address.
func (a *app) codeSearchIndexKey() string {
	if a.location.IsRemote() && a.snapshot.Root != "" {
		return a.location.String()
	}
	return a.currentFlitRepositoryRoot()
}

// codeSearchIndexStopped says the user stopped this repository's indexing. It
// holds across restarts: nothing starts the index again but the user.
func (a *app) codeSearchIndexStopped() bool {
	root := a.codeSearchIndexKey()
	if root == "" {
		return false
	}
	for _, stopped := range a.settings.FlitStoppedRepositories {
		if canonicalFlitRepositoryRoot(stopped) == root {
			return true
		}
	}
	return false
}

// stopCodeSearchIndex ends the build in progress and keeps indexing off for
// this repository. Search is unavailable meanwhile.
func (a *app) stopCodeSearchIndex() {
	root := a.codeSearchIndexKey()
	if root == "" || a.codeSearchIndexStopped() {
		return
	}
	a.settings.FlitStoppedRepositories = normalizeFlitDisabledRepositories(
		append(a.settings.FlitStoppedRepositories, root))
	a.settingsChanged()
	if a.location.IsRemote() {
		a.resetCodeSearchIndex()
		return
	}
	a.resetFlitBuildersFor(root)
}

// startCodeSearchIndexAgain lifts the stop and builds the index.
func (a *app) startCodeSearchIndexAgain() {
	root := a.codeSearchIndexKey()
	if root == "" {
		return
	}
	kept := make([]string, 0, len(a.settings.FlitStoppedRepositories))
	for _, stopped := range a.settings.FlitStoppedRepositories {
		if canonicalFlitRepositoryRoot(stopped) != root {
			kept = append(kept, stopped)
		}
	}
	// Set first: anything below may start the build.
	a.settings.FlitStoppedRepositories = normalizeFlitDisabledRepositories(kept)
	a.settingsChanged()
	a.startCodeSearchIndex()
}

// confirmStopCodeSearchIndex and confirmStartCodeSearchIndex ask before the
// index button changes anything.
func (a *app) confirmStopCodeSearchIndex() {
	a.askConfirm(confirmRequest{
		title:        "Stop indexing this repository?",
		message:      "Indexing stops now and stays stopped until you start it again from the index button. Code search is unavailable meanwhile. You can clear the index cache anytime in Settings → Cache.",
		confirmLabel: "Stop",
		destructive:  true,
		run:          a.stopCodeSearchIndex,
	})
}

func (a *app) confirmStartCodeSearchIndex() {
	a.askConfirm(confirmRequest{
		title:        "Start indexing this repository?",
		message:      "The code search index is built in the background, and search works once it is ready. Click the index button to stop it at any time. You can clear the cache anytime in Settings → Cache.",
		confirmLabel: "Start",
		run:          a.startCodeSearchIndexAgain,
	})
}
