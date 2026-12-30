package repository

import (
	"context"
	"os/exec"
	"slices"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"

	"github.com/FleetingEcho/flit/wsl"
)

// wslBoundedLogLimit is the longest log whose answer from a running shell is
// held whole.
const wslBoundedLogLimit = 5000

// wslReadOnlyGit reports that a Git command line, "git" left out, only reads.
func wslReadOnlyGit(args []string) bool {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-c" || args[0] == "-C" {
			if len(args) < 2 {
				return false
			}
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	name, rest := args[0], args[1:]
	for _, arg := range rest {
		// These read their input or write a file.
		if arg == "--" {
			break
		}
		if arg == "--stdin" || strings.HasPrefix(arg, "--batch") || strings.HasPrefix(arg, "--output=") || arg == "--output" {
			return false
		}
	}
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	switch name {
	case "status", "diff", "diff-tree", "diff-index", "diff-files", "log", "show", "rev-parse", "rev-list",
		"for-each-ref", "ls-files", "ls-tree", "cat-file", "merge-base", "show-ref", "name-rev", "describe",
		"blame", "count-objects", "version", "check-ignore":
		return true
	case "config":
		reads := func(arg string) bool {
			return arg == "--get" || arg == "--get-all" || arg == "--get-regexp" || arg == "--list" || arg == "-l"
		}
		return slices.ContainsFunc(rest, reads)
	case "symbolic-ref":
		names := 0
		for _, arg := range rest {
			switch {
			case arg == "-d" || arg == "--delete" || arg == "-m":
				return false
			case !strings.HasPrefix(arg, "-"):
				names++
			}
		}
		return names == 1
	case "stash":
		return first == "list" || first == "show"
	case "worktree":
		return first == "list"
	case "tag":
		return slices.Contains(rest, "--list") || slices.Contains(rest, "-l")
	case "reflog":
		return first == "show"
	case "remote":
		return first == "" || first == "-v" || first == "get-url"
	}
	return false
}

// wslShellArgs takes apart a command that routeWSLGit has sent to a
// distribution: wsl.exe --distribution D --cd DIR --exec env NAME=value... git
// and its arguments. git is where "git" stands in argv.
func wslShellArgs(cmd *exec.Cmd) (distro, dir string, argv []string, git int, ok bool) {
	a := cmd.Args
	if cmd.Err != nil || len(a) < 7 || a[1] != "--distribution" || a[3] != "--cd" || a[5] != "--exec" {
		return "", "", nil, 0, false
	}
	git = slices.Index(a[6:], "git")
	return a[2], a[4], a[6:], git, git >= 0
}

// countInWSLShell runs a diff-tree that is told its commits on its input, which
// runWSLCommand leaves alone because a Git command given input may write.
func countInWSLShell(ctx context.Context, cmd *exec.Cmd, input string) (wsl.Result, bool) {
	distro, dir, argv, git, ok := wslShellArgs(cmd)
	if !ok || git+1 >= len(argv) || argv[git+1] != "diff-tree" {
		return wsl.Result{}, false
	}
	return wsl.Run(ctx, distro, dir, false, argv, input)
}

// runWSLCommand runs on a running shell a command that routeWSLGit has sent to
// a distribution, when it only reads.
func runWSLCommand(ctx context.Context, cmd *exec.Cmd, merge bool) (wsl.Result, bool) {
	distro, dir, argv, git, ok := wslShellArgs(cmd)
	if !ok || cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil || !wslReadOnlyGit(argv[git+1:]) {
		return wsl.Result{}, false
	}
	return wsl.Run(ctx, distro, dir, merge, argv, "")
}

// wslRead answers a lazygit command from a running shell. A command that asks
// for a password or streams its output is left to lazygit.
func wslRead(ctx context.Context, command *oscommands.CmdObj, merge bool) (wsl.Result, bool) {
	if command.ShouldStreamOutput() || command.GetCredentialStrategy() != oscommands.NONE {
		return wsl.Result{}, false
	}
	return runWSLCommand(ctx, command.GetCmd(), merge)
}

// combinedWSLResult is the result as lazygit's RunWithOutput gives it: a failure
// is named by what it printed.
func combinedWSLResult(r wsl.Result) (string, error) {
	output, err := string(r.Stdout), r.Err()
	if err != nil && output != "" {
		err = &wslOutputError{output, r.Code}
	}
	return output, err
}

// separateWSLResult is the result as lazygit's RunWithOutputs gives it.
func separateWSLResult(r wsl.Result) (string, string, error) {
	stderr, err := string(r.Stderr), r.Err()
	if err != nil && stderr != "" {
		err = &wslOutputError{stderr, r.Code}
	}
	return string(r.Stdout), stderr, err
}

type wslOutputError struct {
	output string
	code   int
}

func (e *wslOutputError) Error() string { return e.output }
func (e *wslOutputError) ExitCode() int { return e.code }
