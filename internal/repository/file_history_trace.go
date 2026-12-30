package repository

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A file's history under all its names is read in two steps: the names are
// traced first, then Git logs those paths together. git log --follow does both
// in one walk of one name at a time, so it loses older names where branches
// cross, cannot use the changed-path filters, and takes minutes on a very large
// repository.

const (
	// The most names one file is traced through, and the most times one name is
	// looked at as newly added. Both only guard against pathological histories.
	maxFileNames    = 32
	maxFileNameAdds = 16
)

// FileNameTracer is a session that knows the names a file has gone by.
type FileNameTracer interface {
	// FileHistoryNames lists path and the other names its history holds. hash is
	// the commit the history was opened from, or empty.
	FileHistoryNames(ctx context.Context, path, hash string) ([]string, error)
}

// fileSegment is one name of a file and the revisions to read it from. A name
// that another file may since have taken is read only from before the file left
// it.
type fileSegment struct {
	name string
	revs []string
}

// fileTraceMemo keeps what was read for the file whose history was read last:
// its names, and the commits read so far. The lock is never held while Git
// runs, so a slow read does not hold up another file's.
type fileTraceMemo struct {
	mu       sync.Mutex
	key      string
	segments []fileSegment
	commits  []Commit
	complete bool
}

func (s *gitSession) FileHistoryNames(ctx context.Context, path, hash string) ([]string, error) {
	path = strings.TrimSpace(path)
	if s.jj.enabled() || path == "" || (hash != "" && !fullRevisionObjectID(hash)) {
		return []string{path}, nil
	}
	refs := []string{"HEAD"}
	if hash != "" {
		refs = []string{hash}
		if s.headHasCommit() {
			refs = []string{"HEAD", hash}
		}
	} else if !s.headHasCommit() {
		return []string{path}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, fileHistoryReadTimeout)
	defer cancel()
	segments, err := s.traceFileNames(ctx, path, refs)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, segment := range segments {
		if !slices.Contains(names, segment.name) {
			names = append(names, segment.name)
		}
	}
	return names, nil
}

func (s *gitSession) traceFileNames(ctx context.Context, path string, refs []string) ([]fileSegment, error) {
	tips, err := s.fileGit(ctx, append([]string{"rev-parse"}, refs...)...)
	if err != nil {
		return nil, err
	}
	key := path + "\x00" + tips
	s.fileTrace.mu.Lock()
	known, segments := s.fileTrace.key == key, s.fileTrace.segments
	s.fileTrace.mu.Unlock()
	if known {
		return segments, nil
	}

	segments = []fileSegment{{path, refs}}
	// Opened from an older commit, the file may have a newer name on HEAD.
	if len(refs) == 2 {
		later, err := s.laterFileNames(ctx, path, refs[1])
		if err != nil {
			return nil, err
		}
		for _, name := range later {
			segments = append(segments, fileSegment{name, refs})
		}
	}
	seen := map[string]bool{}
	for _, segment := range segments {
		seen[segment.name] = true
	}
	for i := 0; i < len(segments) && len(segments) < maxFileNames; i++ {
		segment := segments[i]
		args := []string{"log", "--no-merges", "--no-renames", "--diff-filter=A", "--no-show-signature", "--format=%H"}
		adds, err := s.fileGit(ctx, append(append(args, segment.revs...), "--", segment.name)...)
		if err != nil {
			return nil, err
		}
		hashes := strings.Fields(adds)
		for _, added := range hashes[:min(len(hashes), maxFileNameAdds)] {
			source, renamed, err := s.fileSource(ctx, added, segment.name)
			if err != nil {
				return nil, err
			}
			if source == "" || seen[source] {
				continue
			}
			seen[source] = true
			revs := []string{added + "^"}
			if renamed {
				// A name nobody has now is read everywhere, so that changes made
				// to it on branches merged after the rename are listed.
				reused, err := s.fileNameReused(ctx, source, added, refs)
				if err != nil {
					return nil, err
				}
				if !reused {
					revs = refs
				}
			}
			segments = append(segments, fileSegment{source, revs})
		}
	}
	s.fileTrace.mu.Lock()
	s.fileTrace.key, s.fileTrace.segments = key, segments
	s.fileTrace.commits, s.fileTrace.complete = nil, false
	s.fileTrace.mu.Unlock()
	return segments, nil
}

