package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

func (s *gitSession) currentBranch() (*models.Branch, error) {
	branches, err := s.localBranches()
	if err != nil {
		return nil, fmt.Errorf("load current branch: %w", err)
	}
	for _, branch := range branches {
		if branch.Head && !branch.DetachedHead {
			return branch, nil
		}
	}
	return nil, fmt.Errorf("operation requires a local branch checkout")
}

func (s *gitSession) CommitFiles(ctx context.Context, commit Commit) ([]CommitFile, error) {
	if commit.OperationID() != "" {
		// Empty, not nil: the pane reads nil as "not read yet".
		return []CommitFile{}, nil
	}
	return s.commitFiles(ctx, commit, true, false)
}

func (s *gitSession) CommitFilesWithoutStats(ctx context.Context, commit Commit) ([]CommitFile, error) {
	return s.commitFiles(ctx, commit, false, false)
}

// commitFiles lists every file of the commit, however many. A commit over
// LargeCommitFileLimit files is listed by name and status alone, with its lines
// marked as not counted, unless allowLarge says the caller asked for them.
func (s *gitSession) commitFiles(ctx context.Context, commit Commit, includeStats, allowLarge bool) ([]CommitFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if commit.OperationID() != "" {
		return []CommitFile{}, nil
	}
	if s.jj.enabled() && commitUsesJJDiff(commit) {
		files, err := s.jjCommitFiles(ctx, commit)
		if err != nil {
			return nil, err
		}
		if !allowLarge && len(files) > LargeCommitFileLimit {
			for i := range files {
				files[i].LinesSkipped = true
			}
			return files, nil
		}
		if includeStats {
			stats, err := s.jjFileStats(ctx, jjIDRevset(commit.Hash))
			if err != nil {
				return nil, err
			}
			for i := range files {
				stat := stats[files[i].Path]
				files[i].LinesAdded, files[i].LinesDeleted = stat.Added, stat.Deleted
			}
		}
		return files, nil
	}
	from := commitDiffBase(commit)
	// A commit that changes a huge number of files is never diffed: rename
	// detection and line counting on it can freeze the machine. Its list is
	// still complete, read the cheap way.
	if !allowLarge {
		if listed, total, err := s.nameStatus(ctx, commit, -1); err == nil && total > LargeCommitFileLimit {
			for i := range listed {
				listed[i].LinesSkipped = true
			}
			return listed, nil
		} else if err != nil && ctx.Err() != nil {
			return nil, err
		}
	}
	files, err := s.git.Loaders.CommitFileLoader.GetFilesInDiff(from, commit.Hash, false)
	if err != nil {
		return nil, fmt.Errorf("load commit files: %w", err)
	}
	var stats map[string]commitLineStats
	if includeStats {
		var err error
		if stats, err = s.commitLineStats(ctx, from, commit.Hash); err != nil {
			return nil, err
		}
	}
	result := make([]CommitFile, 0, len(files))
	for _, file := range files {
		stat := stats[file.Path]
		result = append(result, CommitFile{
			Path: file.Path, PreviousPath: file.PreviousPath, Status: file.ChangeStatus,
			LinesAdded: stat.added, LinesDeleted: stat.deleted,
		})
	}
	return result, nil
}

// commitLineStats reads git's numstat between two commits. Counting lines is
// the slow part of a commit's file list, so it can be cancelled: the process
// is killed with its context.
func (s *gitSession) commitLineStats(ctx context.Context, from, to string) (map[string]commitLineStats, error) {
	command, err := s.commandContext(ctx, []string{
		"git", "diff", "--no-ext-diff", "--numstat", "-z",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold),
		from, to,
	})
	if err != nil {
		return nil, fmt.Errorf("load commit line statistics: %w", err)
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, fmt.Errorf("load commit line statistics: %w", err)
	}
	return parseCommitLineStats(output), nil
}

// CommitLineCount is the lines one file of a commit added and deleted.
type CommitLineCount struct{ Added, Deleted int }

// CommitStatsSession reads the line counts of a commit apart from its file
// list, so a view can list the files first and fill the counts in after.
type CommitStatsSession interface {
	CommitFileStats(ctx context.Context, commit Commit) (map[string]CommitLineCount, error)
}

