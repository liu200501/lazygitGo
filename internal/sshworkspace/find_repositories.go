package sshworkspace

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// findRepositoriesScript prints, NUL-terminated, the folders below the current
// directory that hold a .git, looking depth levels down and stopping at limit.
// It does not go inside a repository it found, follow links, or visit hidden
// folders, node_modules or vendor, so a large checkout costs little. It uses
// only POSIX shell built-ins.
const findRepositoriesScript = `found=0; limit=$2
scan() {
  for d in "$1"/*/; do
    [ "$found" -ge "$limit" ] && return
    [ -d "$d" ] || continue
    n=${d%/}
    [ -L "$n" ] && continue
    case ${n##*/} in node_modules|vendor) continue;; esac
    if [ -e "$n/.git" ]; then printf '%s\0' "$n"; found=$((found+1)); continue; fi
    if [ "$2" -gt 1 ]; then scan "$n" $(($2 - 1)); fi
  done
}
scan . "$1"`

// FindGitRepositories lists the Git repositories inside a folder that is not
// one itself, as paths relative to it. Failure to look is not an error worth
// showing: callers treat it as "none found".
func (c *Client) FindGitRepositories(ctx context.Context, remotePath string, depth, limit int) ([]string, error) {
	if err := c.ready(); err != nil {
		return nil, err
	}
	cleaned, err := cleanRemotePath(remotePath)
	if err != nil {
		return nil, err
	}
	if depth < 1 || limit < 1 {
		return nil, errors.New("find repositories: depth and limit must be positive")
	}
	var stdout, stderr bytes.Buffer
	result, runErr := c.RunStreaming(ctx, ExecOptions{Dir: cleaned, Stdout: &stdout, Stderr: &stderr},
		"sh", "-c", findRepositoriesScript, "sh", strconv.Itoa(depth), strconv.Itoa(limit))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if runErr != nil || result.ExitCode != 0 {
		if runErr == nil {
			runErr = errors.New("find repositories: " + strings.TrimSpace(stderr.String()))
		}
		return nil, runErr
	}
	return parseFoundRepositories(stdout.Bytes()), nil
}

func parseFoundRepositories(output []byte) []string {
	var found []string
	for _, record := range bytes.Split(output, []byte{0}) {
		name := strings.TrimPrefix(string(record), "./")
		if name == "" || name == "." || strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
			continue
		}
		found = append(found, name)
	}
	sort.Strings(found)
	return found
}
