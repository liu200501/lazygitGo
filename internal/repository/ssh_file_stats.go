package repository

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"strconv"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

//go:embed ssh_file_stats.py
var sshFileStatsScript string

// The helper uses the same worktree and filtered environment as Git. Paths
// travel on stdin as base64 so that literal, non-UTF-8 filenames survive.
func (s *gitSession) runSSHFileStats(ctx context.Context, request any, response *sshFileStats) bool {
	command := s.cmd.New([]string{"git"})
	env, err := s.remote.environment(command)
	if err != nil {
		return false
	}
	args := append(env, "python3", "-I", "-c", sshFileStatsScript, strconv.Itoa(maxUntrackedLineStatsBytes))
	input, err := json.Marshal(request)
	if err != nil {
		return false
	}
	var stdout bytes.Buffer
	_, err = s.remote.client.RunStreaming(ctx, sshworkspace.ExecOptions{
		Dir: command.GetCmd().Dir, Stdin: bytes.NewReader(input), Stdout: &stdout,
	}, "env", args...)
	return err == nil && ctx.Err() == nil && json.Unmarshal(stdout.Bytes(), response) == nil
}

type sshUntrackedCount struct {
	Stamp string
	Lines int
}

type sshUntrackedPath struct {
	Path   []byte
	Cached sshUntrackedCount
}

type sshFileStats struct {
	Total, Staged, Unstaged []byte
	Untracked               []*sshUntrackedCount
	counts                  map[string]sshUntrackedCount
}

func (data sshFileStats) validCounts(expected int) bool {
	if len(data.Untracked) != expected {
		return false
	}
	for _, count := range data.Untracked {
		// Null represents a path that the host skipped or could not read.
		if count != nil && (count.Stamp == "" || count.Lines < 0 || count.Lines > maxUntrackedLineStatsBytes) {
			return false
		}
	}
	return true
}

// Compute all requested diffs and untracked counts on the host in one trip.
// A failed diff remains nil so the usual Go reader can handle unborn branches
// and missing filters. An unreadable untracked file has zero display lines.
func (s *gitSession) readSSHFileStats(ctx context.Context, files []File, total, sides bool) sshFileStats {
	var request struct {
		Total, Staged, Unstaged []string
		Untracked               []sshUntrackedPath
	}
	if total {
		request.Total = s.diffLineStatsArgs(false, "HEAD")
	}
	if sides {
		request.Staged = s.diffLineStatsArgs(true, "HEAD")
		request.Unstaged = s.diffLineStatsArgs(false, "")
	}
	s.untrackedMu.Lock()
	cached := s.sshUntrackedCache
	s.untrackedMu.Unlock()
	for _, file := range files {
		if !file.Tracked && !file.Staged {
			request.Untracked = append(request.Untracked, sshUntrackedPath{
				Path: []byte(file.Path), Cached: cached[file.Path],
			})
		}
	}
	if len(request.Untracked) == 0 {
		return sshFileStats{}
	}
	var data sshFileStats
	if !s.runSSHFileStats(ctx, request, &data) || !data.validCounts(len(request.Untracked)) {
		if ctx.Err() == nil {
			s.sshClient.DisablePython3Helper()
		}
		return sshFileStats{}
	}
	data.counts = make(map[string]sshUntrackedCount, len(request.Untracked))
	for i, count := range data.Untracked {
		if count != nil {
			data.counts[string(request.Untracked[i].Path)] = *count
		}
	}
	// Every reuse is validated with fresh host metadata. Concurrent reads
	// may replace this immutable map in either order without stale hits.
	s.untrackedMu.Lock()
	s.sshUntrackedCache = data.counts
	s.untrackedMu.Unlock()
	return data
}
