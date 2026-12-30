package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LineHistoryLimit bounds how many commits a line history reads.
const LineHistoryLimit = 100

// ErrLinesNotCommitted says every chosen line is new in the working tree, so
// no commit has touched it yet.
var ErrLinesNotCommitted = errors.New("these lines are not committed yet")

// ErrLinesGone says the chosen lines have no counterpart on the branch searched:
// the branch removed them, or the file.
var ErrLinesGone = errors.New("these lines no longer exist on that branch")

// ErrFileNotOnBranch says the branch searched has no copy of the file, under
// this name or one it was renamed from.
var ErrFileNotOnBranch = errors.New("that branch has no such file")

// ErrBranchGone says the branch or revision searched does not exist.
var ErrBranchGone = errors.New("that branch was not found")

// ErrLinesPastEnd says the first chosen line is past the end of the file.
var ErrLinesPastEnd = errors.New("the file has fewer lines than that")

// ErrLinesAddedLocally says the chosen lines were added after the branch
// searched split from this one, so that branch cannot have changed them.
var ErrLinesAddedLocally = errors.New("these lines were added after the branches split")

// ErrNoCommonBase says the branch searched shares no history with HEAD.
var ErrNoCommonBase = errors.New("that branch shares no history with this one")

// LineChange is one commit that changed a range of lines, with its change to
// those lines alone.
type LineChange struct {
	Commit Commit
	// Patch is the diff Git reports for the range in this commit.
	Patch string
	// Body is the commit message after its subject.
	Body string
	// Source says how a commit Git's line log did not reach was found.
	Source LineChangeSource
	// From is the file that held the lines, for LineFromBeforeMove.
	From string
	// Only the last record of a full Git page carries the continuation.
	next *lineHistoryRange
}

// LineChangeSource tells apart the commits of a line history by how surely
// they are about the lines.
type LineChangeSource uint8

const (
	// LineLogged changed the lines where they are, or wrote them as blame says.
	LineLogged LineChangeSource = iota
	// LineFromBeforeMove changed the code before it was moved or copied to
	// where the lines are.
	LineFromBeforeMove
	// LinePossiblyRelated is named by blame for so little text that it may
	// only look like the lines.
	LinePossiblyRelated
)

type lineHistoryRange struct {
	path, revisions string
	first, last     int
}

// LineHistoryContinuation follows the same immutable revisions and mapped
// lines even if a fetch or edit happens between pages.
type LineHistoryContinuation interface {
	LineHistoryAfter(ctx context.Context, listed []LineChange, publish func([]LineChange)) ([]LineChange, error)
}

func (s *gitSession) LineHistoryAfter(ctx context.Context, listed []LineChange, publish func([]LineChange)) ([]LineChange, error) {
	if len(listed) == 0 || listed[len(listed)-1].next == nil {
		return nil, nil
	}
	r := listed[len(listed)-1].next
	return s.readLinePage(ctx, *r, len(listed), listed, publish)
}

// LineHistorySession follows a range of lines back through the history.
type LineHistorySession interface {
	// LineHistory takes the first and last line, counted from 1, as they are in
	// the file in the working tree. publish, when set, gets the changes found so
	// far while Git is still walking older history.
	LineHistory(ctx context.Context, path string, first, last int, publish func([]LineChange)) ([]LineChange, error)
}

// LineHistoryPagedSession reads the history a page at a time: skip is how many
// of the newest commits a first read already gave, and a read returns the next
// LineHistoryLimit after them. ref is as for LineHistoryOn, empty for HEAD.
// For another branch, sinceSplit keeps to what it did after it split from HEAD;
// without it the branch's whole history of the lines is read.
type LineHistoryPagedSession interface {
	LineHistoryFrom(ctx context.Context, path string, first, last int, ref string, skip int, sinceSplit bool, publish func([]LineChange)) ([]LineChange, error)
}

