package app

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// savedTab is one page the app remembers across a restart: a repository's, or
// the Terminals page while it is pinned, which has no path.
type savedTab struct {
	Path      string `json:"path"`
	Terminals bool   `json:"terminals,omitempty"`
	Pinned    bool   `json:"pinned,omitempty"`
	Active    bool   `json:"active,omitempty"`
}

// openTabsFileLimit bounds what loading reads: a hundred paths are far smaller.
const openTabsFileLimit = 1 << 20

// openTabsPath is the file the open pages are remembered in. It lives beside the
// settings rather than in them: every page saves its own copy of the settings,
// and a stale copy must not undo the list.
func (s *shell) openTabsPath() string {
	if s.pathUserData == "" {
		return ""
	}
	return filepath.Join(s.pathUserData, "open-tabs.json")
}

// currentSavedTabs lists the repository pages, and a pinned Terminals page, as
// they are now. The picker and
// the Overview are not saved: they hold no repository to open again.
func (s *shell) currentSavedTabs() []savedTab {
	var saved []savedTab
	for index, t := range s.tabs {
		if t.isTerminals() && t.pinned {
			saved = append(saved, savedTab{Terminals: true, Pinned: true, Active: index == s.active})
			continue
		}
		if t == nil || !t.repository() {
			continue
		}
		path := strings.TrimSpace(t.path())
		if path == "" {
			// A page whose open has not named its root yet is still the folder
			// it was asked to open.
			path = strings.TrimSpace(t.app.path)
		}
		if path == "" {
			continue
		}
		saved = append(saved, savedTab{Path: path, Pinned: t.pinned, Active: index == s.active})
	}
	return saved
}

// persistTabs keeps the open-tabs file current while the setting is on, and
// removes it once the setting is off, so turning it on later never opens
// repositories from an old session. It writes only when the tabs changed.
func (s *shell) persistTabs() {
	path := s.openTabsPath()
	if path == "" {
		return
	}
	if !s.settings.RestoreWorkspace {
		if s.tabsSaved != "off" {
			s.tabsSaved = "off"
			_ = os.Remove(path)
		}
		return
	}
	saved := s.currentSavedTabs()
	data, err := json.Marshal(saved)
	if err != nil {
		return
	}
	if signature := string(data); signature == s.tabsSaved {
		return
	} else {
		s.tabsSaved = signature
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	temporary := path + ".tmp"
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, path)
	}
}

// loadSavedTabs reads the remembered pages. A missing or damaged file gives
// none, and a local folder that is gone is left out, as are repositories past limit.
func loadSavedTabs(path string, limit int) []savedTab {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, openTabsFileLimit+1))
	if err != nil || len(data) > openTabsFileLimit {
		return nil
	}
	var saved []savedTab
	if json.Unmarshal(data, &saved) != nil {
		return nil
	}
	var kept []savedTab
	seen := map[string]bool{}
	repositories := 0
	for _, tab := range saved {
		if tab.Terminals {
			if !seen[""] {
				seen[""] = true
				kept = append(kept, savedTab{Terminals: true, Pinned: tab.Pinned, Active: tab.Active})
			}
			continue
		}
		tab.Path = strings.TrimSpace(tab.Path)
		if tab.Path == "" || seen[tab.Path] || repositories >= limit {
			continue
		}
		if _, remote := canonicalRemoteReference(tab.Path); !remote {
			if info, err := os.Stat(tab.Path); err != nil || !info.IsDir() {
				continue
			}
		}
		seen[tab.Path] = true
		repositories++
		kept = append(kept, tab)
	}
	return kept
}

// restoreTabs opens the remembered pages in place of the picker, and reports
// whether it did. It does nothing unless the user turned the setting on.
func (s *shell) restoreTabs() bool {
	path := s.openTabsPath()
	if !s.settings.RestoreWorkspace || path == "" {
		return false
	}
	saved := loadSavedTabs(path, normalizeRepositoryLimit(s.settings.RepositoryLimit))
	if len(saved) == 0 {
		return false
	}
	active := 0
	tabs := make([]*tab, 0, len(saved))
	for index, entry := range saved {
		t := s.newTab(entry.Path)
		t.pinned = entry.Pinned
		if entry.Terminals {
			t.app.terminals = &s.terminals
		}
		t.app.fetchWhenShown = !entry.Active
		tabs = append(tabs, t)
		if entry.Active {
			active = index
		}
	}
	s.tabs, s.active = tabs, active
	for _, t := range tabs {
		s.pushSettings(t.app)
	}
	for _, t := range tabs {
		if !t.isTerminals() {
			t.app.beginOpenWithPolicy(openAllowPlainEditor)
		}
	}
	if s.activeTab().isTerminals() {
		s.terminals.selected = s.terminals.shownKey()
		s.showTerminals()
	}
	return true
}
