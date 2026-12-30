package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// HostingAccountRunner sends hosting calls for an account rather than for an
// open repository: listing what can be cloned, creating a repository. Such a
// call must not name {owner}, {repo} or :fullpath.
type HostingAccountRunner struct {
	provider PullRequestProvider
	env      []string
}

// NewHostingAccountRunner uses env, the variables SetHostingEnvironment takes.
// Without a token in it, gh and glab use their own sign-in.
func NewHostingAccountRunner(provider PullRequestProvider, env []string) *HostingAccountRunner {
	return &HostingAccountRunner{provider: provider, env: append([]string(nil), env...)}
}

func (r *HostingAccountRunner) PullRequestTool(ctx context.Context) (string, error) {
	switch r.provider {
	case PullRequestGitHub, PullRequestGitLab, PullRequestGitea:
		return pullRequestTool(r.provider), ctx.Err()
	}
	return "", errors.New("this hosting service cannot list or create repositories in this app")
}

func (r *HostingAccountRunner) RunHostingCommand(ctx context.Context, program string, arguments []string) (string, error) {
	tool, err := r.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	if program != tool {
		return "", fmt.Errorf("hosting command %q does not match the account's provider", program)
	}
	secrets := hostingSecretValues(r.env)
	if tool == GiteaTool {
		output, err := runGitea(ctx, resolveGiteaTarget(r.env, nil), arguments)
		if err != nil {
			err = &redactedError{redactHostingSecrets(err.Error(), secrets), err}
		}
		return redactHostingSecrets(output, secrets), err
	}
	ctx = context.WithValue(ctx, hostingEnvironmentKey{}, r.env)
	// Not the app's own folder, whose remotes gh and glab would read.
	output, err := runLocalHostingCommand(ctx, os.TempDir(), tool, arguments)
	for range 2 {
		wait := hostingRetryAfter(output)
		if err == nil || wait <= 0 || !waitHostingRetry(ctx, wait) {
			break
		}
		output, err = runLocalHostingCommand(ctx, os.TempDir(), tool, arguments)
	}
	output = redactHostingSecrets(output, secrets)
	switch {
	case err == nil:
		return output, nil
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, exec.ErrNotFound):
		return "", &HostingToolMissingError{fmt.Errorf("%w: install %s, then authenticate it with '%s auth login'", ErrPullRequestSetup, tool, tool)}
	}
	if words := hostingRefusal(output); words != "" {
		return output, &hostingRefusedError{tool + ": " + words, err}
	}
	message := redactHostingSecrets(RedactSecrets(firstUsefulLine(output, err.Error())), secrets)
	lower := strings.ToLower(output)
	if strings.Contains(lower, "auth login") || strings.Contains(lower, "not logged in") {
		return output, fmt.Errorf("%w: authenticate %s with '%s auth login', then retry", ErrPullRequestSetup, tool, tool)
	}
	return output, &hostingRefusedError{tool + ": " + message, err}
}

// HostingToolMissingError is an ErrPullRequestSetup for gh or glab not being on
// this computer, where a token does not help either.
type HostingToolMissingError struct{ cause error }

func (e *HostingToolMissingError) Error() string {
	if e.cause == nil {
		return ErrPullRequestSetup.Error()
	}
	return e.cause.Error()
}

func (e *HostingToolMissingError) Unwrap() error { return e.cause }

// redactedError replaces an error's words and keeps what it is.
type redactedError struct {
	words string
	cause error
}

func (e *redactedError) Error() string { return e.words }
func (e *redactedError) Unwrap() error { return e.cause }
