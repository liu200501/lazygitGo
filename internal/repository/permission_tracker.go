package repository

import (
	"strings"
	"sync"
)

// permissionTracker remembers the last git command the operating system
// refused because another user owns a file it had to change. A mutation that
// fails that way is then reported as a PermissionError carrying that command,
// so any of them can offer to run it again with sudo, not only the few that
// check for it themselves.
type permissionTracker struct {
	mu   sync.Mutex
	args []string
}

// sudoSubcommands are the git commands that may be repeated with sudo: they
// change files in the working tree. Network commands are left out, because as
// root they would use root's credentials and keys, not the user's. Commit and
// rebase are left out too: they write objects and refs that must stay owned by
// the user, and a rebase is many commands, not one.
var sudoSubcommands = map[string]bool{
	"clean": true, "restore": true, "reset": true, "checkout": true, "switch": true,
	"merge": true, "stash": true, "cherry-pick": true, "revert": true, "rm": true,
	"mv": true, "apply": true,
}

// gitSubcommand is the git command in args ("git", options…, subcommand, …),
// and the index it sits at.
func gitSubcommandAt(args []string) (string, int) {
	if len(args) == 0 || args[0] != "git" {
		return "", -1
	}
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "-c" || args[i] == "-C":
			i++
		case strings.HasPrefix(args[i], "-"):
		default:
			return args[i], i
		}
	}
	return "", -1
}

func isPermissionText(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "permission denied") || strings.Contains(text, "operation not permitted")
}

func (t *permissionTracker) reset() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.args = nil
	t.mu.Unlock()
}

// note records args when a repeatable command failed. The runner's own error
// is often only an exit status, with Git's words added further up, so whether
// the failure was a permission refusal is decided later, by wrap, on the final
// error.
func (t *permissionTracker) note(args []string, err error) {
	if t == nil || err == nil {
		return
	}
	sub, at := gitSubcommandAt(args)
	if at < 0 || !sudoSubcommands[sub] {
		return
	}
	t.mu.Lock()
	// Global options such as -c core.x=y could change what root runs; drop
	// them and keep the subcommand and its own arguments.
	t.args = append([]string(nil), args[at:]...)
	t.mu.Unlock()
}

// wrap turns a permission failure of a mutation into a PermissionError.
func (t *permissionTracker) wrap(err error) error {
	if t == nil || err == nil || !isPermissionText(err) {
		return err
	}
	if _, already := AsPermissionError(err); already {
		return err
	}
	t.mu.Lock()
	args := t.args
	t.mu.Unlock()
	if len(args) == 0 {
		return err
	}
	return &PermissionError{Command: "git " + strings.Join(args, " "), Args: args, Err: err}
}

// DangerOf says how much a repeated command can destroy, for the question the
// user answers before it runs with more rights: "" for an ordinary change, or
// a short key naming the risk.
func DangerOf(args []string) string {
	if len(args) == 0 {
		return ""
	}
	has := func(flags ...string) bool {
		for _, a := range args[1:] {
			for _, f := range flags {
				if a == f {
					return true
				}
			}
		}
		return false
	}
	switch args[0] {
	case "clean":
		return "clean"
	case "reset":
		if has("--hard") {
			return "reset-hard"
		}
	case "checkout", "restore", "switch":
		if has("--", "-f", "--force", "--discard-changes", "-B") || args[0] == "restore" {
			return "overwrite"
		}
	case "rm":
		return "overwrite"
	}
	return ""
}

// PermissionClassifier lets the window turn any failed action into a
// PermissionError when the operating system refused a git command for
// ownership, whichever way the action ran its commands.
type PermissionClassifier interface {
	// ForgetPermission clears what an earlier action left behind.
	ForgetPermission()
	// ClassifyPermission returns err as a PermissionError when it is one.
	ClassifyPermission(err error) error
}

func (s *gitSession) ForgetPermission()                  { s.denied.reset() }
func (s *gitSession) ClassifyPermission(err error) error { return s.denied.wrap(err) }
