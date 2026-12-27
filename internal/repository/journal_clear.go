package repository

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ClearSafetyJournal deletes the finished entries of the safety journal kept in
// one Git directory (the repository's .git, or a linked worktree's folder in
// it), without opening a session. An entry of an operation still running, or a
// paused rebase's, is kept: its continuation state lives there. It returns the
// bytes freed and how many entries had to stay. Recovery snapshots have their
// own lifetime and are not touched.
func ClearSafetyJournal(gitDir string) (freed int64, kept int) {
	dir := filepath.Join(gitDir, "lazygitgo", "journal")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	remove := func(name string) {
		path := filepath.Join(dir, name)
		info, statErr := os.Stat(path)
		if statErr != nil || os.Remove(path) != nil {
			return
		}
		freed += info.Size()
	}
	live := make(map[string]bool)
	var copies []string
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if entry.IsDir() || !ok || !validOperationID(id) {
			continue
		}
		var record OperationRecord
		if data, readErr := os.ReadFile(filepath.Join(dir, entry.Name())); readErr == nil &&
			json.Unmarshal(data, &record) == nil && record.ID == id && !record.CanDelete() {
			live[id] = true
			kept++
			continue
		}
		if record.ID == id && record.PathsCopy != "" && strings.HasPrefix(record.RefName, journalRefPrefix) {
			copies = append(copies, record.RefName)
		}
		// A damaged entry is deletable, as DeleteOperation allows.
		remove(id + ".before")
		remove(entry.Name())
	}
	// A saved "before" copy whose entry is gone is of no use.
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".before"); ok && validOperationID(id) && !live[id] {
			remove(entry.Name())
		}
	}
	unpinCopies(gitDir, copies)
	return freed, kept
}

// unpinCopies lets Git collect the copies of discarded files whose entries are
// gone. Failing leaves them on the disk, which loses nothing.
func unpinCopies(gitDir string, refs []string) {
	if len(refs) == 0 {
		return
	}
	command := exec.Command("git", "--git-dir", gitDir, "update-ref", "--stdin")
	if isWSLDir(gitDir) {
		command.Dir = filepath.VolumeName(gitDir) + string(filepath.Separator)
		routeWSLGit(command)
	}
	configureBackgroundCommand(command)
	command.Stdin = strings.NewReader("delete " + strings.Join(refs, "\ndelete ") + "\n")
	_ = command.Run()
}
