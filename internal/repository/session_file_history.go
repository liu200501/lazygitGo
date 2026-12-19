package repository

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// FileCommits reads up to limit commits that changed path, newest first,
// skipping the newest skip, following renames across the history, so the
// file's own history is browsable without a checkout and pages in as the
// drawer scrolls. Keep limit+skip: Git applies --skip before pathspec
// filtering here, so unrelated commits would otherwise shift a file's pages.
func (s *gitSession) FileCommits(ctx context.Context, path string, limit, skip int) ([]Commit, error) {
	return s.fileCommitsPage(ctx, path, []string{"HEAD"}, limit, skip)
}

// FileCommitsIncluding lets Git order the union of the checkout's file
// history and the history at hash. In particular, it must not concatenate or
// timestamp-sort two logs: either loses Git's order on non-linear history.
// --show-pulls keeps a selected merge in the path history when its changed
// file list includes path.
func (s *gitSession) FileCommitsIncluding(ctx context.Context, path, hash string, limit, skip int) ([]Commit, error) {
	if !fullRevisionObjectID(hash) {
		return nil, fmt.Errorf("read file history: invalid commit ID")
	}
	refs := []string{hash}
	if s.headHasCommit() {
		refs = []string{"HEAD", hash}
	}
	return s.fileCommitsPage(ctx, path, refs, limit, skip)
}

func (s *gitSession) fileCommitsPage(ctx context.Context, path string, refs []string, limit, skip int) ([]Commit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("read file history: no path chosen")
	}
	if limit <= 0 {
		return nil, fmt.Errorf("read file history: no limit chosen")
	}
	if skip < 0 {
		skip = 0
	}
	if s.jj.enabled() {
		jjCtx, cancel := context.WithTimeout(ctx, fileHistoryReadTimeout)
		defer cancel()
		if commits, ok := s.jjFileCommitsFollowingRenames(jjCtx, path, refs, limit, skip); ok {
			return commits, nil
		}
		scope := "::@"
		for _, ref := range refs {
			if ref != "HEAD" {
				scope += " | ::" + jjIDRevset(ref)
			}
		}
		entries, err := s.jjLog(jjCtx, "("+scope+") & ~root() & files(root-file:"+jjQuote(path)+")", limit+skip)
		if err != nil {
			return nil, fmt.Errorf("read the history of %s: %w", path, err)
		}
		commits := jjEntryCommits(entries)
		return commits[min(skip, len(commits)):], nil
	}
	commits, err := s.fileCommitsWithin(ctx, path, refs, limit+skip, skip)
	if err != nil {
		return nil, fmt.Errorf("read the history of %s: %w", path, err)
	}
	if len(commits) == 0 {
		return nil, nil
	}
	return commits, nil
}

type withoutRenameFollowKey struct{}

// WithoutRenameFollow makes the file history reads under ctx skip --follow.
// Git cannot use its changed-path shortcuts with --follow and walks the whole
// history, which takes many seconds on a history of a million commits, while
// the same log without it answers in a fraction of a second. The commits it
// lists are the file's own, without those from before a rename.
func WithoutRenameFollow(ctx context.Context) context.Context {
	return context.WithValue(ctx, withoutRenameFollowKey{}, true)
}

// RenameFollowSkipped reports whether ctx came from WithoutRenameFollow.
func RenameFollowSkipped(ctx context.Context) bool {
	return ctx.Value(withoutRenameFollowKey{}) != nil
}

// fileHistoryReadTimeout bounds `git log -- <path>`, which on a huge
// history can walk every commit to find a few that touched the file.
const fileHistoryReadTimeout = 60 * time.Second

// fileCommitsWithin gives one cancellable process context to the complete
// File History read, including its exact-path fallback. Timing out now stops
// Git rather than leaving an invisible full-history traversal running.
func (s *gitSession) fileCommitsWithin(ctx context.Context, path string, refs []string, limit, skip int) ([]Commit, error) {
	timeoutContext, cancel := context.WithTimeout(ctx, fileHistoryReadTimeout)
	defer cancel()
	commits, err := s.readFileHistory(timeoutContext, path, refs, limit, skip)
	if errors.Is(timeoutContext.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return nil, fmt.Errorf("Git took longer than %d seconds. This repository is large: turn on the commit-graph in Optimize repository performance, then try again", int(fileHistoryReadTimeout/time.Second))
	}
	return commits, err
}

