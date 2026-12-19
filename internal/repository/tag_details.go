package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
)

// TagRelation describes how the checked-out HEAD and a tag's target commit
// relate. Ahead is the number of commits unique to HEAD; Behind is the number
// unique to the tag. The names describe what merging the tag into HEAD does.
type TagRelation string

const (
	TagRelationSame        TagRelation = "same"
	TagRelationContained   TagRelation = "contained"
	TagRelationFastForward TagRelation = "fast-forward"
	TagRelationDiverged    TagRelation = "diverged"
	TagRelationUnrelated   TagRelation = "unrelated"
	TagRelationUnborn      TagRelation = "unborn"
)

// TagDetails is the selected tag's immutable target and its relationship to
// the checkout. It is deliberately read on demand instead of adding work for
// every tag to the repository snapshot.
type TagDetails struct {
	Name        string
	ObjectHash  string
	Annotated   bool
	TaggerName  string
	TaggerEmail string
	TaggedAt    int64
	Commit      Commit
	HeadHash    string
	Ahead       int
	Behind      int
	Relation    TagRelation
}

func exactTagRef(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("tag name is required")
	}
	return "refs/tags/" + name, nil
}

// TagDetails resolves only one selected tag. The three bounded Git reads are
// independent of the number of tags in the repository: ref metadata, one
// commit record, and the symmetric HEAD/target count.
func (s *gitSession) TagDetails(ctx context.Context, name string) (TagDetails, error) {
	if err := ctx.Err(); err != nil {
		return TagDetails{}, err
	}
	ref, err := exactTagRef(name)
	if err != nil {
		return TagDetails{}, err
	}

	format := "%(refname)%00%(objecttype)%00%(objectname)%00%(taggername)%00%(taggeremail)%00%(taggerdate:unix)"
	// A refname argument is a prefix pattern to for-each-ref, not an exact
	// lookup. Bound the output to one record and verify its full name below so
	// even a missing tag with many similarly named descendants stays O(1).
	output, err := s.tagGitOutput(ctx, "for-each-ref", "--count=1", "--format="+format, ref)
	if err != nil {
		return TagDetails{}, fmt.Errorf("read tag %s: %w", name, err)
	}
	fields := strings.Split(strings.TrimSuffix(output, "\n"), "\x00")
	if len(fields) != 6 || fields[0] != ref {
		return TagDetails{}, fmt.Errorf("read tag %s: tag no longer exists", name)
	}
	detail := TagDetails{
		Name:        name,
		ObjectHash:  strings.TrimSpace(fields[2]),
		Annotated:   fields[1] == "tag",
		TaggerName:  strings.TrimSpace(fields[3]),
		TaggerEmail: strings.Trim(strings.TrimSpace(fields[4]), "<>"),
		Relation:    TagRelationUnborn,
	}
	if fields[5] != "" {
		detail.TaggedAt, _ = strconv.ParseInt(strings.TrimSpace(fields[5]), 10, 64)
	}

	target, err := s.resolveExactTagCommit(ctx, ref)
	if err != nil {
		return TagDetails{}, fmt.Errorf("read tag %s: %w", name, err)
	}
	commitOutput, err := s.tagGitOutput(ctx, "show", "--no-patch", commitLogFormat, target, "--")
	if err != nil {
		return TagDetails{}, fmt.Errorf("read tag %s target: %w", name, err)
	}
	commits := parseCommitLog(commitOutput)
	if len(commits) != 1 || commits[0].Hash != target {
		return TagDetails{}, fmt.Errorf("read tag %s target: Git returned no commit", name)
	}
	detail.Commit = commits[0]

	head, err := s.tagGitOutput(ctx, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		// An unborn branch has no HEAD commit. The tag is still inspectable and
		// can be used to create a branch, but it cannot be merged yet.
		if code, ok := commandExitCode(err); ok && code == 1 {
			return detail, nil
		}
		return TagDetails{}, fmt.Errorf("read current HEAD: %w", err)
	}
	detail.HeadHash = strings.TrimSpace(head)
	if detail.HeadHash == "" {
		return detail, nil
	}

	counts, err := s.tagGitOutput(ctx, "rev-list", "--left-right", "--count", "--end-of-options",
		detail.HeadHash+"..."+detail.Commit.Hash, "--")
	if err != nil {
		return TagDetails{}, fmt.Errorf("compare tag %s with HEAD: %w", name, err)
	}
	parts := strings.Fields(counts)
	if len(parts) != 2 {
		return TagDetails{}, fmt.Errorf("compare tag %s with HEAD: unexpected counts %q", name, strings.TrimSpace(counts))
	}
	detail.Ahead, err = strconv.Atoi(parts[0])
	if err != nil {
		return TagDetails{}, fmt.Errorf("compare tag %s with HEAD: unexpected ahead count %q", name, parts[0])
	}
	detail.Behind, err = strconv.Atoi(parts[1])
	if err != nil {
		return TagDetails{}, fmt.Errorf("compare tag %s with HEAD: unexpected behind count %q", name, parts[1])
	}
	switch {
	case detail.Ahead == 0 && detail.Behind == 0:
		detail.Relation = TagRelationSame
	case detail.Behind == 0:
		detail.Relation = TagRelationContained
	case detail.Ahead == 0:
		detail.Relation = TagRelationFastForward
	default:
		_, baseErr := s.tagGitOutput(ctx, "merge-base", "--end-of-options", detail.HeadHash, detail.Commit.Hash)
		if code, ok := commandExitCode(baseErr); ok && code == 1 {
			detail.Relation = TagRelationUnrelated
		} else if baseErr != nil {
			return TagDetails{}, fmt.Errorf("compare tag %s merge base: %w", name, baseErr)
		} else {
			detail.Relation = TagRelationDiverged
		}
	}
	return detail, nil
}

