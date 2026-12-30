package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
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
	// remote means the paths are an SSH host's.
	remote bool
}

func (g *jjOwnGit) env() []string {
	if g.remote {
		return []string{"GIT_DIR=" + g.gitDir, "GIT_WORK_TREE=" + g.root,
			"GIT_INDEX_FILE=" + path.Join(g.root, ".jj", "lazygitgo.index")}
	}
	return []string{
		"GIT_DIR=" + g.gitDir,
		"GIT_WORK_TREE=" + g.root,
		"GIT_INDEX_FILE=" + filepath.Join(g.root, ".jj", "lazygitgo.index"),
	}
}

// location is where an SSH command may be told the repository is.
func (g *jjOwnGit) location() map[string]string {
	return map[string]string{"GIT_DIR": g.gitDir, "GIT_WORK_TREE": g.root}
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

// jjRemoteFiles is what finding a jj repository on an SSH host reads.
type jjRemoteFiles interface {
	Stat(string) (os.FileInfo, error)
	ReadFile(string) ([]byte, error)
}

// findRemoteJJOwnGit is findJJOwnGit for a folder on an SSH host.
func findRemoteJJOwnGit(files jjRemoteFiles, dir string) *jjOwnGit {
	resolve := func(from, target string) string {
		target = strings.TrimSpace(target)
		if !path.IsAbs(target) {
			target = path.Join(from, target)
		}
		return path.Clean(target)
	}
	for dir = path.Clean(dir); ; dir = path.Dir(dir) {
		if _, err := files.Stat(path.Join(dir, ".git")); err == nil {
			return nil
		}
		jjDir := path.Join(dir, ".jj")
		if info, err := files.Stat(jjDir); err != nil || !info.IsDir() {
			if dir == "/" || dir == "." {
				return nil
			}
			continue
		}
		repo := path.Join(jjDir, "repo")
		info, err := files.Stat(repo)
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			target, err := files.ReadFile(repo)
			if err != nil {
				return nil
			}
			repo = resolve(jjDir, string(target))
		}
		store := path.Join(repo, "store")
		target, err := files.ReadFile(path.Join(store, "git_target"))
		if err != nil {
			return nil
		}
		gitDir := resolve(store, string(target))
		if info, err := files.Stat(gitDir); err != nil || !info.IsDir() {
			return nil
		}
		return &jjOwnGit{root: dir, gitDir: gitDir, internal: gitDir == path.Join(store, "git"), remote: true}
	}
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
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	if env, ok := jjOwnRoots.Load(filepath.Clean(root)); ok {
		cmd.Env = append(os.Environ(), env.([]string)...)
	}
	// A Git hook's process hands GIT_INDEX_FILE on to the Git it runs.
	if cmd.Env == nil && isWSLDir(root) {
		cmd.Env = os.Environ()
	}
	routeWSLGit(cmd)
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
		if s.remote != nil {
			command, err := s.commandContext(ctx, append([]string{"git"}, args...))
			if err != nil {
				return err
			}
			if out, err := s.remote.runWithOutputContext(ctx, command.AddEnvVars(own.env()...).DontLog()); err != nil {
				return errors.New("git " + args[0] + ": " + strings.TrimSpace(out))
			}
			return nil
		}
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