// LineHistoryOnSession follows a range of lines onto another branch: the
// commits there that changed them since it split from HEAD.
type LineHistoryOnSession interface {
	// LineHistoryOn is LineHistory for ref. The lines are carried back to the
	// commit where HEAD and ref split, and on to ref's copy of the file. It
	// changes no ref, HEAD, index or file. An empty ref or HEAD reads HEAD's own
	// history.
	LineHistoryOn(ctx context.Context, path string, first, last int, ref string, publish func([]LineChange)) ([]LineChange, error)
}

// LineHistoryOn implements LineHistoryOnSession.
func (s *gitSession) LineHistoryOn(ctx context.Context, path string, first, last int, ref string, publish func([]LineChange)) ([]LineChange, error) {
	return s.LineHistoryFrom(ctx, path, first, last, ref, 0, true, publish)
}

// LineHistoryFrom implements LineHistoryPagedSession.
func (s *gitSession) LineHistoryFrom(ctx context.Context, path string, first, last int, ref string, skip int, sinceSplit bool, publish func([]LineChange)) ([]LineChange, error) {
	ref = strings.TrimSpace(ref)
	head := "HEAD"
	if s.jj.enabled() {
		// HEAD in a colocated repo normally points at @'s first parent.
		// Resolve both ends against the operation that supplied the range.
		if ref == "" || ref == "HEAD" {
			ref = "@"
		}
		from, to, native, err := s.jjCompareRevisions(ctx, "@", ref)
		if err != nil {
			return nil, err
		}
		if native {
			return nil, ErrJJLineConflict
		}
		head = from
		if ref == "@" {
			ref = ""
		} else {
			ref = to
		}
	}
	changes, err := s.lineHistoryFromAt(ctx, path, first, last, head, ref, skip, sinceSplit, publish)
	if err != nil || !s.jj.enabled() || len(changes) == 0 {
		return changes, err
	}
	ids := make([]string, 0, len(changes))
	for _, change := range changes {
		ids = append(ids, jjIDRevset(change.Commit.Hash))
	}
	entries, err := s.jjLog(ctx, strings.Join(ids, " | "), len(ids))
	if err != nil {
		return nil, err
	}
	commits := make(map[string]Commit, len(entries))
	for _, entry := range entries {
		commits[entry.Commit.CommitID] = entry.commit()
	}
	for i, change := range changes {
		if commit, ok := commits[change.Commit.Hash]; ok {
			changes[i].Commit = commit
		}
	}
	return changes, nil
}

var ErrJJLineConflict = errors.New("line history requires revisions without jj conflicts")

func (s *gitSession) lineHistoryFromAt(ctx context.Context, path string, first, last int, head, ref string, skip int, sinceSplit bool, publish func([]LineChange)) ([]LineChange, error) {
	if head == "HEAD" {
		// Diff, blob lookup, log and blame must refer to the same checkout.
		var err error
		head, err = s.resolveHistoryRef(ctx, head)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !s.headHasCommit() {
				return nil, ErrLinesNotCommitted
			}
			return nil, err
		}
	}
	if ref == "" || ref == "HEAD" {
		return s.lineHistory(ctx, path, first, last, head, skip, publish)
	}
	if path == "" || strings.ContainsRune(path, 0) || first < 1 || last < first {
		return nil, fmt.Errorf("line history: choose lines of a file")
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\x00\n") {
		return nil, fmt.Errorf("invalid revision %q", ref)
	}
	read := func(args ...string) (string, error) {
		out, err := s.historyChangeGit(ctx, "", args...)
		return strings.TrimSpace(out), err
	}
	tip, err := s.resolveHistoryRef(ctx, ref)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrBranchGone
	}
	if !sinceSplit {
		if tip == head {
			return s.lineHistory(ctx, path, first, last, head, skip, publish)
		}
		return s.lineHistoryOfBranch(ctx, path, first, last, head, tip, skip, publish)
	}
	base, err := read("merge-base", head, tip)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || base == "" {
		return nil, ErrNoCommonBase
	}
	if base == tip {
		// The branch has nothing HEAD lacks.
		return nil, nil
	}
	// Working tree to HEAD, HEAD to the split, then the split to the branch.
	headPath, from, to, err := s.committedRange(ctx, path, first, last, head)
	if err != nil {
		return nil, err
	}
	basePath, from, to, ok, err := s.carryLines(ctx, base, head, headPath, from, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrLinesAddedLocally
	}
	// The split is the newer side here, so the lines come out as the branch's
	// copy of the file has them.
	tipPath, from, to, ok, err := s.carryLines(ctx, tip, base, basePath, from, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, missingOnBranch(tipPath)
	}
	return s.logLines(ctx, tipPath, from, to, base+".."+tip, skip, publish)
}