func (s *gitSession) tagGitOutput(ctx context.Context, args ...string) (string, error) {
	command, err := s.commandContext(ctx, append([]string{"git"}, args...))
	if err != nil {
		return "", err
	}
	return s.runWithOutputContext(ctx, command)
}

func (s *gitSession) resolveExactTagCommit(ctx context.Context, ref string) (string, error) {
	output, err := s.tagGitOutput(ctx, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("tag does not point to a commit: %w", err)
	}
	hash := strings.TrimSpace(output)
	if hash == "" {
		return "", fmt.Errorf("tag does not point to a commit")
	}
	return hash, nil
}

// MergeTag merges the exact target the user inspected. Both HEAD and the tag
// target are checked again immediately before the mutation; an old confirmation
// can therefore never merge a newer tag or into a newer checkout silently.
func (s *gitSession) MergeTag(ctx context.Context, name, expectedTarget, expectedHead string) error {
	ref, err := exactTagRef(name)
	if err != nil {
		return err
	}
	expectedTarget = strings.TrimSpace(expectedTarget)
	expectedHead = strings.TrimSpace(expectedHead)
	if expectedTarget == "" || expectedHead == "" {
		return fmt.Errorf("merge tag %s: expected tag target and HEAD are required", name)
	}
	if state := s.workingTreeState(); state.Any() {
		return fmt.Errorf("merge tag %s: finish or abort the %s operation first", name, state.Effective().CommandName())
	}
	if _, err := s.tagGitOutput(ctx, "symbolic-ref", "--quiet", "--short", "HEAD"); err != nil {
		if code, ok := commandExitCode(err); ok && code == 1 {
			return fmt.Errorf("merge tag %s: HEAD is detached; check out a branch first", name)
		}
		return fmt.Errorf("merge tag %s: read current branch: %w", name, err)
	}

	summary := "Merge tag " + name
	return s.withWorkspaceMutation(ctx, OperationMerge, summary, true, func() error {
		target, resolveErr := s.resolveExactTagCommit(ctx, ref)
		if resolveErr != nil {
			return fmt.Errorf("merge tag %s: %w", name, resolveErr)
		}
		if target != expectedTarget {
			return fmt.Errorf("merge tag %s: tag moved from %s to %s; review it again", name,
				shortObjectID(expectedTarget), shortObjectID(target))
		}
		head, headErr := s.tagGitOutput(ctx, "rev-parse", "--verify", "HEAD^{commit}")
		if headErr != nil {
			return fmt.Errorf("merge tag %s: read current HEAD: %w", name, headErr)
		}
		head = strings.TrimSpace(head)
		if head != expectedHead {
			return fmt.Errorf("merge tag %s: HEAD moved from %s to %s; review the merge again", name,
				shortObjectID(expectedHead), shortObjectID(head))
		}
		if mergeErr := s.git.Branch.Merge(expectedTarget, git_commands.MERGE_VARIANT_REGULAR); mergeErr != nil {
			return fmt.Errorf("merge tag %s: %w", name, mergeErr)
		}
		return nil
	}, func(ctx context.Context) (WorkSnapshot, error) {
		return s.captureRefMutationSnapshot(ctx, summary, expectedTarget)
	})
}

func shortObjectID(hash string) string {
	hash = strings.TrimSpace(hash)
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}
