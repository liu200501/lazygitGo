package repository

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// HookRefusedError is a commit or push that one of the repository's own Git
// hooks stopped. Its text is what the hook wrote, such as the failures of a test
// run, so nothing in it tells what Git met.
type HookRefusedError struct {
	Push bool
	Err  error
}

func (e *HookRefusedError) Error() string { return e.Err.Error() }
func (e *HookRefusedError) Unwrap() error { return e.Err }

// AsHookRefused finds the HookRefusedError in err's chain.
func AsHookRefused(err error) (*HookRefusedError, bool) {
	var refused *HookRefusedError
	ok := errors.As(err, &refused)
	return refused, ok
}

// pushFailed is what Git ends every push with that it began and did not finish.
const pushFailed = "error: failed to push some refs to"

// pushStatusLine is Git's line for a ref that was turned down.
var pushStatusLine = regexp.MustCompile(`(?m)^[ \t]*! \[.*$`)

// pushError classifies a failed push. One that lists no ref was stopped here,
// where a pre-push hook is what stops it.
func (s *gitSession) pushError(err error, force bool) error {
	lower := strings.ToLower(ansiEscapePattern.ReplaceAllString(err.Error(), ""))
	if !strings.Contains(lower, pushFailed) || pushStatusLine.MatchString(lower) ||
		containsAny(lower, "error: src refspec", "rpc failed", "the remote end hung up", "unexpected disconnect") ||
		!s.hasGitHook("pre-push") {
		return safeNetworkError(err, force)
	}
	// Git LFS uploads from this hook, and so does meet the server.
	var lfs []string
	for line := range strings.Lines(err.Error()) {
		if containsAny(strings.ToLower(line), "lfs", "batch response:") {
			lfs = append(lfs, line)
		}
	}
	if len(lfs) > 0 {
		kind := safeNetworkError(errors.New(strings.Join(lfs, "")), false)
		if errors.Is(kind, ErrAuthentication) || errors.Is(kind, ErrRemoteUnreachable) || errors.Is(kind, ErrRemoteNotFound) {
			return kind
		}
	}
	return &HookRefusedError{Push: true, Err: errors.New(RedactSecrets(err.Error()))}
}

// commitError marks err, of a git commit that wrote output, when a hook refused
// it. Git tells of its own failures in a line that begins with "fatal:", or by
// the few words below; a hook's refusal it leaves to the hook.
func (s *gitSession) commitError(err error, output string) error {
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "fatal: ") || strings.HasPrefix(line, "error: Error building trees") ||
			strings.HasPrefix(line, "nothing to commit") || strings.HasPrefix(line, "nothing added to commit") ||
			strings.HasPrefix(line, "no changes added to commit") {
			return err
		}
	}
	if !slices.ContainsFunc([]string{"pre-commit", "commit-msg", "prepare-commit-msg", "pre-merge-commit"}, s.hasGitHook) {
		return err
	}
	return &HookRefusedError{Err: err}
}

// hasGitHook says the repository has a hook of that name. Newer versions of Git
// also read hooks from the configuration.
func (s *gitSession) hasGitHook(name string) bool {
	// These are not part of what the user did, whose command ends the log.
	ask := func(args ...string) string {
		output, err := s.cmd.New(append([]string{"git"}, args...)).DontLog().RunWithOutput()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(output)
	}
	if path := ask("rev-parse", "--path-format=absolute", "--git-path", "hooks/"+name); path != "" {
		if info, err := s.fileService().Stat(path); err == nil && !info.IsDir() {
			return true
		}
	}
	return slices.Contains(strings.Fields(ask("config", "--get-regexp", `^hook\..*\.event$`)), name)
}
