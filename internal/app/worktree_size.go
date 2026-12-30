package app

import (
	"io/fs"
	"path/filepath"
	"time"
)

// worktreeSizeTTL is how long a measured size is trusted before the folder is
// measured again the next time its worktree is shown.
const worktreeSizeTTL = 2 * time.Minute

// worktreeSize is what one folder weighed, and when that was read.
type worktreeSize struct {
	bytes   int64
	files   int
	at      time.Time
	partial bool
}

// worktreeSizeText is the size a worktree's detail shows: "" while nothing is
// known, "…" while the folder is being measured for the first time. Asking
// starts a measurement when there is none or it is stale. Remote folders are not
// measured: it would mean walking them over the connection.
func (a *app) worktreeSizeText(path string) string {
	if a.location.IsRemote() || path == "" {
		return ""
	}
	size, known := a.worktreeSizes[path]
	if !a.worktreeSizing[path] && (!known || time.Since(size.at) > worktreeSizeTTL) {
		a.measureWorktree(path)
	}
	if !known {
		return "…"
	}
	text := formatBytes(size.bytes)
	if size.partial {
		text = "≥ " + text
	}
	return text
}

// measureWorktree adds up the files under a folder off the UI loop. Symbolic
// links count for themselves, not for what they point at, so a link out of the
// folder does not pull another tree into its size.
func (a *app) measureWorktree(path string) {
	if a.worktreeSizing == nil {
		a.worktreeSizing = map[string]bool{}
		a.worktreeSizes = map[string]worktreeSize{}
	}
	a.worktreeSizing[path] = true
	go func() {
		defer a.recoverBackground()
		result := worktreeSize{at: time.Now()}
		_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
			if err != nil {
				result.partial = true
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.Type().IsRegular() {
				if info, infoErr := entry.Info(); infoErr == nil {
					result.bytes += info.Size()
					result.files++
				}
			}
			return nil
		})
		a.update(func() {
			delete(a.worktreeSizing, path)
			a.worktreeSizes[path] = result
		})
	}()
}
