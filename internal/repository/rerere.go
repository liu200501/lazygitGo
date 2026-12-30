package repository

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// Git's rerere records how a conflict was resolved and resolves the same one
// again the next time. It writes the resolution into the file but leaves the
// file unmerged, to be looked over.

// RerereSession turns that memory on and off and takes back what it did.
type RerereSession interface {
	// RemembersResolutions says rerere is on for this repository.
	RemembersResolutions(ctx context.Context) (bool, error)
	SetRememberResolutions(ctx context.Context, on bool) error
	// ShowConflictAgain forgets the resolution of a file and writes its
	// conflict back into it.
	ShowConflictAgain(ctx context.Context, path string) error
}

// RemembersResolutions implements RerereSession.
func (s *gitSession) RemembersResolutions(ctx context.Context) (bool, error) {
	// Git exits with an error for a setting that is not there.
	if out, err := s.historyChangeGit(ctx, "", "config", "--bool", "--get", "rerere.enabled"); err == nil {
		return strings.TrimSpace(out) == "true", nil
	}
	if ctx.Err() != nil || s.remote != nil || s.sshClient != nil {
		return false, ctx.Err()
	}
	// Unset, Git uses rerere where its cache already exists.
	dir, err := s.historyChangeGit(ctx, "", "rev-parse", "--path-format=absolute", "--git-path", "rr-cache")
	if err != nil {
		return false, fmt.Errorf("look for the resolutions kept: %w", err)
	}
	info, err := os.Stat(strings.TrimSpace(dir))
	return err == nil && info.IsDir(), nil
}

// SetRememberResolutions implements RerereSession.
func (s *gitSession) SetRememberResolutions(ctx context.Context, on bool) error {
	_, err := s.historyChangeGit(ctx, "", "config", "--local", "rerere.enabled", fmt.Sprint(on))
	return err
}

// ShowConflictAgain implements RerereSession.
func (s *gitSession) ShowConflictAgain(ctx context.Context, path string) error {
	defer s.lockWorktreeMutation()()
	// The file may have been edited by hand since it was resolved.
	return s.mutatePaths(ctx, OperationFileRestore, "Show the conflict again in "+path, []string{path}, func() error {
		if _, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "rerere", "forget", "--", path); err != nil {
			return fmt.Errorf("forget the resolution: %w", err)
		}
		if _, err := s.historyChangeGit(ctx, "", "--literal-pathspecs", "checkout", "-m", "--", path); err != nil {
			return fmt.Errorf("write the conflict again: %w", err)
		}
		return nil
	})
}

// markReplayed marks the conflicted files rerere has already resolved. It is
// an extra of a snapshot: a failure marks none.
func (s *gitSession) markReplayed(ctx context.Context, files []File) {
	var paths []string
	for _, file := range files {
		if file.HasMergeConflicts && (file.Status == "UU" || file.Status == "AA") {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	if on, err := s.RemembersResolutions(ctx); err != nil || !on {
		return
	}
	list := func(args ...string) map[string]bool {
		out, err := s.historyChangeGit(ctx, "", args...)
		// git grep exits 1 when it lists nothing.
		if err != nil && out == "" {
			return map[string]bool{}
		}
		found := map[string]bool{}
		for name := range strings.SplitSeq(out, "\x00") {
			if name != "" {
				found[name] = true
			}
		}
		return found
	}
	remaining, err := s.historyChangeGit(ctx, "", "-c", "core.quotePath=false", "rerere", "remaining")
	if err != nil {
		return
	}
	waiting := map[string]bool{}
	for name := range strings.SplitSeq(remaining, "\n") {
		waiting[name] = true
	}
	// A file still holding markers was not resolved, and rerere cannot have
	// resolved a binary one.
	grep := func(flag, pattern string) map[string]bool {
		return list(append([]string{"--literal-pathspecs", "grep", "-I", "-z", flag, "-e", pattern, "--"}, paths...)...)
	}
	text, unmarked := grep("-l", ""), grep("-L", "^<<<<<<<")
	for i := range files {
		name := files[i].Path
		files[i].Replayed = text[name] && unmarked[name] && !waiting[name]
	}
}
