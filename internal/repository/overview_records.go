package repository

import (
	"context"
	"strings"
)

// overviewRecords consumes Git output as it arrives. Only a record split
// across writes needs a separate buffer. Paths can contain newlines.
type overviewRecords struct {
	separator string
	pending   strings.Builder
	consume   func(string)
	count     int
}

func (r *overviewRecords) Write(data []byte) (int, error) {
	rest := string(data)
	for len(rest) > 0 {
		part, tail, ok := strings.Cut(rest, r.separator)
		if !ok {
			r.pending.WriteString(rest)
			break
		}
		if r.pending.Len() > 0 {
			r.pending.WriteString(part)
			part = r.pending.String()
			r.pending.Reset()
		}
		r.consume(part)
		r.count++
		rest = tail
	}
	return len(data), nil
}

func (s *gitSession) readOverviewRecords(ctx context.Context, separator string, consume func(string), args ...string) (int, error) {
	out := &overviewRecords{separator: separator, consume: consume}
	if err := s.streamGitOutput(ctx, "git "+args[0], nil, "", out, args...); err != nil {
		return 0, err
	}
	if out.pending.Len() > 0 {
		consume(out.pending.String())
		out.count++
	}
	return out.count, nil
}
