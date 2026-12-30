package app

import (
	"sort"
	"strings"
)

// buildFileTreeRowsFast builds the same rows as buildFileTreeRowsCompact does
// without compacting, for paths and directories that are each sorted. It does
// not look at what a folded folder holds, so a huge repository with its
// folders folded costs the folders shown, not every file: the paths below a
// folder are a contiguous run of the sorted list, which a search jumps over.
//
// collapsed says whether a folder is folded; it is asked only for the folders
// reached, and for the first folder it has no answer for it may decide.
//
// With compact set, a folder whose only content is one folder shares that
// folder's row ("src/web/static"), as buildFileTreeRowsCompact draws it. Only
// the first and last path below the folder are looked at, so folding costs
// nothing for a folder that holds more.
func buildFileTreeRowsFast(paths, directories []string, compact bool, collapsed func(directory string) bool) []fileTreeRow {
	type entry struct {
		path      string
		source    int
		directory bool
	}
	entries := make([]entry, 0, len(paths)+len(directories))
	next := 0
	for source, path := range paths {
		for next < len(directories) && directories[next] < path {
			if directories[next] != "" {
				entries = append(entries, entry{path: directories[next], source: -1, directory: true})
			}
			next++
		}
		entries = append(entries, entry{path: path, source: source})
	}
	for ; next < len(directories); next++ {
		if directories[next] != "" {
			entries = append(entries, entry{path: directories[next], source: -1, directory: true})
		}
	}

	type span struct{ lo, hi int }
	type group struct {
		name   string
		path   string
		folder bool
		source int
		spans  []span
	}
	rows := make([]fileTreeRow, 0, 256)
	var emit func(spans []span, prefix, depth int)
	emit = func(spans []span, prefix, depth int) {
		var groups []*group
		byName := make(map[string]*group)
		get := func(name, path string) *group {
			if found := byName[name]; found != nil {
				return found
			}
			created := &group{name: name, path: path, source: -1}
			byName[name] = created
			groups = append(groups, created)
			return created
		}
		for _, current := range spans {
			for i := current.lo; i < current.hi; {
				rest := entries[i].path[prefix:]
				slash := strings.IndexByte(rest, '/')
				if slash < 0 {
					found := get(rest, entries[i].path)
					if entries[i].directory {
						found.folder = true
					} else {
						found.source = entries[i].source
					}
					i++
					continue
				}
				name := rest[:slash]
				folderPrefix := entries[i].path[:prefix+slash+1]
				// The entries below the folder are the run that shares its prefix.
				run := sort.Search(current.hi-i, func(offset int) bool {
					return !strings.HasPrefix(entries[i+offset].path, folderPrefix)
				})
				found := get(name, entries[i].path[:prefix+slash])
				found.folder = true
				found.spans = append(found.spans, span{i, i + run})
				i += run
			}
		}
		sort.Slice(groups, func(i, j int) bool {
			if groups[i].folder != groups[j].folder {
				return groups[i].folder
			}
			return groups[i].name < groups[j].name
		})
		for _, found := range groups {
			if !found.folder {
				rows = append(rows, fileTreeRow{source: found.source, path: found.path, name: found.name, depth: depth})
				continue
			}
			if compact && len(found.spans) == 1 {
				for {
					current := found.spans[0]
					rest := entries[current.lo].path[len(found.path)+1:]
					slash := strings.IndexByte(rest, '/')
					if slash < 0 || !strings.HasPrefix(entries[current.hi-1].path, found.path+"/"+rest[:slash+1]) {
						break
					}
					found.name += "/" + rest[:slash]
					found.path += "/" + rest[:slash]
				}
			}
			rows = append(rows, fileTreeRow{source: -1, path: found.path, name: found.name, depth: depth})
			// A folder is folded or not whether it holds anything shown, so its
			// state is settled once for every folder reached.
			folded := collapsed(found.path)
			if len(found.spans) > 0 && !folded {
				emit(found.spans, len(found.path)+1, depth+1)
			}
		}
	}
	if len(entries) > 0 {
		emit([]span{{0, len(entries)}}, 0, 0)
	}
	return rows
}
