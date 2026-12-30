package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// MergeCheckFileLimit bounds the text read of one conflicted file.
const MergeCheckFileLimit = 1 << 20

// ErrMergeCheckUnsupported says the installed Git cannot merge in memory
// (git merge-tree --write-tree arrived in Git 2.38).
var ErrMergeCheckUnsupported = errors.New("this Git cannot check a merge without doing it; Git 2.38 or newer is needed")

// MergeConflict is one path a merge could not settle by itself.
type MergeConflict struct {
	Path string
	// Messages are what Git said of it, such as "CONFLICT (content): Merge
	// conflict in a.go".
	Messages []string
}

// MergeCheck is what merging Compare into Base would do, found without
// touching the working tree, the index or any ref.
type MergeCheck struct {
	// Tree holds the merged result, with conflict markers in the files that
	// conflicted. It is kept by Git until it is collected.
	Tree      string
	Clean     bool
	Conflicts []MergeConflict
	// Messages are the lines of Git's report that name no listed path.
	Messages []string
}

// MergeCheckOptions adjusts the in-memory merge check. AllowUnrelated lets
// branches without a common ancestor be checked; MergeBase, when set, is the
// tree-ish the merge compares against (a recorded upstream sync point, for
// example) instead of the commit graph's merge base.
type MergeCheckOptions struct {
	AllowUnrelated bool
	MergeBase      string
}

type quietMergeCheckKey struct{}

// WithoutMergeCheckLog marks a context whose CheckMerge calls are a background
// scan of many branches: they are not entered in the command log, which would
// otherwise keep a line, with its output, for every branch each time.
func WithoutMergeCheckLog(ctx context.Context) context.Context {
	return context.WithValue(ctx, quietMergeCheckKey{}, true)
}

// CheckMerge merges compare into base in memory, as `git merge` would, and
// reports the conflicts. Nothing in the repository's work or refs changes.
func (s *gitSession) CheckMerge(ctx context.Context, base, compare string) (MergeCheck, error) {
	return s.CheckMergeWithOptions(ctx, base, compare, MergeCheckOptions{})
}