func (s *gitSession) readFileHistory(ctx context.Context, path string, refs []string, limit, skip int) ([]Commit, error) {
	// An unborn HEAD makes git log fail instead of printing nothing, so answer
	// before asking Git (the previous model-loader path guarded this too).
	if slices.Equal(refs, []string{"HEAD"}) && !s.headHasCommit() {
		return nil, nil
	}
	if RenameFollowSkipped(ctx) {
		// The quick read must list what the followed read lists, rename
		// aside: same merges shown or left out, or the list changes under the
		// user when the followed read replaces it.
		commits, err := s.readFileHistoryLog(ctx, path, refs, limit, false, len(refs) > 1)
		if err != nil {
			return nil, err
		}
		if len(commits) == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			// The same last resort the followed read has.
			if commits, err = s.readFileHistoryLog(ctx, path, refs, limit, false, true); err != nil {
				return nil, err
			}
		}
		return commits[min(skip, len(commits)):], nil
	}
	commits, err := s.readFileHistoryLog(ctx, path, refs, limit, true, len(refs) > 1)
	if err != nil {
		return nil, err
	}
	if len(commits) > 0 {
		return commits[min(skip, len(commits)):], nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// --follow can lose the path entirely on non-linear history. The
	// exact-path log can still show edits and merges that introduced it.
	commits, err = s.readFileHistoryLog(ctx, path, refs, limit, false, true)
	if err != nil {
		return nil, err
	}
	return commits[min(skip, len(commits)):], nil
}

func (s *gitSession) readFileHistoryLog(ctx context.Context, path string, refs []string, limit int, follow, showPulls bool) ([]Commit, error) {
	args := []string{
		"git", "--literal-pathspecs", "log", "--no-patch", "--no-show-signature",
		fmt.Sprintf("--max-count=%d", limit), commitLogFormat,
	}
	if follow {
		args = append(args, "--follow")
	} else {
		args = append(args, "--no-follow")
	}
	if showPulls {
		args = append(args, "--show-pulls")
	}
	// Git's default order, newest first by date, whatever order the commit
	// lists use. The topological order groups a merged branch's commits apart
	// from the merge that brought them, so the file's own history came out in
	// no date order, and the merges the quick read adds by date sat far from
	// their commits. It is also what stops after the newest commits without
	// walking the whole history.
	args = append(args, refs...)
	args = append(args, "--", path)
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return nil, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, err
	}
	commits := parseCommitLog(output)
	if err := s.restoreCommitParents(ctx, commits); err != nil {
		return nil, err
	}
	return commits, nil
}

// restoreCommitParents puts each commit's real parents back. A log limited to a
// path rewrites them to the previous commit that touched the path, which is not
// the commit the files of this one are compared with: the diff of any other
// file of the commit would be read against the wrong base, or come out empty.
func (s *gitSession) restoreCommitParents(ctx context.Context, commits []Commit) error {
	if len(commits) == 0 {
		return nil
	}
	args := []string{"git", "log", "--no-walk=unsorted", "--no-show-signature", "--format=%H %P"}
	for _, commit := range commits {
		args = append(args, commit.Hash)
	}
	command, err := s.commandContext(ctx, args)
	if err != nil {
		return err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return err
	}
	parents := make(map[string][]string, len(commits))
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			parents[fields[0]] = fields[1:]
		}
	}
	for i := range commits {
		if real, ok := parents[commits[i].Hash]; ok {
			commits[i].Parents = real
		}
	}
	return nil
}

func (s *gitSession) worktreeFilePath(root string, filePath string) (string, error) {
	if s.sshClient != nil {
		cleanPath := pathpkg.Clean(filePath)
		if cleanPath == "." || pathpkg.IsAbs(cleanPath) || cleanPath == ".." || strings.HasPrefix(cleanPath, "../") {
			return "", fmt.Errorf("invalid repository path %q", filePath)
		}
		return pathpkg.Join(root, cleanPath), nil
	}
	cleanPath := filepath.Clean(filePath)
	if cleanPath == "." || filepath.IsAbs(cleanPath) || cleanPath == ".." || strings.HasPrefix(cleanPath, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid repository path %q", filePath)
	}
	return filepath.Join(root, cleanPath), nil
}

