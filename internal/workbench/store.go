package workbench

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	dirName    = "workbench"
	configFile = "config.json"
	cacheFile  = "cache.json"
	// maxStoreFile bounds what a damaged or foreign file can make us read.
	maxStoreFile = 64 << 20
)

// RepoConfig is one repository the user keeps in Workbench.
type RepoConfig struct {
	Path     string `json:"path"`
	Name     string `json:"name,omitempty"`
	Favorite bool   `json:"favorite,omitempty"`
	// Nick is a short name of the user's own for finding the repository. It
	// lives only here: the repository on disk never learns of it.
	Nick string `json:"nick,omitempty"`
}

// ErrNickTaken is returned when another repository already has the nickname.
var ErrNickTaken = errors.New("another repository already has this nickname")

// SetNick gives a repository a nickname, or takes it away when nick is empty.
// Nicknames are unique, ignoring case.
func (c *Config) SetNick(path, nick string) error {
	nick = strings.TrimSpace(nick)
	i := c.index(path)
	if i < 0 {
		return os.ErrNotExist
	}
	for j := range c.Repos {
		if j != i && nick != "" && strings.EqualFold(c.Repos[j].Nick, nick) {
			return ErrNickTaken
		}
	}
	c.Repos[i].Nick = nick
	return nil
}

// SetPinned keeps a repository at the top of the list, or lets it go back to its
// place. It reports whether the repository is known.
func (c *Config) SetPinned(path string, pinned bool) bool {
	i := c.index(path)
	if i < 0 {
		return false
	}
	c.Repos[i].Favorite = pinned
	return true
}

// NickOf is the nickname of the repository at path, or "".
func (c *Config) NickOf(path string) string {
	if i := c.index(path); i >= 0 {
		return c.Repos[i].Nick
	}
	return ""
}

// Config is what the user chose. It is kept apart from the cache, so deleting
// or rebuilding the cache never loses a choice.
type Config struct {
	Version int          `json:"version"`
	Repos   []RepoConfig `json:"repos,omitempty"`
	// Removed lists paths the user took out, so a later scan does not add them
	// back. Adding a path by hand clears it from here.
	Removed []string `json:"removed,omitempty"`
}

// Cache is the part that can be rebuilt from the disk.
type Cache struct {
	Version int    `json:"version"`
	SavedAt int64  `json:"savedAt,omitempty"`
	Repos   []Repo `json:"repos,omitempty"`
}

// CleanPath resolves a folder the same way each time, so "/work/repo",
// "/work/./repo" and a link to it are one repository.
func CleanPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

// Normalize drops blank and repeated entries, keeping the first of each path.
func (c *Config) Normalize() {
	seen := make(map[string]bool, len(c.Repos))
	repos := c.Repos[:0]
	for _, repo := range c.Repos {
		repo.Path = strings.TrimSpace(repo.Path)
		if repo.Path == "" || seen[repo.Path] {
			continue
		}
		seen[repo.Path] = true
		repos = append(repos, repo)
	}
	clear(c.Repos[len(repos):])
	c.Repos = repos

	known := seen
	seen = make(map[string]bool, len(c.Removed))
	removed := c.Removed[:0]
	for _, path := range c.Removed {
		path = strings.TrimSpace(path)
		if path == "" || seen[path] || known[path] {
			continue
		}
		seen[path] = true
		removed = append(removed, path)
	}
	clear(c.Removed[len(removed):])
	c.Removed = removed
}

func (c *Config) index(path string) int {
	for i := range c.Repos {
		if c.Repos[i].Path == path {
			return i
		}
	}
	return -1
}

// Add keeps a repository. It reports whether the set changed. Adding a path
// that was removed brings it back.
func (c *Config) Add(path string) bool {
	path = CleanPath(path)
	if path == "" {
		return false
	}
	c.dropRemoved(path)
	if c.index(path) >= 0 {
		return false
	}
	c.Repos = append(c.Repos, RepoConfig{Path: path})
	return true
}

