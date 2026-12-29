package repository

import "sync/atomic"

// fastReads is the user's choice to have local repositories read with as few
// waits for Git to start as possible: settings are read ahead, what changed is
// told from Git's files, the lists of an opening serve the first refresh too,
// and all lists are read at once. What is shown is read from the repository
// either way.
var fastReads atomic.Bool

// SetFastReads applies the choice, also to the repositories already open.
func SetFastReads(on bool) { fastReads.Store(on) }