// LineHistory reads the commits reachable from HEAD that changed the lines,
// newest first, following them as they moved within the file.
func (s *gitSession) LineHistory(ctx context.Context, path string, first, last int, publish func([]LineChange)) ([]LineChange, error) {
	return s.LineHistoryFrom(ctx, path, first, last, "", 0, false, publish)
}

func (s *gitSession) lineHistory(ctx context.Context, path string, first, last int, head string, skip int, publish func([]LineChange)) ([]LineChange, error) {
	if path == "" || strings.ContainsRune(path, 0) || first < 1 || last < first {
		return nil, fmt.Errorf("line history: choose lines of a file")
	}
	// Git reads the range in HEAD's copy of the file, so lines are carried
	// back over what has not been committed.
	headPath, first, last, err := s.committedRange(ctx, path, first, last, head)
	if err != nil {
		return nil, err
	}
	return s.logLines(ctx, headPath, first, last, head, skip, publish)
}

// missingOnBranch tells a file the branch lacks from lines it lacks: carrying
// gives no name for the former.
func missingOnBranch(path string) error {
	if path == "" {
		return ErrFileNotOnBranch
	}
	return ErrLinesGone
}

// committedRange carries the chosen lines of the working tree to head, and
// ends them where head's copy of the file does.
func (s *gitSession) committedRange(ctx context.Context, path string, first, last int, head string) (string, int, int, error) {
	headPath, from, to, ok, err := s.carryLines(ctx, head, "", path, first, last)
	if err != nil {
		return "", 0, 0, err
	}
	if !ok {
		return "", 0, 0, ErrLinesNotCommitted
	}
	lines, err := s.blobLines(ctx, head, headPath)
	if err != nil {
		return "", 0, 0, err
	}
	if from > len(lines) {
		return "", 0, 0, ErrLinesPastEnd
	}
	return headPath, from, min(to, len(lines)), nil
}

// blobLines are the lines of the file at path in revision.
func (s *gitSession) blobLines(ctx context.Context, revision, path string) ([]string, error) {
	out, err := s.historyChangeGit(ctx, "", "cat-file", "blob", revision+":"+path)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n"), nil
}

// soleBlock is where block starts in lines, counted from 1, or 0 when it is
// not there exactly once.
func soleBlock(lines, block []string) int {
	found := 0
	for i := 0; i+len(block) <= len(lines); i++ {
		if lines[i] == block[0] && slices.Equal(lines[i:i+len(block)], block) {
			if found != 0 {
				return 0
			}
			found = i + 1
		}
	}
	return found
}

// The settings of a user that would change what a line history finds are
// overridden by these: renames are followed however many a commit holds.
var lineHistoryRenames = []string{"-M", "-l0"}

// lineHistoryConfig precedes the log that follows the lines, which takes some
// of these from the configuration alone: Git's line tracing heeds
// diff.renameLimit over -l0. The rest decide where its hunks fall and how they
// are written.
var lineHistoryConfig = []string{"-c", "diff.renames=true", "-c", "diff.renameLimit=0",
	"-c", "diff.algorithm=myers", "-c", "diff.interHunkContext=0", "-c", "diff.context=3",
	"-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false", "-c", "diff.relative=false"}

