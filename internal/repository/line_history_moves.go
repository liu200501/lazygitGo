package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Git's line log follows lines where they are: code that a commit moved, within
// a file or from another one, looks added there, and the history of it stops at
// the move. A line history goes on from where such code came from.

// lineMoveWeight is how many letters and digits a run of lines needs to count
// as moved: Git's own measure for copies. Shorter runs, such as braces and
// blank lines, are alike all over a tree.
const lineMoveWeight = 40

// lineMoveReaders bounds the line logs that run side by side.
const lineMoveReaders = 4

// lineSource is a range of lines of a file as revision has it.
type lineSource struct {
	revision, path string
	first, last    int
}

// movedHistory reads the commits that changed the lines of found before they
// were moved to where found has them, and before the moves of those in turn.
// exclude is a revision whose history is left out, or empty. It gives none of
// the commits in found. An error from Git leaves out what it would have read.
func (s *gitSession) movedHistory(ctx context.Context, r lineHistoryRange, found []LineChange) []LineChange {
	exclude, tip, ranged := strings.Cut(r.revisions, "..")
	if !ranged {
		exclude, tip = "", r.revisions
	}
	known := make(map[string]bool, len(found))
	for _, change := range found {
		known[change.Commit.Hash] = true
	}
	searched := map[lineSource]bool{}
	var sources, short []lineSource
	var added []LineChange
	if !ranged {
		// Lines copied from another file of the same commit, which Git's blame
		// finds by comparing within that commit.
		sources, short = s.blameOrigins(ctx, r.path, r.first, r.last, tip, known)
	}
	for frontier := found; (len(frontier) > 0 || len(sources) > 0) && ctx.Err() == nil; {
		sources = append(sources, s.moveSources(ctx, frontier)...)
		var fresh []lineSource
		for _, source := range sources {
			if !searched[source] {
				searched[source] = true
				fresh = append(fresh, source)
			}
		}
		sources, frontier = nil, nil
		for _, change := range s.logSources(ctx, fresh, exclude) {
			if !known[change.Commit.Hash] {
				known[change.Commit.Hash] = true
				change.Source, change.From = LineFromBeforeMove, readPatchPath(change.Patch)
				added = append(added, change)
				frontier = append(frontier, change)
			}
		}
	}
	// A line or two can look like others elsewhere: the commit blame names is
	// listed, and the history of those others is not gone into.
	for _, source := range short {
		if known[source.revision] || ctx.Err() != nil {
			continue
		}
		writer := blameWriter{hash: source.revision, file: source.path, first: source.first, last: source.last}
		if change, ok := s.writerChange(ctx, writer); ok {
			known[source.revision] = true
			change.Source = LinePossiblyRelated
			added = append(added, change)
		}
	}
	return added
}

// readPatchPath is the file a line log's patch leaves the lines in.
func readPatchPath(patch string) string {
	for line := range strings.SplitSeq(patch, "\n") {
		if name, ok := strings.CutPrefix(line, "+++ b/"); ok {
			return name
		}
	}
	return ""
}

// logSources runs Git's line log over the sources, one for each revision.
func (s *gitSession) logSources(ctx context.Context, sources []lineSource, exclude string) []LineChange {
	var revisions []string
	ranges := map[string][]lineSource{}
	for _, source := range sources {
		if ranges[source.revision] == nil {
			revisions = append(revisions, source.revision)
		}
		ranges[source.revision] = append(ranges[source.revision], source)
	}
	results := make([][]LineChange, len(revisions))
	slots := make(chan struct{}, lineMoveReaders)
	var wait sync.WaitGroup
	for i, revision := range revisions {
		slots <- struct{}{}
		wait.Add(1)
		go func() {
			defer func() { <-slots; wait.Done() }()
			defer safego.Recover()
			args := append(slices.Clone(lineHistoryConfig), "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature")
			args = append(args, lineHistoryRenames...)
			args = append(args, "--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02%b%x02")
			for _, source := range ranges[revision] {
				args = append(args, fmt.Sprintf("-L%d,%d:%s", source.first, source.last, source.path))
			}
			args = append(args, revision)
			if exclude != "" {
				args = append(args, "^"+exclude)
			}
			out, err := s.historyChangeGit(ctx, "", append(args, "--")...)
			if err == nil {
				results[i] = parseLineHistory(out)
			}
		}()
	}
	wait.Wait()
	return slices.Concat(results...)
}

