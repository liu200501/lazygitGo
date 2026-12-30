package repository

import (
	"context"
	"fmt"
	"strings"
)

// discardFilesBatched discards many files with a handful of git commands. Each
// git command refreshes the index, which reads every modified file of the tree,
// so a command per file took minutes for a couple of thousand changes. The
// ordinary kinds of file go in batches; renames, conflicts and the odd
// statuses keep to the one-at-a-time path, which knows their rules. With
// keepStaged, a file staged in part goes back to its staged version.
func (s *gitSession) discardFilesBatched(ctx context.Context, files []File, keepStaged bool) error {
	var unstageNew, reset, checkout, remove, single []File
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		m := modelFile(file)
		switch {
		case keepStaged && file.Staged && file.Unstaged && !file.HasMergeConflicts:
			checkout = append(checkout, file) // from the index
		case file.PreviousPath != "" || (file.Added && !file.Staged) || m.IsRename():
			single = append(single, file)
		case !file.Tracked:
			if file.Staged {
				unstageNew = append(unstageNew, file)
			}
			remove = append(remove, file)
		case m.ShortStatus == "AA" || m.ShortStatus == "DU" || m.ShortStatus == "DD" || m.ShortStatus == "AU":
			single = append(single, file)
		default:
			if m.HasStagedChanges {
				reset = append(reset, file)
			}
			if m.Added {
				remove = append(remove, file)
			} else {
				checkout = append(checkout, file)
			}
		}
	}
	run := func(args []string, group []File) error {
		if len(group) == 0 {
			return nil
		}
		var list strings.Builder
		for _, file := range group {
			list.WriteString(file.Path + "\x00")
		}
		name, cleanup, err := s.temporaryFile("lazygitgo-discard-paths-*", []byte(list.String()), 0o600)
		if err != nil {
			return err
		}
		defer cleanup()
		command := append([]string{"git", "--literal-pathspecs"}, args...)
		command = append(command, "--pathspec-from-file="+name, "--pathspec-file-nul")
		if output, err := s.cmd.New(command).RunWithOutput(); err != nil {
			return fmt.Errorf("%s: %w: %s", args[0], err, strings.TrimSpace(output))
		}
		return nil
	}
	// A file that cannot be changed, such as one the user may not write, is
	// skipped and named at the end, so the others are still discarded.
	var skipped []string
	skip := func(file File, err error) {
		reason := strings.TrimSpace(err.Error())
		if at := strings.LastIndex(reason, "\n"); at >= 0 {
			reason = strings.TrimSpace(reason[at+1:])
		}
		skipped = append(skipped, fmt.Sprintf("%s (%s)", file.Path, reason))
	}
	// A batch that fails is run again a file at a time to find the one at fault.
	group := func(args []string, files []File) {
		if len(files) == 0 || run(args, files) == nil {
			return
		}
		for _, file := range files {
			if err := run(args, []File{file}); err != nil {
				skip(file, err)
			}
		}
	}
	group([]string{"rm", "--cached", "--force", "-q"}, unstageNew)
	group([]string{"reset", "-q"}, reset)
	group([]string{"checkout"}, checkout)
	for _, file := range remove {
		path, err := s.worktreeFilePath(s.git.RepoPaths.WorktreePath(), file.Path)
		if err == nil {
			err = s.fileService().RemoveAll(path)
		}
		if err != nil {
			skip(file, err)
		}
	}
	for _, file := range single {
		if err := s.discardFile(ctx, file); err != nil {
			skip(file, err)
		}
	}
	if len(skipped) > 0 {
		shown := skipped
		if len(shown) > 5 {
			shown = shown[:5]
		}
		more := ""
		if len(skipped) > len(shown) {
			more = fmt.Sprintf(" and %d more", len(skipped)-len(shown))
		}
		return fmt.Errorf("discarded the other files, but %d could not be changed and were skipped: %s%s",
			len(skipped), strings.Join(shown, "; "), more)
	}
	return nil
}
