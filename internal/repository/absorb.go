package repository

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Absorb puts each staged hunk into the commit of the current branch that it
// belongs to: the newest one that changed those lines or the lines beside them.
// A hunk commutes with every newer commit, so the rewrite cannot conflict. It
// makes new commit objects and moves the branch; the index and the working tree
// are not touched, and what was not absorbed stays staged.

// absorbDepth bounds how many commits of a branch a hunk is looked for in.
const absorbDepth = 50

var (
	// ErrNothingStaged says there is no staged change to absorb.
	ErrNothingStaged = errors.New("stage the changes to absorb first")
	// ErrNothingToAbsorbInto says the branch has no commit that may be rewritten.
	ErrNothingToAbsorbInto = errors.New("there is no commit to absorb into")
	// ErrAbsorbChanged says HEAD or the index moved after the preview was made.
	ErrAbsorbChanged = errors.New("the branch or the staged changes moved since the preview")
)

// AbsorbSession previews and performs an absorb.
type AbsorbSession interface {
	// PlanAbsorb reads where each staged hunk belongs. Without includePushed
	// only commits that no remote has are offered.
	PlanAbsorb(ctx context.Context, includePushed bool) (AbsorbPlan, error)
	// Absorb rewrites the branch. targets names, for each hunk of the plan, an
	// index into its commits, or -1 to leave the hunk staged.
	Absorb(ctx context.Context, plan AbsorbPlan, targets []int) error
}

// AbsorbHunk is one staged change.
type AbsorbHunk struct {
	Path string
	// Line is where the change starts in the staged file, counted from 1.
	Line           int
	Removed, Added []string
	// Target is the commit of the plan the hunk belongs to, or -1 when no
	// commit of it touched those lines.
	Target int
	// Oldest is the oldest commit the hunk may be put into: it can also go into
	// any newer one.
	Oldest int
	// at is where the removed lines start in each commit's copy of the file,
	// counted from 0, for the commits down to Oldest.
	at []int
}

// AbsorbPlan is a preview of an absorb.
type AbsorbPlan struct {
	// Commits are those a hunk may go into, newest first.
	Commits []Commit
	Hunks   []AbsorbHunk
	// Skipped are the staged files that are left alone, such as new, deleted
	// and binary ones.
	Skipped []string
	// Stacked are other branches that point at commits of the plan; they keep
	// pointing at the old ones.
	Stacked []string

	ref, head, index string
}

// run is Git's standard output, as made.
func (s *gitSession) absorbGit(ctx context.Context, stdin string, args ...string) (string, error) {
	return s.historyChangeGit(ctx, stdin, args...)
}

func (s *gitSession) absorbID(ctx context.Context, args ...string) (string, error) {
	out, err := s.absorbGit(ctx, "", args...)
	return strings.TrimSpace(out), err
}

// absorbState is the ref HEAD stands on, its commit and the tree of the index.
func (s *gitSession) absorbState(ctx context.Context) (ref, head, index string, err error) {
	if s.jj.enabled() {
		return "", "", "", fmt.Errorf("absorb: use jj absorb in a jj repository")
	}
	if state := s.workingTreeState(); state.Any() {
		return "", "", "", fmt.Errorf("cannot absorb while a %s is in progress", state.Effective().CommandName())
	}
	// A replaced object reads as its replacement, which a rewrite would keep.
	if replaced, err := s.absorbID(ctx, "for-each-ref", "--count=1", "refs/replace"); err != nil || replaced != "" {
		return "", "", "", fmt.Errorf("absorb: the repository has replaced objects (git replace)")
	}
	if head, err = s.absorbID(ctx, "rev-parse", "--verify", "HEAD^{commit}"); err != nil {
		return "", "", "", ErrNothingToAbsorbInto
	}
	if ref, err = s.absorbID(ctx, "symbolic-ref", "-q", "HEAD"); err != nil {
		if ctx.Err() != nil {
			return "", "", "", ctx.Err()
		}
		ref = "HEAD"
	}
	if index, err = s.absorbID(ctx, "write-tree"); err != nil {
		return "", "", "", fmt.Errorf("absorb: resolve conflicts first: %w", err)
	}
	return ref, head, index, nil
}

// rawChange is one entry of Git's raw diff.
type rawChange struct {
	oldMode, newMode, oldID, newID, status, path string
}