// logLines reads the commits of revisions that changed lines first to last of
// the file at path, as its newest revision has them.
func (s *gitSession) logLines(ctx context.Context, path string, first, last int, revisions string, skip int, publish func([]LineChange)) ([]LineChange, error) {
	return s.readLinePage(ctx, lineHistoryRange{path, revisions, first, last}, skip, nil, publish)
}

func (s *gitSession) readLinePage(ctx context.Context, r lineHistoryRange, skip int, listed []LineChange, publish func([]LineChange)) ([]LineChange, error) {
	stream := &lineHistoryStream{publish: publish}
	args := append(slices.Clone(lineHistoryConfig), "log", "--no-color", "--no-ext-diff", "--no-textconv", "--no-show-signature")
	args = append(args, lineHistoryRenames...)
	args = append(args,
		"--max-count="+strconv.Itoa(LineHistoryLimit), "--skip="+strconv.Itoa(max(skip, 0)),
		"--format=%x01%x01%H%x02%h%x02%an%x02%ae%x02%at%x02%s%x02%b%x02",
		fmt.Sprintf("-L%d,%d:%s", r.first, r.last, r.path), r.revisions, "--")
	if err := s.historyChangeGitTo(ctx, nil, "", stream, args...); err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	page := parseLineHistory(stream.output.String())
	if len(page) == LineHistoryLimit {
		page[len(page)-1].next = &r
	}
	page = s.completeLineHistory(ctx, r, skip, listed, page, publish)
	return page, ctx.Err()
}

