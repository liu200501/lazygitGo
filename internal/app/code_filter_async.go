package app

import (
	"strings"
	"sync/atomic"
)

const (
	// codeFilterShownLimit is how many matches the explorer lists: the best
	// ones. A short query matches nearly every file of a huge repository, and
	// building a row for each would take longer than any reader would scroll.
	codeFilterShownLimit = 3000
	// codeFilterAsyncFrom is the size of the file list from which the matching
	// runs off the interface thread.
	codeFilterAsyncFrom = 20000
)

// codeFilterCache is the last filter's answer, and the one being worked out.
type codeFilterCache struct {
	// key is the query and workspace folder the matches are for; version is the
	// file list they were taken from.
	key     string
	version uint64
	matches []string

	pendingKey string
	cancel     *atomic.Bool
	seq        uint64
}

func codeFilterKey(scope, query string) string { return scope + "\x00" + strings.TrimSpace(query) }

// codeFilterMatches returns the files that match the filter, best first and
// limited to the number shown. A big file list is matched on a worker: it
// reports false until that answer is in, and the explorer keeps its rows from
// the previous query meanwhile, so typing never waits for the matching.
func (a *app) codeFilterMatches(scope, query string) ([]string, bool) {
	cache := &a.code.filterCache
	key := codeFilterKey(scope, query)
	if cache.key == key && cache.version == a.code.filesVersion {
		return cache.matches[:min(len(cache.matches), codeFilterShownLimit)], true
	}
	// The files to match: those the previous, shorter query already matched
	// when this one extends it (a fuzzy match of "abc" is a match of "ab").
	base := a.code.files
	if previous := cache.key; cache.version == a.code.filesVersion && previous != "" {
		prevScope, prevQuery, _ := strings.Cut(previous, "\x00")
		if prevScope == scope && prevQuery != "" && strings.HasPrefix(strings.TrimSpace(query), prevQuery) {
			base = cache.matches
		}
	}
	compute := func(cancel *atomic.Bool) ([]string, bool) {
		candidates := base
		if scope != "" {
			scoped := make([]string, 0, len(candidates)/4)
			for _, file := range candidates {
				if codePathWithin(file, scope) {
					scoped = append(scoped, file)
				}
			}
			candidates = scoped
		}
		return filterCodePathsFzfCancelable(candidates, query, cancel)
	}
	if len(base) < codeFilterAsyncFrom {
		matches, _ := compute(nil)
		cache.key, cache.version, cache.matches = key, a.code.filesVersion, matches
		return matches[:min(len(matches), codeFilterShownLimit)], true
	}
	if cache.pendingKey == key {
		return nil, false
	}
	if cache.cancel != nil {
		cache.cancel.Store(true)
	}
	cancel := new(atomic.Bool)
	cache.cancel, cache.pendingKey = cancel, key
	cache.seq++
	seq, version := cache.seq, a.code.filesVersion
	go func() {
		defer a.recoverBackground()
		matches, done := compute(cancel)
		if !done {
			return
		}
		a.updateChanged(func() bool {
			if seq != cache.seq || version != a.code.filesVersion {
				return false
			}
			cache.key, cache.version, cache.matches = key, version, matches
			cache.pendingKey, cache.cancel = "", nil
			return a.workspaceTab == sectionCode
		})
	}()
	return nil, false
}
