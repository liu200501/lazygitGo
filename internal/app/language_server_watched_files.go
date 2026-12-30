package app

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A language server reads the files that are not open from the disk, and asks
// the editor to say when they change (workspace/didChangeWatchedFiles): a
// branch switched, a pull, a file an agent wrote, a go.mod saved here. The app
// already hears of these through its own refreshes, so there is no watcher
// more: after each, the files a server asked about are compared with what they
// were by size and time.

const (
	languageServerRegister   = "client/registerCapability"
	languageServerUnregister = "client/unregisterCapability"
	languageServerWatchFiles = "workspace/didChangeWatchedFiles"

	languageServerFileCreated = 1
	languageServerFileChanged = 2
	languageServerFileDeleted = 3
)

type languageServerFileChange struct {
	URI  string `json:"uri"`
	Type int    `json:"type"`
}

// languageServerWatchPattern is files a server wants to hear about.
type languageServerWatchPattern struct {
	glob *regexp.Regexp
	base string // the folder the pattern is relative to, or empty
	// kinds are the changes wanted: 1 created, 2 changed, 4 deleted.
	kinds int
}

// languageServerFileWatcher is the part of a connection that was asked to
// report file changes.
type languageServerFileWatcher interface {
	WatchedFiles() []languageServerWatchPattern
	DidChangeWatchedFiles(changes []languageServerFileChange)
}

// matches reports whether the pattern is about a file, given by its path in
// the workspace and in full, both with slashes.
func (p languageServerWatchPattern) matches(relative, full string) bool {
	if p.base != "" {
		inside, ok := strings.CutPrefix(full, strings.TrimSuffix(p.base, "/")+"/")
		return ok && p.glob.MatchString(inside)
	}
	return p.glob.MatchString(full) || p.glob.MatchString(relative)
}

func languageServerWatchWants(patterns []languageServerWatchPattern, relative, full string, kinds int) bool {
	return slices.ContainsFunc(patterns, func(pattern languageServerWatchPattern) bool {
		return pattern.kinds&kinds != 0 && pattern.matches(relative, full)
	})
}

