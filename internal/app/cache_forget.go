package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// repositoryPathVariants are the spellings of path a stored key may use: as
// given, cleaned, absolute and with symlinks resolved. A repository deleted from
// disk can no longer be resolved, so the others are kept too.
func repositoryPathVariants(path string) []string {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	var variants []string
	add := func(value string) {
		if value != "" && !slices.Contains(variants, value) {
			variants = append(variants, value)
		}
	}
	add(path)
	add(cleanRecentPath(path))
	if _, remote := canonicalRemoteReference(path); remote {
		return variants
	}
	if absolute, err := filepath.Abs(path); err == nil {
		add(absolute)
		if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
			add(resolved)
		}
	}
	return variants
}

// workspaceDataKeysFor are the folder names of the workspace state for path,
// for a Git and for a jj workspace.
func workspaceDataKeysFor(path string) []string {
	var keys []string
	for _, variant := range repositoryPathVariants(path) {
		for _, jj := range []bool{false, true} {
			key := sha256.Sum256([]byte(fmt.Sprintf("%t\x00%s", jj, variant)))
			if name := hex.EncodeToString(key[:]); !slices.Contains(keys, name) {
				keys = append(keys, name)
			}
		}
	}
	return keys
}

func (o repositoryCacheOwnership) keepKeys(keys func(string) []string) map[string]bool {
	keep := make(map[string]bool)
	for _, repo := range o.history() {
		for _, key := range keys(repo.Path) {
			keep[key] = true
		}
	}
	for _, root := range o.roots {
		for _, key := range keys(root) {
			keep[key] = true
		}
	}
	return keep
}

const workspaceDataDirName = "workspaces"

func cleanupForgottenRepositoryFolders(o repositoryCacheOwnership, removed []string) {
	if o.dataDir == "" {
		return
	}
	keep := o.keepKeys(workspaceDataKeysFor)
	for _, path := range removed {
		for _, key := range workspaceDataKeysFor(path) {
			if !keep[key] {
				_ = os.RemoveAll(filepath.Join(o.dataDir, workspaceDataDirName, key))
			}
		}
	}
}

func gcRepositoryFolders(o repositoryCacheOwnership, now time.Time) {
	if o.dataDir == "" {
		return
	}
	root := filepath.Join(o.dataDir, workspaceDataDirName)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	keep := o.keepKeys(workspaceDataKeysFor)
	for _, entry := range entries {
		if !entry.IsDir() || !cacheHashHex(entry.Name(), 32) || keep[entry.Name()] {
			continue
		}
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) >= codeSearchOrphanAge {
			_ = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}

// pruneRepositorySettings removes the settings entries kept for the
// repositories at paths. Pinned commands and the like are not tied to one.
func pruneRepositorySettings(s *appSettings, paths []string) {
	targets := make(map[string]bool)
	for _, path := range paths {
		for _, variant := range repositoryPathVariants(path) {
			targets[variant] = true
		}
	}
	matches := func(key string) bool {
		return targets[key] || targets[cleanRecentPath(key)] || targets[canonicalFlitRepositoryRoot(key)]
	}
	for key := range s.PinnedBranches {
		if matches(key) {
			delete(s.PinnedBranches, key)
		}
	}
	for key := range s.RecentCompareRefs {
		if matches(key) {
			delete(s.RecentCompareRefs, key)
		}
	}
	for key := range s.WorktreeSetups {
		if matches(key) {
			delete(s.WorktreeSetups, key)
		}
	}
	for key := range s.RemoteWebURLs {
		if matches(key) {
			delete(s.RemoteWebURLs, key)
		}
	}
	if slices.ContainsFunc(slices.Collect(maps.Keys(s.HostingRoutes)), matches) {
		s.HostingRoutes = maps.Clone(s.HostingRoutes)
		maps.DeleteFunc(s.HostingRoutes, func(key string, _ repository.HostingRoute) bool { return matches(key) })
	}
	for key := range s.HostingBindings {
		if matches(key) {
			delete(s.HostingBindings, key)
		}
	}
	if slices.ContainsFunc(slices.Collect(maps.Keys(s.IssueChoices)), matches) {
		s.IssueChoices = maps.Clone(s.IssueChoices)
		maps.DeleteFunc(s.IssueChoices, func(key string, _ issueChoice) bool { return matches(key) })
	}
	for key := range s.RequestSearches {
		if matches(key) {
			delete(s.RequestSearches, key)
		}
	}
	drop := func(list []string) []string {
		if !slices.ContainsFunc(list, matches) {
			return list
		}
		return slices.DeleteFunc(slices.Clone(list), matches)
	}
	s.FlitDisabledRepositories = drop(s.FlitDisabledRepositories)
	s.FlitStoppedRepositories = drop(s.FlitStoppedRepositories)
	s.JJGitRepositories = drop(s.JJGitRepositories)
	s.HiddenIssuePages = drop(s.HiddenIssuePages)
}

// forgetRepositoryRecords is the part of forgetting a repository that changes
// settings and the palette history, which every tab shares.
func (s *shell) forgetRepositoryRecords(paths []string) {
	if len(paths) == 0 {
		return
	}
	pruneRepositorySettings(&s.settings, paths)
	for _, tab := range s.tabs {
		if tab != nil && tab.app != nil {
			pruneRepositorySettings(&tab.app.settings, paths)
		}
	}
	if a := s.activeApp(); a != nil {
		repository.SetJJGitRepositories(a.settings.JJGitRepositories)
		s.forgetPaletteHistory(a, paths)
		if a.dataDir() != "" {
			a.saveSettings()
		}
	}
}

// forgetPaletteHistory drops the history entries made in the removed
// repositories.
func (s *shell) forgetPaletteHistory(a *app, paths []string) {
	s.loadPaletteHistory(a)
	h := &s.palette.history
	if h.loadFailed {
		return
	}
	targets := make(map[string]bool)
	for _, path := range paths {
		for _, variant := range repositoryPathVariants(path) {
			targets[variant] = true
		}
	}
	kept := slices.DeleteFunc(slices.Clone(h.Entries), func(entry paletteHistoryEntry) bool {
		return entry.Workspace != "" && (targets[entry.Workspace] || targets[cleanRecentPath(entry.Workspace)])
	})
	if len(kept) == len(h.Entries) {
		return
	}
	before := h.Entries
	h.Entries = kept
	if err := h.save(); err != nil {
		h.Entries, h.err = before, safeError(err)
		return
	}
	s.syncPaletteHistoryRecents()
	s.savePaletteState()
}
