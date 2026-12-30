// Package gitmachine looks after the Git of a machine other than this computer:
// an SSH server, a container or a WSL distribution. It reads what is there, sets
// the default author, and finds out whether a repository there can push.
//
// Everything runs as one small sh script on the machine, through the connection
// its workspace already has. Nothing is installed and no secret is read.
package gitmachine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Runner runs a program on the machine in dir, or where its shell starts when dir
// is empty. A program that ran and failed gives its exit code and no error; the
// error is for a machine that cannot be reached.
type Runner func(ctx context.Context, dir, name string, args ...string) (stdout, stderr string, code int, err error)

// WSL is the runner of a distribution.
func WSL(distribution string) Runner {
	return func(ctx context.Context, dir, name string, args ...string) (string, string, int, error) {
		line := []string{"--distribution", distribution}
		if dir != "" {
			line = append(line, "--cd", dir)
		} else {
			line = append(line, "--cd", "~")
		}
		command := executil.CommandContext(ctx, "wsl.exe", append(append(line, "--exec", name), args...)...)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr, command.WaitDelay = &stdout, &stderr, time.Second
		err := command.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) && ctx.Err() == nil {
			// wsl.exe itself fails with -1, in UTF-16.
			if code := exit.ExitCode(); code >= 0 && code <= 255 {
				return stdout.String(), stderr.String(), code, nil
			}
			text := strings.TrimSpace(strings.ReplaceAll(stdout.String()+stderr.String(), "\x00", ""))
			return "", "", -1, fmt.Errorf("WSL: %s", text)
		}
		return stdout.String(), stderr.String(), 0, err
	}
}

// State is what a machine has.
type State struct {
	// Git is the path of the program, and empty when there is none. Problem is why
	// it does not run.
	Git, Problem string
	Version      repository.GitVersionInfo
	VersionKnown bool
	// Name and Email are the author of repositories that do not set their own.
	Name, Email string
	// System names the operating system, as it calls itself.
	System string
	User   string
	Root   bool
	// Container says that what is installed or set lives only as long as it does.
	Container bool

	manager string
	sudo    bool
}

func (s State) Ready() bool { return s.Git != "" && s.Problem == "" }

const readScript = `LC_ALL=C; export LC_ALL
say() { printf '%s=%s\n' "$1" "$(printf '%s' "$2" | tr '\r\n' '  ')"; }
say system "$( (. /etc/os-release && printf '%s' "${PRETTY_NAME:-$NAME}") 2>/dev/null || uname -sr 2>/dev/null)"
say user "$(id -un 2>/dev/null)"
say uid "$(id -u 2>/dev/null)"
command -v sudo >/dev/null 2>&1 && say sudo yes
if [ -f /.dockerenv ] || [ -f /run/.containerenv ]; then say container yes; fi
for manager in apk apt-get dnf microdnf yum zypper pacman xbps-install brew pkg; do
	if command -v "$manager" >/dev/null 2>&1; then say manager "$manager"; break; fi
done
[ "$(uname -s 2>/dev/null)" = Darwin ] && say mac yes
git=$(command -v git 2>/dev/null) || exit 0
say git "$git"
if version=$(git --version 2>&1 </dev/null); then say version "$version"; else say problem "$version"; exit 0; fi
cd / 2>/dev/null
say name "$(git config --get user.name 2>/dev/null)"
say email "$(git config --get user.email 2>/dev/null)"
exit 0`

// Read looks at the machine.
func Read(ctx context.Context, run Runner) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	stdout, stderr, code, err := run(ctx, "", "sh", "-c", readScript)
	if err != nil {
		return State{}, err
	}
	if code != 0 {
		return State{}, errors.New(firstOf(lastLines(stderr, 3), fmt.Sprintf("sh ended with code %d", code)))
	}
	return parseState(stdout), nil
}

func parseState(output string) State {
	values := map[string]string{}
	for line := range strings.Lines(output) {
		if key, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "="); ok {
			values[key] = strings.TrimSpace(value)
		}
	}
	state := State{Git: values["git"], Problem: values["problem"], Name: values["name"], Email: values["email"], System: values["system"],
		User: values["user"], Root: values["uid"] == "0", Container: values["container"] != "", manager: values["manager"], sudo: values["sudo"] != ""}
	if values["mac"] != "" && state.manager != "brew" {
		state.manager = "xcode-select"
	}
	if version, ok := repository.ParseGitVersion(values["version"]); ok {
		state.Version, state.VersionKnown = version, true
	}
	return state
}

var installs = map[string]string{
	"apk": "apk add git", "apt-get": "apt-get install git", "dnf": "dnf install git", "microdnf": "microdnf install git", "yum": "yum install git",
	"zypper": "zypper install git", "pacman": "pacman -S git", "xbps-install": "xbps-install -S git", "pkg": "pkg install git",
	"brew": "brew install git", "xcode-select": "xcode-select --install",
}

// InstallCommand is the line that installs Git there, for the user to read and
// run. allowed is false when this account cannot: it is then for an administrator.
func (s State) InstallCommand() (command string, allowed bool) {
	command = installs[s.manager]
	switch {
	case command == "":
		return "", false
	case s.manager == "brew" || s.manager == "xcode-select":
		return command, true
	}
	prefix := ""
	if !s.Root && s.sudo {
		prefix = "sudo "
	}
	command = prefix + command
	if s.manager == "apt-get" {
		// A fresh image or server has no package lists.
		command = prefix + "apt-get update && " + command
	}
	return command, s.Root || s.sudo
}

const authorScript = `LC_ALL=C; export LC_ALL
cd / 2>/dev/null
git config --global --replace-all user.name "$1" && git config --global --replace-all user.email "$2"`

// SetAuthor writes the default author to the account's global configuration.
func SetAuthor(ctx context.Context, run Runner, name, email string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(email) == "" || strings.ContainsAny(name+email, "\x00\r\n") {
		return errors.New("a name and an email are needed")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	stdout, stderr, code, err := run(ctx, "", "sh", "-c", authorScript, "sh", name, email)
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(firstOf(lastLines(stderr+"\n"+stdout, 3), fmt.Sprintf("git config ended with code %d", code)))
	}
	return nil
}

func firstOf(texts ...string) string {
	for _, text := range texts {
		if text != "" {
			return text
		}
	}
	return ""
}

// chatter begins the lines of ssh's log, and what Git adds to every refusal, which
// would push the words of the server out of sight.
var chatter = []string{"debug1:", "OpenSSH_", "Authenticated to ", "Transferred: ", "Bytes per second:",
	"fatal: Could not read from remote repository.", "Please make sure you have the correct access rights", "and the repository exists."}

// lastLines are the last words of a program, without secrets and chatter.
func lastLines(output string, count int) string {
	var lines []string
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if line != "" && !slices.ContainsFunc(chatter, func(start string) bool { return strings.HasPrefix(line, start) }) {
			lines = append(lines, line)
		}
	}
	return repository.RedactSecrets(strings.Join(lines[max(0, len(lines)-count):], "\n"))
}
