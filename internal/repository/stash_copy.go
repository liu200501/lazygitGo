package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SaveFilesToStash records a stash entry holding the chosen files as they are
// now, and touches neither the index nor the working tree. Git's own stash
// push and apply would each read every modified file of the tree again, which
// takes seconds with thousands of changes; this reads only the chosen files.
//
// The entry has the shape git stash makes: a commit of the working tree over
// HEAD, with the index commit as its second parent and, for files git does not
// track, a commit of those as the third.
func (s *gitSession) SaveFilesToStash(ctx context.Context, message string, files []File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("stash selected files: no files chosen")
	}
	message = stashMessageOrDefault(message)
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() error {
		if err := s.saveFilesToStash(message, files); err != nil {
			return fmt.Errorf("stash selected files: %w", err)
		}
		return nil
	}, s.changesCapture("Stash "+message, false))
}

func (s *gitSession) saveFilesToStash(message string, files []File) error {
	head, err := s.gitText("rev-parse", "--verify", "HEAD")
	if err != nil {
		return fmt.Errorf("HEAD is required")
	}
	branch, err := s.gitText("symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil || branch == "" {
		branch = "(no branch)"
	}
	root := s.git.RepoPaths.WorktreePath()
	known := s.indexedPaths(files)
	var tracked, untracked []string
	seen := map[string]bool{}
	for _, file := range files {
		for _, path := range []string{file.Path, file.PreviousPath} {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			if known[path] || (path == file.PreviousPath && file.PreviousPath != "") {
				tracked = append(tracked, path)
			} else {
				untracked = append(untracked, path)
			}
		}
	}
	identity := []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=recovery@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=recovery@localhost",
	}
	// Each tree is built in an index of its own, so the real one is not touched.
	tree := func(fromHead bool, entries string) (string, error) {
		name, remove, err := s.temporaryFile("lazygitgo-stash-copy-", nil, 0o600)
		if err != nil {
			return "", err
		}
		defer remove()
		if err := s.fileService().Remove(name); err != nil && !os.IsNotExist(err) {
			return "", err
		}
		env := "GIT_INDEX_FILE=" + name
		if fromHead {
			if output, err := s.cmd.New([]string{"git", "read-tree", head}).AddEnvVars(env).RunWithOutput(); err != nil {
				return "", fmt.Errorf("read HEAD: %w: %s", err, strings.TrimSpace(output))
			}
		}
		if entries != "" {
			if output, err := s.cmd.New([]string{"git", "update-index", "--add", "--remove", "-z", "--index-info"}).AddEnvVars(env).SetStdin(entries).RunWithOutput(); err != nil {
				return "", fmt.Errorf("write the entries: %w: %s", err, strings.TrimSpace(output))
			}
		}
		out, err := s.cmd.New([]string{"git", "write-tree"}).AddEnvVars(env).RunWithOutput()
		if err != nil {
			return "", fmt.Errorf("write the tree: %w: %s", err, strings.TrimSpace(out))
		}
		return strings.TrimSpace(out), nil
	}
	zeros := strings.Repeat("0", len(head))
	// What each chosen path holds in the working tree now.
	worktreeEntries := func(paths []string) (string, error) {
		var entries strings.Builder
		var regular []string
		modes := map[string]string{}
		for _, path := range paths {
			full := filepath.Join(root, filepath.FromSlash(path))
			info, err := os.Lstat(full)
			if err != nil || info.IsDir() {
				entries.WriteString("0 " + zeros + "\t" + path + "\x00")
				continue
			}
			mode := "100644"
			if info.Mode()&0o111 != 0 {
				mode = "100755"
			}
			if info.Mode()&os.ModeSymlink == 0 && !strings.ContainsAny(path, "\r\n\"") {
				regular, modes[path] = append(regular, path), mode
				continue
			}
			var blob string
			if info.Mode()&os.ModeSymlink != 0 {
				target, err := os.Readlink(full)
				if err != nil {
					return "", err
				}
				mode = "120000"
				blob, err = s.cmd.New([]string{"git", "hash-object", "-w", "--stdin"}).SetStdin(target).RunWithOutput()
				if err != nil {
					return "", fmt.Errorf("save %s: %w: %s", path, err, strings.TrimSpace(blob))
				}
			} else if blob, err = s.cmd.New([]string{"git", "hash-object", "-w", "--path=" + path, "--", full}).RunWithOutput(); err != nil {
				return "", fmt.Errorf("save %s: %w: %s", path, err, strings.TrimSpace(blob))
			}
			entries.WriteString(mode + " " + strings.TrimSpace(blob) + " 0\t" + path + "\x00")
		}
		if len(regular) > 0 {
			// One process for all of them. A path within the repository also
			// tells Git which attributes the file has.
			output, err := s.cmd.New([]string{"git", "-C", root, "hash-object", "-w", "--stdin-paths"}).SetStdin(strings.Join(regular, "\n") + "\n").RunWithOutput()
			blobs := strings.Fields(output)
			if err != nil || len(blobs) != len(regular) {
				return "", fmt.Errorf("save %d files: %w: %s", len(regular), err, strings.TrimSpace(output))
			}
			for i, path := range regular {
				entries.WriteString(modes[path] + " " + blobs[i] + " 0\t" + path + "\x00")
			}
		}
		return entries.String(), nil
	}
	workEntries, err := worktreeEntries(tracked)
	if err != nil {
		return err
	}
	workTree, err := tree(true, workEntries)
	if err != nil {
		return err
	}
	// What the index holds for them.
	listing, _, err := s.readGit([]string{"git", "ls-files", "--stage", "-z"})
	if err != nil {
		return fmt.Errorf("read the index: %w", err)
	}
	chosen := map[string]bool{}
	for _, path := range tracked {
		chosen[path] = true
	}
	var indexEntries strings.Builder
	inIndex := map[string]bool{}
	for _, record := range strings.Split(listing, "\x00") {
		meta, path, ok := strings.Cut(record, "\t")
		if ok && chosen[path] && strings.HasSuffix(meta, " 0") {
			inIndex[path] = true
			indexEntries.WriteString(record + "\x00")
		}
	}
	for _, path := range tracked {
		if !inIndex[path] {
			indexEntries.WriteString("0 " + zeros + "\t" + path + "\x00")
		}
	}
	indexTree, err := tree(true, indexEntries.String())
	if err != nil {
		return err
	}
	commit := func(treeID, msg string, parents ...string) (string, error) {
		args := []string{"git", "commit-tree", treeID}
		for _, parent := range parents {
			args = append(args, "-p", parent)
		}
		args = append(args, "-m", msg)
		out, err := s.cmd.New(args).AddEnvVars(identity...).RunWithOutput()
		if err != nil {
			return "", fmt.Errorf("write a commit: %w: %s", err, strings.TrimSpace(out))
		}
		return strings.TrimSpace(out), nil
	}
	indexCommit, err := commit(indexTree, "index on "+branch, head)
	if err != nil {
		return err
	}
	parents := []string{head, indexCommit}
	if len(untracked) > 0 {
		entries, err := worktreeEntries(untracked)
		if err != nil {
			return err
		}
		untrackedTree, err := tree(false, entries)
		if err != nil {
			return err
		}
		untrackedCommit, err := commit(untrackedTree, "untracked files on "+branch)
		if err != nil {
			return err
		}
		parents = append(parents, untrackedCommit)
	}
	label := "On " + branch + ": " + message
	stash, err := commit(workTree, label, parents...)
	if err != nil {
		return err
	}
	if output, err := s.cmd.New([]string{"git", "stash", "store", "-m", label, stash}).RunWithOutput(); err != nil {
		return fmt.Errorf("store the stash: %w: %s", err, strings.TrimSpace(output))
	}
	return nil
}
