package repository

import (
	"slices"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// pathSubcommands are the Git commands the app gives file names to after "--".
var pathSubcommands = map[string]bool{
	"add": true, "blame": true, "checkout": true, "clean": true, "commit": true,
	"diff": true, "log": true, "ls-files": true, "ls-tree": true, "mv": true,
	"reset": true, "restore": true, "rm": true, "show": true, "stash": true,
}

// useLiteralPathspecs makes Git take the file names of a command as they are.
// It reads a name after "--" as a pattern: "[id].tsx" also means "i.tsx" and
// "d.tsx", so discarding or staging one file would take the others with it.
// Names are only patterns when they hold a wildcard, and a command that asks
// for Git's pathspec magic itself (":(glob)…") is left as it is.
func useLiteralPathspecs(command *oscommands.CmdObj) {
	cmd := command.GetCmd()
	if cmd == nil {
		return
	}
	args := cmd.Args
	end := slices.Index(args, "--")
	if end < 0 || len(args) == 0 || args[0] != "git" || slices.Contains(args[:end], "--literal-pathspecs") {
		return
	}
	paths := args[end+1:]
	if !slices.ContainsFunc(paths, func(path string) bool { return strings.ContainsAny(path, `*?[`) }) ||
		slices.ContainsFunc(paths, func(path string) bool { return strings.HasPrefix(path, ":(") }) {
		return
	}
	subcommand := ""
	for i := 1; i < end; i++ {
		if args[i] == "-c" || args[i] == "-C" {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			subcommand = args[i]
			break
		}
	}
	if pathSubcommands[subcommand] {
		cmd.Args = slices.Insert(slices.Clone(args), 1, "--literal-pathspecs")
	}
}
