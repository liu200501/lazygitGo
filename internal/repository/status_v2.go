package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/git_commands"
	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

type porcelainStatus struct {
	files                                []*models.File
	branch, oid, upstream, ahead, behind string
	partialUntracked                     bool
}

func (s *gitSession) readStatus(ctx context.Context, options git_commands.GetStatusFileOptions, includeBranch bool) (porcelainStatus, string, error) {
	untracked := "all"
	if s.sshClient == nil && !options.ForceShowUntracked {
		if configured := s.git.Config.GetShowUntrackedFiles(); configured != "" {
			untracked = configured
		}
	}
	build := func(mode string) []string {
		args := []string{"git", "status", "--porcelain=v2", "-z", "--untracked-files=" + mode, s.statusRenameOption(options)}
		if includeBranch {
			args = append(args, "--branch", "--ahead-behind")
		}
		return args
	}

	run := func(argv []string) (string, string, error) {
		cmd := s.cmd.New(argv).DontLog()
		if !options.Background {
			cmd.RemoveEnvVar(git_commands.OptionalLocksEnvVar)
		}
		if s.remote != nil {
			return s.remote.runWithOutputsContext(ctx, cmd)
		}
		return cmd.RunWithOutputs()
	}
	note := ""
	read := func(mode string) (string, string, error) {
		args := build(mode)
		initial := args
		if s.sshClient != nil {
			initial = withoutLFSFilters(args)
		}
		stdout, stderr, err := run(initial)
		if retry, ok := s.filterRetryArgs(args, err, stderr); ok {
			stdout, stderr, err = run(retry)
			if s.sshClient == nil {
				note = lfsUnavailableNote
			}
		}
		return stdout, stderr, err
	}
	mode := untracked
	if mode == "all" && s.sshClient == nil {
		mode = "normal"
	}
	stdout, stderr, err := read(mode)
	if err == nil && mode != untracked && strings.Contains(stdout, "/\x00") {
		if expanded, ok := expandUntracked(stdout, run); ok {
			stdout = expanded
		} else {
			stdout, stderr, err = read("all")
		}
	}
	if err != nil {
		return porcelainStatus{}, "", fmt.Errorf("read working-tree status: %w: %s", err, strings.TrimSpace(stderr))
	}
	status, err := parseStatusV2(stdout)
	if err != nil {
		return porcelainStatus{}, "", err
	}
	if includeBranch && (status.branch == "" || status.oid == "") {
		return porcelainStatus{}, "", fmt.Errorf("read working-tree status: missing HEAD information")
	}
	status.partialUntracked = untracked != "all"
	if len(status.files) == 0 {
		note = ""
	}
	s.setConflictMarkerSizes(status.files)
	return status, note, nil
}

// Expand only the directories collapsed by -unormal. Keep the branch,
// tracked files and loose untracked files from the original status.
// Fall back to a full walk if the paths changed or the command is too long.
func expandUntracked(output string, run func([]string) (string, string, error)) (string, bool) {
	args := []string{"git", "--literal-pathspecs", "status", "--porcelain=v2", "-z", "--untracked-files=all", "--"}
	first := len(args)
	size := 0
	for record := range strings.SplitSeq(output, "\x00") {
		if strings.HasPrefix(record, "? ") && strings.HasSuffix(record, "/") {
			size += len(record) + 1
			if size > 12000 {
				return "", false
			}
			args = append(args, record[2:])
		}
	}
	if len(args) == first {
		return output, true
	}
	extra, _, err := run(args)
	if err != nil {
		return "", false
	}
	var result strings.Builder
	for output != "" {
		record, rest, ok := strings.Cut(output, "\x00")
		if !ok {
			return "", false
		}
		output = rest
		if !strings.HasPrefix(record, "? ") || !strings.HasSuffix(record, "/") {
			result.WriteString(record)
			result.WriteByte(0)
			continue
		}
		if !strings.HasPrefix(extra, record) {
			return "", false
		}
		for strings.HasPrefix(extra, record) {
			line, tail, ok := strings.Cut(extra, "\x00")
			if !ok {
				return "", false
			}
			result.WriteString(line)
			result.WriteByte(0)
			extra = tail
		}
	}
	return result.String(), extra == ""
}