// CommitFileStats counts the lines each file of the commit changed, by path.
// Cancelling ctx stops the work.
func (s *gitSession) CommitFileStats(ctx context.Context, commit Commit) (map[string]CommitLineCount, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	from := commitDiffBase(commit)
	if s.commitIsLarge(ctx, commit) {
		// Never count the lines of a huge commit.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return map[string]CommitLineCount{}, nil
	}
	if s.jj.enabled() && commitUsesJJDiff(commit) {
		return s.jjFileStats(ctx, jjIDRevset(commit.Hash))
	}
	stats, err := s.commitLineStats(ctx, from, commit.Hash)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]CommitLineCount, len(stats))
	for path, stat := range stats {
		counts[path] = CommitLineCount{Added: stat.added, Deleted: stat.deleted}
	}
	return counts, nil
}

type commitLineStats struct {
	added   int
	deleted int
	// skipped marks a commit with too many files to count.
	skipped bool
}

// parseCommitLineStats reads git diff --numstat -z. Ordinary records hold
// "added\tdeleted\tpath"; a rename has an empty path followed by separate old
// and new path fields. Binary files use dashes, which correctly count as no
// textual line additions or deletions.
func parseCommitLineStats(output string) map[string]commitLineStats {
	stats := make(map[string]commitLineStats)
	at := 0
	for at < len(output) {
		field, _ := nextNULField(output, &at)
		stat, path, ok := splitNumstatField(field)
		if !ok {
			continue
		}
		if path == "" {
			// Skip the old path and key the rename by its new path, matching
			// the name-status records returned by the raw records.
			if _, oldOK := nextNULField(output, &at); !oldOK {
				break
			}
			newPath, newOK := nextNULField(output, &at)
			if !newOK {
				break
			}
			path = newPath
		}
		if path != "" {
			stats[path] = stat
		}
	}
	return stats
}

func (s *gitSession) CommitFileDiff(ctx context.Context, commit Commit, file CommitFile, options DiffOptions) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	optionArgs, err := diffOptionArgs(options)
	if err != nil {
		return Diff{}, fmt.Errorf("load commit file diff: %w", err)
	}
	if s.jj.enabled() && commitUsesJJDiff(commit) {
		paths := []string{file.Path}
		if file.PreviousPath != "" && file.PreviousPath != file.Path {
			paths = append(paths, file.PreviousPath)
		}
		revision := jjIDRevset(commit.Hash)
		diff, err := s.jjFileDiff(ctx, revision, paths, options, "Commit")
		if err == nil && commit.Conflict && diff.Patch == "" {
			diff.NewText, err = s.jjRead(ctx, "file", "show", "-r", revision, "--", "root-file:"+jjQuote(file.Path))
		}
		return diff, err
	}
	from := models.EmptyTreeCommitHash
	if len(commit.Parents) > 0 {
		from = commit.Parents[0]
	}
	args := append([]string{
		"git", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--submodule",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold),
	}, optionArgs...)
	args = append(args, from, commit.Hash, "--", file.Path)
	if file.PreviousPath != "" && file.PreviousPath != file.Path {
		args = append(args, file.PreviousPath)
	}
	patch, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return Diff{}, fmt.Errorf("load commit file diff: %w", err)
	}
	return Diff{Patch: patch, Kind: "Commit"}, nil
}

// compareArgs builds the common, option-safe part of a tree-to-tree diff.
// --end-of-options keeps a ref that starts with a dash from becoming a Git
// option; command arguments are never interpolated into a shell command.
func (s *gitSession) compareArgs(from, to, outputMode string, options DiffOptions) ([]string, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" || to == "" {
		return nil, fmt.Errorf("choose both refs to compare")
	}
	if err := s.rejectAmbiguousRef(from); err != nil {
		return nil, err
	}
	if err := s.rejectAmbiguousRef(to); err != nil {
		return nil, err
	}
	optionArgs, err := diffOptionArgs(options)
	if err != nil {
		return nil, err
	}
	args := []string{
		"git", "diff", "--no-color", "--no-ext-diff",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold),
	}
	if outputMode != "" {
		args = append(args, diffSummaryArgs(options)...)
		args = append(args, outputMode, "-z")
	} else {
		args = append(args, optionArgs...)
	}
	return append(args, "--end-of-options", from, to), nil
}