// AddPaths appends new repositories in input order, resolving each new path
// once. Explicit additions also restore previously removed repositories.
func (c *Config) AddPaths(paths []string) []RepoConfig {
	if len(paths) == 0 {
		return nil
	}
	start := len(c.Repos)
	known := make(map[string]bool, start+len(paths))
	for _, repo := range c.Repos {
		known[repo.Path] = true
	}
	for _, raw := range paths {
		if known[raw] {
			continue
		}
		path := CleanPath(raw)
		if path == "" || known[path] {
			continue
		}
		known[path] = true
		c.Repos = append(c.Repos, RepoConfig{Path: path})
	}
	c.Removed = slices.DeleteFunc(c.Removed, func(path string) bool { return known[path] })
	return c.Repos[start:]
}

// Remove takes a repository out of Workbench and remembers that it was
// removed. Nothing on disk is touched.
func (c *Config) Remove(path string) bool {
	path = CleanPath(path)
	i := c.index(path)
	if i < 0 {
		return false
	}
	c.Repos = append(c.Repos[:i], c.Repos[i+1:]...)
	c.Removed = append(c.Removed, path)
	return true
}

// RemovePaths removes a selection of already canonical config paths and
// returns the ones that actually left the list.
func (c *Config) RemovePaths(paths map[string]bool) []string {
	start := len(c.Removed)
	c.Repos = slices.DeleteFunc(c.Repos, func(r RepoConfig) bool {
		if !paths[r.Path] {
			return false
		}
		c.Removed = append(c.Removed, r.Path)
		return true
	})
	return c.Removed[start:]
}

// IsRemoved reports whether the user took the path out.
func (c *Config) IsRemoved(path string) bool {
	path = CleanPath(path)
	for _, removed := range c.Removed {
		if removed == path {
			return true
		}
	}
	return false
}

// Restore undoes Remove for a path, without adding the repository back.
func (c *Config) Restore(path string) bool {
	return c.dropRemoved(CleanPath(path))
}

func (c *Config) dropRemoved(path string) bool {
	for i, removed := range c.Removed {
		if removed == path {
			c.Removed = append(c.Removed[:i], c.Removed[i+1:]...)
			return true
		}
	}
	return false
}

// Store reads and writes the two files under the app's data directory. A store
// made with an empty directory keeps nothing, which is what a test or a window
// without a data directory wants.
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore returns a store that keeps its files in dataDir/workbench.
func NewStore(dataDir string) *Store {
	if dataDir == "" {
		return &Store{}
	}
	return &Store{dir: filepath.Join(dataDir, dirName)}
}

// LoadConfig never fails the app: a missing or damaged file is an empty set.
func (s *Store) LoadConfig() Config {
	var config Config
	if !s.read(configFile, &config) || config.Version != FormatVersion {
		return Config{Version: FormatVersion}
	}
	config.Normalize()
	return config
}

// SaveConfig writes the config atomically.
func (s *Store) SaveConfig(config Config) error {
	config.Version = FormatVersion
	config.Normalize()
	return s.write(configFile, config)
}

// LoadCache never fails the app: a missing, damaged or outdated cache is an
// empty one, and the index is read again from the repositories.
func (s *Store) LoadCache() Cache {
	var cache Cache
	if !s.read(cacheFile, &cache) || cache.Version != FormatVersion {
		return Cache{Version: FormatVersion}
	}
	for i := range cache.Repos {
		cache.Repos[i].Link()
	}
	return cache
}

// SaveCache writes the cache atomically.
func (s *Store) SaveCache(cache Cache) error {
	cache.Version = FormatVersion
	return s.write(cacheFile, cache)
}

// ResetCache deletes the cache and leaves the config alone.
func (s *Store) ResetCache() error {
	if s.dir == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(filepath.Join(s.dir, cacheFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) read(name string, into any) bool {
	if s.dir == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxStoreFile {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, into) == nil
}

// write replaces the file in one step: a crash mid-write leaves the last good
// file, never a truncated one.
func (s *Store) write(name string, value any) error {
	if s.dir == "" {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, name+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(tmpName, 0o644)
	}
	if err == nil {
		err = os.Rename(tmpName, filepath.Join(s.dir, name))
	}
	if err != nil {
		_ = os.Remove(tmpName)
	}
	return err
}
