package repository

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// jjOn is the user's choice to read colocated jj repositories with jj. Like
// the safety journal switch it is a window preference shared by every tab.
var jjOn atomic.Bool

// SetJJEnabled turns jj support on or off for repositories opened after the
// call. The application initializes this from its persisted setting.
func SetJJEnabled(enabled bool) { jjOn.Store(enabled) }

// jjGitRoots are the colocated repositories the user chose to open with Git,
// by working-tree root.
var jjGitRoots atomic.Pointer[map[string]bool]

// SetJJGitRepositories chooses which colocated repositories open with Git
// instead of jj, for repositories opened after the call.
func SetJJGitRepositories(roots []string) {
	chosen := make(map[string]bool, len(roots))
	for _, root := range roots {
		chosen[root] = true
	}
	jjGitRoots.Store(&chosen)
}

func jjGitChosen(root string) bool {
	chosen := jjGitRoots.Load()
	return chosen != nil && (*chosen)[root]
}

// ErrJJReadOnly is the reason a Git action is refused in a jj repository: jj
// owns the working-copy commit and the history, and a Git rewrite there leaves
// jj to reconcile changes the user did not make with jj.
var ErrJJReadOnly = errors.New("this action is turned off in a jj repository; use jj to change history or the working copy")

// jjState marks a session that reads a jj repository with jj. The
// command runner and the session share it, so the runner can refuse Git
// mutations for the library's commands as well as for the session's own.
type jjState struct {
	on atomic.Bool
	// warning tells the user why a repository with .jj opened with Git only.
	warning atomic.Pointer[string]
	// gitChosen marks a colocated repository the user opened with Git.
	gitChosen bool
	// own says how Git reads a repository that is not colocated. It is set
	// before any command runs and does not change.
	own       *jjOwnGit
	ownMu     sync.Mutex
	ownParent string
}

// JJColocatedGit reports a colocated jj repository opened with Git by choice,
// which can be switched back to jj.
func (s *gitSession) JJColocatedGit() bool { return s.jj != nil && s.jj.gitChosen }

// JJColocated reports a jj repository that Git could open too.
func (s *gitSession) JJColocated() bool { return s.jj.enabled() && s.jj.own == nil }

func (j *jjState) enabled() bool { return j != nil && j.on.Load() }

// JJ reports whether jj reads this repository, so the window can show it.
func (s *gitSession) JJ() bool { return s.jj.enabled() }

// fallbackWarning says why a repository with .jj opened with Git only.
func (j *jjState) fallbackWarning() string {
	if j == nil {
		return ""
	}
	if warning := j.warning.Load(); warning != nil {
		return *warning
	}
	return ""
}

// guard returns ErrJJReadOnly for a Git command that would change the
// repository, when the session is in jj mode.
func (j *jjState) guard(args []string) error {
	if j.fallbackWarning() != "" && len(args) > 0 && args[0] == "git" {
		sub, _ := gitSubcommand(args[1:])
		if sub == "fetch" || sub == "push" || sub == "tag" {
			return ErrJJReadOnly
		}
	} else if !j.enabled() {
		return nil
	}
	if gitCommandAllowedInJJ(args) {
		return nil
	}
	return ErrJJReadOnly
}

// Commands with both read and write forms are checked separately below.
var gitReadCommands = map[string]bool{
	"annotate": true, "archive": true, "blame": true, "cat-file": true, "check-attr": true,
	"check-ignore": true, "check-ref-format": true, "cherry": true, "count-objects": true,
	"describe": true, "diff": true, "diff-files": true, "diff-index": true, "diff-tree": true,
	"for-each-ref": true, "format-patch": true, "fsck": true, "grep": true,
	"help": true, "interpret-trailers": true, "log": true, "ls-files": true, "ls-remote": true,
	"ls-tree": true, "merge-base": true, "merge-tree": true, "name-rev": true, "patch-id": true,
	"range-diff": true, "rev-list": true, "rev-parse": true,
	"shortlog": true, "show": true, "show-ref": true, "status": true, "var": true,
	"verify-commit": true, "verify-tag": true, "version": true, "whatchanged": true,
}

