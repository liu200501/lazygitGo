package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// MergePreview is what merging a branch into the current one would do.
type MergePreview struct {
	// Incoming counts the commits the branch has that HEAD does not. Zero
	// means there is nothing to merge.
	Incoming int
	// FastForward says HEAD has no commits of its own, so it can simply move.
	FastForward bool
	// Unrelated says HEAD and the branch have no common ancestor commit. A
	// plain Git merge refuses such histories unless it is told to allow them.
	Unrelated bool
	// Conflicts are the paths a merge could not settle by itself.
	Conflicts []string
}

// MergePreviewSession foretells a merge without touching the repository.
type MergePreviewSession interface {
	PreviewMerge(context.Context, string) (MergePreview, error)
}

// PreviewMerge reports how merging name into HEAD would go. Nothing in the
// working tree, the index or any ref changes.
func (s *gitSession) PreviewMerge(ctx context.Context, name string) (MergePreview, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, "-") {
		return MergePreview{}, fmt.Errorf("preview merge: invalid revision %q", name)
	}
	// A name shared by a local branch and a remote (or tag) is ambiguous to
	// Git, which then writes a warning next to the command output. Reject it
	// with the explicit choices instead of misreading the warning as output.
	if err := s.rejectAmbiguousRef(name); err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	resolved, err := s.cmd.New([]string{"git", "rev-parse", "--verify", "--end-of-options", name + "^{commit}"}).DontLog().RunWithOutput()
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	sha := strings.TrimSpace(resolved)
	if sha == "" {
		return MergePreview{}, fmt.Errorf("preview merge: invalid revision %q", name)
	}
	command, err := s.commandContext(ctx, []string{"git", "rev-list", "--left-right", "--count", "HEAD..." + sha, "--"})
	if err != nil {
		return MergePreview{}, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	counts := strings.Fields(output)
	if len(counts) != 2 {
		return MergePreview{}, fmt.Errorf("preview merge: unexpected count %q", output)
	}
	ours, err := strconv.Atoi(counts[0])
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	incoming, err := strconv.Atoi(counts[1])
	if err != nil {
		return MergePreview{}, fmt.Errorf("preview merge: %w", err)
	}
	preview := MergePreview{Incoming: incoming, FastForward: ours == 0}
	if incoming == 0 || preview.FastForward {
		return preview, nil
	}
	options := MergeCheckOptions{}
	if _, err := s.cmd.New([]string{"git", "merge-base", "HEAD", sha}).DontLog().RunWithOutput(); err != nil {
		if !strings.Contains(err.Error(), "exit status 1") {
			return MergePreview{}, fmt.Errorf("preview merge: %w", err)
		}
		preview.Unrelated = true
		options.AllowUnrelated = true
	}
	check, err := s.CheckMergeWithOptions(ctx, "HEAD", sha, options)
	if err != nil {
		return MergePreview{}, err
	}
	for _, conflict := range check.Conflicts {
		preview.Conflicts = append(preview.Conflicts, conflict.Path)
	}
	return preview, nil
}
