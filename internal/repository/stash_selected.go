package repository

import (
	"fmt"
	"strings"
)

// pushSelectedStash runs the "git stash push" in args on the paths. Git records
// the whole index in a stash whatever paths are named, so changes staged in
// other files would be saved too, and come back when it is applied. When there
// are any, the push runs on a copy of the index that does not hold them.
func (s *gitSession) pushSelectedStash(args, paths []string) error {
	selected := make(map[string]bool, len(paths))
	for _, path := range paths {
		selected[path] = true
	}
	push := func(env ...string) error {
		output, err := s.runWithPaths(args, paths, env...)
		if err != nil {
			return fmt.Errorf("stash selected files: %w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	staged, _, err := s.readGit([]string{"git", "diff", "--cached", "--name-only", "--no-renames", "-z"})
	if err != nil {
		return fmt.Errorf("stash selected files: read staged files: %w", err)
	}
	var others []string
	for _, path := range strings.Split(staged, "\x00") {
		if path != "" && !selected[path] {
			others = append(others, path)
		}
	}
	// With a conflict git refuses the push; a copy of the index must not
	// resolve it out of the way.
	unmerged, _, err := s.readGit([]string{"git", "ls-files", "--unmerged", "-z"})
	if err != nil {
		return fmt.Errorf("stash selected files: read conflicts: %w", err)
	}
	if len(others) == 0 || unmerged != "" {
		return push()
	}

	indexPath, err := s.gitText("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return fmt.Errorf("stash selected files: find the index: %w", err)
	}
	// Read before the index itself; see keepIndexTime.
	indexInfo, err := s.fileService().Stat(indexPath)
	if err != nil {
		return fmt.Errorf("stash selected files: read the index: %w", err)
	}
	index, err := s.fileService().ReadFile(indexPath)
	if err != nil {
		return fmt.Errorf("stash selected files: read the index: %w", err)
	}
	copyName, removeCopy, err := s.temporaryFile("lazygitgo-stash-index-", index, 0o600)
	if err != nil {
		return err
	}
	defer removeCopy()
	if err := s.keepIndexTime(copyName, indexInfo); err != nil {
		return fmt.Errorf("stash selected files: copy the index: %w", err)
	}
	env := "GIT_INDEX_FILE=" + copyName
	reset := func(paths []string, env ...string) error {
		if output, err := s.runWithPaths([]string{"reset", "-q", "HEAD"}, paths, env...); err != nil {
			return fmt.Errorf("stash selected files: %w: %s", err, strings.TrimSpace(output))
		}
		return nil
	}
	if err := s.indexWithOnly(copyName, selected); err != nil {
		// Without a HEAD to start from, take the other files out one by one.
		if err := reset(others, env); err != nil {
			return err
		}
	}
	if err := push(env); err != nil {
		return err
	}
	// The push cleared the chosen files from the tree and from the copy; the
	// real index still holds what was staged in them.
	if err := reset(paths); err != nil {
		return fmt.Errorf("the files were saved, but are still staged: %w", err)
	}
	return nil
}

// indexWithOnly makes the index copy, which starts as the real index, hold
// HEAD's version of every other staged file, so that the stash saves only the
// chosen files' staged changes. It does that in one pass whatever the number of
// files, where resetting them by pathspec grows with its square. The others
// are marked assume-unchanged, because their entries carry no stat data and
// git would otherwise read every one of them again to refresh the copy.
func (s *gitSession) indexWithOnly(copyName string, selected map[string]bool) error {
	env := "GIT_INDEX_FILE=" + copyName
	listing, _, err := s.readGit([]string{"git", "diff", "--cached", "--raw", "-z", "--no-renames", "--no-abbrev"})
	if err != nil {
		return fmt.Errorf("read the staged files: %w", err)
	}
	var entries, kept strings.Builder
	fields := strings.Split(listing, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		meta, path := fields[i], fields[i+1]
		if selected[path] {
			continue
		}
		parts := strings.Fields(strings.TrimPrefix(meta, ":"))
		if len(parts) < 5 {
			return fmt.Errorf("unexpected staged file record %q", meta)
		}
		oldMode, oldSHA := parts[0], parts[2]
		if strings.Trim(oldSHA, "0") == "" {
			// Staged as new: HEAD has no such file.
			entries.WriteString("0 " + oldSHA + "\t" + path + "\x00")
			continue
		}
		entries.WriteString(oldMode + " " + oldSHA + " 0\t" + path + "\x00")
		kept.WriteString(path + "\x00")
	}
	if entries.Len() == 0 {
		return nil
	}
	if output, err := s.cmd.New([]string{"git", "update-index", "-z", "--index-info"}).AddEnvVars(env).SetStdin(entries.String()).RunWithOutput(); err != nil {
		return fmt.Errorf("put HEAD's files into the copy: %w: %s", err, strings.TrimSpace(output))
	}
	if kept.Len() > 0 {
		if output, err := s.cmd.New([]string{"git", "--literal-pathspecs", "update-index", "--assume-unchanged", "-z", "--stdin"}).AddEnvVars(env).SetStdin(kept.String()).RunWithOutput(); err != nil {
			return fmt.Errorf("mark the other files in the copy: %w: %s", err, strings.TrimSpace(output))
		}
	}
	return nil
}