// gitCommandAllowedInJJ reports whether a Git command line is safe to run in
// a jj repository. Anything it does not know is refused.
func gitCommandAllowedInJJ(args []string) bool {
	if len(args) == 0 || args[0] != "git" {
		return true
	}
	sub, rest := gitSubcommand(args[1:])
	if gitReadCommands[sub] {
		return true
	}
	positional := slices.DeleteFunc(slices.Clone(rest), func(arg string) bool { return strings.HasPrefix(arg, "-") })
	first := ""
	if len(positional) > 0 {
		first = positional[0]
	}
	switch sub {
	case "":
		// "git --version" and similar.
		return true
	case "tag":
		return true
	case "fetch":
		// Native jj fetch handles branches. Keep the dedicated tag action.
		return slices.Equal(rest, []string{"--tags"})
	case "push":
		// Only the explicit tag forms used by PushTag and DeleteRemoteTag.
		if len(rest) < 2 || strings.HasPrefix(rest[0], "-") {
			return false
		}
		return len(rest) == 3 && rest[1] == "tag" && !strings.HasPrefix(rest[2], "-") ||
			len(rest) == 2 && rest[1] == "--tags" ||
			len(rest) == 2 && strings.HasPrefix(rest[1], ":refs/tags/") && !strings.Contains(rest[1][1:], ":")
	case "remote":
		return first == "" || first == "get-url" || first == "show"
	case "config":
		return slices.ContainsFunc(rest, func(arg string) bool {
			switch arg {
			case "--get", "--get-all", "--get-regexp", "--get-urlmatch", "--list", "-l", "get", "list":
				return true
			}
			return false
		})
	case "branch":
		return !slices.ContainsFunc(rest, func(arg string) bool {
			switch arg {
			case "-d", "-D", "--delete", "-m", "-M", "--move", "-c", "-C", "--copy", "-f", "--force",
				"-u", "--unset-upstream", "--edit-description", "--create-reflog", "-t", "--track", "--no-track":
				return true
			}
			return strings.HasPrefix(arg, "--set-upstream-to")
		}) && (len(positional) == 0 || slices.ContainsFunc(rest, func(arg string) bool {
			switch arg {
			case "--list", "-l", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at":
				return true
			}
			return false
		}))
	case "stash":
		return first == "list" || first == "show"
	case "worktree":
		return first == "list"
	case "reflog":
		return first != "expire" && first != "delete" && first != "drop"
	case "bisect":
		return first == "log"
	case "submodule":
		return first == "status"
	case "apply":
		return slices.Contains(rest, "--check")
	case "hash-object":
		return !slices.Contains(rest, "-w")
	case "symbolic-ref":
		return len(positional) <= 1 && !slices.Contains(rest, "-d") && !slices.Contains(rest, "--delete")
	}
	return false
}

// gitSubcommand skips Git's global options and returns the subcommand and
// its arguments.
func gitSubcommand(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-c" || arg == "-C" || arg == "--git-dir" || arg == "--work-tree" || arg == "--namespace":
			i++
		case strings.HasPrefix(arg, "-"):
		default:
			return arg, args[i+1:]
		}
	}
	return "", nil
}

// RepositoryCapabilities describes the native actions the session exposes.
// Native jj fetch and explicit Git tag actions remain available in jj mode;
// actions addressed to the current Git branch need an attached Git checkout.
type RepositoryCapabilities struct {
	MutateGitWorkspace bool
	SyncCurrentBranch  bool
}

func (s *gitSession) Capabilities() RepositoryCapabilities {
	gitWorkspace := !s.jj.enabled() && s.jj.fallbackWarning() == ""
	return RepositoryCapabilities{MutateGitWorkspace: gitWorkspace, SyncCurrentBranch: gitWorkspace}
}
