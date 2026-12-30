package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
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
	// A repository set up for Git LFS names git-lfs as a clean filter. Without
	// the program, "git add" dies on the first LFS file ("git-lfs: not found")
	// and the whole snapshot with it. The filter only turns a file into its
	// pointer, which the snapshot does not need to be readable, so it is
	// switched off when the program is missing.
	var filterOverrides []string
	if !s.gitLFSAvailable(worktreePath) {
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
	unborn := false
	if err != nil {
		// A branch with no commit yet has no HEAD to read; any other failure
		// is a real one.
		if _, symbolic := git(nil, "symbolic-ref", "-q", "HEAD"); symbolic != nil {
			return "", fmt.Errorf("read the worktree's HEAD: %w", err)
		}
		unborn = true
	}
	identity := []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=lazygitgo@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=lazygitgo@localhost",
	}
	// The throwaway index lives where Git runs: a local temporary directory, or,
	// on an SSH host, a scratch directory on that host.
	dir, err := s.worktreeStateDir()
	if err != nil {
		return "", err
	}
	files := s.fileService()
	defer files.RemoveAll(dir)
	indexCopy := s.joinPath(dir, "index")
	env := []string{"GIT_INDEX_FILE=" + indexCopy}
	if unborn {
		// With no commit to compare against, the state is compared with an
		// empty one: every file shows as new, as in a first commit.
		emptyIndex := []string{"GIT_INDEX_FILE=" + s.joinPath(dir, "empty-index")}
		emptyTree, err := git(emptyIndex, "write-tree")
		if err != nil {
			return "", fmt.Errorf("write an empty tree: %w", err)
		}
		if head, err = git(identity, "commit-tree", emptyTree, "-m", "Empty state of a worktree"); err != nil {
			return "", fmt.Errorf("record an empty state: %w", err)
		}
	}
	// Start from a copy of the worktree's own index: it remembers each file's
	// size and modification time, so "add -A" hashes only what changed. An
	// index built from "read-tree HEAD" knows nothing about the files and makes
	// git read every tracked file, which takes tens of seconds in a big tree.
	seeded := false
	if indexPath, err := git(nil, "rev-parse", "--path-format=absolute", "--git-path", "index"); err == nil && indexPath != "" {
		// The time is read first; see keepIndexTime.
		if info, err := files.Stat(indexPath); err == nil {
			if data, err := files.ReadFile(indexPath); err == nil && files.WriteFileAtomic(indexCopy, data, 0o600) == nil {
				seeded = s.keepIndexTime(indexCopy, info) == nil
			}
		}
	}
	if !seeded {
		if _, err := git(env, "read-tree", head); err != nil {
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
	headTree, err := git(nil, "rev-parse", "--verify", head+"^{tree}")
	if err != nil {
		return "", err
	}
	if tree == headTree {
		return head, nil
	}
	commit, err := git(identity, "commit-tree", tree, "-p", head, "-m", "Uncommitted state of a worktree")
	if err != nil {
		return "", fmt.Errorf("record the worktree's state: %w", err)
	}
	return commit, nil
}

// keepIndexTime gives a copy of the index the original's time. Git reads a
// file again when it is no older than the index, so a newer copy would hide an
// edit that kept the file's size, made in the second the index was written. The
// original's time is read before its content: an index rewritten in between
// then only makes Git look at more files.
func (s *gitSession) keepIndexTime(name string, original os.FileInfo) error {
	return s.fileService().Chtimes(name, original.ModTime(), original.ModTime())
}

// gitLFSAvailable reports whether git-lfs can be run where the worktree is.
func (s *gitSession) gitLFSAvailable(worktreePath string) bool {
	if s.sshClient != nil || isWSLDir(worktreePath) {
		_, err := s.cmd.New([]string{"git", "-C", worktreePath, "lfs", "version"}).RunWithOutput()
		return err == nil
	}
	_, err := exec.LookPath("git-lfs")
	return err == nil
}

// worktreeStateDir makes the private directory the snapshot's index lives in.
func (s *gitSession) worktreeStateDir() (string, error) {
	if remote, ok := s.fileService().(*sshSessionFiles); ok {
		var suffix [8]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return "", err
		}
		dir := s.joinPath(remote.scratchRoot, "worktree-state-"+hex.EncodeToString(suffix[:]))
		if remote.scratchRoot == "" {
			return "", fmt.Errorf("remote scratch directory is not configured")
		}
		if err := remote.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		return dir, nil
	}
	return os.MkdirTemp(s.gitTempDir(), "lazygitgo-worktree-state-")
}
