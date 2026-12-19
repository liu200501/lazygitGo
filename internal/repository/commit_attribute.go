package repository

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// identityPattern is Git's "Name <email>" form, the one --author and the
// Co-authored-by trailer take.
var identityPattern = regexp.MustCompile(`^[^<>\n]+ <[^<>\s]+@[^<>\s]+>$`)

// ValidateIdentity reports whether value reads "Name <email>".
func ValidateIdentity(value string) error {
	if !identityPattern.MatchString(strings.TrimSpace(value)) {
		return fmt.Errorf("write it as Name <email@example.com>")
	}
	return nil
}

// SetCommitAuthor makes author ("Name <email>") the author of a commit on the
// checked-out branch, rewriting the commits above it when it is older than
// HEAD. Its message and files stay as they are.
func (s *gitSession) SetCommitAuthor(ctx context.Context, commit Commit, author string) error {
	author = strings.TrimSpace(author)
	if err := ValidateIdentity(author); err != nil {
		return fmt.Errorf("author: %w", err)
	}
	return s.amendCommitAttribute(ctx, commit, "Set the author of ",
		func() error { return s.git.Commit.SetAuthor(author) },
		func(commits []*models.Commit, index int) error {
			return s.git.Rebase.SetCommitAuthor(commits, index, index, author)
		})
}

// ResetCommitAuthor makes the configured Git user the author of a commit.
func (s *gitSession) ResetCommitAuthor(ctx context.Context, commit Commit) error {
	return s.amendCommitAttribute(ctx, commit, "Reset the author of ",
		func() error { return s.git.Commit.ResetAuthor() },
		func(commits []*models.Commit, index int) error {
			return s.git.Rebase.ResetCommitAuthor(commits, index, index)
		})
}

// AddCommitCoAuthor appends a Co-authored-by trailer for coAuthor
// ("Name <email>") to a commit's message.
func (s *gitSession) AddCommitCoAuthor(ctx context.Context, commit Commit, coAuthor string) error {
	coAuthor = strings.TrimSpace(coAuthor)
	if err := ValidateIdentity(coAuthor); err != nil {
		return fmt.Errorf("co-author: %w", err)
	}
	return s.amendCommitAttribute(ctx, commit, "Add a co-author to ",
		func() error { return s.git.Commit.AddCoAuthor(commit.Hash, coAuthor) },
		func(commits []*models.Commit, index int) error {
			return s.git.Rebase.AddCommitCoAuthor(commits, index, index, coAuthor)
		})
}

// amendCommitAttribute runs head on HEAD itself and older on the rebase that
// reaches an older commit, the way RewordCommit does. Rewriting an older
// commit needs Git to call back into this executable, which a remote
// workspace cannot do.
func (s *gitSession) amendCommitAttribute(
	ctx context.Context, commit Commit, summary string,
	head func() error, older func([]*models.Commit, int) error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	commits, index, err := s.editableHeadHistory(commit.Hash)
	if err != nil {
		return fmt.Errorf("%s%s: %w", strings.ToLower(summary[:1])+summary[1:], commit.ShortHash, err)
	}
	if models.IsHeadCommit(commits, index) {
		return s.runWorkspaceMutation(ctx, OperationCommit, summary+commit.ShortHash, true, head)
	}
	if s.sshClient != nil {
		return fmt.Errorf("only the latest commit can be changed over SSH")
	}
	return s.runHistoryRebase(summary+commit.ShortHash, func() error { return older(commits, index) })
}

// CommitAttribute is which identity AmendCommitRange sets on a run of commits.
type CommitAttribute string

const (
	AttributeAuthor      CommitAttribute = "author"
	AttributeResetAuthor CommitAttribute = "reset-author"
	AttributeCoAuthor    CommitAttribute = "co-author"
)

// AmendCommitRange changes the author of every commit in a consecutive run,
// resets it to the configured user, or adds a co-author to each. The run is
// found again in the fresh history, so a stale or gappy selection is refused.
func (s *gitSession) AmendCommitRange(ctx context.Context, selected []Commit, attribute CommitAttribute, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(selected) == 0 {
		return fmt.Errorf("select commits first")
	}
	value = strings.TrimSpace(value)
	if attribute != AttributeResetAuthor {
		if err := ValidateIdentity(value); err != nil {
			return fmt.Errorf("%s: %w", attribute, err)
		}
	}
	if s.sshClient != nil {
		return fmt.Errorf("a range of commits cannot be rewritten over SSH")
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	commits, first, last, err := s.headRangeOf(selected)
	if err != nil {
		return err
	}
	summary := fmt.Sprintf("Change the author of %d commits", len(selected))
	switch attribute {
	case AttributeResetAuthor:
		summary = fmt.Sprintf("Reset the author of %d commits", len(selected))
	case AttributeCoAuthor:
		summary = fmt.Sprintf("Add a co-author to %d commits", len(selected))
	}
	return s.runHistoryRebase(summary, func() error {
		switch attribute {
		case AttributeAuthor:
			return s.git.Rebase.SetCommitAuthor(commits, first, last, value)
		case AttributeResetAuthor:
			return s.git.Rebase.ResetCommitAuthor(commits, first, last)
		case AttributeCoAuthor:
			return s.git.Rebase.AddCommitCoAuthor(commits, first, last, value)
		}
		return fmt.Errorf("unknown commit attribute %q", attribute)
	})
}
