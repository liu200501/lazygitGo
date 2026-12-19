package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Git's line log and its blame can differ over lines that look like others
// around them (a blank line, a brace, a comment's edge): where a commit added
// a block, the log may count such a line as one that was always there, while
// blame names the commit that added the block as its writer. A line history
// that must name every commit that wrote the lines adds those writers to
// what the log found.

// lineHistorySeen are the commits the pages of one line history read so far,
// so that the writers the log lacks are told from the commits it gave.
type lineHistorySeen struct {
	mu     sync.Mutex
	key    string
	hashes map[string]bool
	// writers is set once the writers the log lacked were added.
	writers bool
}

// withBlameWriters adds to the page of the line history that ends it the
// commits that blame says wrote the lines and the log did not give. Pages
// before it must have been read by this session, in order, to tell which those
// are; the others are returned as they are.
func (s *gitSession) withBlameWriters(ctx context.Context, path string, first, last int, revisions string, skip int, page []LineChange) []LineChange {
	if strings.Contains(revisions, "..") {
		return page
	}
	key := fmt.Sprintf("%s\x00%s\x00%d\x00%d", revisions, path, first, last)
	seen := &s.lineSeen
	seen.mu.Lock()
	if skip <= 0 || seen.key != key || seen.hashes == nil {
		if skip > 0 {
			seen.mu.Unlock()
			return page
		}
		seen.key, seen.hashes, seen.writers = key, map[string]bool{}, false
	}
	for _, change := range page {
		seen.hashes[change.Commit.Hash] = true
	}
	final := len(page) < LineHistoryLimit && !seen.writers
	known := make(map[string]bool, len(seen.hashes))
	for hash := range seen.hashes {
		known[hash] = true
	}
	seen.mu.Unlock()
	if !final {
		return page
	}
	extras := s.blameWriters(ctx, path, first, last, revisions, known)
	seen.mu.Lock()
	if seen.key == key {
		seen.writers = true
		for _, change := range extras {
			seen.hashes[change.Commit.Hash] = true
		}
	}
	seen.mu.Unlock()
	// Each goes in among the commits by its time, as the log lists them.
	for _, extra := range extras {
		at := len(page)
		for i, change := range page {
			if change.Commit.UnixTimestamp < extra.Commit.UnixTimestamp {
				at = i
				break
			}
		}
		page = append(page, LineChange{})
		copy(page[at+1:], page[at:])
		page[at] = extra
	}
	return page
}

// blameWriter is a commit that wrote some of the lines as they are, where its
// copy of the file has them.
type blameWriter struct {
	hash        string
	file        string
	first, last int
}

// blameWriters reads the commits of revision that wrote lines first to last of
// the file at path, as blame names them, except those in known, with their
// change to the file. It gives none when blame cannot read the lines.
func (s *gitSession) blameWriters(ctx context.Context, path string, first, last int, revision string, known map[string]bool) []LineChange {
	out, err := s.historyChangeGit(ctx, "", "-c", "blame.ignoreRevsFile=", "-c", "blame.markIgnoredLines=false",
		"blame", "--porcelain", fmt.Sprintf("-L%d,%d", first, last), revision, "--", path)
	if err != nil {
		return nil
	}
	var writers []blameWriter
	index := map[string]int{}
	current := -1
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "\t") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && len(fields[0]) >= 40 && isHex(fields[0]) {
			original, err := strconv.Atoi(fields[1])
			if err != nil {
				continue
			}
			i, ok := index[fields[0]]
			if !ok {
				i = len(writers)
				index[fields[0]] = i
				writers = append(writers, blameWriter{hash: fields[0], file: path, first: original, last: original})
			}
			current = i
			w := &writers[i]
			w.first, w.last = min(w.first, original), max(w.last, original)
			continue
		}
		if current >= 0 && strings.HasPrefix(line, "filename ") {
			writers[current].file = strings.TrimPrefix(line, "filename ")
		}
	}
	var extras []LineChange
	for _, w := range writers {
		if known[w.hash] {
			continue
		}
		if change, ok := s.writerChange(ctx, w); ok {
			extras = append(extras, change)
		}
	}
	return extras
}

// writerChange reads the commit, with its change to the file near the lines it
// wrote.
func (s *gitSession) writerChange(ctx context.Context, w blameWriter) (LineChange, bool) {
	args := append(slices.Clone(lineHistoryConfig), "show", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature")
	args = append(args, lineHistoryRenames...)
	args = append(args, "-U3", "--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02%b%x02", w.hash, "--", w.file)
	out, err := s.historyChangeGit(ctx, "", args...)
	if err != nil {
		return LineChange{}, false
	}
	changes := parseLineHistory(out)
	if len(changes) != 1 {
		// A commit with no change to the file in its own name still wrote
		// lines of it: it is named without a diff.
		args = append(slices.Clone(lineHistoryConfig), "show", "--no-color", "--no-show-signature", "-s",
			"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02%b%x02%x02", w.hash)
		out, err = s.historyChangeGit(ctx, "", args...)
		if err != nil {
			return LineChange{}, false
		}
		changes = parseLineHistory(out)
		if len(changes) != 1 {
			return LineChange{}, false
		}
		return changes[0], true
	}
	changes[0].Patch = nearHunks(changes[0].Patch, w.first, w.last)
	return changes[0], true
}

// nearHunks keeps the header and the hunks of a file's diff that touch the
// lines first to last, as the file was after the commit, or all of them when
// none do.
func nearHunks(patch string, first, last int) string {
	lines := strings.Split(patch, "\n")
	var header, kept []string
	var hunk []string
	keep := false
	flush := func() {
		if keep {
			kept = append(kept, hunk...)
		}
		hunk, keep = nil, false
	}
	started := false
	for _, line := range lines {
		if strings.HasPrefix(line, "@@") {
			flush()
			started = true
			if from, count, ok := hunkNewRange(line); ok && from <= last+3 && from+max(count, 1)-1 >= first-3 {
				keep = true
			}
		}
		if started {
			hunk = append(hunk, line)
		} else {
			header = append(header, line)
		}
	}
	flush()
	if len(kept) == 0 {
		return patch
	}
	return strings.Join(append(header, kept...), "\n")
}

func isHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