// parseRawChanges reads "-z --raw" output: a header and a path for each file.
func parseRawChanges(fields []string) []rawChange {
	var changes []rawChange
	for i := 0; i+1 < len(fields); i++ {
		header := strings.Fields(strings.TrimLeft(fields[i], "\n"))
		if len(header) != 5 || !strings.HasPrefix(header[0], ":") {
			continue
		}
		changes = append(changes, rawChange{header[0][1:], header[1], header[2], header[3], header[4], fields[i+1]})
		i++
	}
	return changes
}

// lineSpan is a half-open range of lines counted from 0.
type lineSpan struct{ start, end int }

type spanHunk struct{ old, new lineSpan }

// blobHunks are the changes from one blob to another, with no context.
func (s *gitSession) blobHunks(ctx context.Context, older, newer string) ([]spanHunk, error) {
	out, err := s.absorbGit(ctx, "", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--text",
		"-U0", "--inter-hunk-context=0", "--diff-algorithm=histogram", older, newer)
	if err != nil {
		return nil, err
	}
	var hunks []spanHunk
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "@@" {
			continue
		}
		span := func(text string) lineSpan {
			from, count, found := strings.Cut(text[1:], ",")
			start, _ := strconv.Atoi(from)
			length := 1
			if found {
				length, _ = strconv.Atoi(count)
			}
			if length == 0 {
				// An insertion or deletion point names the line it follows.
				return lineSpan{start, start}
			}
			return lineSpan{start - 1, start - 1 + length}
		}
		hunks = append(hunks, spanHunk{span(fields[1]), span(fields[2])})
	}
	return hunks, nil
}

// fileLines are the lines of a blob, each with its newline when it has one.
func (s *gitSession) fileLines(ctx context.Context, id string) ([]string, bool, error) {
	out, err := s.absorbGit(ctx, "", "cat-file", "blob", id)
	if err != nil || strings.IndexByte(out, 0) >= 0 {
		return nil, false, err
	}
	lines := strings.SplitAfter(out, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, true, nil
}

func (s *gitSession) stagedHunks(ctx context.Context) (hunks []AbsorbHunk, spans []lineSpan, skipped []string, err error) {
	out, err := s.absorbGit(ctx, "", "diff", "--cached", "--raw", "-z", "--no-renames", "--no-abbrev", "HEAD", "--")
	if err != nil {
		return nil, nil, nil, err
	}
	changes := parseRawChanges(strings.Split(out, "\x00"))
	if len(changes) == 0 {
		return nil, nil, nil, ErrNothingStaged
	}
	for _, c := range changes {
		if c.status != "M" || c.oldMode != c.newMode || c.oldMode != "100644" && c.oldMode != "100755" {
			skipped = append(skipped, c.path)
			continue
		}
		before, text, err := s.fileLines(ctx, c.oldID)
		if err != nil {
			return nil, nil, nil, err
		}
		after, textAfter, err := s.fileLines(ctx, c.newID)
		if err != nil {
			return nil, nil, nil, err
		}
		if !text || !textAfter {
			skipped = append(skipped, c.path)
			continue
		}
		changed, err := s.blobHunks(ctx, c.oldID, c.newID)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, h := range changed {
			hunks = append(hunks, AbsorbHunk{Path: c.path, Line: h.new.start + 1,
				Removed: before[h.old.start:h.old.end], Added: after[h.new.start:h.new.end], Target: -1})
			spans = append(spans, h.old)
		}
	}
	return hunks, spans, skipped, nil
}

// absorbCommits are the commits of the branch that may be rewritten, newest
// first: down to the first merge, and not those another branch already has.
func (s *gitSession) absorbCommits(ctx context.Context, ref string, includePushed bool) ([]Commit, error) {
	args := []string{"log", "--first-parent", "--no-show-signature", "--max-count=" + strconv.Itoa(absorbDepth),
		"--format=%H%x00%h%x00%P%x00%an%x00%ae%x00%at%x00%s%x00", "HEAD"}
	if !includePushed {
		args = append(args, "--not", "--remotes")
	} else {
		// Stop where the branch left the main one, when this is not it.
		for _, main := range []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
			name := main[strings.LastIndexByte(main, '/')+1:]
			if ref == "refs/heads/"+name {
				continue
			}
			if _, err := s.absorbID(ctx, "rev-parse", "--verify", "-q", main+"^{commit}"); err == nil {
				if target, _ := s.absorbID(ctx, "symbolic-ref", "-q", main); target != "" && ref == "refs/heads/"+strings.TrimPrefix(target, "refs/remotes/origin/") {
					continue
				}
				args = append(args, "--not", main)
				break
			}
		}
	}
	out, err := s.absorbGit(ctx, "", append(args, "--")...)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	fields := strings.Split(out, "\x00")
	for i := 0; i+7 <= len(fields); i += 7 {
		parents := strings.Fields(fields[i+2])
		if len(parents) > 1 {
			break
		}
		when, _ := strconv.ParseInt(fields[i+5], 10, 64)
		commits = append(commits, Commit{Hash: strings.TrimSpace(fields[i]), ShortHash: fields[i+1], Parents: parents,
			AuthorName: fields[i+3], AuthorEmail: fields[i+4], UnixTimestamp: when, Subject: fields[i+6]})
	}
	if len(commits) == 0 {
		return nil, ErrNothingToAbsorbInto
	}
	return commits, nil
}

