package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
)

// authorCacheDir is where the author lists are kept between runs; "" keeps
// none. On a very large history, as the Linux kernel's, reading every author
// takes long, so a list is read once and then only brought up to date.
var authorCacheDir atomic.Value

// SetAuthorCacheDirectory says where the lists of authors are cached.
func SetAuthorCacheDirectory(dir string) { authorCacheDir.Store(dir) }

const authorCacheVersion = 1

// authorCache is one stored list: the history it was read from, named by the
// commits it started at, and the people found there.
type authorCache struct {
	Version int      `json:"version"`
	Key     string   `json:"key"`
	Heads   []string `json:"heads"`
	Exclude []string `json:"exclude"`
	Authors []string `json:"authors"`
}

func authorCacheDirectory() string {
	dir, _ := authorCacheDir.Load().(string)
	return dir
}

// authorCacheKey names a repository and the way its history is walked.
func (s *gitSession) authorCacheKey(ctx context.Context, flags, revs []string, noMerges bool) (string, bool) {
	output, err := s.cachedGit(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil || strings.TrimSpace(output) == "" {
		return "", false
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(output) + "\x00" + strings.Join(flags, " ") + "\x00" + strings.Join(revs, " ") + "\x00" + boolText(noMerges)))
	return hex.EncodeToString(sum[:16]), true
}

func boolText(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func (s *gitSession) cachedGit(ctx context.Context, args ...string) (string, error) {
	command, err := s.commandContext(ctx, append([]string{"git"}, args...))
	if err != nil {
		return "", err
	}
	return s.runWithOutputContext(ctx, command.DontLog())
}

// scopeTips are the commits the revisions of a scope start at, and those they
// leave out, each sorted.
func (s *gitSession) scopeTips(ctx context.Context, revs []string) (heads, exclude []string, ok bool) {
	args := append([]string{"rev-parse", "--revs-only"}, revs...)
	output, err := s.cachedGit(ctx, args...)
	if err != nil {
		return nil, nil, false
	}
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "^"):
			exclude = append(exclude, line)
		case strings.HasPrefix(line, "-"):
			return nil, nil, false
		default:
			heads = append(heads, line)
		}
	}
	sort.Strings(heads)
	sort.Strings(exclude)
	return slices.Compact(heads), slices.Compact(exclude), len(heads) > 0
}

func readAuthorCache(key string) (authorCache, bool) {
	dir := authorCacheDirectory()
	if dir == "" {
		return authorCache{}, false
	}
	data, err := os.ReadFile(filepath.Join(dir, "authors-"+key+".json"))
	if err != nil {
		return authorCache{}, false
	}
	var cache authorCache
	if json.Unmarshal(data, &cache) != nil || cache.Version != authorCacheVersion || cache.Key != key {
		return authorCache{}, false
	}
	return cache, true
}

func writeAuthorCache(cache authorCache) {
	dir := authorCacheDirectory()
	if dir == "" {
		return
	}
	data, err := json.Marshal(cache)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	temp, err := os.CreateTemp(dir, "authors-*.tmp")
	if err != nil {
		return
	}
	_, werr := temp.Write(data)
	cerr := temp.Close()
	if werr != nil || cerr != nil || os.Rename(temp.Name(), filepath.Join(dir, "authors-"+cache.Key+".json")) != nil {
		_ = os.Remove(temp.Name())
	}
}

// mergeAuthors is both lists as one sorted list without repeats.
func mergeAuthors(a, b []string) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, name := range list {
			if _, ok := seen[name]; !ok {
				seen[name] = struct{}{}
				out = append(out, name)
			}
		}
	}
	sortAuthors(out)
	return out
}

func sortAuthors(authors []string) {
	sort.Slice(authors, func(i, j int) bool {
		left, right := strings.ToLower(authors[i]), strings.ToLower(authors[j])
		if left == right {
			return authors[i] < authors[j]
		}
		return left < right
	})
}
