//go:build !windows && !darwin

package repository

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// worktreeWatch adds watches to a working tree, leaving out what Git ignores:
// every directory costs one of the system's limited inotify watches, and
// folders such as node_modules hold most of them.
type worktreeWatch struct {
	root     string
	excluded func(string, fs.DirEntry) bool
	add      func(string) error

	// skipped holds the ignored directories left unwatched, to look at again
	// when the index or the ignore rules change.
	skipped map[string]bool
	// nested holds submodules and other repositories inside the tree. Their
	// contents answer to their own rules, so these rules do not apply there.
	nested map[string]bool
}

func newWorktreeWatch(root string, excluded func(string, fs.DirEntry) bool, add func(string) error) *worktreeWatch {
	return &worktreeWatch{
		root: root, excluded: excluded, add: add,
		skipped: make(map[string]bool), nested: make(map[string]bool),
	}
}

// walk watches the directories at dirs and below, one level at a time so that
// Git is asked once per level. It reports how many it watched.
func (w *worktreeWatch) walk(ctx context.Context, dirs []string) (int, error) {
	tracked := w.trackedDirs(ctx)
	added := 0
	for level := dirs; len(level) > 0; {
		ignored := w.ignored(ctx, level, tracked)
		var next []string
		for _, dir := range level {
			if err := ctx.Err(); err != nil {
				return added, err
			}
			if ignored[dir] {
				w.skipped[dir] = true
				continue
			}
			delete(w.skipped, dir)
			// The watch comes before the listing, so a directory created in
			// between is reported.
			var entries []os.DirEntry
			err := w.add(dir)
			if err == nil {
				added++
				entries, err = os.ReadDir(dir)
			}
			// A directory below the root can vanish while it is being read.
			if err != nil {
				if dir != w.root && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)) {
					continue
				}
				return added, err
			}
			for _, entry := range entries {
				path := filepath.Join(dir, entry.Name())
				if entry.Name() == ".git" && dir != w.root {
					w.nested[dir] = true
				}
				if entry.IsDir() && !w.excluded(path, entry) {
					next = append(next, path)
				}
			}
		}
		level = next
	}
	return added, nil
}

// trackedDirs names the directories holding something in the index, which are
// watched even where an ignore rule covers them. It is read only when needed
// to overrule a rule, but a failure leaves the set empty either way.
func (w *worktreeWatch) trackedDirs(ctx context.Context) map[string]bool {
	output, err := GitCommand(ctx, w.root, "ls-files", "-z").Output()
	if err != nil {
		return nil
	}
	tracked := make(map[string]bool)
	for name := range strings.SplitSeq(string(output), "\x00") {
		// A submodule is listed by its own directory, so the name counts too.
		for name != "" && name != "." && !tracked[filepath.Join(w.root, name)] {
			tracked[filepath.Join(w.root, name)] = true
			name = filepath.Dir(name)
		}
	}
	return tracked
}

// ignored reports which of dirs an ignore rule covers and nothing tracked
// keeps. When Git cannot say, nothing is left out.
func (w *worktreeWatch) ignored(ctx context.Context, dirs []string, tracked map[string]bool) map[string]bool {
	if tracked == nil {
		return nil
	}
	var input strings.Builder
	for _, dir := range dirs {
		if dir == w.root || tracked[dir] || w.inNested(dir) {
			continue
		}
		relative, err := filepath.Rel(w.root, dir)
		if err != nil {
			continue
		}
		// The prefix keeps a name starting with ":" from reading as magic.
		input.WriteString("./" + relative + "\x00")
	}
	if input.Len() == 0 {
		return nil
	}
	// --no-index asks the rules alone; what is tracked was dealt with above.
	command := GitCommand(ctx, w.root, "check-ignore", "--no-index", "-z", "--stdin")
	command.Stdin = strings.NewReader(input.String())
	output, err := command.Output()
	// Git exits with 1 when none of them is ignored.
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return nil
	}
	ignored := make(map[string]bool)
	for name := range strings.SplitSeq(string(output), "\x00") {
		if name != "" {
			ignored[filepath.Join(w.root, name)] = true
		}
	}
	return ignored
}

// inNested reports whether dir lies inside a repository nested in the tree.
func (w *worktreeWatch) inNested(dir string) bool {
	for parent := filepath.Dir(dir); parent != w.root && len(parent) > len(w.root); parent = filepath.Dir(parent) {
		if w.nested[parent] {
			return true
		}
	}
	return false
}