// PlanAbsorb implements AbsorbSession.
func (s *gitSession) PlanAbsorb(ctx context.Context, includePushed bool) (AbsorbPlan, error) {
	var plan AbsorbPlan
	var err error
	if plan.ref, plan.head, plan.index, err = s.absorbState(ctx); err != nil {
		return plan, err
	}
	hunks, spans, skipped, err := s.stagedHunks(ctx)
	if err != nil {
		return plan, err
	}
	plan.Skipped = skipped
	if plan.Commits, err = s.absorbCommits(ctx, plan.ref, includePushed); err != nil {
		return plan, err
	}

	var paths []string
	for _, h := range hunks {
		if !slices.Contains(paths, h.Path) {
			paths = append(paths, h.Path)
		}
	}
	// What each commit did to those files.
	touched := map[string]rawChange{}
	if len(paths) > 0 {
		args := []string{"--literal-pathspecs", "log", "--no-walk=unsorted", "--stdin", "--raw", "-z", "--no-renames",
			"--no-abbrev", "--no-show-signature", "--diff-merges=off", "--root", "--format=%x01%H", "--"}
		var stdin strings.Builder
		for _, commit := range plan.Commits {
			stdin.WriteString(commit.Hash + "\n")
		}
		out, err := s.absorbGit(ctx, stdin.String(), append(args, paths...)...)
		if err != nil {
			return plan, err
		}
		for record := range strings.SplitSeq(out, "\x01") {
			hash, rest, _ := strings.Cut(record, "\x00")
			for _, c := range parseRawChanges(strings.Split(rest, "\x00")) {
				touched[strings.TrimSpace(hash)+"\x00"+c.path] = c
			}
		}
	}

	read := map[string][]spanHunk{}
	for i := range hunks {
		h, span := &hunks[i], spans[i]
		h.Oldest = len(plan.Commits) - 1
		for n, commit := range plan.Commits {
			h.at = append(h.at, span.start)
			c, changed := touched[commit.Hash+"\x00"+h.Path]
			if !changed {
				continue
			}
			if c.status != "M" {
				// It added the file, or made it something else: the hunk can
				// go no further back.
				h.Oldest = n
				if c.status == "A" {
					h.Target = n
				}
				break
			}
			key := c.oldID + c.newID
			theirs, ok := read[key]
			if !ok {
				if theirs, err = s.blobHunks(ctx, c.oldID, c.newID); err != nil {
					return plan, err
				}
				read[key] = theirs
			}
			shift, meets := 0, false
			for _, t := range theirs {
				switch {
				case span.start <= t.new.end && t.new.start <= span.end:
					meets = true
				case t.new.end < span.start:
					shift += (t.new.end - t.new.start) - (t.old.end - t.old.start)
				}
			}
			if meets {
				h.Target, h.Oldest = n, n
				break
			}
			span.start, span.end = span.start-shift, span.end-shift
		}
	}
	plan.Hunks = hunks

	out, err := s.absorbGit(ctx, "", "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads")
	if err != nil {
		return plan, err
	}
	for line := range strings.SplitSeq(out, "\n") {
		id, name, _ := strings.Cut(line, " ")
		if name != plan.ref && slices.ContainsFunc(plan.Commits, func(c Commit) bool { return c.Hash == id }) {
			plan.Stacked = append(plan.Stacked, strings.TrimPrefix(name, "refs/heads/"))
		}
	}
	return plan, ctx.Err()
}