// CheckMergeWithOptions is CheckMerge with explicit flags for unrelated
// histories and for a merge base that is not in the branches' ancestry.
func (s *gitSession) CheckMergeWithOptions(ctx context.Context, base, compare string, options MergeCheckOptions) (MergeCheck, error) {
	if err := ctx.Err(); err != nil {
		return MergeCheck{}, err
	}
	base, compare = strings.TrimSpace(base), strings.TrimSpace(compare)
	if base == "" || compare == "" {
		return MergeCheck{}, fmt.Errorf("choose both refs to check")
	}
	if strings.HasPrefix(base, "-") || strings.HasPrefix(compare, "-") {
		return MergeCheck{}, fmt.Errorf("check merge: invalid revision")
	}
	baseName, compareName := base, compare
	if s.jj.enabled() {
		var err error
		if base, compare, err = s.jjMergeRevisions(ctx, base, compare); err != nil {
			return MergeCheck{}, err
		}
	}
	for _, ref := range []string{base, compare} {
		if err := s.rejectAmbiguousRef(ref); err != nil {
			return MergeCheck{}, err
		}
	}
	args := []string{
		"git", "-c", "merge.conflictStyle=diff3", "merge-tree", "--write-tree", "--name-only",
	}
	if options.AllowUnrelated {
		args = append(args, "--allow-unrelated-histories")
	}
	if options.MergeBase != "" {
		args = append(args, "--merge-base="+options.MergeBase)
	}
	args = append(args, "--end-of-options", base, compare)
	command := s.cmd.New(args)
	if quiet, _ := ctx.Value(quietMergeCheckKey{}).(bool); quiet {
		command = command.DontLog()
	}
	// The runner takes no context, so a stopped check ends the Git process
	// itself: closing the dialog must not leave the merge running.
	finished := make(chan struct{})
	if process := command.GetCmd(); process != nil && ctx.Done() != nil {
		go func() {
			defer safego.Recover()
			select {
			case <-finished:
			case <-ctx.Done():
				for i := 0; i < 50; i++ {
					select {
					case <-finished:
						return
					default:
					}
					if p := process.Process; p != nil {
						_ = p.Kill()
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
		}()
	}
	stdout, stderr, err := command.RunWithOutputs()
	close(finished)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return MergeCheck{}, ctxErr
	}
	result, parsed := parseMergeCheck(stdout)
	if base != baseName || compare != compareName {
		// Git was given hashes; its messages name what the user chose.
		names := strings.NewReplacer(base, baseName, compare, compareName)
		for i := range result.Conflicts {
			for j, message := range result.Conflicts[i].Messages {
				result.Conflicts[i].Messages[j] = names.Replace(message)
			}
		}
		for i, message := range result.Messages {
			result.Messages[i] = names.Replace(message)
		}
	}
	if err == nil {
		result.Clean = true
		return result, nil
	}
	// Exit status 1 is a merge with conflicts; anything else is a failure.
	if parsed && len(result.Conflicts) > 0 {
		return result, nil
	}
	message := strings.TrimSpace(stderr)
	if message == "" {
		message = strings.TrimSpace(stdout)
	}
	if strings.Contains(message, "unknown option") || strings.Contains(message, "usage: git merge-tree") {
		return MergeCheck{}, ErrMergeCheckUnsupported
	}
	if message != "" {
		return MergeCheck{}, fmt.Errorf("check merge: %s", message)
	}
	return MergeCheck{}, fmt.Errorf("check merge: %w", err)
}

// jjMergeRevisions is the commits jj means by two revisions: Git reads `@` as
// HEAD, which is the working copy's parent. A commit with unresolved conflicts
// is refused, as Git would merge the form jj stores them in, not the files.
func (s *gitSession) jjMergeRevisions(ctx context.Context, base, compare string) (string, string, error) {
	baseID, compareID, native, err := s.jjCompareRevisions(ctx, base, compare)
	if err != nil || !native {
		return baseID, compareID, err
	}
	for _, side := range [][2]string{{base, baseID}, {compare, compareID}} {
		_, conflicted, err := s.jjResolveOne(ctx, side[1], jjIDRevset(side[1]))
		if err != nil {
			return "", "", err
		}
		if conflicted {
			return "", "", fmt.Errorf("check merge: %s has unresolved conflicts; resolve them first", side[0])
		}
	}
	return baseID, compareID, nil
}

// parseMergeCheck reads `git merge-tree --write-tree --name-only`: the merged
// tree, then the conflicted paths, a blank line, and Git's messages.
func parseMergeCheck(output string) (MergeCheck, bool) {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	if len(lines) == 0 || len(strings.TrimSpace(lines[0])) < 40 {
		return MergeCheck{}, false
	}
	result := MergeCheck{Tree: strings.TrimSpace(lines[0])}
	rest := lines[1:]
	at := 0
	for at < len(rest) && rest[at] != "" {
		result.Conflicts = append(result.Conflicts, MergeConflict{Path: rest[at]})
		at++
	}
	for _, line := range rest[min(at+1, len(rest)):] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		placed := false
		for i := range result.Conflicts {
			if strings.Contains(line, result.Conflicts[i].Path) {
				result.Conflicts[i].Messages = append(result.Conflicts[i].Messages, line)
				placed = true
			}
		}
		if !placed {
			result.Messages = append(result.Messages, line)
		}
	}
	return result, true
}

// MergeCheckFile reads one path of a merged tree CheckMerge returned: the text
// a conflicted file would have in the working tree, with its markers.
func (s *gitSession) MergeCheckFile(ctx context.Context, tree, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(tree) < 40 || strings.TrimLeft(tree, "0123456789abcdef") != "" || path == "" {
		return "", fmt.Errorf("read merged file: invalid tree or path")
	}
	stdout, stderr, err := s.cmd.New([]string{"git", "show", "--end-of-options", tree + ":" + path}).DontLog().RunWithOutputs()
	if err != nil {
		if message := strings.TrimSpace(stderr); message != "" {
			return "", fmt.Errorf("read merged file: %s", message)
		}
		return "", fmt.Errorf("read merged file: %w", err)
	}
	if len(stdout) > MergeCheckFileLimit {
		stdout = stdout[:MergeCheckFileLimit]
	}
	return stdout, nil
}