// carryLines carries lines first to last of the file at path back from the
// revision newer, the working tree when empty, to older. It gives the name the
// file had there, which a rename in between changes, and reports false when the
// file, then with no name, or all of the lines are not in older.
func (s *gitSession) carryLines(ctx context.Context, older, newer, path string, first, last int) (string, int, int, bool, error) {
	// Hunks must hold what changed and no more, and a file Git was told not to
	// diff still has lines to count. The algorithm is named so that a setting
	// does not move the lines elsewhere.
	hunks := []string{"-U0", "--inter-hunk-context=0", "--text", "--diff-algorithm=histogram"}
	diff := func(options []string, operands ...string) (string, error) {
		args := append([]string{"--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "--no-textconv"}, lineHistoryRenames...)
		out, err := s.historyChangeGit(ctx, "", append(append(args, options...), operands...)...)
		if err != nil {
			err = fmt.Errorf("line history: %w", err)
		}
		return out, err
	}
	revisions := []string{older}
	if newer != "" {
		revisions = append(revisions, newer)
	}
	exists, err := s.pathIn(ctx, older, path)
	if err != nil {
		return "", 0, 0, false, err
	}
	paths, before := []string{path}, path
	if !exists {
		// Not there under this name: renamed since, or new.
		before = ""
		if newer != "" {
			// The commit that renamed it shows the old name at once, on
			// whichever side it was made.
			if before, err = s.nameBefore(ctx, older, newer, path); err == nil && before == "" {
				before, err = s.nameAfter(ctx, older, newer, path)
			}
			if err != nil {
				return "", 0, 0, false, err
			}
		}
		if before == "" {
			// Comparing whole trees finds the rest. Between releases far apart
			// an unlimited search for renames takes many minutes, so this one is
			// bounded, and by a number no setting changes.
			renames, err := diff([]string{"-l1000", "--name-status", "-z", "--diff-filter=R"}, append(revisions, "--")...)
			if err != nil {
				return "", 0, 0, false, err
			}
			before = renamedFrom(renames, path)
		}
		if before == "" {
			return "", 0, 0, false, nil
		}
		paths = []string{before, path}
	}
	var out string
	if newer == "" {
		out, err = diff(hunks, append(append(revisions, "--"), paths...)...)
	} else {
		// Lines still standing together as they were, in one place of each
		// copy, are there, however much changed around them: a diff of files
		// far apart can pair them with others that look alike.
		now, err := s.blobLines(ctx, newer, path)
		if err != nil {
			return "", 0, 0, false, err
		}
		then, err := s.blobLines(ctx, older, before)
		if err != nil {
			return "", 0, 0, false, err
		}
		if first >= 1 && first <= last && last <= len(now) {
			block := now[first-1 : last]
			if at := soleBlock(then, block); at > 0 && soleBlock(now, block) == first {
				return before, at, at + len(block) - 1, true, nil
			}
		}
		out, err = diff(hunks, older+":"+before, newer+":"+path)
		if err != nil {
			return "", 0, 0, false, err
		}
	}
	if err != nil {
		return "", 0, 0, false, err
	}
	first, last, ok := committedLines(out, first, last)
	return before, first, last, ok, nil
}

// pathIn says revision holds path.
func (s *gitSession) pathIn(ctx context.Context, revision, path string) (bool, error) {
	listed, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "ls-tree", "--name-only", "-z", revision, "--", path)
	if err != nil {
		return false, fmt.Errorf("line history: %w", err)
	}
	return listed != "", nil
}

// renamedFrom is the old name of path among renames listed with -z: each is
// its score, the old name and the new one.
func renamedFrom(renames, path string) string {
	fields := strings.Split(renames, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if fields[i+2] == path {
			return fields[i+1]
		}
	}
	return ""
}

// renamedTo is renamedFrom the other way: the new name of path.
func renamedTo(renames, path string) string {
	fields := strings.Split(renames, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if fields[i+1] == path {
			return fields[i+2]
		}
	}
	return ""
}

// nameBefore follows the renames that led to path, commit by commit from
// newer, to a name older holds. It is empty when there is none.
func (s *gitSession) nameBefore(ctx context.Context, older, newer, path string) (string, error) {
	// Far more renames than a file goes through.
	for range 32 {
		commit, renames, err := s.lastRenames(ctx, "A", older+".."+newer, path)
		if err != nil || commit == "" {
			return "", err
		}
		if path = renamedFrom(renames, path); path == "" {
			return "", nil
		}
		exists, err := s.pathIn(ctx, older, path)
		if err != nil || exists {
			return path, err
		}
		newer = commit + "^"
	}
	return "", nil
}

// nameAfter is nameBefore for a file that older's side renamed: it follows
// the commits that took path away there, to the name older holds.
func (s *gitSession) nameAfter(ctx context.Context, older, newer, path string) (string, error) {
	for range 32 {
		commit, renames, err := s.lastRenames(ctx, "D", newer+".."+older, path)
		if err != nil || commit == "" {
			return "", err
		}
		if path = renamedTo(renames, path); path == "" {
			return "", nil
		}
		exists, err := s.pathIn(ctx, older, path)
		if err != nil || exists {
			return path, err
		}
	}
	return "", nil
}

// lastRenames finds the newest commit of revisions that added ("A") or removed
// ("D") path, and lists the renames it made. Both are empty without one.
func (s *gitSession) lastRenames(ctx context.Context, change, revisions, path string) (string, string, error) {
	found, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "log", "--max-count=1", "--format=%H",
		"--no-show-signature", "--no-renames", "--diff-filter="+change, revisions, "--", path)
	if err != nil {
		return "", "", fmt.Errorf("line history: %w", err)
	}
	commit := strings.TrimSpace(found)
	if commit == "" {
		return "", "", nil
	}
	args := append([]string{"diff-tree", "-r", "--no-commit-id", "--name-status", "-z", "--diff-filter=R"}, lineHistoryRenames...)
	renames, err := s.historyChangeGit(ctx, "", append(args, commit)...)
	if err != nil {
		return "", "", fmt.Errorf("line history: %w", err)
	}
	return commit, renames, nil
}

// lineHistoryPublishEvery spaces out partial results, so a history that comes
// quickly does not redraw the window for every commit.
const lineHistoryPublishEvery = 200 * time.Millisecond

