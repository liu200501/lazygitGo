package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// LargeCommitFileLimit is how many changed files a commit may have before its
// diff is never worked out. Past it, rename detection and line counting (both
// grow much faster than the file count) are skipped and only the first
// LargeCommitFileLimit paths are listed, so opening a commit that touches
// 100,000 files cannot freeze the machine.
const LargeCommitFileLimit = 500

// LoadAllCommitFilesLimit is the most files of one commit the app will ever list
// whole, with their lines counted, when asked to. Past it there is no way to
// load them: a diff that large is for the command line.
const LoadAllCommitFilesLimit = 5000

// ErrCommitTooLarge says a commit changes more files than can be loaded whole.
var ErrCommitTooLarge = fmt.Errorf("the commit changes more than %d files", LoadAllCommitFilesLimit)

// AllCommitFilesSession lists every file of a commit that has up to
// LoadAllCommitFilesLimit files, with their lines, past the usual cap.
type AllCommitFilesSession interface {
	CommitFilesAll(ctx context.Context, commit Commit) ([]CommitFile, error)
}

// CommitFilesAll is CommitFiles without the cap on a big commit, for a user who
// asked for it. A commit over LoadAllCommitFilesLimit files is refused.
func (s *gitSession) CommitFilesAll(ctx context.Context, commit Commit) ([]CommitFile, error) {
	if commit.OperationID() != "" {
		return []CommitFile{}, nil
	}
	_, total, err := s.nameStatus(ctx, commit, 0)
	if err != nil {
		return nil, err
	}
	if total > LoadAllCommitFilesLimit {
		return nil, ErrCommitTooLarge
	}
	return s.commitFiles(ctx, commit, true, true)
}

// CappedCommitFilesSession lists a commit's files without ever doing the
// expensive work on a huge one.
type CappedCommitFilesSession interface {
	// CommitFilesCapped is CommitFilesWithoutStats, except that a commit over
	// LargeCommitFileLimit files returns only its first LargeCommitFileLimit
	// paths, with no rename detection, and large set.
	CommitFilesCapped(ctx context.Context, commit Commit) (files []CommitFile, large bool, err error)
}

// CommitFileCountSession says how many files a commit changed without listing
// or diffing them, so a view can decide whether to load them by itself.
type CommitFileCountSession interface {
	CommitFileCount(ctx context.Context, commit Commit) (int, error)
}

func commitDiffBase(commit Commit) string {
	if len(commit.Parents) > 0 {
		return commit.Parents[0]
	}
	return models.EmptyTreeCommitHash
}

// CommitFileCount is how many files the commit changes. It reads only the
// changed paths, with no rename detection and no contents, so it is cheap
// even for a commit that touches a hundred thousand files, and cancelling ctx
// stops it.
func (s *gitSession) CommitFileCount(ctx context.Context, commit Commit) (int, error) {
	if commit.OperationID() != "" {
		return 0, nil
	}
	_, total, err := s.nameStatus(ctx, commit, 0)
	return total, err
}

// cappedNameStatus reads the commit's changed paths the cheap way: no rename
// detection and no contents, so the cost is linear in the file count. It
// returns the first LargeCommitFileLimit of them and whether there were more.
// Only the blame card, which cannot draw a hundred thousand rows, asks for it.
func (s *gitSession) cappedNameStatus(ctx context.Context, commit Commit) ([]CommitFile, bool, error) {
	files, total, err := s.nameStatus(ctx, commit, LargeCommitFileLimit)
	large := total > LargeCommitFileLimit
	if large {
		for i := range files {
			files[i].LinesSkipped = true
		}
	}
	return files, large, err
}

// nameStatus returns the changed paths and their number. keep is how many of
// them to return: all of them when negative, none when zero.
func (s *gitSession) nameStatus(ctx context.Context, commit Commit, keep int) ([]CommitFile, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if s.jj.enabled() && commitUsesJJDiff(commit) {
		files, err := s.jjCommitFiles(ctx, commit)
		total := len(files)
		if keep >= 0 && keep < total {
			files = files[:keep]
		}
		return files, total, err
	}
	command, err := s.commandContext(ctx, []string{
		"git", "diff-tree", "-r", "--no-renames", "--name-status", "-z",
		"--no-ext-diff", "--no-textconv", commitDiffBase(commit), commit.Hash,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count commit files: %w", err)
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, 0, fmt.Errorf("count commit files: %w", err)
	}
	files, total := parseCommitNameStatus(output, keep)
	return files, total, nil
}

// parseCommitNameStatus separates the records a caller keeps from the one Git
// output they came from. A capped result must not keep the uncapped output alive.
func parseCommitNameStatus(output string, keep int) ([]CommitFile, int) {
	records := strings.Count(output, "\x00") / 2
	capacity := records
	detach := keep >= 0 && keep < records
	if keep >= 0 {
		capacity = min(capacity, keep)
	}
	files := make([]CommitFile, 0, capacity)
	total := 0
	for at := 0; at < len(output); {
		status, ok := nextNULField(output, &at)
		if !ok {
			break
		}
		path, ok := nextNULField(output, &at)
		if !ok {
			break
		}
		total++
		if keep < 0 || len(files) < keep {
			if detach {
				path, status = strings.Clone(path), strings.Clone(status)
			}
			files = append(files, CommitFile{Path: path, Status: status})
		}
	}
	return files, total
}

// CommitFilesCapped lists the files of a commit, never working out the diff of
// one that changes more than LargeCommitFileLimit files.
func (s *gitSession) CommitFilesCapped(ctx context.Context, commit Commit) ([]CommitFile, bool, error) {
	if commit.OperationID() != "" {
		return []CommitFile{}, false, nil
	}
	capped, large, err := s.cappedNameStatus(ctx, commit)
	if err != nil {
		return nil, false, err
	}
	if large {
		return capped, true, nil
	}
	files, err := s.commitFiles(ctx, commit, false, false)
	return files, false, err
}

// commitIsLarge says whether the commit changes more than LargeCommitFileLimit
// files. A failed check counts as large: the caller only skips expensive,
// optional work.
func (s *gitSession) commitIsLarge(ctx context.Context, commit Commit) bool {
	_, large, err := s.cappedNameStatus(ctx, commit)
	return err != nil || large
}

// largeCommitsAmong names the commits, among the hashes given, that change more
// than LargeCommitFileLimit files. One read lists every path with no rename
// detection and no contents. A failed read names none: the caller then does
// what it always did.
func (s *gitSession) largeCommitsAmong(ctx context.Context, hashes []string) map[string]bool {
	if len(hashes) == 0 {
		return nil
	}
	output, err := s.commitStatsGit(ctx, strings.Join(hashes, "\n")+"\n",
		"diff-tree", "--stdin", "--root", "-r", "--no-renames", "--name-only", "-z",
		"--no-ext-diff", "--no-textconv", "--diff-merges=first-parent", "--pretty=format:%x01%H")
	if err != nil {
		return nil
	}
	return parseLargeCommits(output)
}

func parseLargeCommits(output string) map[string]bool {
	large := map[string]bool{}
	for _, chunk := range strings.Split(output, "\x01") {
		hash, paths, found := strings.Cut(chunk, "\n")
		if !found || strings.Count(paths, "\x00") <= LargeCommitFileLimit {
			continue
		}
		large[strings.Clone(hash)] = true
	}
	return large
}
