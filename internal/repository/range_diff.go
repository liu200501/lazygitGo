package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// rangeDiffLimit is the most commits of both sides that are compared: Git
// pairs them by comparing each with each.
const rangeDiffLimit = 300

// ErrRangeDiffTooLarge says the two versions have too many commits to pair.
var ErrRangeDiffTooLarge = errors.New("too many commits to compare")

// RangeDiffKind says what became of a commit between two versions of a branch.
type RangeDiffKind byte

const (
	RangeDiffSame    RangeDiffKind = '='
	RangeDiffChanged RangeDiffKind = '!'
	RangeDiffDropped RangeDiffKind = '<'
	RangeDiffAdded   RangeDiffKind = '>'
)

// RangeDiffPair is a commit of one version and the commit of the other that
// stands for it. A dropped commit has no New, an added one no Old.
type RangeDiffPair struct {
	Kind     RangeDiffKind
	Old, New string
	Subject  string
	// Patch is how a changed commit's message and change differ.
	Patch string
}

// RangeDiffSession compares two versions of a branch commit by commit.
type RangeDiffSession interface {
	// RangeDiff pairs the commits only oldTip has with those only newTip has.
	RangeDiff(ctx context.Context, oldTip, newTip string) ([]RangeDiffPair, error)
}

var rangeDiffHeader = regexp.MustCompile(`^ {0,3}(?:\d+|-):\s+([0-9a-f]+|-+) ([=!<>]) +(?:\d+|-):\s+([0-9a-f]+|-+) (.*)$`)

// RangeDiff implements RangeDiffSession.
func (s *gitSession) RangeDiff(ctx context.Context, oldTip, newTip string) ([]RangeDiffPair, error) {
	for _, tip := range []string{oldTip, newTip} {
		if tip == "" || strings.HasPrefix(tip, "-") || !isHex(tip) {
			return nil, fmt.Errorf("compare versions: invalid commit %q", tip)
		}
	}
	count, err := s.historyChangeGit(ctx, "", "rev-list", "--count", "--no-merges", oldTip+"..."+newTip, "--")
	if err != nil {
		return nil, err
	}
	var commits int
	if _, err := fmt.Sscan(count, &commits); err != nil || commits > rangeDiffLimit {
		return nil, ErrRangeDiffTooLarge
	}
	out, err := s.historyChangeGit(ctx, "", "-c", "core.abbrev=no", "range-diff", "--no-color", "--no-notes", oldTip+"..."+newTip)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("compare versions: %w", err)
	}
	return parseRangeDiff(out), nil
}

func parseRangeDiff(out string) []RangeDiffPair {
	var pairs []RangeDiffPair
	var patch strings.Builder
	finish := func() {
		if n := len(pairs); n > 0 {
			pairs[n-1].Patch = patch.String()
		}
		patch.Reset()
	}
	hash := func(text string) string {
		if strings.HasPrefix(text, "-") {
			return ""
		}
		return text
	}
	for line := range strings.SplitSeq(out, "\n") {
		if m := rangeDiffHeader.FindStringSubmatch(line); m != nil {
			finish()
			pairs = append(pairs, RangeDiffPair{Kind: RangeDiffKind(m[2][0]), Old: hash(m[1]), New: hash(m[3]), Subject: m[4]})
		} else if rest, ok := strings.CutPrefix(line, "    "); ok {
			patch.WriteString(rest + "\n")
		}
	}
	finish()
	return pairs
}