// Absorb implements AbsorbSession.
func (s *gitSession) Absorb(ctx context.Context, plan AbsorbPlan, targets []int) error {
	if len(targets) != len(plan.Hunks) {
		return fmt.Errorf("absorb: the preview and its choices differ")
	}
	oldest, count := -1, 0
	for i, target := range targets {
		if target < 0 {
			continue
		}
		if target > plan.Hunks[i].Oldest || target >= len(plan.Commits) {
			return fmt.Errorf("absorb: a hunk cannot go into a commit older than the lines it changes")
		}
		oldest, count = max(oldest, target), count+1
	}
	if count == 0 {
		return fmt.Errorf("absorb: no hunk was chosen")
	}
	summary := "Absorb staged changes"
	return s.mutateRef(ctx, OperationAbsorb, summary, plan.ref, func() error {
		unchanged := func() error {
			ref, head, index, err := s.absorbState(ctx)
			if err != nil {
				return err
			}
			if ref != plan.ref || head != plan.head || index != plan.index {
				return ErrAbsorbChanged
			}
			return nil
		}
		if err := unchanged(); err != nil {
			return err
		}
		tip, err := s.rewriteAbsorbed(ctx, plan, targets, oldest)
		if err != nil {
			return fmt.Errorf("absorb: %w", err)
		}
		// With nothing left out, the new branch must hold exactly what was
		// staged.
		if count == len(plan.Hunks) && len(plan.Skipped) == 0 {
			if tree, err := s.absorbID(ctx, "rev-parse", tip+"^{tree}"); err != nil || tree != plan.index {
				return fmt.Errorf("absorb: the rewritten history does not hold the staged files; nothing was changed")
			}
		}
		if err := unchanged(); err != nil {
			return err
		}
		// The reflog message lets Undo take it back softly, which leaves the
		// changes staged again.
		_, err = s.absorbGit(ctx, "", "update-ref", "-m", "absorb: "+strconv.Itoa(count)+" staged changes", plan.ref, tip, plan.head)
		return err
	})
}

// rewriteAbsorbed makes the new commits from plan.Commits[oldest] up, and
// gives the newest of them.
func (s *gitSession) rewriteAbsorbed(ctx context.Context, plan AbsorbPlan, targets []int, oldest int) (string, error) {
	sign, _ := s.absorbID(ctx, "config", "--bool", "commit.gpgsign")
	parent := ""
	if parents := plan.Commits[oldest].Parents; len(parents) > 0 {
		parent = parents[0]
	}
	// Most files are the same in one commit as in the next, and a repository
	// has many of them: what was made once is not made again.
	blobs, trees := map[string]string{}, map[string]string{}
	for n := oldest; n >= 0; n-- {
		commit := plan.Commits[n]
		// The hunks this commit holds: its own and those of older ones.
		edits := map[string][]int{}
		for i, target := range targets {
			if target >= n {
				edits[plan.Hunks[i].Path] = append(edits[plan.Hunks[i].Path], i)
			}
		}
		ids, err := s.blobsAt(ctx, commit.Hash, slices.Sorted(maps.Keys(edits)))
		if err != nil {
			return "", err
		}
		files := map[string]string{}
		for path, hunks := range edits {
			id, ok := ids[path]
			if !ok {
				return "", fmt.Errorf("%s is not in %s", path, commit.ShortHash)
			}
			// From the end, so that earlier positions stay true.
			slices.SortFunc(hunks, func(a, b int) int {
				x, y := plan.Hunks[a], plan.Hunks[b]
				if x.at[n] != y.at[n] {
					return y.at[n] - x.at[n]
				}
				return len(y.Removed) - len(x.Removed)
			})
			key := id
			for _, i := range hunks {
				key += " " + strconv.Itoa(i) + "@" + strconv.Itoa(plan.Hunks[i].at[n])
			}
			if files[path], ok = blobs[key]; ok {
				continue
			}
			lines, _, err := s.fileLines(ctx, id)
			if err != nil {
				return "", err
			}
			for _, i := range hunks {
				h := plan.Hunks[i]
				from, to := h.at[n], h.at[n]+len(h.Removed)
				if from < 0 || to > len(lines) || !slices.Equal(lines[from:to], h.Removed) {
					return "", fmt.Errorf("%s does not hold the expected lines in %s", path, commit.ShortHash)
				}
				lines = slices.Replace(lines, from, to, h.Added...)
			}
			blob, err := s.absorbGit(ctx, strings.Join(lines, ""), "hash-object", "-w", "--stdin", "--no-filters")
			if err != nil {
				return "", err
			}
			files[path] = strings.TrimSpace(blob)
			blobs[key] = files[path]
		}
		root, err := s.absorbID(ctx, "rev-parse", "--verify", commit.Hash+"^{tree}")
		if err != nil {
			return "", err
		}
		tree, err := s.treeWith(ctx, root, files, trees)
		if err != nil {
			return "", err
		}
		if parent, err = s.commitAgain(ctx, commit.Hash, tree, parent, sign == "true"); err != nil {
			return "", err
		}
	}
	return parent, nil
}