// fileSource is the file that name was renamed or copied from in the commit
// that added it, if any. Git finds it as --follow does.
func (s *gitSession) fileSource(ctx context.Context, hash, name string) (source string, renamed bool, err error) {
	args := []string{"log", "--follow", "--max-count=1", "--no-show-signature", "--name-status", "-z",
		"--format=%x01%H"}
	if s.renameSimilarityThreshold > 0 {
		args = append(args, "--find-renames="+strconv.Itoa(s.renameSimilarityThreshold)+"%")
	}
	output, err := s.fileGit(ctx, append(args, hash, "--", name)...)
	if err != nil {
		return "", false, err
	}
	fields := strings.Split(output, "\x00")
	if strings.TrimRight(strings.TrimPrefix(fields[0], "\x01"), "\n") != hash {
		return "", false, nil
	}
	for i := 1; i+2 < len(fields); i++ {
		status := strings.TrimLeft(fields[i], "\n")
		if (strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C")) && fields[i+2] == name {
			return fields[i+1], status[0] == 'R', nil
		}
	}
	return "", false, nil
}

// fileNameReused reports whether name belongs to another file since the commit
// that renamed it away.
func (s *gitSession) fileNameReused(ctx context.Context, name, renamedIn string, refs []string) (bool, error) {
	for _, ref := range refs {
		exists, err := s.fileExists(ctx, ref, name)
		if err != nil || exists {
			return exists, err
		}
	}
	// A plain range is quick, and also names additions on branches that never
	// had the rename, so each is checked. --ancestry-path would do both in one
	// read, but takes many seconds on a large history.
	args := []string{"log", "--no-renames", "--diff-filter=A", "--max-count=" + strconv.Itoa(maxFileNameAdds),
		"--no-show-signature", "--format=%H"}
	for _, ref := range refs {
		args = append(args, renamedIn+".."+ref)
	}
	added, err := s.fileGit(ctx, append(args, "--", name)...)
	if err != nil {
		return false, err
	}
	for _, hash := range strings.Fields(added) {
		base, err := s.fileGit(ctx, "merge-base", renamedIn, hash)
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(base) == renamedIn {
			return true, nil
		}
	}
	return false, nil
}

// laterFileNames follows path forward from the commit at hash to the name HEAD
// has it under.
func (s *gitSession) laterFileNames(ctx context.Context, path, hash string) ([]string, error) {
	var names []string
	name, from := path, hash
	for len(names) < maxFileNames {
		exists, err := s.fileExists(ctx, "HEAD", name)
		if err != nil || exists {
			return names, err
		}
		removed, err := s.fileGit(ctx, "log", "--no-merges", "--no-renames", "--diff-filter=D",
			"--no-show-signature", "--format=%H", from+"..HEAD", "--", name)
		if err != nil {
			return nil, err
		}
		next := ""
		hashes := strings.Fields(removed)
		// Oldest first: that is where the file first left the name.
		for i := len(hashes) - 1; i >= 0 && next == ""; i-- {
			output, err := s.fileGit(ctx, "diff-tree", "-r", "-M", "-l0", "--no-commit-id",
				"--name-status", "-z", hashes[i])
			if err != nil {
				return nil, err
			}
			fields := strings.Split(output, "\x00")
			for j := 0; j+1 < len(fields); j += 2 {
				if !strings.HasPrefix(fields[j], "R") {
					continue
				}
				if j+2 < len(fields) && fields[j+1] == name {
					next, from = fields[j+2], hashes[i]
					break
				}
				j++ // a rename row has two paths
			}
		}
		if next == "" || next == path || slices.Contains(names, next) {
			break
		}
		name = next
		names = append(names, name)
	}
	return names, nil
}

func (s *gitSession) fileExists(ctx context.Context, rev, name string) (bool, error) {
	output, err := s.fileGit(ctx, "ls-tree", "--name-only", rev, "--", name)
	return strings.TrimSpace(output) != "", err
}

func (s *gitSession) fileGit(ctx context.Context, args ...string) (string, error) {
	command, err := s.commandContext(ctx, append([]string{"git", "--literal-pathspecs"}, args...))
	if err != nil {
		return "", err
	}
	return s.runWithOutputContext(ctx, command)
}

