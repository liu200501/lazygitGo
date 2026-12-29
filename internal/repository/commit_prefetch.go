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
	// named is closed once fingerprint is there, or "" for none. It is taken
	// before the history, so that it is never newer than what it stands for.
	named       chan struct{}
	fingerprint string

	done    chan struct{}
	commits []Commit
	err     error
}

func (s *gitSession) PrefetchCommits(ctx context.Context) {
	if ctx.Err() != nil || s.jj.enabled() {
		return
	}
	read := &commitPrefetch{named: make(chan struct{}), done: make(chan struct{}), err: errors.New("the history was not read")}
	s.prefetched.Store(read)
	go func() {
		defer close(read.done)
		// A fault leaves err set, and the details read tries again itself.
		defer func() { _ = recover() }()
		func() {
			defer close(read.named)
			if !fastReads.Load() {
				return
			}
			// Only from files: the history does not wait for one more program.
			if fingerprint, err := s.detailsFiles(); err == nil {
				read.fingerprint = s.detailsDigest(fingerprint)
			}
		}()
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

// openingFingerprint is what the lists derive from, as named ahead of the
// history that was read ahead, and "" without one. It leaves that history be.
func (s *gitSession) openingFingerprint(ctx context.Context) string {
	read := s.prefetched.Load()
	if read == nil {
		return ""
	}
	select {
	case <-read.named:
		return read.fingerprint
	case <-ctx.Done():
		return ""
	}
}
