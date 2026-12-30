package repository

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// CommitLineStats returns copies of commits with their added and deleted line
// counts filled in and StatsPending cleared. It is how the progressive open
// completes the commits it published without counts.
func (s *gitSession) CommitLineStats(ctx context.Context, commits []Commit) ([]Commit, error) {
	out := make([]Commit, len(commits))
	copy(out, commits)
	return s.readCommitLineStats(ctx, out)
}

// SetDeferCommitStats chooses whether commit reads wait for line counts. On a
// large repository that read is by far the slowest part of listing commits, so
// the app turns it off and asks for the counts of the commits it shows through
// CommitLineStats. Counts already cached still arrive with the commits.
func (s *gitSession) SetDeferCommitStats(deferred bool) {
	s.deferCommitStats.Store(deferred)
}

func markStatsPending(commits []Commit) {
	for i := range commits {
		commits[i].StatsPending = true
	}
}

func clearStatsPending(commits []Commit) {
	for i := range commits {
		commits[i].StatsPending = false
	}
}

// withCommitLineStats reads a whole page in one command, including over SSH.
// The first-parent comparison matches CommitFiles; roots compare to an empty
// tree. Commit objects and their totals are immutable, so a session caches
// them instead of repeating expensive diff-tree work on refresh or another view.
func (s *gitSession) withCommitLineStats(ctx context.Context, commits []Commit) ([]Commit, error) {
	if !s.deferCommitStats.Load() {
		return s.readCommitLineStats(ctx, commits)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.commitTotalsMu.Lock()
	defer s.commitTotalsMu.Unlock()
	for i := range commits {
		if stat, ok := s.commitTotals[commits[i].Hash]; ok {
			commits[i].LinesAdded, commits[i].LinesDeleted = stat.added, stat.deleted
			commits[i].StatsSkipped = stat.skipped
			commits[i].StatsPending = false
		} else {
			commits[i].StatsPending = true
		}
	}
	return commits, nil
}

func (s *gitSession) readCommitLineStats(ctx context.Context, commits []Commit) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(commits) == 0 {
		return commits, nil
	}

	// One read at a time avoids duplicate in-flight batches when History and
	// Graph request the same commits.
	s.commitStatsReadMu.Lock()
	defer s.commitStatsReadMu.Unlock()

	found := make(map[string]commitLineStats, len(commits))
	s.commitTotalsMu.Lock()
	for _, commit := range commits {
		if stat, ok := s.commitTotals[commit.Hash]; ok {
			found[commit.Hash] = stat
		}
	}
	s.commitTotalsMu.Unlock()
	// A caller canceled while waiting must not start another Git read after
	// the previous batch releases the lock.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var input strings.Builder
	uncached := make(map[string]bool, len(commits))
	var pending, jjPending []string
	for _, commit := range commits {
		if _, ok := found[commit.Hash]; ok || uncached[commit.Hash] {
			continue
		}
		uncached[commit.Hash] = true
		// Git sees no useful diff for some jj commits, so jj counts them below.
		if s.jj.enabled() && commitUsesJJDiff(commit) {
			jjPending = append(jjPending, commit.Hash)
		} else {
			pending = append(pending, commit.Hash)
		}
	}
	// A commit that changes a huge number of files is never counted: its
	// totals stay zero, and counting them could freeze the machine.
	for hash := range s.largeCommitsAmong(ctx, pending) {
		found[hash] = commitLineStats{skipped: true}
		s.storeCommitTotals(hash, found[hash])
		delete(uncached, hash)
	}
	for _, hash := range pending {
		if uncached[hash] {
			fmt.Fprintln(&input, hash)
		}
	}
	if input.Len() > 0 {
		output, err := s.commitStatsGit(ctx, input.String(),
			"diff-tree", "--stdin", "--root", "-r", "--numstat", "-z",
			"--no-ext-diff", "--no-textconv", "--diff-merges=first-parent",
			fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold))
		if err != nil {
			// Counts are presentation-only metadata. Preserve immutable commits
			// and already cached totals rather than vetoing all repository details.
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			applyCommitTotals(commits, found)
			return commits, nil
		}
		stats := parseCommitTotals(output)
		for _, hash := range pending {
			// Only newly fetched keys are stored: a cache hit was omitted from
			// this command's input and has no parsed entry.
			if uncached[hash] {
				found[hash] = stats[hash]
				s.storeCommitTotals(hash, found[hash])
			}
		}
	}
	if len(jjPending) > 0 {
		stats, err := s.jjCommitTotals(ctx, jjPending)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			applyCommitTotals(commits, found)
			return commits, nil
		}
		for _, hash := range jjPending {
			found[hash] = stats[hash]
			s.storeCommitTotals(hash, found[hash])
		}
	}
	applyCommitTotals(commits, found)
	return commits, ctx.Err()
}

// applyCommitTotals fills the counts read, and stops every commit waiting.
func applyCommitTotals(commits []Commit, totals map[string]commitLineStats) {
	for i := range commits {
		if stat, ok := totals[commits[i].Hash]; ok {
			commits[i].LinesAdded, commits[i].LinesDeleted = stat.added, stat.deleted
			commits[i].StatsSkipped = stat.skipped
		}
		commits[i].StatsPending = false
	}
}