// addedRun is a run of lines that a commit's change to the tracked lines added.
type addedRun struct {
	path  string
	lines []string
}

// removedRun is a run of lines a commit removed, and where its parent had it.
type removedRun struct {
	path  string
	first int
	lines []string
}

// trackedChange is what a line log's patch says about one commit: the lines it
// added to the tracked ranges, and the old ranges the log goes on to follow.
type trackedChange struct {
	added    []addedRun
	followed []removedRun
}

func readTrackedChange(patch string) trackedChange {
	var change trackedChange
	var path, oldPath string
	var run []string
	flush := func() {
		if lineWeight(run) >= lineMoveWeight {
			change.added = append(change.added, addedRun{path, run})
		}
		run = nil
	}
	inHunk := false
	for line := range strings.SplitSeq(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			inHunk = false
		case !inHunk && strings.HasPrefix(line, "--- "):
			oldPath = strings.TrimPrefix(strings.TrimPrefix(line, "--- "), "a/")
		case !inHunk && strings.HasPrefix(line, "+++ "):
			path = strings.TrimPrefix(strings.TrimPrefix(line, "+++ "), "b/")
		case strings.HasPrefix(line, "@@"):
			flush()
			inHunk = true
			// "@@ -12,3 +14,5 @@": the old range is followed already.
			fields := strings.Fields(line)
			if len(fields) > 1 {
				start, count, found := strings.Cut(strings.TrimPrefix(fields[1], "-"), ",")
				first, _ := strconv.Atoi(start)
				length := 1
				if found {
					length, _ = strconv.Atoi(count)
				}
				if length > 0 {
					change.followed = append(change.followed, removedRun{path: oldPath, first: first, lines: make([]string, length)})
				}
			}
		case inHunk && strings.HasPrefix(line, "+"):
			run = append(run, line[1:])
		default:
			flush()
		}
	}
	flush()
	return change
}

// moveSources finds, for the lines the changes added, where the same commit
// removed them from.
func (s *gitSession) moveSources(ctx context.Context, changes []LineChange) []lineSource {
	tracked := map[string]trackedChange{}
	var hashes []string
	for _, change := range changes {
		if t := readTrackedChange(change.Patch); len(t.added) > 0 {
			tracked[change.Commit.Hash] = t
			hashes = append(hashes, change.Commit.Hash)
		}
	}
	if len(hashes) == 0 {
		return nil
	}
	// One Git reads them all. A root commit removes nothing, and would be
	// printed as the whole tree.
	args := append(slices.Clone(lineHistoryConfig), "-c", "log.showRoot=false", "log", "--no-walk=unsorted", "--stdin",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature", "--diff-merges=off", "-p", "-U0",
		"--format=%x01%x01%H%x02%P%x02")
	args = append(args, lineHistoryRenames...)
	out, err := s.historyChangeGit(ctx, strings.Join(hashes, "\n")+"\n", args...)
	if err != nil {
		return nil
	}
	var sources []lineSource
	for record := range strings.SplitSeq(out, "\x01\x01") {
		fields := strings.SplitN(record, "\x02", 3)
		if len(fields) != 3 {
			continue
		}
		parents := strings.Fields(fields[1])
		change, ok := tracked[fields[0]]
		if !ok || len(parents) != 1 {
			continue
		}
		sources = append(sources, matchMoves(parents[0], change, removedRuns(fields[2]))...)
	}
	return sources
}

// removedRuns are the lines a diff with no context removes.
func removedRuns(patch string) []removedRun {
	var runs []removedRun
	var path string
	next, inHunk, open := 0, false, false
	for line := range strings.SplitSeq(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			inHunk, open, path = false, false, ""
		case !inHunk && strings.HasPrefix(line, "--- a/"):
			path = strings.TrimPrefix(line, "--- a/")
		case strings.HasPrefix(line, "@@"):
			inHunk, open = true, false
			if fields := strings.Fields(line); len(fields) > 1 {
				start, _, _ := strings.Cut(strings.TrimPrefix(fields[1], "-"), ",")
				next, _ = strconv.Atoi(start)
			}
		case inHunk && path != "" && strings.HasPrefix(line, "-"):
			if !open {
				runs = append(runs, removedRun{path: path, first: next})
				open = true
			}
			runs[len(runs)-1].lines = append(runs[len(runs)-1].lines, line[1:])
			next++
		}
	}
	return runs
}

