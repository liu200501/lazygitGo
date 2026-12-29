package app

import (
	"sync"
	"time"
)

// drawnPathAge is how long drawnRepoPath goes by what it last read.
const drawnPathAge = 2 * time.Second

type drawnPath struct {
	clean string
	read  time.Time
}

// drawnPaths is what drawnRepoPath read, by the path it was asked for.
var drawnPaths = struct {
	sync.Mutex
	known map[string]drawnPath
}{known: map[string]drawnPath{}}

// readDrawnPath is what drawnRepoPath reads a path with; tests count it.
var readDrawnPath = cleanRepoPath

// drawnRepoPath is cleanRepoPath for what is asked each time the window is
// drawn, such as at every step of dragging a divider. Resolving a folder looks
// up each of its parents on the disk, which takes most of a frame on Windows. A
// link that is changed is followed a moment later: what opens, writes or
// deletes a folder asks cleanRepoPath.
func drawnRepoPath(path string) string {
	now := time.Now()
	drawnPaths.Lock()
	known, ok := drawnPaths.known[path]
	drawnPaths.Unlock()
	if ok && now.Sub(known.read) < drawnPathAge {
		return known.clean
	}
	clean := readDrawnPath(path)
	drawnPaths.Lock()
	defer drawnPaths.Unlock()
	if len(drawnPaths.known) >= 512 {
		clear(drawnPaths.known)
	}
	drawnPaths.known[path] = drawnPath{clean, now}
	return clean
}