// commitTotalsLimit bounds the cache, which only spares reading a commit again
// when it comes back into view.
const commitTotalsLimit = 2000

func (s *gitSession) storeCommitTotals(hash string, stat commitLineStats) {
	s.commitTotalsMu.Lock()
	defer s.commitTotalsMu.Unlock()
	if s.commitTotals == nil {
		s.commitTotals = make(map[string]commitLineStats)
		s.commitTotalsOrder = nil
	}
	if _, ok := s.commitTotals[hash]; !ok {
		s.commitTotalsOrder = append(s.commitTotalsOrder, hash)
	}
	s.commitTotals[hash] = stat
	for len(s.commitTotalsOrder) > commitTotalsLimit {
		delete(s.commitTotals, s.commitTotalsOrder[0])
		s.commitTotalsOrder = s.commitTotalsOrder[1:]
	}
}

// commitStatsGit is a Git read that stops when ctx does, so a count nobody is
// waiting for does not run on. It is in the command log like any other read.
func (s *gitSession) commitStatsGit(ctx context.Context, stdin string, args ...string) (string, error) {
	command := s.cmd.New(append([]string{"git"}, args...)).DontLog()
	if err := s.jj.guard(command.Args()); err != nil {
		return "", err
	}
	command.SetStdin(stdin)
	s.commandLog.logCommand(command.ToString(), true)
	built := command.GetCmd()
	var stdout, stderr bytes.Buffer
	var err error
	if s.remote != nil {
		err = s.remote.execute(ctx, command, built.Stdin, &stdout, &stderr)
	} else {
		cmd := exec.CommandContext(ctx, built.Path, built.Args[1:]...)
		cmd.Dir, cmd.Env, cmd.Stdin = built.Dir, built.Env, built.Stdin
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		routeWSLGit(cmd)
		configureBackgroundCommand(cmd)
		if result, ran := countInWSLShell(ctx, cmd, stdin); ran {
			stdout.Write(result.Stdout)
			stderr.Write(result.Stderr)
			err = result.Err()
		} else {
			err = cmd.Run()
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("count commit lines: %w%s", err, commandOutputSummary(stderr.String()))
	}
	return stdout.String(), nil
}

// nextNULField returns the next -z record without allocating a slice of
// every record and path. Returned strings share the input's storage: callers
// that retain only a small part must clone those strings at their ownership
// boundary, while a 12k-file read still avoids thousands of temporary headers.
func nextNULField(input string, at *int) (string, bool) {
	if *at >= len(input) {
		return "", false
	}
	start := *at
	if end := strings.IndexByte(input[start:], 0); end >= 0 {
		*at = start + end + 1
		return input[start : start+end], true
	}
	*at = len(input)
	return input[start:], true
}

// splitNumstatField recognizes one added/deleted/path record without creating
// a three-string slice. A false result is a commit header in diff-tree output.
func splitNumstatField(field string) (commitLineStats, string, bool) {
	first := strings.IndexByte(field, '\t')
	if first < 0 {
		return commitLineStats{}, "", false
	}
	second := strings.IndexByte(field[first+1:], '\t')
	if second < 0 {
		return commitLineStats{}, "", false
	}
	second += first + 1
	added, _ := strconv.Atoi(field[:first])
	deleted, _ := strconv.Atoi(field[first+1 : second])
	return commitLineStats{added: added, deleted: deleted}, field[second+1:], true
}

func parseCommitTotals(output string) map[string]commitLineStats {
	stats := make(map[string]commitLineStats)
	var hash string
	at := 0
	for at < len(output) {
		field, _ := nextNULField(output, &at)
		item, path, ok := splitNumstatField(field)
		if !ok {
			// The session retains these keys long after this output would
			// otherwise be collectible. Do not pin the whole numstat through
			// a forty-byte hash.
			hash = strings.Clone(field)
			continue
		}
		stat := stats[hash]
		stat.added += item.added
		stat.deleted += item.deleted
		stats[hash] = stat
		if path == "" {
			// Renames carry two further NUL-delimited path fields. Neither
			// can be interpreted as a commit header, regardless of its name.
			nextNULField(output, &at)
			nextNULField(output, &at)
		}
	}
	return stats
}

// jjCommitTotals counts changes the way their files are listed: against the
// merged parents, with conflicts as their markers.
func (s *gitSession) jjCommitTotals(ctx context.Context, hashes []string) (map[string]commitLineStats, error) {
	revsets := make([]string, len(hashes))
	for i, hash := range hashes {
		revsets[i] = jjIDRevset(hash)
	}
	template := fmt.Sprintf(`commit_id ++ if(self.diff().files().len() > %d, " - -", " " ++ self.diff().stat().total_added() ++ " " ++ self.diff().stat().total_removed()) ++ "\n"`, LargeCommitFileLimit)
	output, err := s.jjRead(ctx, "log", "--no-graph", "-r", strings.Join(revsets, "|"), "-T", template)
	if err != nil {
		return nil, err
	}
	totals := make(map[string]commitLineStats, len(hashes))
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		added, addedErr := strconv.Atoi(fields[1])
		deleted, deletedErr := strconv.Atoi(fields[2])
		totals[fields[0]] = commitLineStats{added: added, deleted: deleted, skipped: addedErr != nil || deletedErr != nil}
	}
	return totals, nil
}
