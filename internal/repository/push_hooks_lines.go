package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// hookDiffOptions make git print the changes in one known form whatever the
// user's configuration says.
var hookDiffOptions = []string{"--unified=0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames",
	"--diff-filter=AMT", "--src-prefix=a/", "--dst-prefix=b/"}

// addedLines reads the lines that the diff git makes of revs adds: two
// revisions, or --cached for the staged changes. It stops once
// PushHookDiffBytes have been kept, which truncated reports.
func (s *gitSession) addedLines(ctx context.Context, revs ...string) (added string, truncated bool, err error) {
	args := append([]string{"git", "-c", "core.quotePath=false", "diff"}, hookDiffOptions...)
	return s.readAdded(ctx, append(append(args, revs...), "--"))
}

// historyLines reads the lines each commit of revs adds, merges by what they
// add over all their parents.
func (s *gitSession) historyLines(ctx context.Context, revs ...string) (added string, truncated bool, err error) {
	args := append([]string{"git", "-c", "core.quotePath=false", "-c", "log.showRoot=true", "log", "--patch", "--cc",
		"--no-show-signature", "--format=%x02%H"}, hookDiffOptions...)
	return s.readAdded(ctx, append(append(args, revs...), "--"))
}

// historyPaths lists the files the commits of revs add or change, once each.
func (s *gitSession) historyPaths(ctx context.Context, revs ...string) ([]string, error) {
	args := []string{"git", "-c", "log.showRoot=true", "log", "--cc", "--name-only", "-z", "--no-renames", "--no-ext-diff",
		"--diff-filter=AMT", "--no-show-signature", "--format="}
	return s.pathsOf(ctx, append(append(args, revs...), "--"))
}

// pathsOf reads the paths a command prints between NULs, once each.
func (s *gitSession) pathsOf(ctx context.Context, args []string) ([]string, error) {
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return nil, err
	}
	output, err := s.runWithOutputContext(ctx, command.DontLog())
	if err != nil {
		return nil, fmt.Errorf("read the changed files: %w", err)
	}
	var paths []string
	seen := map[string]bool{}
	for p := range strings.SplitSeq(output, "\x00") {
		if p = strings.Trim(p, "\n"); p != "" && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// readAdded runs a git command that prints a patch and keeps its added lines. A
// read that fails is an error: changes nobody read must not pass for clean.
func (s *gitSession) readAdded(ctx context.Context, args []string) (string, bool, error) {
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return "", false, err
	}
	reader := &addedReader{limit: PushHookDiffBytes}
	if s.remote != nil {
		text, err := s.runWithOutputContext(ctx, command.DontLog())
		if err != nil {
			return "", false, fmt.Errorf("read the changes: %w", err)
		}
		_, _ = reader.Write([]byte(text))
	} else {
		var stderr bytes.Buffer
		cmd := backgroundExec(command)
		cmd.Stdout, cmd.Stderr = reader, &stderr
		err := cmd.Run()
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if err != nil && !reader.truncated {
			return "", false, fmt.Errorf("read the changes: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
	}
	reader.finish()
	return reader.out.String(), reader.truncated, nil
}

var errAddedLimit = errors.New("enough of the changes was read")

// addedReader keeps the added lines of a patch written to it, in the form of
// hooks.Facts.Added: a "+++ b/path" line for each file, a "commit" line for each
// commit when the patch names them, and the added lines with one plus. It knows
// where a hunk starts, so a line that only looks like a header is not taken for
// one, and it keeps lines of any length.
type addedReader struct {
	limit     int
	out       strings.Builder
	truncated bool

	line     []byte // the line not yet ended
	skipping bool   // the rest of the line is not wanted
	commit   string // the commit read, until it is written
	file     string
	inHunk   bool
	parents  int // the columns of signs in front of a line; a merge has several
}

func (r *addedReader) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		part, rest, ended := bytes.Cut(p, []byte{'\n'})
		p = rest
		if !r.skipping {
			r.line = append(r.line, part...)
			// Removed lines are not kept, however long.
			if r.inHunk && len(r.line) > 0 && r.line[0] == '-' {
				r.skipping = true
			} else if len(r.line) > r.limit {
				r.truncated = true
			}
		}
		if ended && !r.truncated {
			if !r.skipping {
				r.take(string(r.line))
			}
			r.line, r.skipping = r.line[:0], false
		}
		if r.truncated {
			return 0, errAddedLimit
		}
	}
	return n, nil
}

// finish takes a last line that has no line break.
func (r *addedReader) finish() {
	if len(r.line) > 0 && !r.skipping && !r.truncated {
		r.take(string(r.line))
	}
	r.line = nil
}

func (r *addedReader) take(line string) {
	switch {
	case strings.HasPrefix(line, "\x02"): // historyLines' format; no line of a patch starts so
		r.commit, r.file, r.inHunk = line[1:], "", false
	case strings.HasPrefix(line, "diff "):
		r.file, r.inHunk = "", false
	case strings.HasPrefix(line, "@@"):
		r.parents = max(1, len(line)-len(strings.TrimLeft(line, "@"))-1)
		if !r.inHunk && r.file != "" {
			if r.commit != "" { // said once, by the first file it adds to
				r.keep("commit " + r.commit)
				r.commit = ""
			}
			r.keep("+++ b/" + r.file)
		}
		r.inHunk = true
	case !r.inHunk:
		if name, ok := strings.CutPrefix(line, "+++ "); ok {
			r.file = patchPath(name)
		}
	case len(line) >= r.parents && strings.Count(line[:r.parents], "+") == r.parents:
		text := strings.TrimSuffix(line[r.parents:], "\r")
		if strings.HasPrefix(text, "++ ") {
			text = " " + text // not to be read as a header
		}
		r.keep("+" + text)
	}
}

func (r *addedReader) keep(line string) {
	if r.truncated || r.out.Len()+len(line) > r.limit {
		r.truncated = true
		return
	}
	r.out.WriteString(line)
	r.out.WriteByte('\n')
}

// patchPath is the file a "+++ " line names. Git ends a name that has spaces
// with a tab and quotes one that has odd characters.
func patchPath(name string) string {
	name = strings.TrimSuffix(name, "\t")
	if strings.HasPrefix(name, `"`) {
		if plain, err := strconv.Unquote(name); err == nil {
			name = strings.ReplaceAll(plain, "\n", " ")
		}
	}
	return strings.TrimPrefix(name, "b/")
}
