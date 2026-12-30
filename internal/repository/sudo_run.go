package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ErrSudoPassword says sudo did not accept the password.
var ErrSudoPassword = errors.New("incorrect password")

// ErrSudoUnavailable says this computer has no sudo, or it cannot be used here.
var ErrSudoUnavailable = errors.New("sudo is not available")

// PrivilegedSession runs a git command again with more rights, for what the
// operating system refused because another user owns the files.
type PrivilegedSession interface {
	RunGitWithSudo(ctx context.Context, args []string, password string) (output string, err error)
}

// sudoTimeout bounds one run, so a hung sudo cannot keep the window busy.
const sudoTimeout = 10 * time.Minute

// RunGitWithSudo runs `sudo git args…` in the repository. The password goes to
// sudo's standard input only: it is not an argument, not in the environment,
// not logged and not kept. Git run as root may leave the index owned by root,
// which would stop the user's own git from updating it, so the index is handed
// back afterwards.
func (s *gitSession) RunGitWithSudo(ctx context.Context, args []string, password string) (string, error) {
	if s.remote != nil || s.sshClient != nil {
		return "", fmt.Errorf("sudo is not available over SSH")
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		// Only a plain git subcommand is ever repeated, never an option that
		// could change which program or config git uses.
		return "", fmt.Errorf("nothing to run")
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return "", ErrSudoUnavailable
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, sudoTimeout)
	defer cancel()
	root := s.git.RepoPaths.WorktreePath()
	run := func(command ...string) (string, error) {
		full := append([]string{"-S", "-p", "", "-k", "--"}, command...)
		cmd := exec.CommandContext(ctx, sudo, full...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C", "GIT_TERMINAL_PROMPT=0")
		cmd.Stdin = strings.NewReader(password + "\n")
		configureBackgroundCommand(cmd)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		text := out.String()
		lower := strings.ToLower(text)
		if err != nil && (strings.Contains(lower, "incorrect password") || strings.Contains(lower, "sorry, try again") ||
			strings.Contains(lower, "no password was provided") || strings.Contains(lower, "authentication failure")) {
			return "", ErrSudoPassword
		}
		return text, err
	}
	output, err := run(append([]string{"git"}, args...)...)
	if err == nil || !errors.Is(err, ErrSudoPassword) {
		s.handBackIndex(run)
	}
	if err != nil {
		if errors.Is(err, ErrSudoPassword) {
			return "", err
		}
		return output, fmt.Errorf("sudo git %s: %w", strings.Join(args, " "), err)
	}
	return output, nil
}

// ErrPromptDismissed says the system's password prompt was closed or refused.
var ErrPromptDismissed = errors.New("the password prompt was dismissed")

// SystemPromptSession runs a git command with administrator rights through the
// operating system's own password prompt (polkit's pkexec on Linux), so the
// password never passes through this window at all.
type SystemPromptSession interface {
	RunGitWithSystemPrompt(ctx context.Context, args []string) (output string, err error)
}

// SystemPromptAvailable says the system prompt can be used here: Linux with
// pkexec installed and a graphical session for its prompt to appear in.
func SystemPromptAvailable() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return false
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// RunGitWithSystemPrompt runs `pkexec git -c safe.directory=… -C … args…`.
// pkexec starts a clean environment and does not set SUDO_UID, so without
// safe.directory Git would refuse the user's own repository as "dubious
// ownership"; it is passed for this one command and only for this repository.
func (s *gitSession) RunGitWithSystemPrompt(ctx context.Context, args []string) (string, error) {
	if s.remote != nil || s.sshClient != nil {
		return "", fmt.Errorf("the system prompt is not available over SSH")
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", fmt.Errorf("nothing to run")
	}
	if !SystemPromptAvailable() {
		return "", ErrSudoUnavailable
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return "", ErrSudoUnavailable
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, sudoTimeout)
	defer cancel()
	root := s.git.RepoPaths.WorktreePath()
	run := func(command ...string) (string, error) {
		cmd := exec.CommandContext(ctx, pkexec, command...)
		cmd.Dir = root
		configureBackgroundCommand(cmd)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) && (exit.ExitCode() == 126 || exit.ExitCode() == 127) {
			// 126: the user dismissed the prompt; 127: authentication failed.
			return out.String(), ErrPromptDismissed
		}
		return out.String(), err
	}
	output, err := run(append([]string{git, "-c", "safe.directory=" + root, "-C", root}, args...)...)
	if !errors.Is(err, ErrPromptDismissed) {
		s.handBackIndex(func(command ...string) (string, error) { return run(command...) })
	}
	if err != nil {
		if errors.Is(err, ErrPromptDismissed) {
			return "", err
		}
		return output, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return output, nil
}