func (s *gitSession) CompareFiles(ctx context.Context, from, to string, options DiffOptions) ([]CommitFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	from, to, native, err := s.jjCompareRevisions(ctx, from, to)
	if err != nil {
		return nil, err
	}
	if native {
		return s.jjCompareFiles(ctx, from, to, options)
	}

	nameArgs, err := s.compareArgs(from, to, "--name-status", diffFileListOptions(options))
	if err != nil {
		return nil, fmt.Errorf("load comparison files: %w", err)
	}
	// Rename-limit warnings are written to stderr even when Git succeeds.
	// Keeping stderr separate prevents those warnings from corrupting the
	// NUL-delimited name-status records.
	output, _, err := s.cmd.New(nameArgs).RunWithOutputs()
	if err != nil {
		return nil, fmt.Errorf("load comparison files: %w", err)
	}
	files, err := parseNameStatus(output)
	if err != nil {
		return nil, fmt.Errorf("load comparison files: %w", err)
	}

	statArgs, err := s.compareArgs(from, to, "--numstat", options)
	if err != nil {
		return nil, fmt.Errorf("load comparison line statistics: %w", err)
	}
	output, _, err = s.cmd.New(statArgs).RunWithOutputs()
	if err != nil {
		return nil, fmt.Errorf("load comparison line statistics: %w", err)
	}
	stats := parseCommitLineStats(output)
	for i := range files {
		stat := stats[files[i].Path]
		files[i].LinesAdded = stat.added
		files[i].LinesDeleted = stat.deleted
	}
	return files, nil
}

func (s *gitSession) CompareDiff(ctx context.Context, from, to string, options DiffOptions) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	from, to, native, err := s.jjCompareRevisions(ctx, from, to)
	if err != nil {
		return Diff{}, err
	}
	if native {
		return s.jjComparePatch(ctx, from, to, options, nil)
	}

	args, err := s.compareArgs(from, to, "", options)
	if err != nil {
		return Diff{}, fmt.Errorf("load comparison diff: %w", err)
	}
	patch, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return Diff{}, fmt.Errorf("load comparison diff: %w", err)
	}
	return Diff{Patch: patch, Kind: "Compare"}, nil
}

func (s *gitSession) CompareFileDiff(ctx context.Context, from, to string, file CommitFile, options DiffOptions) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	from, to, native, err := s.jjCompareRevisions(ctx, from, to)
	if err != nil {
		return Diff{}, err
	}
	if native {
		return s.jjComparePatch(ctx, from, to, options, &file)
	}

	args, err := s.compareArgs(from, to, "", options)
	if err != nil {
		return Diff{}, fmt.Errorf("load comparison file diff: %w", err)
	}
	paths := []string{file.Path}
	if file.PreviousPath != "" && file.PreviousPath != file.Path {
		paths = append(paths, file.PreviousPath)
	}
	args = append(args, "--")
	args = append(args, paths...)
	patch, err := s.cmd.New(args).RunWithOutput()
	if err != nil {
		return Diff{}, fmt.Errorf("load comparison file diff: %w", err)
	}
	return Diff{Patch: patch, Kind: "Compare"}, nil
}

// BranchCommits reads a branch with one bounded git log query, so its
// history is browsable without checking it out. This uses the same parser and
// immutable-statistics cache as History, rather than hydrating and sorting a
// second commit-loader pipeline before the first result can be shown.
func (s *gitSession) BranchCommits(ctx context.Context, branch string, limit int) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, fmt.Errorf("read branch commits: no branch chosen")
	}
	commits, err := s.SearchCommits(ctx, CommitFilter{Branch: branch, Limit: limit})
	if err != nil {
		return nil, fmt.Errorf("read commits of %s: %w", branch, err)
	}
	return commits, nil
}

// commitLogFormat is one commit per line: its fields separated by the unit
// separator, none of which a hash, name, date, parent list or subject line
// contains, so parsing stays unambiguous.
const commitLogFormat = "--format=%H%x1f%h%x1f%an%x1f%ae%x1f%at%x1f%P%x1f%D%x1f%s"
