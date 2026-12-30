package sshworkspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrNoGit is a host or container without Git.
var ErrNoGit = errors.New("Git is not installed there")

// UntrustedError is a repository Git refuses to read, because another user
// owns it and it is not listed in safe.directory.
type UntrustedError struct{ Path string }

func (e *UntrustedError) Error() string {
	return "Git does not trust the repository at " + e.Path + ", which another user owns"
}

// As newer and as older Git word it.
var untrustedPath = regexp.MustCompile(`(?:dubious ownership in repository at|unsafe repository \() *'([^'\n]+)'`)

// GitRoot checks repository membership, including subfolders and linked
// worktrees. Only Git's explicit not-a-repository diagnostic means absence;
// permission, missing executable and transport failures remain errors.
func (c *Client) GitRoot(ctx context.Context, dir string) (string, bool, error) {
	result, err := c.Run(ctx, dir, "env", "LC_ALL=C", "git", "rev-parse", "--show-toplevel")
	output := strings.TrimSpace(string(result.Output))
	if err != nil {
		if result.ExitCode == 128 && strings.Contains(output, "fatal: not a git repository") {
			return "", false, nil
		}
		// env's status for a command it cannot find.
		if result.ExitCode == 127 {
			return "", false, ErrNoGit
		}
		if found := untrustedPath.FindStringSubmatch(output); result.ExitCode == 128 && found != nil {
			return "", false, &UntrustedError{Path: found[1]}
		}
		return "", false, fmt.Errorf("check remote Git repository: %s: %w", output, err)
	}
	if !strings.HasPrefix(output, "/") || strings.ContainsAny(output, "\r\n\x00") {
		return "", false, fmt.Errorf("Git returned an invalid repository root %q", output)
	}
	return output, true, nil
}
