package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// CommitLineChangeLimit is the most lines of one hunk a caller gets back, and
// CommitLineChangeWidth the most characters of each, so one minified file
// cannot fill a card.
const (
	CommitLineChangeLimit = 24
	CommitLineChangeWidth = 400
)

// DiffLine is one line of a hunk. Kind is '+', '-' or ' '.
type DiffLine struct {
	Kind byte
	Text string
}

// CommitLineChangeSession is optional: a session that can show how a commit
// changed one line of one file.
type CommitLineChangeSession interface {
	CommitLineChange(ctx context.Context, commit Commit, path string, line int) ([]DiffLine, error)
}

// CommitLineChange returns the hunk of the commit's change to path that holds
// the given line (1-based, in the commit's version of the file). Only that one
// file's diff is read, so the cost does not grow with the size of the commit.
// No hunk holding the line gives nil.
func (s *gitSession) CommitLineChange(ctx context.Context, commit Commit, path string, line int) ([]DiffLine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path == "" || line <= 0 || commit.Hash == "" {
		return nil, nil
	}
	command, err := s.commandContext(ctx, []string{
		"git", "show", "--format=", "-U0", "--no-ext-diff", "--no-textconv", "--no-color",
		"--diff-merges=first-parent", commit.Hash, "--", ":(literal)" + path,
	})
	if err != nil {
		return nil, fmt.Errorf("read line change: %w", err)
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, fmt.Errorf("read line change: %w", err)
	}
	return hunkHoldingLine(output, line), nil
}

// hunkHoldingLine picks, out of a -U0 diff, the hunk whose added lines include
// the line; a line a hunk only sits beside gets none.
func hunkHoldingLine(diff string, line int) []DiffLine {
	var hunk []DiffLine
	holds, inHunk := false, false
	for _, text := range strings.Split(diff, "\n") {
		if strings.HasPrefix(text, "@@") {
			if holds {
				return hunk
			}
			hunk, inHunk = nil, true
			start, count, ok := hunkNewRange(text)
			holds = ok && line >= start && line < start+count
			continue
		}
		if !inHunk || !holds || text == "" || strings.HasPrefix(text, `\`) {
			continue
		}
		kind := text[0]
		if kind != '+' && kind != '-' && kind != ' ' {
			continue
		}
		if len(hunk) >= CommitLineChangeLimit {
			continue
		}
		body := text[1:]
		if len([]rune(body)) > CommitLineChangeWidth {
			body = string([]rune(body)[:CommitLineChangeWidth]) + "…"
		}
		hunk = append(hunk, DiffLine{Kind: kind, Text: body})
	}
	if holds {
		return hunk
	}
	return nil
}

// hunkNewRange reads "+start,count" out of a hunk header.
func hunkNewRange(header string) (start, count int, ok bool) {
	at := strings.Index(header, " +")
	if at < 0 {
		return 0, 0, false
	}
	field := header[at+2:]
	if end := strings.IndexByte(field, ' '); end >= 0 {
		field = field[:end]
	}
	startText, countText, hasCount := strings.Cut(field, ",")
	start, err := strconv.Atoi(startText)
	if err != nil {
		return 0, 0, false
	}
	count = 1
	if hasCount {
		if count, err = strconv.Atoi(countText); err != nil {
			return 0, 0, false
		}
	}
	return start, count, true
}
