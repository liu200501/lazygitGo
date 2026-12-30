package repository

import (
	"errors"
	"strings"
)

// PermissionError is a Git command that stopped because the user may not
// change a file: it is owned by another user, as a build run in a container
// leaves it. Command is the line that failed, so it can be run again with
// more rights, where the user can see it and type a password.
type PermissionError struct {
	Command string
	// Args are the arguments after "git", for running it again with sudo
	// without parsing Command. Empty when the command cannot be repeated.
	Args []string
	Err  error
}

func (e *PermissionError) Error() string { return e.Err.Error() }
func (e *PermissionError) Unwrap() error { return e.Err }

// permissionFailure marks err as a PermissionError when its text says the
// operating system refused the change; any other error comes back as it is.
func permissionFailure(command string, err error) error {
	if err == nil {
		return nil
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "permission denied") || strings.Contains(text, "operation not permitted") {
		return &PermissionError{Command: command, Err: err}
	}
	return err
}

// AsPermissionError finds the PermissionError in err's chain.
func AsPermissionError(err error) (*PermissionError, bool) {
	var denied *PermissionError
	if errors.As(err, &denied) {
		return denied, true
	}
	return nil, false
}

// permissionFailureArgs is permissionFailure for a git command whose arguments
// are known, so the user can run it again with more rights.
func permissionFailureArgs(args []string, err error) error {
	failed := permissionFailure(strings.Join(args, " "), err)
	if denied, ok := failed.(*PermissionError); ok && len(args) > 1 && args[0] == "git" {
		denied.Args = append([]string(nil), args[1:]...)
	}
	return failed
}
