package workbench

import "slices"

// Merge builds the repositories to show from what the user chose and what the
// cache remembers. The order is the config's. A repository the cache does not
// know yet appears as a placeholder with nothing read, so it can be listed at
// once and filled in by the first refresh. A cached repository the user took
// out is not carried over.
func Merge(config Config, cached []Repo) []Repo {
	byPath := make(map[string]*Repo, len(cached))
	for i := range cached {
		byPath[cached[i].Path] = &cached[i]
	}
	out := make([]Repo, 0, len(config.Repos))
	for _, chosen := range config.Repos {
		var repo Repo
		if known := byPath[chosen.Path]; known != nil {
			repo = *known
		} else {
			repo = Repo{ID: chosen.Path, Path: chosen.Path}
		}
		repo.Name = chosen.Name
		repo.Nick = chosen.Nick
		repo.Pinned = chosen.Favorite
		repo.Link()
		out = append(out, repo)
	}
	return out
}

// Unique drops a repository whose identity an earlier one already has, which
// happens when two folders the user added are worktrees of one repository. The
// slice itself is returned when nothing repeats, so callers that change a
// repository in place keep seeing their change.
func Unique(repos []Repo) []Repo {
	seen := make(map[string]struct{}, len(repos))
	dup := false
	for i := range repos {
		if _, ok := seen[repos[i].ID]; ok {
			dup = true
			break
		}
		seen[repos[i].ID] = struct{}{}
	}
	if !dup {
		return repos
	}
	clear(seen)
	out := make([]Repo, 0, len(repos))
	for i := range repos {
		if _, ok := seen[repos[i].ID]; ok {
			continue
		}
		seen[repos[i].ID] = struct{}{}
		out = append(out, repos[i])
	}
	return out
}

// CloneRepos copies the repositories so another goroutine can save them while
// the originals keep changing. Strings are shared; they are never modified.
func CloneRepos(repos []Repo) []Repo {
	out := make([]Repo, len(repos))
	for i := range repos {
		out[i] = repos[i]
		out[i].Worktrees = slices.Clone(repos[i].Worktrees)
		out[i].Branches = slices.Clone(repos[i].Branches)
	}
	return out
}