// Porcelain v2 terminates paths, including the source path of a rename or
// copy, with NUL. Spaces, tabs and newlines in either path are literal.
func parseStatusV2(output string) (porcelainStatus, error) {
	var result porcelainStatus
	for len(output) > 0 {
		record, remaining, ok := strings.Cut(strings.TrimSuffix(output, "\n"), "\x00")
		if !ok || len(record) < 2 || record[1] != ' ' {
			return porcelainStatus{}, fmt.Errorf("malformed porcelain v2 status record %q", record)
		}
		output = remaining
		if record[0] == '#' {
			key, value, _ := strings.Cut(record[2:], " ")
			switch key {
			case "branch.head":
				result.branch = value
			case "branch.oid":
				result.oid = value
			case "branch.upstream":
				result.upstream = value
			case "branch.ab":
				ahead, behind, _ := strings.Cut(value, " ")
				result.ahead = strings.TrimPrefix(ahead, "+")
				result.behind = strings.TrimPrefix(behind, "-")
			}
			continue
		}
		var xy, path, previous string
		switch record[0] {
		case '?', '!':
			xy, path = record[:1]+record[:1], record[2:]
		case '1', '2', 'u':
			fieldsCount := 9
			if record[0] == '2' {
				fieldsCount = 10
				previous, output, ok = strings.Cut(strings.TrimSuffix(output, "\n"), "\x00")
				if !ok || previous == "" {
					return porcelainStatus{}, fmt.Errorf("porcelain v2 rename or copy has no previous path")
				}
			} else if record[0] == 'u' {
				fieldsCount = 11
			}
			fields := strings.SplitN(record, " ", fieldsCount)
			if len(fields) != fieldsCount || len(fields[1]) != 2 {
				return porcelainStatus{}, fmt.Errorf("malformed porcelain v2 file record %q", record)
			}
			xy, path = strings.ReplaceAll(fields[1], ".", " "), fields[fieldsCount-1]
		default:
			return porcelainStatus{}, fmt.Errorf("unknown porcelain v2 file record %q", record)
		}
		file := &models.File{Path: strings.TrimSuffix(path, "/"), PreviousPath: previous}
		if strings.HasSuffix(path, "/") {
			file.DirectoryKind = models.PlainDirectory
		}
		models.SetStatusFields(file, xy)
		result.files = append(result.files, file)
	}
	return result, nil
}

func (s *gitSession) setConflictMarkerSizes(files []*models.File) {
	var paths []string
	for _, file := range files {
		if file.HasInlineMergeConflicts {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	output, _, err := s.cmd.New([]string{"git", "check-attr", "-z", "--stdin", "conflict-marker-size"}).
		SetStdin(strings.Join(paths, "\x00")).DontLog().RunWithOutputs()
	if err != nil {
		return
	}
	sizes := make(map[string]int, len(paths))
	fields := strings.Split(output, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if size, err := strconv.Atoi(fields[i+2]); err == nil && size > 0 {
			sizes[fields[i]] = size
		}
	}
	for _, file := range files {
		file.ConflictMarkerSize = sizes[file.Path]
	}
}

func (s *gitSession) readUpstreamConfig(ctx context.Context, branch string) string {
	// The status header names a local tracking ref. Splitting it at a slash
	// would misidentify local upstreams, remote names containing slashes and
	// custom fetch refspecs. Ask Git for the configured pair without walking
	// either commit graph again.
	cmd, err := s.commandContext(ctx, []string{"git", "for-each-ref", "--format=%(upstream:remotename)%00%(upstream:remoteref)", "refs/heads/" + branch})
	if err != nil {
		return ""
	}
	output, err := s.runWithOutputContext(ctx, cmd)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(output)
}

func (status porcelainStatus) headBranch(upstreamConfig string) *Branch {
	if status.oid == "(initial)" {
		return nil
	}
	branch := &Branch{Name: status.branch, DisplayName: status.branch, Head: true, Ahead: "?", Behind: "?"}
	if status.upstream == "" {
		return branch
	}
	remote, ref, ok := strings.Cut(upstreamConfig, "\x00")
	if !ok {
		return nil
	}
	branch.UpstreamRemote, branch.UpstreamBranch = remote, strings.TrimPrefix(ref, "refs/heads/")
	if status.ahead == "" || status.behind == "" {
		branch.UpstreamGone = true
	} else {
		branch.Ahead, branch.Behind = status.ahead, status.behind
	}
	return branch
}
