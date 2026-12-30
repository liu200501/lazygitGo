package repository

import (
	"context"
	"errors"
	"strings"
)

// PullBlockedError is a pull Git refused before it changed any file, because
// uncommitted work is where the pull has to write.
type PullBlockedError struct {
	// Strategy is how the refused pull was to integrate, for trying it again.
	Strategy PullStrategy
	// Local are tracked files with uncommitted changes, and Untracked are files
	// Git does not track yet. Both are empty when Git names none: a rebase wants
	// the whole working tree clean.
	Local, Untracked []string
	message          string
}

func (e *PullBlockedError) Error() string { return e.message }

// AsPullBlocked finds the PullBlockedError in err's chain.
func AsPullBlocked(err error) (*PullBlockedError, bool) {
	var blocked *PullBlockedError
	ok := errors.As(err, &blocked)
	return blocked, ok
}

// PullAutostashSession pulls with uncommitted changes set aside meanwhile.
type PullAutostashSession interface {
	// PullWithAutostash stashes the changes to tracked files, pulls, and puts
	// them back. The zero strategy follows the repository's settings. kept says
	// that putting them back conflicted: the files hold the conflict and the
	// changes are still in the stash.
	PullWithAutostash(ctx context.Context, strategy PullStrategy) (kept bool, err error)
}

func (s *gitSession) PullWithAutostash(ctx context.Context, strategy PullStrategy) (bool, error) {
	before := s.latestStash()
	if err := s.pull(ctx, strategy, true); err != nil {
		return false, err
	}
	// Git reports success when the changes conflict as they come back, and
	// leaves them in the stash.
	after := s.latestStash()
	return after != "" && after != before, nil
}

func (s *gitSession) latestStash() string {
	hash, err := s.gitText("rev-parse", "--quiet", "--verify", "refs/stash")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(hash)
}

// pullBlocked reads what stood in the way of a pull from Git's answer, nil when
// the pull failed for another reason.
func pullBlocked(err error, strategy PullStrategy) *PullBlockedError {
	message := RedactSecrets(err.Error())
	blocked := &PullBlockedError{Strategy: strategy, message: message}
	found := false
	var list *[]string
	for line := range strings.SplitSeq(message, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.Contains(line, "Your local changes to the following files would be overwritten by"):
			found, list = true, &blocked.Local
		case strings.Contains(line, "untracked working tree files would be overwritten by"),
			strings.Contains(line, "untracked working tree files would be removed by"):
			found, list = true, &blocked.Untracked
		case strings.Contains(line, "cannot pull with rebase"):
			found, list = true, nil
		case list != nil && (strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "  ")):
			*list = append(*list, strings.TrimSpace(line))
		default:
			list = nil
		}
	}
	if !found {
		return nil
	}
	return blocked
}