// matchMoves finds the runs of added lines among the removed ones, leading and
// trailing blanks aside, and gives where parent had them.
func matchMoves(parent string, change trackedChange, removed []removedRun) []lineSource {
	type place struct{ run, line int }
	places := map[string][]place{}
	for i, run := range removed {
		for j, line := range run.lines {
			if key := strings.TrimSpace(line); key != "" {
				places[key] = append(places[key], place{i, j})
			}
		}
	}
	followed := func(path string, first, last int) bool {
		return slices.ContainsFunc(change.followed, func(f removedRun) bool {
			return f.path == path && first >= f.first && last < f.first+len(f.lines)
		})
	}
	var sources []lineSource
	for _, added := range change.added {
		keys := make([]string, len(added.lines))
		for i, line := range added.lines {
			keys[i] = strings.TrimSpace(line)
		}
		// From each line, the longest run found anywhere among the removed; the
		// search goes on after it.
		for at := 0; at < len(keys); {
			best, from := 0, place{}
			for _, p := range places[keys[at]] {
				lines := removed[p.run].lines
				n := 1
				for at+n < len(keys) && p.line+n < len(lines) && strings.TrimSpace(lines[p.line+n]) == keys[at+n] {
					n++
				}
				if n > best {
					best, from = n, p
				}
			}
			if best == 0 || lineWeight(keys[at:at+best]) < lineMoveWeight {
				at++
				continue
			}
			run := removed[from.run]
			first := run.first + from.line
			if !followed(run.path, first, first+best-1) {
				sources = append(sources, lineSource{parent, run.path, first, first + best - 1})
			}
			at += best
		}
	}
	return sources
}

func lineWeight(lines []string) int {
	n := 0
	for _, line := range lines {
		for _, c := range line {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				n++
			}
		}
	}
	return n
}

// blameOrigins are where blame, following moves and copies within each commit,
// says the lines were written, for the commits not in known: runs long enough
// to follow, and the shorter ones.
func (s *gitSession) blameOrigins(ctx context.Context, path string, first, last int, revision string, known map[string]bool) (long, short []lineSource) {
	out, err := s.historyChangeGit(ctx, "", "-c", "blame.ignoreRevsFile=", "-c", "blame.markIgnoredLines=false",
		"blame", "--line-porcelain", "-M", "-C", fmt.Sprintf("-L%d,%d", first, last), revision, "--", path)
	if err != nil {
		return nil, nil
	}
	var sources []lineSource
	var texts [][]string
	var at lineSource
	for line := range strings.SplitSeq(out, "\n") {
		if text, ok := strings.CutPrefix(line, "\t"); ok {
			if at.revision == "" || known[at.revision] {
				continue
			}
			if n := len(sources); n > 0 && sources[n-1].revision == at.revision && sources[n-1].path == at.path && sources[n-1].last+1 == at.first {
				sources[n-1].last = at.first
				texts[n-1] = append(texts[n-1], text)
			} else {
				sources = append(sources, at)
				texts = append(texts, []string{text})
			}
			continue
		}
		if name, ok := strings.CutPrefix(line, "filename "); ok {
			if decoded, err := strconv.Unquote(name); err == nil && strings.HasPrefix(name, "\"") {
				name = decoded
			}
			at.path = name
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && len(fields[0]) >= 40 && isHex(fields[0]) {
			original, err := strconv.Atoi(fields[1])
			if err == nil {
				at = lineSource{revision: fields[0], first: original, last: original}
			}
		}
	}
	for i, source := range sources {
		if lineWeight(texts[i]) >= lineMoveWeight {
			long = append(long, source)
		} else {
			short = append(short, source)
		}
	}
	return long, short
}
