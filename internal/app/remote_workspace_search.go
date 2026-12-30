package app

import (
	"context"
	"path"
	"sync"

	"github.com/FleetingEcho/flit"
)

const (
	// remoteSearchFirstBatch is how much is fetched before the first look for a
	// page of results. Each further batch is four times as large.
	remoteSearchFirstBatch = 4 << 20
	// remoteContentsLimit bounds the file contents kept for the next search.
	remoteContentsLimit = 32 << 20
)

// searchRemoteWorkspaceFiles finds the matches in the named files of a remote
// workspace. The host only sends the files; Flit matches them here, so a search
// finds the same as in a local folder and needs no program on the host. contents
// may be nil.
func searchRemoteWorkspaceFiles(ctx context.Context, client remoteWorkspaceClient, root string, paths []string, options flit.Options, limit int, contents *remoteContents) ([]flit.Match, flit.Backend, error) {
	if options.Query == "" || limit <= 0 || ctx.Err() != nil {
		return nil, flit.BackendNone, nil
	}
	matcher, err := flit.NewMatcher(options)
	if err != nil {
		return nil, flit.BackendNone, err
	}
	var names []string
	for _, candidate := range flit.FilterPaths(paths, options) {
		if cleaned, ok := flit.CleanPath(candidate); ok {
			names = append(names, cleaned)
		}
	}
	// The sizes keep a file too big to search from being sent, and the times
	// tell whether one fetched before is still current.
	files, err := statRemoteFiles(ctx, client, root, names, nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil, flit.BackendScan, nil
		}
		return searchRemoteWorkspaceFilesystem(ctx, client, root, names, matcher, limit), flit.BackendScan, nil
	}

	var matches []flit.Match
	batch := int64(remoteSearchFirstBatch)
	for start := 0; start < len(names) && len(matches) < limit && ctx.Err() == nil; batch *= 4 {
		found := map[string][]flit.Match{}
		match := func(name string, data []byte) {
			found[name] = matcher.Match(ctx, name, data, limit-len(matches))
		}
		var missing []string
		var size int64
		end := start
		for ; end < len(names) && (size < batch || limit == flit.AllResults); end++ {
			name := names[end]
			file, ok := files[name]
			if !ok {
				continue
			}
			if data, ok := contents.get(name, file.Stamp); ok {
				match(name, data)
				continue
			}
			missing = append(missing, name)
			size += file.Size
		}
		err := downloadRemoteFiles(ctx, client, root, missing, func(name string, data []byte) error {
			match(name, data)
			contents.put(name, files[name].Stamp, data)
			return nil
		})
		if err != nil && ctx.Err() == nil {
			// A host without tar can still be read file by file.
			clear(found)
			for _, name := range names[start:end] {
				if _, ok := files[name]; ok {
					found[name] = searchRemoteWorkspaceFilesystem(ctx, client, root, []string{name}, matcher, limit-len(matches))
				}
			}
		}
		for _, name := range names[start:end] {
			matches = append(matches, found[name]...)
		}
		start = end
	}
	return matches[:min(len(matches), limit)], flit.BackendScan, nil
}

// searchRemoteWorkspaceFilesystem reads the files one by one.
func searchRemoteWorkspaceFilesystem(ctx context.Context, client remoteWorkspaceClient, root string, names []string, matcher *flit.Matcher, limit int) []flit.Match {
	var matches []flit.Match
	for _, name := range names {
		if ctx.Err() != nil || len(matches) >= limit {
			break
		}
		if data, ok := readRemoteSearchFile(client, root, name); ok {
			matches = append(matches, matcher.Match(ctx, name, data, limit-len(matches))...)
		}
	}
	return matches
}

func readRemoteSearchFile(client remoteWorkspaceClient, root, name string) ([]byte, bool) {
	if flit.BinaryExtension(name) {
		return nil, false
	}
	filename, info, err := remoteRegularFile(client, root, path.Clean(name))
	if err != nil || info.Size() > flit.MaxFileSize {
		return nil, false
	}
	data, err := client.ReadFile(filename)
	return data, err == nil && len(data) <= flit.MaxFileSize
}

// remoteContents keeps files that searches fetched, so that typing on or
// searching again does not send them again. A nil one keeps nothing.
type remoteContents struct {
	mu    sync.Mutex
	files map[string]remoteContent
	size  int
}

type remoteContent struct {
	stamp string
	data  []byte
}

func (c *remoteContents) get(name, stamp string) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	file, ok := c.files[name]
	return file.data, ok && file.stamp == stamp
}

func (c *remoteContents) put(name, stamp string, data []byte) {
	if c == nil || len(data) > remoteContentsLimit/4 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.files[name]; ok {
		c.size -= len(old.data)
		delete(c.files, name)
	}
	// Whichever files the map gives first make room.
	for other, file := range c.files {
		if c.size+len(data) <= remoteContentsLimit {
			break
		}
		c.size -= len(file.data)
		delete(c.files, other)
	}
	if c.files == nil {
		c.files = map[string]remoteContent{}
	}
	c.files[name] = remoteContent{stamp, data}
	c.size += len(data)
}
