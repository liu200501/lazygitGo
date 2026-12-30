package repository

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// ErrNoSuchFunction says Git found no function of that name in the file.
var ErrNoSuchFunction = errors.New("no function of that name was found")

// FunctionLinesSession finds a function of a file as Git knows functions, for
// where no language server can say.
type FunctionLinesSession interface {
	// FunctionLines gives the first and last line, counted from 1, of the first
	// function of the working-tree file whose declaration holds name.
	FunctionLines(ctx context.Context, path, name string) (first, last int, err error)
}

// FunctionLines implements FunctionLinesSession.
func (s *gitSession) FunctionLines(ctx context.Context, path, name string) (int, int, error) {
	if name == "" || strings.ContainsAny(name, ":\x00\n") {
		return 0, 0, ErrNoSuchFunction
	}
	out, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "blame", "--porcelain", "-L", ":"+regexp.QuoteMeta(name), "--", path)
	if err != nil {
		if ctx.Err() != nil {
			return 0, 0, ctx.Err()
		}
		return 0, 0, ErrNoSuchFunction
	}
	first, last := 0, 0
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if strings.HasPrefix(line, "\t") || len(fields) < 3 || len(fields[0]) < 40 || !isHex(fields[0]) {
			continue
		}
		if n, err := strconv.Atoi(fields[2]); err == nil {
			if first == 0 || n < first {
				first = n
			}
			last = max(last, n)
		}
	}
	if first == 0 {
		return 0, 0, ErrNoSuchFunction
	}
	return first, last, nil
}
