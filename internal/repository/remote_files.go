package repository

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

func (s *gitSession) statusFiles(options git_commands.GetStatusFileOptions) ([]*models.File, error) {
	status, _, err := s.readStatus(context.Background(), options, false)
	return status.files, err
}

// lfsUnavailableNote is shown when status had to ignore Git LFS to answer.
const lfsUnavailableNote = "Git LFS could not run, so files it manages may be listed as modified. Make git-lfs available to the app (it must be on its PATH) for exact status."

func (s *gitSession) statusRenameOption(options git_commands.GetStatusFileOptions) string {
	if options.NoRenames {
		return "--no-renames"
	}
	return fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold)
}

// filterDisablingArgs overrides every configured process/clean/smudge filter
// only for the child Git command that reads optional metadata. It does not
// write repository or user configuration. Keys are sorted for deterministic
// command lines and existing filters are disabled as required=false as well.
// filterRetryArgs is the argv for running a read-only Git command again with
// every configured filter off, when the failure was an optional filter (such
// as git-lfs missing from PATH) rather than the command itself. ok is false
// for any other failure, which the caller must report as it was.
func (s *gitSession) filterRetryArgs(args []string, failure error, output string) ([]string, bool) {
	if failure == nil || !isOptionalFilterStatsError(fmt.Errorf("%w: %s", failure, output)) {
		return nil, false
	}
	configured, err := s.filterDisablingArgs()
	if err != nil {
		return nil, false
	}
	retry := append([]string{args[0]}, configured...)
	retry = append(retry, args[1:]...)
	return withoutLFSFilters(retry), true
}

// readGit runs a read-only Git command and, when only an optional filter
// failed, once more with the filters off. Never use it for commands that
// write: a skipped clean filter would store the wrong content.
func (s *gitSession) readGit(args []string) (string, string, error) {
	stdout, stderr, err := s.cmd.New(args).RunWithOutputs()
	if retry, ok := s.filterRetryArgs(args, err, stdout+stderr); ok {
		return s.cmd.New(retry).RunWithOutputs()
	}
	return stdout, stderr, err
}

func (s *gitSession) filterDisablingArgs() ([]string, error) {
	output, err := s.cmd.New([]string{"git", "config", "--get-regexp", `^filter\..*\.(process|clean|smudge|required)$`}).RunWithOutput()
	if err != nil {
		if code, ok := commandExitCode(err); !ok || code != 1 {
			return nil, err
		}
	}
	drivers := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(output), "\n") {
		key, _, ok := strings.Cut(line, " ")
		if !ok || key == "" {
			continue
		}
		name := strings.TrimPrefix(key, "filter.")
		end := strings.LastIndex(name, ".")
		if end > 0 {
			drivers["filter."+name[:end]] = true
		}
	}
	names := make([]string, 0, len(drivers))
	for name := range drivers {
		names = append(names, name)
	}
	sort.Strings(names)
	args := make([]string, 0, len(names)*6)
	for _, name := range names {
		args = append(args,
			"-c", name+".required=false",
			"-c", name+".process=",
			"-c", name+".clean=",
			"-c", name+".smudge=",
		)
	}
	return args, nil
}
