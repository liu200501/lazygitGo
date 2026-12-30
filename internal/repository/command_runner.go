package repository

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/flit/wsl"
	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// backgroundCmdBuilder preserves Lazygit's command construction and execution
// while applying the platform's GUI-safe child-process attributes immediately
// before every run. Doing this in the runner also covers commands that Git
// loaders construct internally after a repository has opened.
func backgroundCmdBuilder(builder *oscommands.CmdObjBuilder, dir string, logCommand func(string, bool)) *oscommands.CmdObjBuilder {
	return builder.CloneWithNewRunner(func(inner oscommands.ICmdObjRunner) oscommands.ICmdObjRunner {
		r := &backgroundCmdRunner{inner: inner, logCommand: logCommand}
		if isWSLDir(dir) {
			r.wslDir = dir
		}
		return r
	})
}

// backgroundExec covers the few commands that need exec.Cmd's CombinedOutput
// directly because Git uses exit status 1 for an ordinary diff result. Those
// commands intentionally bypass CmdObjRunner, so configure them at extraction.
func backgroundExec(command *oscommands.CmdObj) *exec.Cmd {
	cmd := command.GetCmd()
	routeWSLGit(cmd)
	configureBackgroundCommand(cmd)
	return cmd
}

// commandContext preserves Lazygit's argv, repository directory and command
// runner while replacing the local exec.Cmd with one whose cancellation also
// kills Git's process group. Remote builders keep their normal command object;
// runWithOutputContext passes ctx to the SSH runner instead.
func (s *gitSession) commandContext(ctx context.Context, args []string) (*oscommands.CmdObj, error) {
	command := s.cmd.New(args)
	if s.remote != nil {
		return command, nil
	}
	original := command.GetCmd()
	contextual := exec.CommandContext(ctx, original.Path, original.Args[1:]...)
	contextual.Dir = original.Dir
	contextual.Env = append([]string(nil), original.Env...)
	contextual.Stdin = original.Stdin
	configureCloneCommand(contextual)
	contextual.WaitDelay = 5 * time.Second
	// CmdObjBuilder's Git wrapper intentionally does not expose NewFromCmd,
	// but GetCmd returns the same fresh, never-started exec.Cmd owned by the
	// command. Replace that empty value before Start so every Lazygit runner
	// and command option remains attached to the cancellable process.
	*original = *contextual
	return command, nil
}

func (s *gitSession) runWithOutputContext(ctx context.Context, command *oscommands.CmdObj) (string, error) {
	var output string
	var err error
	if s.remote != nil {
		output, err = s.remote.runWithOutputContext(ctx, command)
	} else {
		wslContexts.Store(command, ctx)
		defer wslContexts.Delete(command)
		output, err = command.RunWithOutput()
	}
	if contextErr := ctx.Err(); contextErr != nil {
		return "", contextErr
	}
	return output, err
}

// output preserves stdout as bytes, including NULs and invalid UTF-8 in Git
// objects and binary patches. Remote execution never passes through a string.
func (s *gitSession) output(command *oscommands.CmdObj) ([]byte, []byte, error) {
	useLiteralPathspecs(command)
	if err := s.jj.guard(command.Args()); err != nil {
		return nil, nil, err
	}
	if s.remote != nil {
		var stdout, stderr bytes.Buffer
		s.remote.prepare(command)
		err := s.remote.execute(context.Background(), command, command.GetCmd().Stdin, &stdout, &stderr)
		return stdout.Bytes(), stderr.Bytes(), err
	}
	cmd := backgroundExec(command)
	if result, ran := runWSLCommand(context.Background(), cmd, false); ran {
		return result.Stdout, result.Stderr, result.Err()
	}
	stdout, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok {
		return stdout, exit.Stderr, err
	}
	return stdout, nil, err
}

func (s *gitSession) saveStagedChanges(message string) error {
	if s.sshClient != nil && s.git.Version.IsOlderThan(2, 35, 0) {
		// Lazygit's compatibility implementation evaluates host shell commands
		// and files. Refuse it rather than touching similarly named GUI paths.
		return fmt.Errorf("stash only staged changes over SSH requires Git 2.35 or newer")
	}
	if s.git.Version.IsAtLeast(2, 35, 0) {
		// Git takes the staged part out of the files by applying its reverse as a
		// patch, which a whitespace policy (apply.whitespace=error, say) turns
		// into a failure over trailing spaces nobody changed. Only the stash's
		// own apply is told to ignore whitespace; nothing else is.
		return s.cmd.New([]string{"git", "-c", "apply.whitespace=nowarn", "stash", "push", "--staged", "-m", message}).Run()
	}
	return s.git.Stash.SaveStagedChanges(message)
}

func (s *gitSession) syncRemotePath(name string) error {
	if s.sshClient == nil {
		return s.syncDirectory(name)
	}
	_, err := s.sshClient.Run(context.Background(), "", "sync", "-d", "--", name)
	return err
}

func (s *gitSession) combinedOutput(command *oscommands.CmdObj) ([]byte, error) {
	if err := s.jj.guard(command.Args()); err != nil {
		return nil, err
	}
	if s.remote != nil {
		var stdout, stderr bytes.Buffer
		s.remote.prepare(command)
		err := s.remote.execute(context.Background(), command, command.GetCmd().Stdin, &stdout, &stderr)
		return append(stdout.Bytes(), stderr.Bytes()...), err
	}
	cmd := backgroundExec(command)
	if result, ran := runWSLCommand(context.Background(), cmd, true); ran {
		return result.Stdout, result.Err()
	}
	return cmd.CombinedOutput()
}