// blobsAt are the blobs a commit holds at paths.
func (s *gitSession) blobsAt(ctx context.Context, commit string, paths []string) (map[string]string, error) {
	args := []string{"--literal-pathspecs", "ls-tree", "-z", "--full-tree", commit, "--"}
	out, err := s.absorbGit(ctx, "", append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for entry := range strings.SplitSeq(out, "\x00") {
		header, path, ok := strings.Cut(entry, "\t")
		if fields := strings.Fields(header); ok && len(fields) == 3 {
			ids[path] = fields[2]
		}
	}
	return ids, nil
}

// treeWith is tree with the files at the given paths holding the given blobs.
// made keeps the trees written, by what they were made from.
func (s *gitSession) treeWith(ctx context.Context, tree string, files, made map[string]string) (string, error) {
	key := tree
	for _, path := range slices.Sorted(maps.Keys(files)) {
		key += "\x00" + path + "\x00" + files[path]
	}
	if id, ok := made[key]; ok {
		return id, nil
	}
	out, err := s.absorbGit(ctx, "", "ls-tree", "-z", "--full-tree", tree)
	if err != nil {
		return "", err
	}
	below := map[string]map[string]string{}
	for path, blob := range files {
		if dir, rest, nested := strings.Cut(path, "/"); nested {
			if below[dir] == nil {
				below[dir] = map[string]string{}
			}
			below[dir][rest] = blob
		}
	}
	var entries strings.Builder
	for entry := range strings.SplitSeq(out, "\x00") {
		header, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 {
			continue
		}
		if blob, ok := files[name]; ok {
			fields[2] = blob
		} else if inside, ok := below[name]; ok {
			if fields[2], err = s.treeWith(ctx, fields[2], inside, made); err != nil {
				return "", err
			}
		}
		entries.WriteString(fields[0] + " " + fields[1] + " " + fields[2] + "\t" + name + "\x00")
	}
	id, err := s.absorbGit(ctx, entries.String(), "mktree", "-z")
	if err != nil {
		return "", err
	}
	made[key] = strings.TrimSpace(id)
	return made[key], nil
}

// commitAgain writes original's message and author on another tree and parent.
func (s *gitSession) commitAgain(ctx context.Context, original, tree, parent string, sign bool) (string, error) {
	raw, err := s.absorbGit(ctx, "", "cat-file", "commit", original)
	if err != nil {
		return "", err
	}
	headers, message, ok := strings.Cut(raw, "\n\n")
	if !ok {
		message = ""
	}
	var env []string
	var config []string
	for line := range strings.SplitSeq(headers, "\n") {
		if value, ok := strings.CutPrefix(line, "author "); ok {
			open, close := strings.LastIndex(value, " <"), strings.LastIndex(value, "> ")
			if open < 0 || close < open {
				return "", fmt.Errorf("cannot read the author of %s", original)
			}
			env = []string{"GIT_AUTHOR_NAME=" + value[:open], "GIT_AUTHOR_EMAIL=" + value[open+2:close], "GIT_AUTHOR_DATE=@" + value[close+2:]}
		}
		if value, ok := strings.CutPrefix(line, "encoding "); ok {
			config = []string{"-c", "i18n.commitEncoding=" + value}
		}
	}
	args := append(append([]string{"git"}, config...), "commit-tree", tree)
	if parent != "" {
		args = append(args, "-p", parent)
	}
	if sign {
		args = append(args, "-S")
	}
	args = append(args, "-F", "-")
	stdout, stderr, err := s.cmd.New(args).AddEnvVars(env...).SetStdin(message).DontLog().RunWithOutputs()
	if err != nil {
		return "", fmt.Errorf("write commit: %w%s", err, commandOutputSummary(stderr))
	}
	return strings.TrimSpace(stdout), nil
}
