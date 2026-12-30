package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// gitHookRunsFile is where the runs made by Git hooks are kept, one JSON line
// each, so the app's hook history can show what happened outside it.
const gitHookRunsFile = "hook-runs.jsonl"

const (
	gitHookRunsKeep = 300
	gitHookRunsMax  = 400
)

// gitHookRunRecord is one run of the hooks from a Git hook.
type gitHookRunRecord struct {
	When    time.Time `json:"when"`
	Source  string    `json:"source"`
	Root    string    `json:"root"`
	Branch  string    `json:"branch"`
	Hooks   []string  `json:"hooks"`
	Outcome string    `json:"outcome"`
	Lines   []string  `json:"lines"`
}

// appendGitHookRun adds a run to the file and keeps the file short. A failure
// is silent: a hook that cannot write its history must still answer Git.
func appendGitHookRun(dir string, r gitHookRunRecord) {
	if dir == "" {
		return
	}
	path := filepath.Join(dir, gitHookRunsFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.Marshal(r)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(data, '\n'))
	_ = f.Close()
	if existing, err := os.ReadFile(path); err == nil && bytes.Count(existing, []byte{'\n'}) > gitHookRunsMax {
		lines := strings.Split(strings.TrimRight(string(existing), "\n"), "\n")
		_ = os.WriteFile(path, []byte(strings.Join(lines[len(lines)-gitHookRunsKeep:], "\n")+"\n"), 0o644)
	}
}

// readGitHookRuns reads the kept runs, newest first, skipping damaged lines.
func readGitHookRuns(dir string) []gitHookRunRecord {
	if dir == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, gitHookRunsFile))
	if err != nil {
		return nil
	}
	var runs []gitHookRunRecord
	for _, line := range strings.Split(string(data), "\n") {
		var r gitHookRunRecord
		if line != "" && json.Unmarshal([]byte(line), &r) == nil {
			runs = append(runs, r)
		}
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].When.After(runs[j].When) })
	return runs
}
