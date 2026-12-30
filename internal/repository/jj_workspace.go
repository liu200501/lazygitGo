package repository

import (
	"context"
	"errors"
	"os"
	"strings"
)

var errJJStale = errors.New("the jj working copy is stale; update it before making changes")

// JJWorkspace is one working copy of a jj repository.
type JJWorkspace struct {
	Name, Head, Path string
	Current          bool
}

// JJWorkspaceSession lists the repository's workspaces.
type JJWorkspaceSession interface {
	JJWorkspaces(ctx context.Context) ([]JJWorkspace, error)
}

func (s *gitSession) JJWorkspaces(ctx context.Context) ([]JJWorkspace, error) {
	if !s.jj.enabled() {
		return nil, errJJOnly
	}
	const template = `"{\"name\":" ++ json(name) ++ ",\"head\":" ++ json(target.commit_id()) ++ ",\"path\":" ++ json(root) ++ "}\n"`
	output, err := s.jjOutput(ctx, "--ignore-working-copy", "workspace", "list", "-T", template)
	if err != nil {
		return nil, err
	}
	list, err := parseJSONLines[JJWorkspace](output)
	if err != nil {
		return nil, err
	}
	root := s.git.RepoPaths.WorktreePath()
	for i := range list {
		list[i].Current = sameDirectory(list[i].Path, root)
	}
	return list, nil
}

// sameDirectory follows links, so /tmp and /private/tmp are one place.
func sameDirectory(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

// JJSetupSession sets jj up beside an existing Git repository, and reports on
// the jj that reads one.
type JJSetupSession interface {
	// InitJJ adds jj to the repository, keeping Git beside it.
	InitJJ(ctx context.Context) error
	// JJDiagnostics lists the jj version and the settings this app depends on.
	JJDiagnostics(ctx context.Context) ([]string, error)
	// JJSparsePatterns lists the paths the working copy keeps.
	JJSparsePatterns(ctx context.Context) ([]string, error)
	// JJIdentity is the author jj commits with, from its own user settings.
	// Either is empty when unset: jj does not read Git's.
	JJIdentity(ctx context.Context) (name, email string, err error)
	// SetJJIdentity writes the author into the user's jj settings, so it
	// applies to every jj repository.
	SetJJIdentity(ctx context.Context, name, email string) error
}

func (s *gitSession) JJIdentity(ctx context.Context) (name, email string, err error) {
	read := func(key string) (string, error) {
		value, err := s.jjOutput(ctx, "--ignore-working-copy", "config", "get", key)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			return "", nil // Not set.
		}
		return strings.TrimSpace(value), nil
	}
	if name, err = read("user.name"); err != nil {
		return "", "", err
	}
	if email, err = read("user.email"); err != nil {
		return "", "", err
	}
	return name, email, nil
}

func (s *gitSession) SetJJIdentity(ctx context.Context, name, email string) error {
	name, email = strings.TrimSpace(name), strings.TrimSpace(email)
	if name == "" || email == "" || strings.ContainsAny(name+email, "\x00\r\n") {
		return errors.New("a name and an email are needed")
	}
	for _, kv := range [][2]string{{"user.name", name}, {"user.email", email}} {
		if _, err := s.jjOutput(ctx, "--ignore-working-copy", "config", "set", "--user", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func (s *gitSession) InitJJ(ctx context.Context) error {
	if s.jj.enabled() {
		return errors.New("jj is already set up here")
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	_, err := s.jjOutput(ctx, "git", "init", "--colocate")
	return err
}

func (s *gitSession) JJDiagnostics(ctx context.Context) ([]string, error) {
	version, err := s.jjOutput(ctx, "version")
	if err != nil {
		return nil, err
	}
	lines := []string{strings.TrimSpace(version)}
	for _, key := range []string{"user.name", "user.email", "ui.merge-editor", "snapshot.auto-track", "snapshot.max-new-file-size"} {
		value, err := s.jjOutput(ctx, "--ignore-working-copy", "config", "get", key)
		if err != nil {
			value = "-" // Not set.
		}
		lines = append(lines, key+" = "+RedactSecrets(strings.TrimSpace(value)))
	}
	return lines, nil
}

func (s *gitSession) JJSparsePatterns(ctx context.Context) ([]string, error) {
	if !s.jj.enabled() {
		return nil, errJJOnly
	}
	output, err := s.jjOutput(ctx, "--ignore-working-copy", "sparse", "list")
	if err != nil {
		return nil, err
	}
	var paths []string
	for line := range strings.SplitSeq(output, "\n") {
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}