// datedCommit is a commit with the committer date Git orders its logs by.
type datedCommit struct {
	Commit
	committed int64
}

// tracedHistory is readTracedHistory for path, read ahead: each log starts from
// its newest commit, so reading page after page would repeat the same walk.
func (s *gitSession) tracedHistory(ctx context.Context, path string, refs []string, limit int) ([]Commit, error) {
	segments, err := s.traceFileNames(ctx, path, refs)
	if err != nil {
		return nil, err
	}
	s.fileTrace.mu.Lock()
	key, commits, complete := s.fileTrace.key, s.fileTrace.commits, s.fileTrace.complete
	s.fileTrace.mu.Unlock()
	if len(commits) < limit && !complete {
		wanted := max(limit, 4*len(commits))
		if commits, err = s.readTracedHistory(ctx, segments, wanted, len(refs) > 1); err != nil {
			return nil, err
		}
		s.fileTrace.mu.Lock()
		if s.fileTrace.key == key {
			s.fileTrace.commits, s.fileTrace.complete = commits, len(commits) < wanted
		}
		s.fileTrace.mu.Unlock()
	}
	// The caller puts real parents in place, which must not change the memo.
	return slices.Clone(commits[:min(limit, len(commits))]), nil
}

// readTracedHistory lists the first limit commits of a file's segments, newest
// first: every commit that changed one of its names, on any branch, and the
// merges that differ from all their parents. showPulls adds the merges that
// brought a change in, for a history opened from a commit that may be one.
func (s *gitSession) readTracedHistory(ctx context.Context, segments []fileSegment, limit int, showPulls bool) ([]Commit, error) {
	// Names read from the same revisions share a log.
	var revs, names [][]string
	for _, segment := range segments {
		i := slices.IndexFunc(revs, func(r []string) bool { return slices.Equal(r, segment.revs) })
		if i < 0 {
			i = len(revs)
			revs, names = append(revs, segment.revs), append(names, nil)
		}
		names[i] = append(names[i], segment.name)
	}
	// Each log is a walk of its own, so they run side by side.
	logs := make([][]datedCommit, 2*len(revs))
	errs := make([]error, len(logs))
	reads := s.newReadGroup(4)
	for i := range revs {
		merges := []string{"--merges"}
		if showPulls {
			merges = append(merges, "--show-pulls")
		}
		for j, filter := range [][]string{{"--full-history", "--no-merges"}, merges} {
			args := []string{"log", "--no-patch", "--no-show-signature",
				"--max-count=" + strconv.Itoa(limit), "--format=%ct%x1f" + strings.TrimPrefix(commitLogFormat, "--format=")}
			args = append(append(append(args, filter...), revs[i]...), "--")
			args = append(args, names[i]...)
			reads.Go(func() {
				output, err := s.fileGit(ctx, args...)
				logs[2*i+j], errs[2*i+j] = parseDatedCommitLog(output), err
			})
		}
	}
	if err := reads.Wait(); err != nil {
		return nil, err
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return mergeDatedLogs(logs, limit), nil
}

func parseDatedCommitLog(output string) []datedCommit {
	var commits []datedCommit
	for line := range strings.SplitSeq(output, "\n") {
		date, rest, _ := strings.Cut(line, "\x1f")
		commit, ok := parseCommitLine(rest)
		if !ok {
			continue
		}
		committed, _ := strconv.ParseInt(date, 10, 64)
		commits = append(commits, datedCommit{commit, committed})
	}
	return commits
}

// mergeDatedLogs interleaves logs by date without reordering any of them, so
// the first n commits of the result need only the first n of each log, and
// pages stay the same however far they are read. Where commit dates run
// backwards, a merge may land a row away from where a single log would put it.
func mergeDatedLogs(logs [][]datedCommit, limit int) []Commit {
	var merged []Commit
	seen := map[string]bool{}
	for len(merged) < limit {
		newest := -1
		for i, log := range logs {
			if len(log) > 0 && (newest < 0 || log[0].committed > logs[newest][0].committed) {
				newest = i
			}
		}
		if newest < 0 {
			break
		}
		commit := logs[newest][0].Commit
		logs[newest] = logs[newest][1:]
		if !seen[commit.Hash] {
			seen[commit.Hash] = true
			merged = append(merged, commit)
		}
	}
	return merged
}
