package repository

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// compareReviewLimit bounds the marks kept for compared files; the oldest go
// first.
const compareReviewLimit = 5000

// ComparedReviewed is the files of a comparison marked reviewed. A mark is for
// the change itself, the content of the file on both sides, so it holds when a
// branch gains commits that leave the file alone, and goes when the file changes.
func (s *gitSession) ComparedReviewed(ctx context.Context, from, to string) (map[string]bool, error) {
	changes, err := s.comparedChangeIDs(ctx, from, to)
	if err != nil {
		return nil, err
	}
	s.reviewMu.Lock()
	defer s.reviewMu.Unlock()
	state, err := s.readReviewFile(s.compareReviewPath())
	if err != nil {
		return nil, err
	}
	reviewed := make(map[string]bool)
	for path, id := range changes {
		if _, marked := state.Files[id]; marked {
			reviewed[path] = true
		}
	}
	return reviewed, nil
}

// SetComparedReviewed marks one file of a comparison reviewed, or takes the
// mark away.
func (s *gitSession) SetComparedReviewed(ctx context.Context, from, to, path string, reviewed bool) error {
	changes, err := s.comparedChangeIDs(ctx, from, to)
	if err != nil {
		return err
	}
	id, ok := changes[path]
	if !ok {
		return fmt.Errorf("mark %s reviewed: the comparison does not change it", path)
	}
	s.reviewMu.Lock()
	defer s.reviewMu.Unlock()
	name := s.compareReviewPath()
	state, err := s.readReviewFile(name)
	if err != nil {
		return err
	}
	if !reviewed {
		delete(state.Files, id)
		return s.writeReviewFile(name, state)
	}
	state.Files[id] = strconv.FormatInt(time.Now().UnixNano(), 10)
	if extra := len(state.Files) - compareReviewLimit; extra > 0 {
		ids := make([]string, 0, len(state.Files))
		for id := range state.Files {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, func(a, b string) int { return cmp.Compare(state.Files[a], state.Files[b]) })
		for _, old := range ids[:extra] {
			delete(state.Files, old)
		}
	}
	return s.writeReviewFile(name, state)
}

// compareReviewPath is shared by the repository's worktrees, as its refs are.
func (s *gitSession) compareReviewPath() string {
	return s.joinPath(s.git.RepoPaths.RepoGitDirPath(), "lazygitgo", "compare-reviewed.json")
}

// comparedChangeIDs names each change of a comparison by its content: the
// modes and objects on both sides, and the paths.
func (s *gitSession) comparedChangeIDs(ctx context.Context, from, to string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	from, to, _, err := s.jjCompareRevisions(ctx, from, to)
	if err != nil {
		return nil, err
	}
	args, err := s.compareArgs(from, to, "--raw", DiffOptions{})
	if err != nil {
		return nil, fmt.Errorf("read compared files: %w", err)
	}
	output, _, err := s.cmd.New(slices.Insert(args, 2, "--no-abbrev")).DontLog().RunWithOutputs()
	if err != nil {
		return nil, fmt.Errorf("read compared files: %w", err)
	}
	ids := make(map[string]string)
	fields := strings.Split(output, "\x00")
	for at := 0; at+1 < len(fields); {
		header := strings.Fields(strings.TrimPrefix(fields[at], ":"))
		if len(header) != 5 || !strings.HasPrefix(fields[at], ":") {
			return nil, fmt.Errorf("read compared files: unexpected record %q", fields[at])
		}
		paths := fields[at+1 : at+2]
		if status := header[4][0]; status == 'R' || status == 'C' {
			if at+2 >= len(fields) {
				return nil, fmt.Errorf("read compared files: incomplete rename")
			}
			paths = fields[at+1 : at+3]
		}
		at += 1 + len(paths)
		sum := sha256.Sum256([]byte(strings.Join(header[:4], " ") + "\x00" + strings.Join(paths, "\x00")))
		ids[paths[len(paths)-1]] = hex.EncodeToString(sum[:])
	}
	return ids, nil
}
