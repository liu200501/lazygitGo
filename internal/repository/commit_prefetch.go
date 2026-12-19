package repository

import (
	"context"
	"errors"
)

// CommitPrefetchSession is an optional extension of Session for opening: the
// first page of history is read while the working tree's status still is.
type CommitPrefetchSession interface {
	// PrefetchCommits starts the read and returns at once. The next details
	// read takes its result.
	PrefetchCommits(context.Context)
}

type commitPrefetch struct {
	done    chan struct{}
	commits []Commit
	err     error
}

func (s *gitSession) PrefetchCommits(ctx context.Context) {
	if ctx.Err() != nil || s.jj.enabled() {
		return
	}
	read := &commitPrefetch{done: make(chan struct{}), err: errors.New("the history was not read")}
	s.prefetched.Store(read)
	go func() {
		defer close(read.done)
		// A fault leaves err set, and the details read tries again itself.
		defer func() { _ = recover() }()
		read.commits, read.err = s.snapshotCommits(ctx, SnapshotCommitLimit, 0)
	}()
}

// openingCommits is the first page of history, from the read made ahead when
// there is one. That one is used once: a later read must see what changed.
func (s *gitSession) openingCommits(ctx context.Context) ([]Commit, error) {
	if read := s.prefetched.Swap(nil); read != nil {
		select {
		case <-read.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if read.err == nil {
			return read.commits, nil
		}
	}
	return s.snapshotCommits(ctx, SnapshotCommitLimit, 0)
}
