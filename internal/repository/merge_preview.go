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
	// LocalChanges are tracked files with uncommitted changes that the merge
	// also has to write. Git refuses to merge over them.
	LocalChanges []string
	// Untracked are untracked files at paths the merge has to create. Git
	// refuses to overwrite those too.
	Untracked []string
}

// MergePreviewSession foretells a merge without touching the repository.
type MergePreviewSession interface {
	PreviewMerge(context.Context, string) (MergePreview, error)
}

// MergePreviewIntoSession foretells a merge into a branch that is not checked
// out, which is checked out first. LocalChanges and Untracked are then what is in
// the way of both steps together.
type MergePreviewIntoSession interface {
	PreviewMergeInto(ctx context.Context, into, name string) (MergePreview, error)
}

// PreviewMerge reports how merging name into HEAD would go. Nothing in the
// working tree, the index or any ref changes.
func (s *gitSession) PreviewMerge(ctx context.Context, name string) (MergePreview, error) {
	return s.PreviewMergeInto(ctx, "HEAD", name)
}

func (s *gitSession) PreviewMergeInto(ctx context.Context, into, name string) (MergePreview, error) {
	if into == "" || strings.HasPrefix(into, "-") {
		return MergePreview{}, fmt.Errorf("preview merge: invalid revision %q", into)
	}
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
	command, err := s.commandContext(ctx, []string{"git", "rev-list", "--left-right", "--count", into + "..." + sha, "--"})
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
	if incoming == 0 {
		return preview, nil
	}
	// The result the working tree would be brought to: the branch itself for a
	// fast-forward, otherwise the in-memory merge.
	target := sha
	if !preview.FastForward {
		options := MergeCheckOptions{}
		if _, err := s.cmd.New([]string{"git", "merge-base", into, sha}).DontLog().RunWithOutput(); err != nil {
			if !strings.Contains(err.Error(), "exit status 1") {
				return MergePreview{}, fmt.Errorf("preview merge: %w", err)
			}
			preview.Unrelated = true
			options.AllowUnrelated = true
		}
		check, err := s.CheckMergeWithOptions(ctx, into, sha, options)
		if err != nil {
			return MergePreview{}, err
		}
		for _, conflict := range check.Conflicts {
			preview.Conflicts = append(preview.Conflicts, conflict.Path)
		}
		target = check.Tree
	}
	// The working-tree check only warns. It must never turn a good preview
	// into an error, so a failure here leaves those lists empty.
	if local, untracked, err := s.mergeBlockers(ctx, target); err == nil {
		preview.LocalChanges, preview.Untracked = local, untracked
	}
	return preview, nil
}

// mergePathChunkBytes keeps one git command's pathspecs well under the
// smallest argument limit any platform has.
const mergePathChunkBytes = 24 * 1024

// mergeBlockers finds what Git would refuse to overwrite. Only the paths the
// merge writes are looked at: the diff between HEAD and the merge result is a
// tree comparison, and status limited to those paths neither scans the rest of
// the working tree nor hashes unrelated files, so this stays fast in a large
// repository.
func (s *gitSession) mergeBlockers(ctx context.Context, target string) (local, untracked []string, err error) {
	command, err := s.commandContext(ctx, []string{"git", "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", "HEAD", target, "--"})
	if err != nil {
		return nil, nil, err
	}
	output, err := s.runWithOutputContext(ctx, command)
	if err != nil {
		return nil, nil, err
	}
	paths := splitNUL(output)
	for start := 0; start < len(paths); {
		end, size := start, 0
		for end < len(paths) && (end == start || size+len(paths[end])+1 <= mergePathChunkBytes) {
			size += len(paths[end]) + 1
			end++
		}
		args := []string{"git", "--no-optional-locks", "--literal-pathspecs", "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all", "--"}
		command, err := s.commandContext(ctx, append(args, paths[start:end]...))
		if err != nil {
			return nil, nil, err
		}
		status, err := s.runWithOutputContext(ctx, command)
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range splitNUL(status) {
			if len(entry) < 4 {
				continue
			}
			switch code, path := entry[:2], entry[3:]; code {
			case "??":
				untracked = append(untracked, path)
			case "!!":
			default:
				local = append(local, path)
			}
		}
		start = end
	}
	return local, untracked, nil
}

func splitNUL(text string) []string {
	var parts []string
	for _, part := range strings.Split(text, "\x00") {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}
