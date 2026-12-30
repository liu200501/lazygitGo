package repository

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

// ChangesSide says which of the uncommitted changes a patch holds.
type ChangesSide int

const (
	// StagedSide is what the index adds to HEAD.
	StagedSide ChangesSide = iota
	// UnstagedSide is what the working tree adds to the index, with the
	// untracked files.
	UnstagedSide
	// BothSides is what the working tree adds to HEAD, with the untracked
	// files.
	BothSides
)

// ChangesPatch writes one patch of that side of the uncommitted changes, which
// git apply takes: of the files named, or of all of them when none is.
// Conflicted files are left out. It runs the same few Git commands however
// many files changed, and writes their output as it comes.
func (s *gitSession) ChangesPatch(ctx context.Context, side ChangesSide, to io.Writer, only ...File) error {
	var paths []string
	for _, file := range only {
		for _, path := range fileNames(file) {
			paths = append(paths, ":(literal)"+path)
		}
	}
	conflicted, err := s.changesGit(ctx, nil, "", "ls-files", "-u", "-z")
	if err != nil {
		return err
	}
	last := ""
	for entry := range strings.SplitSeq(conflicted, "\x00") {
		if _, path, ok := strings.Cut(entry, "\t"); ok && path != last {
			paths, last = append(paths, ":(exclude,literal)"+path), path
		}
	}

	// The prefixes and the submodule format are named, so that no setting
	// writes a patch git apply cannot read.
	diff := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--binary", "--full-index",
		"--unified=3", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold)}
	tracked := append([]string(nil), diff...)
	if side != UnstagedSide {
		base := "HEAD"
		if _, err := s.changesGit(ctx, nil, "", "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
			// Only a branch with no commit yet is compared with nothing.
			if _, symbolicErr := s.changesGit(ctx, nil, "", "symbolic-ref", "--quiet", "--short", "HEAD"); symbolicErr != nil {
				return fmt.Errorf("load changes patch: read HEAD: %w", err)
			}
			base = models.EmptyTreeCommitHash
		}
		if side == StagedSide {
			tracked = append(tracked, "--cached")
		}
		tracked = append(tracked, base)
	}
	tracked = append(append(tracked, "--"), paths...)
	if err := s.changesGitTo(ctx, nil, "", to, tracked...); err != nil {
		return err
	}
	if side == StagedSide {
		return nil
	}

	untracked, err := s.changesGit(ctx, nil, "", append([]string{"ls-files", "--others", "--exclude-standard", "-z", "--"}, paths...)...)
	if err != nil {
		return err
	}
	// A directory listed is a repository of its own, whose files are not ours.
	var listed strings.Builder
	for path := range strings.SplitSeq(untracked, "\x00") {
		if path != "" && !strings.HasSuffix(path, "/") {
			listed.WriteString(path)
			listed.WriteByte(0)
		}
	}
	if listed.Len() == 0 {
		return nil
	}
	// In an index of their own, meant to be added but with no content, one
	// diff shows them all as new files. The real index is not touched.
	index, remove, err := s.temporaryFile("lazygitgo-patch-index-", nil, 0o600)
	if err != nil {
		return err
	}
	defer remove()
	if err := s.fileService().Remove(index); err != nil && !os.IsNotExist(err) {
		return err
	}
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := s.changesGit(ctx, env, listed.String(), "--literal-pathspecs", "add", "--intent-to-add",
		"--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
		return err
	}
	return s.changesGitTo(ctx, env, "", to, append(diff, "--")...)
}

func (s *gitSession) changesGit(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	var stdout bytes.Buffer
	err := s.changesGitTo(ctx, env, stdin, &stdout, args...)
	return stdout.String(), err
}

// changesGitTo writes Git's standard output alone to stdout: a warning, as of
// line endings, is no part of a patch.
func (s *gitSession) changesGitTo(ctx context.Context, env []string, stdin string, stdout io.Writer, args ...string) error {
	return s.streamGitOutput(ctx, "load changes patch", env, stdin, stdout, args...)
}

// streamGitOutput keeps stderr separate from machine-readable Git output.
func (s *gitSession) streamGitOutput(ctx context.Context, operation string, env []string, stdin string, stdout io.Writer, args ...string) error {
	command := s.cmd.New(append([]string{"git", "--no-pager"}, args...)).DontLog()
	command.AddEnvVars(append([]string{"GIT_TERMINAL_PROMPT=0"}, env...)...)
	if err := s.jj.guard(command.Args()); err != nil {
		return err
	}
	command.SetStdin(stdin)
	built := command.GetCmd()
	var stderr bytes.Buffer
	var err error
	if s.remote != nil {
		err = s.remote.execute(ctx, command, built.Stdin, stdout, &stderr)
	} else {
		cmd := exec.CommandContext(ctx, built.Path, built.Args[1:]...)
		cmd.Dir, cmd.Env, cmd.Stdin = built.Dir, built.Env, built.Stdin
		cmd.Stdout, cmd.Stderr = stdout, &stderr
		routeWSLGit(cmd)
		// The git found on Windows is often a launcher: ending it alone would
		// leave the Git it started reading on.
		configureCloneCommand(cmd)
		err = cmd.Run()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%s: %w%s", operation, err, commandOutputSummary(stderr.String()))
	}
	return nil
}

// WriteComparePatch writes the whole difference between two refs as a patch
// git apply takes, as Git makes it, so that thousands of files are never held
// in memory. How the comparison is shown, as with whitespace ignored, does not
// change it.
func (s *gitSession) WriteComparePatch(ctx context.Context, from, to string, out io.Writer) error {
	from, to, native, err := s.jjCompareRevisions(ctx, from, to)
	if err != nil {
		return err
	}
	if native {
		diff, err := s.jjComparePatch(ctx, from, to, DiffOptions{ContextLines: 3}, nil)
		if err == nil {
			_, err = io.WriteString(out, diff.Patch)
		}
		return err
	}
	// compareArgs checks the refs; its options are those of the screen.
	if _, err := s.compareArgs(from, to, "", DiffOptions{ContextLines: 3}); err != nil {
		return fmt.Errorf("load comparison patch: %w", err)
	}
	return s.changesGitTo(ctx, nil, "", out, "diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"--binary", "--full-index", "--unified=3", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold),
		"--end-of-options", strings.TrimSpace(from), strings.TrimSpace(to))
}
