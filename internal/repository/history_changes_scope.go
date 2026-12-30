package repository

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// historyChangeNames is path with the names it went by before: a search of a
// file or folder follows it back through renames. Git's own --follow takes one
// file along one line of history, and loses it at a branch.
func (s *gitSession) historyChangeNames(ctx context.Context, revisions, scope string, progress func()) ([]string, error) {
	under := func(name string, paths []string) bool {
		return slices.ContainsFunc(paths, func(path string) bool {
			return name == path || strings.HasPrefix(name, path+"/")
		})
	}
	names := []string{scope}
	for latest := names; len(latest) > 0; {
		// A file that was renamed to one of these names appears there as
		// added, when the search is limited to the name.
		args := []string{"--literal-pathspecs", "log", "--stdin", "--full-history", "--no-renames", "--diff-filter=A",
			"--diff-merges=combined", "--no-show-signature", "--name-only", "-z", "--format=tformat:%x01%H", "--"}
		output, err := s.historyChangeGit(ctx, revisions, append(args, latest...)...)
		if err != nil {
			return nil, err
		}
		var added strings.Builder
		for _, record := range strings.Split(output, "\x01") {
			hash, files, _ := strings.Cut(record, "\x00")
			if strings.Trim(files, "\x00\n") != "" {
				added.WriteString(hash + "\n")
			}
		}
		progress()
		if added.Len() == 0 {
			break
		}
		output, err = s.historyChangeGit(ctx, added.String(), "log", "--stdin", "--no-walk=unsorted", "--diff-merges=separate",
			"--diff-filter=R", "--find-renames="+strconv.Itoa(s.renameSimilarityThreshold)+"%", "-l0",
			"--no-show-signature", "--name-status", "-z", "--format=")
		if err != nil {
			return nil, err
		}
		var found []string
		fields := strings.Split(output, "\x00")
		for i := 0; i+2 < len(fields); i++ {
			if !strings.HasPrefix(strings.TrimLeft(fields[i], "\n"), "R") {
				continue
			}
			before, after := fields[i+1], fields[i+2]
			i += 2
			if under(after, latest) && !under(before, names) && !under(before, found) {
				found = append(found, before)
			}
		}
		names, latest = append(names, found...), found
	}
	return names, nil
}