// lineHistoryStream collects Git's output and publishes the commits that are
// complete: all those before the last one that has started.
type lineHistoryStream struct {
	output  bytes.Buffer
	publish func([]LineChange)
	sent    int
	last    time.Time
}

func (w *lineHistoryStream) Write(data []byte) (int, error) {
	w.output.Write(data)
	if w.publish == nil || time.Since(w.last) < lineHistoryPublishEvery {
		return len(data), nil
	}
	if end := bytes.LastIndex(w.output.Bytes(), []byte("\x01\x01")); end > 0 {
		if changes := parseLineHistory(string(w.output.Bytes()[:end])); len(changes) > w.sent {
			w.sent, w.last = len(changes), time.Now()
			w.publish(changes)
		}
	}
	return len(data), nil
}

func parseLineHistory(output string) []LineChange {
	var changes []LineChange
	for record := range strings.SplitSeq(output, "\x01\x01") {
		fields := strings.SplitN(record, "\x02", 8)
		if len(fields) != 8 {
			continue
		}
		when, _ := strconv.ParseInt(fields[4], 10, 64)
		changes = append(changes, LineChange{
			Commit: Commit{Hash: fields[0], ShortHash: fields[1], AuthorName: unsetJJAuthor(fields[2]), AuthorEmail: unsetJJAuthor(fields[3]), UnixTimestamp: when, Subject: fields[5]},
			Body:   strings.TrimSpace(fields[6]),
			Patch:  strings.Trim(fields[7], "\n"),
		})
	}
	return changes
}

// committedLines carries a range of working-tree lines back to HEAD, given the
// diff from HEAD to the working tree with no context. Lines that were changed
// widen to the lines they replaced. It reports false when the range holds only
// added lines.
func committedLines(diff string, first, last int) (int, int, bool) {
	type hunk struct{ oldStart, oldCount, newStart, newCount int }
	var hunks []hunk
	span := func(text string) (int, int) {
		start, count, found := strings.Cut(text[1:], ",")
		from, _ := strconv.Atoi(start)
		length := 1
		if found {
			length, _ = strconv.Atoi(count)
		}
		return from, length
	}
	for line := range strings.SplitSeq(diff, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "@@" {
			continue
		}
		var h hunk
		h.oldStart, h.oldCount = span(fields[1])
		h.newStart, h.newCount = span(fields[2])
		hunks = append(hunks, h)
	}
	// carry maps one new line to HEAD. A line inside a hunk goes to the near or
	// the far end of what the hunk replaced.
	carry := func(line int, end bool) int {
		shift := 0
		for _, h := range hunks {
			// A hunk that only deletes names the line it follows.
			newEnd := h.newStart + max(h.newCount, 1) - 1
			if newEnd < line {
				shift += h.oldCount - h.newCount
				continue
			}
			if h.newCount > 0 && line >= h.newStart {
				if h.oldCount == 0 {
					// Added lines sit after oldStart.
					if end {
						return h.oldStart
					}
					return h.oldStart + 1
				}
				if end {
					return h.oldStart + h.oldCount - 1
				}
				return h.oldStart
			}
			break
		}
		return line + shift
	}
	from, to := carry(first, false), carry(last, true)
	return from, to, from >= 1 && to >= from
}

// lineHistoryOfBranch reads the whole history of the lines on the branch whose
// tip is given: they are carried from the working tree to HEAD, then to the
// tip's copy of the file, and followed back from there.
func (s *gitSession) lineHistoryOfBranch(ctx context.Context, path string, first, last int, head, tip string, skip int, publish func([]LineChange)) ([]LineChange, error) {
	headPath, from, to, err := s.committedRange(ctx, path, first, last, head)
	if err != nil {
		return nil, err
	}
	// HEAD is the newer side here, so the lines come out as the tip has them.
	tipPath, from, to, ok, err := s.carryLines(ctx, tip, head, headPath, from, to)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, missingOnBranch(tipPath)
	}
	return s.logLines(ctx, tipPath, from, to, tip, skip, publish)
}