func parseLanguageServerWatchPatterns(raw json.RawMessage) []languageServerWatchPattern {
	var options struct {
		Watchers []struct {
			Glob json.RawMessage `json:"globPattern"`
			Kind *int            `json:"kind"`
		} `json:"watchers"`
	}
	if json.Unmarshal(raw, &options) != nil {
		return nil
	}
	var patterns []languageServerWatchPattern
	for _, watcher := range options.Watchers {
		pattern := languageServerWatchPattern{kinds: 7}
		if watcher.Kind != nil {
			pattern.kinds = *watcher.Kind
		}
		var glob string
		if json.Unmarshal(watcher.Glob, &glob) != nil {
			var relative struct {
				Base    json.RawMessage `json:"baseUri"`
				Pattern string          `json:"pattern"`
			}
			if json.Unmarshal(watcher.Glob, &relative) != nil {
				continue
			}
			var uri string
			if json.Unmarshal(relative.Base, &uri) != nil {
				var folder struct {
					URI string `json:"uri"`
				}
				_ = json.Unmarshal(relative.Base, &folder)
				uri = folder.URI
			}
			base, ok := languageServerFilePath(uri)
			if !ok {
				continue
			}
			glob, pattern.base = relative.Pattern, path.Clean(strings.ReplaceAll(base, `\`, "/"))
		}
		compiled, err := languageServerGlob(strings.ReplaceAll(glob, `\`, "/"), false)
		if err != nil {
			continue
		}
		pattern.glob = compiled
		patterns = append(patterns, pattern)
	}
	return patterns
}

// registerCapabilities keeps what the server registers for after it started.
func (s *stdioLanguageServer) registerCapabilities(method string, raw json.RawMessage) {
	type registration struct {
		ID      string          `json:"id"`
		Method  string          `json:"method"`
		Options json.RawMessage `json:"registerOptions"`
	}
	var params struct {
		Registrations []registration `json:"registrations"`
		// The protocol spells it so.
		Unregistrations []registration `json:"unregisterations"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if method == languageServerUnregister {
		for _, gone := range params.Unregistrations {
			delete(s.watched, gone.ID)
		}
		return
	}
	for _, added := range params.Registrations {
		if added.Method != languageServerWatchFiles {
			continue
		}
		if s.watched == nil {
			s.watched = make(map[string][]languageServerWatchPattern)
		}
		s.watched[added.ID] = parseLanguageServerWatchPatterns(added.Options)
	}
}

func (s *stdioLanguageServer) WatchedFiles() []languageServerWatchPattern {
	s.mu.Lock()
	defer s.mu.Unlock()
	var patterns []languageServerWatchPattern
	for _, registered := range s.watched {
		patterns = append(patterns, registered...)
	}
	return patterns
}

func (s *stdioLanguageServer) DidChangeWatchedFiles(changes []languageServerFileChange) {
	s.notify(languageServerWatchFiles, map[string]any{"changes": changes})
}

// languageServerFileStamp tells two versions of a file apart.
type languageServerFileStamp struct {
	size, modified int64
	version        string // in place of both, as a remote host tells them
}

// languageServerFileWatch is what one server was last told about the files.
type languageServerFileWatch struct {
	files map[string]languageServerFileStamp
	ready bool // files holds a first look at them
	// patterns changed: files seen for the first time are not new ones.
	fresh   bool
	running bool
	all     bool
	names   map[string]bool
}

// checkLanguageServerFiles compares files with what the servers were told of
// them and reports what changed: those named, by their paths in the workspace,
// or every one.
func (a *app) checkLanguageServerFiles(names ...string) {
	if a.snapshot.Root == "" {
		return
	}
	live := a.languageServerConnections()
	for connection := range a.lsp.watches {
		if !slices.Contains(live, connection) {
			delete(a.lsp.watches, connection)
		}
	}
	for _, connection := range live {
		watcher, ok := connection.(languageServerFileWatcher)
		if !ok || a.lsp.watches[connection] == nil && len(watcher.WatchedFiles()) == 0 {
			continue
		}
		watch := a.lsp.watches[connection]
		if watch == nil {
			watch = &languageServerFileWatch{fresh: true}
			if a.lsp.watches == nil {
				a.lsp.watches = make(map[languageServerConnection]*languageServerFileWatch)
			}
			a.lsp.watches[connection] = watch
		}
		if len(names) == 0 {
			watch.all = true
		}
		for _, name := range names {
			if watch.names == nil {
				watch.names = make(map[string]bool)
			}
			watch.names[filepath.ToSlash(name)] = true
		}
		a.scanLanguageServerFiles(connection, watcher, watch)
	}
}

// languageServerPatternsChanged takes up what a server registered.
func (a *app) languageServerPatternsChanged(connection languageServerConnection) {
	if watch := a.lsp.watches[connection]; watch != nil {
		watch.fresh = true
	}
	a.checkLanguageServerFiles()
}

func (a *app) scanLanguageServerFiles(connection languageServerConnection, watcher languageServerFileWatcher, watch *languageServerFileWatch) {
	if watch.running {
		return
	}
	all := watch.all || !watch.ready
	if all && a.code.files == nil {
		// The list of files is being read, and this runs again after it.
		return
	}
	patterns, root, generation := watcher.WatchedFiles(), a.snapshot.Root, a.generation
	names, known, ready, fresh := watch.names, watch.files, watch.ready, watch.fresh
	var files []string
	if all {
		files = slices.Clone(a.code.files)
	}
	watch.running, watch.all, watch.names, watch.fresh = true, false, nil, false
	stat := statLanguageServerFiles
	if a.location.IsRemote() {
		client, err := a.remoteWorkspaceClient()
		if err != nil {
			watch.running = false
			return
		}
		stat = func(root string, names []string) (map[string]languageServerFileStamp, error) {
			return statRemoteLanguageFiles(client, root, names)
		}
	}
	go func() {
		defer a.recoverBackground()
		next, changes, err := compareLanguageServerFiles(stat, root, patterns, known, files, names, all)
		if !ready {
			changes = nil
		} else if fresh {
			changes = slices.DeleteFunc(changes, func(change languageServerFileChange) bool { return change.Type == languageServerFileCreated })
		}
		a.updateChanged(func() bool {
			watch.running = false
			if a.lsp.watches[connection] != watch || generation != a.generation || root != a.snapshot.Root {
				return false
			}
			if err != nil {
				// The host did not answer. What was to be looked at still is,
				// with the next change.
				watch.all = true
				return false
			}
			watch.files, watch.ready = next, true
			if len(changes) > 0 {
				watcher.DidChangeWatchedFiles(changes)
			}
			if watch.all || len(watch.names) > 0 {
				a.scanLanguageServerFiles(connection, watcher, watch)
			}
			return false
		})
	}()
}

// statLanguageServerFiles returns the size and time of files of the workspace,
// leaving out those that are gone.
func statLanguageServerFiles(root string, names []string) (map[string]languageServerFileStamp, error) {
	stamps := make(map[string]languageServerFileStamp, len(names))
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); err == nil && info.Mode().IsRegular() {
			stamps[name] = languageServerFileStamp{size: info.Size(), modified: info.ModTime().UnixNano()}
		}
	}
	return stamps, nil
}

// compareLanguageServerFiles looks at files, and at names, on disk. It returns
// what known becomes and how it differs. known itself is left as it is.
func compareLanguageServerFiles(stat func(root string, names []string) (map[string]languageServerFileStamp, error), root string,
	patterns []languageServerWatchPattern, known map[string]languageServerFileStamp,
	files []string, names map[string]bool, all bool) (map[string]languageServerFileStamp, []languageServerFileChange, error) {
	type watched struct {
		name, full, slashed string
	}
	var wanted []watched
	var asked []string
	seen := make(map[string]bool, len(files)+len(names))
	look := func(name string) {
		if seen[name] || !validCodeRelativePath(name) {
			return
		}
		seen[name] = true
		full := filepath.Join(root, filepath.FromSlash(name))
		slashed := strings.ReplaceAll(full, `\`, "/")
		if _, had := known[name]; !had && !languageServerWatchWants(patterns, name, slashed, 7) {
			return
		}
		wanted, asked = append(wanted, watched{name, full, slashed}), append(asked, name)
	}
	for name := range names {
		look(name)
	}
	if all {
		for _, name := range files {
			look(name)
		}
		for name := range known {
			look(name)
		}
	}
	stamps, err := stat(root, asked)
	if err != nil {
		return nil, nil, err
	}
	next := make(map[string]languageServerFileStamp, len(known))
	for name, stamp := range known {
		next[name] = stamp
	}
	var changes []languageServerFileChange
	for _, file := range wanted {
		before, had := known[file.name]
		var kind int
		if stamp, there := stamps[file.name]; there {
			next[file.name] = stamp
			if !had {
				kind = languageServerFileCreated
			} else if stamp != before {
				kind = languageServerFileChanged
			}
		} else if had {
			delete(next, file.name)
			kind = languageServerFileDeleted
		}
		if kind != 0 && languageServerWatchWants(patterns, file.name, file.slashed, 1<<(kind-1)) {
			changes = append(changes, languageServerFileChange{URI: languageServerFileURI(file.full), Type: kind})
		}
	}
	slices.SortFunc(changes, func(x, y languageServerFileChange) int { return strings.Compare(x.URI, y.URI) })
	return next, changes, nil
}