// stageNames are the paths `git add` is given for a file. A rename's old path
// is named only while the index still has it: once the rename is staged (an
// "R" or "RM" row) the old path is gone from both the index and the working
// tree, and naming it makes git refuse the whole command.
func stageNames(file File) []string {
	if file.Staged {
		return []string{file.Path}
	}
	return fileNames(file)
}

func fileNames(file File) []string {
	names := []string{file.Path}
	if file.PreviousPath != "" {
		names = append(names, file.PreviousPath)
	}
	return names
}

func snapshotFile(file *models.File) File {
	return File{
		Path:                    file.Path,
		PreviousPath:            file.PreviousPath,
		Status:                  file.ShortStatus,
		Staged:                  file.HasStagedChanges,
		Unstaged:                file.HasUnstagedChanges,
		Tracked:                 file.Tracked,
		Added:                   file.Added,
		Deleted:                 file.Deleted,
		HasMergeConflicts:       file.HasMergeConflicts,
		HasInlineMergeConflicts: file.HasInlineMergeConflicts,
		ConflictMarkerSize:      file.ConflictMarkerSize,
		LinesAdded:              file.LinesAdded,
		LinesDeleted:            file.LinesDeleted,
	}
}

func modelFile(file File) *models.File {
	return &models.File{
		Path:                    file.Path,
		PreviousPath:            file.PreviousPath,
		ShortStatus:             file.Status,
		HasStagedChanges:        file.Staged,
		HasUnstagedChanges:      file.Unstaged,
		Tracked:                 file.Tracked,
		Added:                   file.Added,
		Deleted:                 file.Deleted,
		HasMergeConflicts:       file.HasMergeConflicts,
		HasInlineMergeConflicts: file.HasInlineMergeConflicts,
		ConflictMarkerSize:      file.ConflictMarkerSize,
		LinesAdded:              file.LinesAdded,
		LinesDeleted:            file.LinesDeleted,
	}
}

func snapshotCommit(commit *models.Commit) Commit {
	return Commit{
		Hash:          commit.Hash(),
		ShortHash:     commit.ShortHash(),
		Subject:       commit.Name,
		AuthorName:    commit.AuthorName,
		AuthorEmail:   commit.AuthorEmail,
		UnixTimestamp: commit.UnixTimestamp,
		Marks:         &CommitMarks{Tags: append([]string(nil), commit.Tags...)},
		Parents:       append([]string(nil), commit.Parents()...),
	}
}

func snapshotBranch(branch *models.Branch) Branch {
	return Branch{
		Name:           branch.Name,
		DisplayName:    branch.DisplayName,
		Head:           branch.Head,
		DetachedHead:   branch.DetachedHead,
		UpstreamRemote: branch.UpstreamRemote,
		UpstreamBranch: branch.UpstreamBranch,
		Ahead:          branch.AheadForPull,
		Behind:         branch.BehindForPull,
		UpstreamGone:   branch.UpstreamGone,
		Subject:        branch.Subject,
	}
}

type stashAuthor struct {
	name, email string
	unix        int64
}

// stashAuthors reads who saved each stash and when, by commit hash, in one Git
// call. A failure leaves the stashes without that line rather than failing the
// snapshot.
func (s *gitSession) stashAuthors() map[string]stashAuthor {
	output, err := s.cmd.New([]string{"git", "stash", "list", "--format=%H%x1f%an%x1f%ae%x1f%at"}).RunWithOutput()
	if err != nil {
		return nil
	}
	authors := map[string]stashAuthor{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\x1f")
		if len(fields) != 4 || fields[0] == "" {
			continue
		}
		unix, _ := strconv.ParseInt(strings.TrimSpace(fields[3]), 10, 64)
		authors[fields[0]] = stashAuthor{name: fields[1], email: fields[2], unix: unix}
	}
	return authors
}
