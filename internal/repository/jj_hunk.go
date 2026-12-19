package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// jjHunkScript is the diff editor jj runs to take part of one file's change.
// $1 is the parent's files, $2 the change's, $3 a patch of the chosen lines or
// nothing when they are the whole file, $4 the file and $5 "discard" to take the
// lines out of the change instead of choosing them. It is a Git alias, so Git's
// own shell runs it on every system.
const jjHunkScript = `!f() { set -e; unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR; ` +
	`L=$1; R=$2; P=$3; F=$4; chmod -R u+w "$R"; ` +
	`if [ "$5" = discard ]; then ` +
	`if [ -n "$P" ]; then cd "$R"; git apply -R --whitespace=nowarn "$P"; ` +
	`elif [ -e "$L/$F" ]; then mkdir -p "$(dirname "$R/$F")"; rm -f "$R/$F"; cp -p "$L/$F" "$R/$F"; ` +
	`else rm -f "$R/$F"; fi; ` +
	`else ` +
	`K=$(mktemp); H=; if [ -e "$R/$F" ]; then cp -p "$R/$F" "$K"; H=1; fi; ` +
	`find "$R" -mindepth 1 -delete; cp -Rp "$L/." "$R/"; chmod -R u+w "$R"; ` +
	`if [ -n "$P" ]; then cd "$R"; git apply --whitespace=nowarn "$P"; ` +
	`elif [ -n "$H" ]; then mkdir -p "$(dirname "$R/$F")"; rm -f "$R/$F"; cp -p "$K" "$R/$F"; ` +
	`else rm -f "$R/$F"; fi; rm -f "$K"; ` +
	`fi; }; f`

// JJHunks reports whether part of a file can be moved here: the diff editor jj
// runs needs this machine's Git.
func (s *gitSession) JJHunks() bool { return s.jj.enabled() && s.remote == nil }

// applyJJHunk moves, splits off or removes the chosen part of one file in the
// change action.Target. The caller holds the worktree lock and has checked that
// the repository is still the one the user saw.
func (s *gitSession) applyJJHunk(ctx context.Context, action JJAction) error {
	if s.remote != nil {
		return errors.New("moving part of a file is not available over SSH")
	}
	target := jjIDRevset(action.Target)
	if target == "" || len(action.Paths) != 1 || action.Paths[0] == "" {
		return errors.New("choose a change and one file in it")
	}
	patch := ""
	if !action.Whole {
		if action.Patch == "" {
			return errors.New("choose the lines to take")
		}
		file, err := os.CreateTemp("", "lazygitgo-hunk-*.patch")
		if err != nil {
			return err
		}
		defer os.Remove(file.Name())
		_, err = file.WriteString(action.Patch)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		patch = file.Name()
	}
	mode := "choose"
	if action.Kind == JJHunkDiscard {
		mode = "discard"
	}
	// JSON's strings and arrays are also TOML's.
	editArgs, err := json.Marshal([]string{"-c", "alias.lazygitgo-hunk=" + jjHunkScript, "lazygitgo-hunk",
		"$left", "$right", patch, action.Paths[0], mode})
	if err != nil {
		return err
	}
	const tool = "lazygitgo-hunk"
	args := []string{
		"--config=ui.diff-instructions=false",
		"--config=merge-tools." + tool + ".program=\"git\"",
		"--config=merge-tools." + tool + ".edit-args=" + string(editArgs),
	}
	switch action.Kind {
	case JJHunkSquash:
		args = append(args, "squash", "--revision="+target, "--use-destination-message", "--tool="+tool)
	case JJHunkSplit:
		if action.Description == "" {
			return errors.New("enter a description")
		}
		args = append(args, "split", "--revision="+target, "--tool="+tool, "--message="+action.Description)
	case JJHunkDiscard:
		args = append(args, "diffedit", "--revision="+target, "--tool="+tool)
	default:
		return fmt.Errorf("unknown hunk action %d", action.Kind)
	}
	_, err = s.jjOutput(ctx, args...)
	return err
}
