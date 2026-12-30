package app

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// languageServerProcess is a running server, here or on the host of a remote
// workspace.
type languageServerProcess interface {
	// Wait is called once, after the server's output ended.
	Wait() error
	Kill()
}

type localLanguageServerProcess struct{ command *exec.Cmd }

func (p localLanguageServerProcess) Wait() error {
	err := p.command.Wait()
	includeProcess(p.command.Process.Pid)
	return err
}

func (p localLanguageServerProcess) Kill() { _ = p.command.Process.Kill() }

// remoteProcessStarter runs a program on a remote host and leaves it running.
type remoteProcessStarter interface {
	Start(ctx context.Context, options sshworkspace.ExecOptions, name string, args ...string) (*sshworkspace.Process, error)
}

// remoteLanguageServerLaunch is where and how the servers of a remote
// workspace are started.
type remoteLanguageServerLaunch struct {
	starter remoteProcessStarter
	// environment holds NAME=value, the PATH of the user's shell among them.
	environment []string
}

type startedLanguageServer struct {
	process   languageServerProcess
	stdin     io.WriteCloser
	stdout    io.Reader
	stderr    *languageServerStderr
	uris      *wslURIs
	processID any
}

func startLanguageServerProcess(launch languageServerLaunch) (startedLanguageServer, error) {
	started := startedLanguageServer{stderr: &languageServerStderr{}}
	if launch.Remote != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		name, arguments := remoteToolCommand(append(append([]string(nil), launch.Remote.environment...), launch.Env...), launch.Program, launch.Arguments)
		process, err := launch.Remote.starter.Start(ctx, sshworkspace.ExecOptions{Dir: launch.Root, Stderr: started.stderr}, name, arguments...)
		if err != nil {
			return started, err
		}
		started.process, started.stdin, started.stdout = process, process.Stdin, process.Stdout
		return started, nil
	}
	command, inWSL := wslToolCommand(context.Background(), launch.Root, launch.Program, launch.Arguments)
	if inWSL {
		started.uris = newWSLURIs(launch.Root)
	} else {
		// A server that outlives this process stops itself by its process id,
		// which one inside WSL or on another host cannot see.
		started.processID = os.Getpid()
		program, err := languageServerLookPath(launch.Program)
		if err != nil {
			return started, err
		}
		command = exec.Command(program, launch.Arguments...)
		repository.ConfigureBackgroundCommand(command)
		command.Dir = launch.Root
		command.Env = languageServerCommandEnvironment(command.Environ(), program, launch.Env)
	}
	stdin, err := command.StdinPipe()
	if err != nil {
		return started, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return started, err
	}
	command.Stderr = started.stderr
	// A process the server started may keep stderr open after the server ends.
	command.WaitDelay = time.Second
	if err := command.Start(); err != nil {
		_ = stdin.Close()
		return started, err
	}
	excludeProcess(command.Process.Pid)
	started.process, started.stdin, started.stdout = localLanguageServerProcess{command}, stdin, stdout
	return started, nil
}

// remoteToolCommand runs program with environment on a remote host. The shell
// in between lets the program's path hold a "=", which env would take for a
// variable; it is replaced by the program.
func remoteToolCommand(environment []string, program string, arguments []string) (string, []string) {
	command := append([]string(nil), environment...)
	command = append(command, "sh", "-c", `exec "$0" "$@"`, program)
	return "env", append(command, arguments...)
}

// languageServerContentChange is how before became after, as one replaced
// range, so typing in a large file does not send all of it over a slow
// connection. ok is false when the whole text must be sent: a lone carriage
// return ends a line for a server and not here.
func languageServerContentChange(before, after string) (change map[string]any, ok bool) {
	if strings.Contains(before, "\r") || strings.Contains(after, "\r") {
		return nil, false
	}
	start, shorter := 0, min(len(before), len(after))
	for start < shorter && before[start] == after[start] {
		start++
	}
	for start > 0 && (start < len(before) && !utf8.RuneStart(before[start]) || start < len(after) && !utf8.RuneStart(after[start])) {
		start--
	}
	end, endAfter := len(before), len(after)
	for end > start && endAfter > start && before[end-1] == after[endAfter-1] {
		end--
		endAfter--
	}
	for end < len(before) && !utf8.RuneStart(before[end]) {
		end++
		endAfter++
	}
	return map[string]any{
		"range": languageServerRange{Start: languageServerPositionAt(before, start), End: languageServerPositionAt(before, end)},
		"text":  after[start:endAfter],
	}, true
}
