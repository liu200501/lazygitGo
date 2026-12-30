package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Network failures have stable categories so the UI can offer the right next
// step instead of asking the user to interpret Git's wording.
var (
	ErrAuthentication = errors.New("authentication failed; check your Git credentials or SSH agent")
	ErrNoUpstream     = errors.New("branch has no upstream")
	ErrPullDiverged   = errors.New("divergent branches; choose merge or rebase")
	ErrPushRejected   = errors.New("push rejected; fetch and integrate the remote changes first")
	// ErrPushRefused is a rule of the server: a protected branch, a hook.
	ErrPushRefused         = errors.New("the server refused the push")
	ErrPushLeaseRejected   = errors.New("force push with lease rejected; the remote changed since your last fetch")
	ErrPromptCancelled     = errors.New("credential prompt cancelled")
	ErrHostKeyVerification = errors.New("SSH host key verification failed")
	ErrRemoteUnreachable   = errors.New("the remote could not be reached")
	ErrRemoteNotFound      = errors.New("the remote repository was not found, or you may not have access to it")
)

// safeNetworkError retains errors.Is categories while ensuring an underlying
// Git error cannot carry a credential-bearing URL into the UI. The original
// error is intentionally not wrapped: its text can contain the remote secret.
func safeNetworkError(err error, forceWithLease bool) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	for _, kind := range []error{
		ErrAuthentication, ErrNoUpstream, ErrPullDiverged, ErrPushRejected, ErrPushRefused, ErrPushLeaseRejected,
		ErrPromptCancelled, ErrHostKeyVerification, ErrRemoteUnreachable, ErrRemoteNotFound,
	} {
		if errors.Is(err, kind) {
			return err
		}
	}

	message := RedactSecrets(err.Error())
	// Git colors the refs it lists when it writes to a terminal.
	lower := strings.ToLower(ansiEscapePattern.ReplaceAllString(message, ""))
	// Once Git lists the refs it had reached the remote. Whatever else is written
	// there is a hook's, on either side, and may speak of any failure.
	if strings.Contains(lower, pushFailed) {
		if refs := pushStatusLine.FindAllString(lower, -1); len(refs) > 0 {
			lower = strings.Join(refs, "\n")
		}
	}
	kind := error(nil)
	// "failed to push some refs" is only Git's final summary: pre-push hooks
	// and other local failures end with it too, without rejecting a remote ref.
	pushRejected := containsAny(lower,
		"non-fast-forward", "fetch first", "[remote rejected]", "[rejected]", "stale info",
	)
	switch {
	case containsAny(lower,
		"host key verification failed", "remote host identification has changed",
		"the authenticity of host", "no matching host key type",
		"host key algorithm", "changed host key",
	):
		kind = ErrHostKeyVerification
	case errors.Is(err, ErrPromptCancelled) || containsAny(lower,
		"credential prompt cancelled", "credential prompt canceled",
		"authentication prompt cancelled", "authentication prompt canceled",
		"prompt was cancelled", "prompt was canceled",
	):
		kind = ErrPromptCancelled
	case containsAny(lower, "need to specify how to reconcile divergent branches"):
		kind = ErrPullDiverged
	case containsAny(lower,
		"authentication failed", "authentication required", "could not read username",
		"could not read password", "invalid username or password", "invalid username or token",
		"permission denied (publickey", "permission denied, please try again",
		"terminal prompts disabled", "unable to get password from user", "http basic: access denied",
	):
		kind = ErrAuthentication
	case containsAny(lower,
		"repository not found", "does not appear to be a git repository",
		"could not be found or you don't have permission", "project you were looking for could not be found",
		"the requested url returned error: 404",
	) || strings.Contains(lower, "fatal: repository '") && strings.Contains(lower, "' not found"):
		kind = ErrRemoteNotFound
	case containsAny(lower,
		"could not resolve host", "connection timed out", "connection refused", "network is unreachable",
		"failed to connect to", "operation timed out", "temporary failure in name resolution",
		"could not resolve hostname", "no route to host",
	):
		kind = ErrRemoteUnreachable
	case forceWithLease && pushRejected && containsAny(lower, "stale info", "non-fast-forward", "fetch first"):
		kind = ErrPushLeaseRejected
	// What the server says no to itself is not cured by a pull.
	case strings.Contains(lower, "[remote rejected]") && !containsAny(lower, "[rejected]", "non-fast-forward", "fetch first", "stale info"):
		kind = ErrPushRefused
	case pushRejected:
		kind = ErrPushRejected
	}
	if kind == nil {
		return errors.New(message)
	}
	return fmt.Errorf("%w: %s", kind, message)
}

// remoteRefusal is why a ref was turned down, as Git puts it in brackets.
var remoteRefusal = regexp.MustCompile(`! \[remote rejected\].*\((.+)\)\s*$`)

// ServerAnswer is what a server wrote when it refused a push, such as the rule
// that a commit broke, and else Git's short reason. It is "" where neither is
// told.
func ServerAnswer(err error) string {
	if err == nil {
		return ""
	}
	var said []string
	reason := ""
	for line := range strings.Lines(ansiEscapePattern.ReplaceAllString(RedactSecrets(err.Error()), "")) {
		line = strings.TrimSpace(line)
		if found := remoteRefusal.FindStringSubmatch(line); found != nil && reason == "" {
			reason = found[1]
		}
		_, line, ok := strings.Cut(line, "remote: ")
		if !ok {
			continue
		}
		// Progress is written over itself, and only its last state is left.
		if i := strings.LastIndexByte(line, '\r'); i >= 0 {
			line = line[i+1:]
		}
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(line, "remote: ")), "error: "))
		if !strings.ContainsFunc(line, unicode.IsLetter) || slices.Contains(said, line) ||
			containsAny(line, "Resolving deltas:", "Counting objects:", "Compressing objects:", "Checking connectivity:", "Processing changes:") {
			continue
		}
		said = append(said, line)
	}
	if len(said) == 0 {
		return reason
	}
	return strings.Join(said, "\n")
}

func containsAny(text string, fragments ...string) bool {
	for _, fragment := range fragments {
		if strings.Contains(text, fragment) {
			return true
		}
	}
	return false
}
