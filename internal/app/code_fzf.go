package app

import (
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"
)

const (
	fzfSlab16Size = 100 * 1024
	fzfSlab32Size = 2048
)

// fzf's scoring scheme is process-global. Keep scheme switches and their
// scoring calls together so Quick open and content ranking can safely run on
// different workers without racing in the upstream algorithm.
var fzfSchemeMutex sync.Mutex

func withFzfScheme(scheme string, run func(*util.Slab)) {
	fzfSchemeMutex.Lock()
	defer fzfSchemeMutex.Unlock()
	algo.Init(scheme)
	run(util.MakeSlab(fzfSlab16Size, fzfSlab32Size))
}

func fzfPattern(query string, caseSensitive bool) ([]rune, bool) {
	normalize := true
	if !caseSensitive {
		query = strings.ToLower(query)
	}
	pattern := []rune(query)
	normalized := algo.NormalizeRunes(pattern)
	if string(pattern) != string(normalized) {
		normalize = false
	} else {
		pattern = normalized
	}
	return pattern, normalize
}

func filterCodePathsFzf(paths []string, query string) []string {
	filtered, _ := filterCodePathsFzfCancelable(paths, query, nil)
	return filtered
}

// filterCodePathsFzfCancelable ranks the paths that match query, best first. The
// scoring is spread over the processors, and stops early (reporting false)
// when cancel is set, as a newer keystroke makes this answer useless.
func filterCodePathsFzfCancelable(paths []string, query string, cancel *atomic.Bool) ([]string, bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		return append([]string(nil), paths...), true
	}
	pattern, normalize := fzfPattern(query, false)
	type scoredPath struct {
		path  string
		score int
	}
	workers := min(runtime.GOMAXPROCS(0), max(1, len(paths)/4096))
	parts := make([][]scoredPath, workers)
	var failed atomic.Bool
	withFzfScheme("path", func(slab *util.Slab) {
		var wait sync.WaitGroup
		chunk := (len(paths) + workers - 1) / workers
		for worker := 0; worker < workers; worker++ {
			start, end := worker*chunk, min(len(paths), (worker+1)*chunk)
			if start >= end {
				continue
			}
			wait.Add(1)
			go func() {
				defer wait.Done()
				defer func() {
					if recovered := recover(); recovered != nil {
						failed.Store(true)
						reportBackgroundPanic(recovered)
					}
				}()
				// The scheme is set once, under the lock; scoring only reads it, and
				// each worker has a slab of its own.
				local := slab
				if worker > 0 {
					local = util.MakeSlab(fzfSlab16Size, fzfSlab32Size)
				}
				for index := start; index < end; index++ {
					if index&1023 == 0 && cancel != nil && cancel.Load() {
						return
					}
					candidate := paths[index]
					chars := util.ToChars(unsafe.Slice(unsafe.StringData(candidate), len(candidate)))
					result, _ := algo.FuzzyMatchV2(false, normalize, true, &chars, pattern, false, local)
					if result.Start >= 0 {
						parts[worker] = append(parts[worker], scoredPath{path: candidate, score: result.Score})
					}
				}
			}()
		}
		wait.Wait()
	})
	if failed.Load() {
		return nil, false
	}
	if cancel != nil && cancel.Load() {
		return nil, false
	}
	var matches []scoredPath
	for _, part := range parts {
		matches = append(matches, part...)
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].path < matches[j].path
	})
	filtered := make([]string, len(matches))
	for index, match := range matches {
		filtered[index] = match.path
	}
	return filtered, true
}

// rankWorkspaceSearchMatches applies fzf's mature relevance scoring only after
// ripgrep or the native scanner has established the exact result set. This
// keeps case, word, regex, and highlight semantics identical while
// presenting the most relevant lines first. Groups stay intact for the UI.
func rankWorkspaceSearchMatches(matches []workspaceSearchMatch, options workspaceSearchOptions) []workspaceSearchMatch {
	if len(matches) < 2 {
		return matches
	}
	type scoredMatch struct {
		match workspaceSearchMatch
		score int
	}
	type matchGroup struct {
		path    string
		matches []scoredMatch
		best    int
	}
	groups := make([]matchGroup, 0)
	for _, match := range matches {
		if len(groups) == 0 || groups[len(groups)-1].path != match.Path {
			groups = append(groups, matchGroup{path: match.Path})
		}
		group := &groups[len(groups)-1]
		group.matches = append(group.matches, scoredMatch{match: match})
	}

	// fzf's scoring scheme is process-global. Score in bounded batches so a
	// worker ranking one huge file cannot hold the scheme lock against Quick
	// Open for the entire result set. Sorting stays outside the global lock.
	const scoreBatch = 256
	for groupIndex := range groups {
		group := &groups[groupIndex]
		group.best = -1
		for first := 0; first < len(group.matches); first += scoreBatch {
			end := min(first+scoreBatch, len(group.matches))
			withFzfScheme("default", func(slab *util.Slab) {
				for matchIndex := first; matchIndex < end; matchIndex++ {
					scored := &group.matches[matchIndex]
					query := options.Query
					caseSensitive := options.CaseSensitive
					if options.RegularExpr {
						// Regex syntax is not literal fzf input. Score the text selected by
						// the shared matcher instead, including zero-width expressions.
						start, end := workspaceSearchRangeWithOptions(scored.match.Text, options)
						if start < 0 || end < start {
							continue
						}
						query = scored.match.Text[start:end]
						caseSensitive = true
					}
					if query == "" {
						scored.score = 0
					} else {
						pattern, normalize := fzfPattern(query, caseSensitive)
						chars := util.ToChars([]byte(scored.match.Text))
						result, _ := algo.ExactMatchNaive(caseSensitive, normalize, true, &chars, pattern, false, slab)
						scored.score = result.Score
					}
					if scored.score > group.best {
						group.best = scored.score
					}
				}
			})
		}
		sort.SliceStable(group.matches, func(i, j int) bool {
			return group.matches[i].score > group.matches[j].score
		})
	}

	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].best != groups[j].best {
			return groups[i].best > groups[j].best
		}
		return groups[i].path < groups[j].path
	})
	ranked := make([]workspaceSearchMatch, 0, len(matches))
	for _, group := range groups {
		for _, match := range group.matches {
			ranked = append(ranked, match.match)
		}
	}
	return ranked
}
