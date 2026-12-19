package repository

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// WorktreeStateCommit returns a commit holding everything a worktree has right
// now: its HEAD plus the staged, modified and untracked files (ignored files
// stay out). The worktree's own index and files are never touched: the files
// are read into a throwaway index, and only the new objects are written. A
// worktree with nothing uncommitted is its HEAD itself.
func (s *gitSession) WorktreeStateCommit(ctx context.Context, worktreePath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return "", fmt.Errorf("worktree path is required")
	}
	if s.sshClient != nil {
		return "", fmt.Errorf("the state of a worktree on an SSH host cannot be captured here")
	}
	// A repository set up for Git LFS names git-lfs as a clean filter. Without
	// the program, "git add" dies on the first LFS file ("git-lfs: not found")
	// and the whole snapshot with it. The filter only turns a file into its
	// pointer, which the snapshot does not need to be readable, so it is
	// switched off when the program is missing.
	var filterOverrides []string
	if _, err := exec.LookPath("git-lfs"); err != nil {
		filterOverrides = []string{"-c", "filter.lfs.process=", "-c", "filter.lfs.clean=", "-c", "filter.lfs.smudge=", "-c", "filter.lfs.required=false"}
	}
	git := func(env []string, args ...string) (string, error) {
		argv := append([]string{"git", "-C", worktreePath}, filterOverrides...)
		argv = append(argv, args...)
		command := s.cmd.New(argv)
		if len(env) > 0 {
			command = command.AddEnvVars(env...)
		}
		output, err := command.RunWithOutput()
		return strings.TrimSpace(output), err
	}
	head, err := git(nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read the worktree's HEAD: %w", err)
	}
	dir, err := os.MkdirTemp("", "lazygitgo-worktree-state-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	// Start from a copy of the worktree's own index: it remembers each file's
	// size and modification time, so "add -A" hashes only what changed. An
	// index built from "read-tree HEAD" knows nothing about the files and makes
	// git read every tracked file, which takes tens of seconds in a big tree.
	seeded := false
	if indexPath, err := git(nil, "rev-parse", "--path-format=absolute", "--git-path", "index"); err == nil && indexPath != "" {
		if data, err := os.ReadFile(indexPath); err == nil && os.WriteFile(filepath.Join(dir, "index"), data, 0o600) == nil {
			seeded = true
		}
	}
	if !seeded {
		if _, err := git(env, "read-tree", "HEAD"); err != nil {
			return "", fmt.Errorf("read the worktree's tree: %w", err)
		}
	}
	// A file that cannot be read, such as one another user's build left, is left
	// as the index has it: the worktree still opens with everything else.
	if output, err := git(env, "add", "-A", "--ignore-errors"); err != nil && len(unreadFiles(output+"\n"+err.Error())) == 0 {
		return "", fmt.Errorf("read the worktree's files: %w", err)
	}
	tree, err := git(env, "write-tree")
	if err != nil {
		return "", fmt.Errorf("write the worktree's tree: %w", err)
	}
	headTree, err := git(nil, "rev-parse", "--verify", "HEAD^{tree}")
	if err != nil {
		return "", err
	}
	if tree == headTree {
		return head, nil
	}
	identity := []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=lazygitgo@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=lazygitgo@localhost",
	}
	commit, err := git(identity, "commit-tree", tree, "-p", head, "-m", "Uncommitted state of a worktree")
	if err != nil {
		return "", fmt.Errorf("record the worktree's state: %w", err)
	}
	return commit, nil
}
