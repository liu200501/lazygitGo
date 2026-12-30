package repository

import (
	"context"
	"fmt"
	"os"
	pathpkg "path"
	"slices"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
	"github.com/jesseduffield/lazygit/pkg/utils"
)

// sessionWorktrees keeps local behavior unchanged and replaces every local
// stat/read in Lazygit's worktree loader when the repository is over SSH.
func (s *gitSession) sessionWorktrees() ([]*models.Worktree, map[string]worktreeMetadata, error) {
	if s.sshClient == nil {
		var worktrees []*models.Worktree
		var metadata map[string]worktreeMetadata
		var worktreesErr, metadataErr error
		reads := s.newReadGroup(2)
		reads.Go(func() { worktrees, worktreesErr = s.git.Loaders.Worktrees.GetWorktrees() })
		reads.Go(func() { metadata, metadataErr = s.sessionWorktreeMetadata() })
		if err := reads.Wait(); err != nil {
			return nil, nil, err
		}
		if worktreesErr != nil {
			return nil, nil, worktreesErr
		}
		return worktrees, metadata, metadataErr
	}
	output, err := s.cmd.New([]string{"git", "worktree", "list", "--porcelain"}).DontLog().RunWithOutput()
	if err != nil {
		return nil, nil, err
	}
	worktrees := parseSessionWorktrees(output)
	metadata := parseWorktreeMetadata(output)
	for _, worktree := range worktrees {
		if _, statErr := s.fileService().Stat(worktree.Path); statErr != nil {
			worktree.IsPathMissing = os.IsNotExist(statErr)
		}
		if worktree.IsPathMissing {
			continue
		}
		gitDir, gitDirErr := s.cmd.New([]string{"git", "-C", worktree.Path, "rev-parse", "--absolute-git-dir"}).DontLog().RunWithOutput()
		if gitDirErr == nil {
			worktree.GitDir = strings.TrimSpace(gitDir)
		}
	}
	for _, worktree := range worktrees {
		if worktree.GitDir != "" {
			worktree.IsCurrent = worktree.GitDir == s.git.RepoPaths.WorktreeGitDirPath()
			worktree.IsMain = worktree.GitDir == s.git.RepoPaths.RepoGitDirPath()
		} else {
			worktree.IsCurrent = worktree.Path == s.git.RepoPaths.WorktreePath()
			worktree.IsMain = worktree.Path == s.git.RepoPaths.RepoPath()
		}
	}
	uniqueSessionWorktreeNames(worktrees)
	for index, worktree := range worktrees {
		if worktree.IsCurrent {
			copy(worktrees[1:index+1], worktrees[0:index])
			worktrees[0] = worktree
			break
		}
	}
	for _, worktree := range worktrees {
		if worktree.Branch != "" || worktree.GitDir == "" {
			continue
		}
		for _, dir := range []string{"rebase-merge", "rebase-apply"} {
			content, readErr := s.fileService().ReadFile(s.joinPath(worktree.GitDir, dir, "head-name"))
			if readErr == nil {
				worktree.Branch = strings.TrimPrefix(strings.TrimSpace(string(content)), "refs/heads/")
				worktree.IsRebasingOrBisecting = true
				break
			}
		}
		if worktree.Branch == "" {
			if content, readErr := s.fileService().ReadFile(s.joinPath(worktree.GitDir, "BISECT_START")); readErr == nil {
				worktree.Branch = strings.TrimSpace(string(content))
				worktree.IsRebasingOrBisecting = true
			}
		}
	}
	return worktrees, metadata, nil
}

func parseSessionWorktrees(output string) []*models.Worktree {
	var worktrees []*models.Worktree
	var current *models.Worktree
	for _, line := range strings.Split(utils.NormalizeLinefeeds(output), "\n") {
		if line == "" && current != nil {
			worktrees = append(worktrees, current)
			current = nil
			continue
		}
		if line == "bare" {
			current = nil
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			current = &models.Worktree{Path: strings.TrimPrefix(line, "worktree ")}
		case current != nil && strings.HasPrefix(line, "HEAD "):
			current.Head = strings.TrimPrefix(line, "HEAD ")
		case current != nil && strings.HasPrefix(line, "branch "):
			current.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		}
	}
	if current != nil {
		worktrees = append(worktrees, current)
	}
	return worktrees
}

type worktreeMetadata struct {
	Locked      bool
	LockReason  string
	Prunable    bool
	PruneReason string
}

// ListWorktrees returns identities and Git metadata for pickers without inspecting
// the files or the last commit in any checkout.
func (s *gitSession) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	return s.worktreeRows(ctx, nil, true)
}

func (s *gitSession) worktreeRows(ctx context.Context, core *Snapshot, deferLinked bool) ([]Worktree, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	modelWorktrees, worktreeMetadata, err := s.sessionWorktrees()
	if err != nil {
		return nil, err
	}
	worktrees := make([]Worktree, 0, len(modelWorktrees))
	for _, worktree := range modelWorktrees {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		metadata := worktreeMetadata[worktree.Path]
		row := Worktree{
			Name:          worktree.Name,
			Path:          worktree.Path,
			Branch:        worktree.Branch,
			Head:          worktree.Head,
			Current:       worktree.IsCurrent,
			Main:          worktree.IsMain,
			Missing:       worktree.IsPathMissing,
			OperationLive: worktree.IsRebasingOrBisecting,
			Locked:        metadata.Locked,
			LockReason:    metadata.LockReason,
			Prunable:      metadata.Prunable,
			PruneReason:   metadata.PruneReason,
		}
		if !row.Missing && row.Path != "" {
			row.StatusDeferred = true
			switch {
			case canReuseWorktreeStatus(&row, core):
				setCurrentWorktreeStatus(&row, *core)
				s.readWorktreeCommit(ctx, &row)
			case !deferLinked:
				s.readWorktreeStatus(ctx, &row)
			}
		}
		worktrees = append(worktrees, row)
	}
	return worktrees, ctx.Err()
}

