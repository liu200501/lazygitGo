package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// A jj repository without a .git beside it keeps its Git objects inside .jj, or
// borrows the Git directory of the repository it is a workspace of. Git reads it
// when told where both are, with an index of its own that the session keeps in
// step with the working copy's parent, the way jj does for a colocated one.
type jjOwnGit struct {
	root   string
	gitDir string
	// internal means the Git directory is jj's own store, so its HEAD is this
	// session's to keep. A borrowed directory's HEAD belongs to its worktree.
	internal bool
}

func (g *jjOwnGit) env() []string {
	return []string{
		"GIT_DIR=" + g.gitDir,
		"GIT_WORK_TREE=" + g.root,
		"GIT_INDEX_FILE=" + filepath.Join(g.root, ".jj", "lazygitgo.index"),
	}
}

// errJJOwnNeedsJJ is why a repository only jj can write did not open.
var errJJOwnNeedsJJ = errors.New("this folder is a jj repository without Git beside it, and it needs a working jj to open")

// findJJOwnGit returns how to read the jj repository path belongs to, or nil
// when the nearest repository around path is one Git finds by itself.
func findJJOwnGit(path string) *jjOwnGit {
	dir, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return nil
		}
		if info, err := os.Stat(filepath.Join(dir, ".jj")); err == nil && info.IsDir() {
			return jjOwnGitAt(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

func jjOwnGitAt(root string) *jjOwnGit {
	jjDir := filepath.Join(root, ".jj")
	repo := filepath.Join(jjDir, "repo")
	// A secondary workspace has a file here that names the shared repository.
	if info, err := os.Stat(repo); err != nil {
		return nil
	} else if !info.IsDir() {
		target, err := os.ReadFile(repo)
		if err != nil {
			return nil
		}
		repo = resolveFrom(jjDir, string(target))
	}
	store := filepath.Join(repo, "store")
	target, err := os.ReadFile(filepath.Join(store, "git_target"))
	if err != nil {
		return nil
	}
	gitDir := resolveFrom(store, string(target))
	if info, err := os.Stat(gitDir); err != nil || !info.IsDir() {
		return nil
	}
	return &jjOwnGit{root: root, gitDir: gitDir, internal: gitDir == filepath.Join(store, "git")}
}

func resolveFrom(dir, target string) string {
	target = strings.TrimSpace(target)
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	return filepath.Clean(target)
}

// jjOwnRoots are the environments of the open jj-only repositories, by their
// working-tree root, for the Git commands that run outside a session.
var jjOwnRoots sync.Map

// GitCommand is git run in root, told where the repository is when Git cannot
// find that out itself.
func GitCommand(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	if env, ok := jjOwnRoots.Load(filepath.Clean(root)); ok {
		cmd.Env = append(os.Environ(), env.([]string)...)
	}
	configureBackgroundCommand(cmd)
	return cmd
}

// syncJJOwnGit makes Git's view follow jj's in a repository jj does not keep
// colocated: refs are exchanged, and HEAD and the index sit on the working
// copy's parent.
func (s *gitSession) syncJJOwnGit(ctx context.Context) error {
	own := s.jj.own
	s.jj.ownMu.Lock()
	defer s.jj.ownMu.Unlock()
	// Import first, so a tag made with Git reaches jj before jj writes refs.
	for _, step := range []string{"import", "export"} {
		if _, err := s.jjOutput(ctx, "--quiet", "git", step); err != nil {
			return err
		}
	}
	output, err := s.jjRead(ctx, "log", "--no-graph", "-r", "@", "-T", `self.parents().map(|c| c.commit_id()).join(" ")`)
	if err != nil {
		return err
	}
	parent := ""
	if fields := strings.Fields(output); len(fields) > 0 && fields[0] != jjRootCommit {
		parent = fields[0]
	}
	if parent != "" && parent == s.jj.ownParent {
		return nil
	}
	// These write only the private index and jj's own HEAD, so they run
	// outside the guard that refuses Git changes to a jj repository.
	run := func(args ...string) error {
		if out, err := GitCommand(ctx, own.root, args...).CombinedOutput(); err != nil {
			return errors.New("git " + args[0] + ": " + strings.TrimSpace(string(out)))
		}
		return nil
	}
	if parent == "" {
		return run("read-tree", "--empty")
	}
	if err := run("read-tree", "--reset", parent); err != nil {
		return err
	}
	if own.internal {
		if err := run("update-ref", "--no-deref", "HEAD", parent); err != nil {
			return err
		}
	}
	s.jj.ownParent = parent
	return nil
}
