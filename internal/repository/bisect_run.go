package repository

import (
	"context"
	"errors"
	"strings"
)

// BisectRunSession runs only while there is a real checked-out Git candidate.
// The caller owns the trusted test command and its output.
type BisectRunSession interface {
	BisectRun(ctx context.Context, expected string, test func(context.Context, string) (string, error)) (string, error)
}

var (
	ErrBisectMoved = errors.New("bisect: the checkout or the candidate changed")
	ErrBisectDirty = errors.New("bisect: tracked files have changes")
)

// Check both sides of the test. A script may have switched branches, changed
// tracked files or ended the bisect. Never mark another checkout on its behalf.
func (s *gitSession) bisectCandidate(ctx context.Context) (string, error) {
	state, err := s.BisectState(ctx)
	if err != nil {
		return "", err
	}
	if !state.Active || state.Done != "" || state.Current == "" ||
		state.NewTerm != "bad" || state.OldTerm != "good" {
		return "", ErrBisectMoved
	}
	cmd, err := s.commandContext(ctx, []string{"git", "status", "--porcelain=v2", "--branch", "--untracked-files=no"})
	if err != nil {
		return "", err
	}
	status, err := s.runWithOutputContext(ctx, cmd)
	if err != nil {
		return "", err
	}
	var expected, detached bool
	for _, line := range strings.Split(strings.TrimSpace(status), "\n") {
		switch strings.TrimSuffix(line, "\r") {
		case "# branch.oid " + state.Current:
			expected = true
		case "# branch.head (detached)":
			detached = true
		default:
			if !strings.HasPrefix(line, "# ") {
				return "", ErrBisectDirty
			}
		}
	}
	if !expected || !detached {
		return "", ErrBisectMoved
	}
	return state.Current, ctx.Err()
}

func (s *gitSession) BisectRun(ctx context.Context, expected string, test func(context.Context, string) (string, error)) (string, error) {
	if s.remote != nil || s.jj.enabled() || expected == "" {
		return "", ErrBisectMoved
	}
	seen := make(map[string]bool)
	for {
		hash, err := s.bisectCandidate(ctx)
		if err != nil {
			return "", err
		}
		if (len(seen) == 0 && hash != expected) || seen[hash] {
			return "", ErrBisectMoved
		}
		seen[hash] = true
		term, err := test(ctx, hash)
		if err != nil {
			return "", err
		}
		after, err := s.bisectCandidate(ctx)
		if err != nil {
			return "", err
		}
		if after != hash {
			return "", ErrBisectMoved
		}
		done, err := s.BisectMark(ctx, term, hash)
		if err != nil || done != "" {
			return done, err
		}
	}
}