// LoadWorktreeStatuses fills only the deferred rows requested by the view.
func (s *gitSession) LoadWorktreeStatuses(ctx context.Context, worktrees []Worktree) ([]Worktree, error) {
	rows := slices.Clone(worktrees)
	for i := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if rows[i].StatusDeferred && !rows[i].Missing {
			s.readWorktreeStatus(ctx, &rows[i])
		}
	}
	return rows, ctx.Err()
}

func canReuseWorktreeStatus(row *Worktree, core *Snapshot) bool {
	if !row.Current || core == nil || core.partialUntracked {
		return false
	}
	if core.Head == "" && row.Branch != core.Branch {
		return false
	}
	// Git lists an unborn worktree with an all-zero object ID.
	return row.Head == core.HeadHash || (core.HeadHash == "" && strings.Trim(row.Head, "0") == "")
}

func setCurrentWorktreeStatus(row *Worktree, core Snapshot) {
	row.Staged, row.Modified, row.Untracked = 0, 0, 0
	for _, file := range core.Files {
		countWorktreeEntry(row, file.Status)
	}
	row.Ahead, row.Behind = 0, 0
	if branch := core.HeadBranch; branch != nil {
		row.Ahead, _ = strconv.Atoi(branch.Ahead)
		row.Behind, _ = strconv.Atoi(branch.Behind)
	}
	row.StatusDeferred = false
}

func (s *gitSession) readWorktreeGit(ctx context.Context, path string, args ...string) (string, error) {
	cmd, err := s.commandContext(ctx, append([]string{"git", "-C", path}, args...))
	if err != nil {
		return "", err
	}
	return s.runWithOutputContext(ctx, cmd.DontLog())
}

func (s *gitSession) readWorktreeStatus(ctx context.Context, row *Worktree) {
	stdout, err := s.readWorktreeGit(ctx, row.Path, "status", "--porcelain=v1", "--branch", "--untracked-files=all")
	if err == nil {
		row.Staged, row.Modified, row.Untracked, row.Ahead, row.Behind = 0, 0, 0, 0, 0
		parseWorktreeStatus(stdout, row)
		row.StatusDeferred = false
	}
	if ctx.Err() == nil {
		s.readWorktreeCommit(ctx, row)
	}
}

func (s *gitSession) readWorktreeCommit(ctx context.Context, row *Worktree) {
	stdout, err := s.readWorktreeGit(ctx, row.Path, "log", "-1", "--format=%ct%x00%s")
	if err == nil {
		timestamp, subject, _ := strings.Cut(strings.TrimSpace(stdout), "\x00")
		row.LastCommitAt, _ = strconv.ParseInt(timestamp, 10, 64)
		row.LastSubject = subject
	}
}

func parseWorktreeStatus(output string, status *Worktree) {
	for _, line := range strings.Split(utils.NormalizeLinefeeds(output), "\n") {
		if strings.HasPrefix(line, "## ") {
			if bracket := strings.IndexByte(line, '['); bracket >= 0 {
				line = line[bracket+1:]
			}
			for _, part := range strings.Split(line, ",") {
				part = strings.Trim(part, " []")
				if value := strings.TrimPrefix(part, "ahead "); value != part {
					status.Ahead, _ = strconv.Atoi(value)
				}
				if value := strings.TrimPrefix(part, "behind "); value != part {
					status.Behind, _ = strconv.Atoi(value)
				}
			}
			continue
		}
		countWorktreeEntry(status, line)
	}
}

func countWorktreeEntry(row *Worktree, xy string) {
	if len(xy) < 2 {
		return
	}
	if xy[:2] == "??" {
		row.Untracked++
		return
	}
	if xy[0] != ' ' {
		row.Staged++
	}
	if xy[1] != ' ' {
		row.Modified++
	}
}

func (s *gitSession) sessionWorktreeMetadata() (map[string]worktreeMetadata, error) {
	output, err := s.cmd.New([]string{"git", "worktree", "list", "--porcelain"}).DontLog().RunWithOutput()
	if err != nil {
		return nil, err
	}
	return parseWorktreeMetadata(output), nil
}

func parseWorktreeMetadata(output string) map[string]worktreeMetadata {
	metadata := map[string]worktreeMetadata{}
	path := ""
	current := worktreeMetadata{}
	flush := func() {
		if path != "" {
			metadata[path] = current
		}
		path = ""
		current = worktreeMetadata{}
	}
	for _, line := range strings.Split(utils.NormalizeLinefeeds(output), "\n") {
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			path = strings.TrimPrefix(line, "worktree ")
		case line == "locked":
			current.Locked = true
		case strings.HasPrefix(line, "locked "):
			current.Locked = true
			current.LockReason = strings.TrimPrefix(line, "locked ")
		case line == "prunable":
			current.Prunable = true
		case strings.HasPrefix(line, "prunable "):
			current.Prunable = true
			current.PruneReason = strings.TrimPrefix(line, "prunable ")
		}
	}
	flush()
	return metadata
}

func uniqueSessionWorktreeNames(worktrees []*models.Worktree) {
	used := map[string]int{}
	for _, worktree := range worktrees {
		base := pathpkg.Base(pathpkg.Clean(worktree.Path))
		if base == "." || base == "/" || base == "" {
			base = "worktree"
		}
		used[base]++
		name := base
		if used[base] > 1 {
			name = fmt.Sprintf("%s-%d", base, used[base])
		}
		worktree.Name = name
	}
}