type backgroundCmdRunner struct {
	wslDir     string
	inner      oscommands.ICmdObjRunner
	logCommand func(string, bool)
}

// wslContexts holds what can cancel a command while it runs, which a command
// on a shell in WSL has to be told: the runner is handed only the command.
var wslContexts sync.Map // *oscommands.CmdObj to context.Context

// read answers a prepared command from a shell running in WSL, and writes it to
// the command log as lazygit's runner would have.
func (r *backgroundCmdRunner) read(command *oscommands.CmdObj, merge bool) (wsl.Result, bool) {
	ctx := context.Background()
	if value, ok := wslContexts.Load(command); ok {
		ctx = value.(context.Context)
	}
	result, ran := wslRead(ctx, command, merge)
	if ran && command.ShouldLog() && r.logCommand != nil {
		r.logCommand(command.ToString(), true)
	}
	return result, ran
}

func (r *backgroundCmdRunner) prepare(command *oscommands.CmdObj) {
	if command.GetCmd().Dir == "" && r.wslDir != "" {
		command.GetCmd().Dir = r.wslDir
	}
	cmd := command.GetCmd()
	routeWSLGit(cmd)
	configureBackgroundCommand(cmd)
	if cmd.Cancel != nil {
		// gitCmdObjRunner clones exec.Cmd before retrying. exec.CommandContext's
		// Cancel closure captures the original Cmd, so a shallow clone would
		// kill a nil Process instead of the clone actually being executed.
		// Rebind cancellation to this clone while preserving process-group kill.
		configureCloneCommand(cmd)
	}
}

func (r *backgroundCmdRunner) Run(command *oscommands.CmdObj) error {
	r.prepare(command)
	if result, ran := r.read(command, true); ran {
		_, err := combinedWSLResult(result)
		return err
	}
	return r.inner.Run(command)
}

func (r *backgroundCmdRunner) RunWithOutput(command *oscommands.CmdObj) (string, error) {
	args := command.Args()
	r.prepare(command)
	if result, ran := r.read(command, !isGitDiff(args)); ran {
		if isGitDiff(args) {
			stdout, stderr, err := separateWSLResult(result)
			return diffText(stdout, stderr), err
		}
		out, err := combinedWSLResult(result)
		return wslGitOutput(command.GetCmd().Dir, args, out), err
	}
	if isGitDiff(args) {
		stdout, stderr, err := r.inner.RunWithOutputs(command)
		return diffText(stdout, stderr), err
	}
	out, err := r.inner.RunWithOutput(command)
	return wslGitOutput(command.GetCmd().Dir, args, out), err
}

// isBoundedLog reports a log command that names how many commits it reads.
func isBoundedLog(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		if count, ok := strings.CutPrefix(arg, "--max-count="); ok {
			arg = "-" + count
		}
		count, err := strconv.Atoi(arg)
		return err == nil && count < 0 && count >= -wslBoundedLogLimit
	})
}

// diffText is what a diff printed. Its stderr only matters when there is nothing
// else: Git warns there about line endings on Windows while it succeeds, and
// that text must not become part of a patch or a list of line counts.
func diffText(stdout, stderr string) string {
	if stdout != "" {
		return stdout
	}
	return stderr
}

// isGitDiff reports whether args run `git diff`, past any global options.
func isGitDiff(args []string) bool {
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "-c" || args[i] == "-C":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return args[i] == "diff"
		}
	}
	return false
}

func (r *backgroundCmdRunner) RunWithOutputs(command *oscommands.CmdObj) (string, string, error) {
	args := command.Args()
	r.prepare(command)
	if result, ran := r.read(command, false); ran {
		out, stderr, err := separateWSLResult(result)
		return wslGitOutput(command.GetCmd().Dir, args, out), stderr, err
	}
	out, stderr, err := r.inner.RunWithOutputs(command)
	return wslGitOutput(command.GetCmd().Dir, args, out), stderr, err
}

func (r *backgroundCmdRunner) RunAndProcessLines(command *oscommands.CmdObj, onLine func(string) (bool, error)) error {
	r.prepare(command)
	// The refs are all read anyway, and a log of a bounded length can be held;
	// an unbounded one is streamed so that reading can stop early.
	if args := command.Args(); slices.Contains(args, "for-each-ref") || isBoundedLog(args) {
		if result, ran := r.read(command, false); ran {
			for line := range strings.Lines(string(result.Stdout)) {
				stop, err := onLine(strings.TrimRight(line, "\r\n"))
				if err != nil || stop {
					return err
				}
			}
			return result.Err()
		}
	}
	stopped := false
	err := r.inner.RunAndProcessLines(command, func(line string) (bool, error) {
		stop, err := onLine(line)
		stopped = stopped || stop
		return stop, err
	})
	if err != nil {
		return err
	}
	// The upstream line runner discards cmd.Wait's error. Preserve deliberate
	// early stops, but do not turn an ordinary Git failure into an empty read.
	if state := command.GetCmd().ProcessState; !stopped && state != nil && !state.Success() {
		return &exec.ExitError{ProcessState: state}
	}
	return nil
}
