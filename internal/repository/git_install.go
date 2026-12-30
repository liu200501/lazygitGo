package repository

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// GitInstaller is a way to get Git without leaving the app.
type GitInstaller struct {
	// Command is what is run, or what the user has to run where Run is false,
	// since it needs an administrator's password.
	Command []string
	Run     bool
}

func (i GitInstaller) String() string { return strings.Join(i.Command, " ") }

// FindGitInstaller finds one for this system.
func FindGitInstaller() (GitInstaller, bool) {
	has := func(program string) bool { _, err := exec.LookPath(program); return err == nil }
	return gitInstallerFor(runtime.GOOS, has)
}

func gitInstallerFor(goos string, has func(string) bool) (GitInstaller, bool) {
	switch goos {
	case "windows":
		if has("winget") {
			return GitInstaller{[]string{"winget", "install", "--id", "Git.Git", "--exact", "--source", "winget",
				"--accept-source-agreements", "--accept-package-agreements", "--disable-interactivity"}, true}, true
		}
	case "darwin":
		return GitInstaller{[]string{"/usr/bin/xcode-select", "--install"}, true}, true
	default:
		for _, command := range [][]string{
			{"apt-get", "sudo apt-get install git"}, {"dnf", "sudo dnf install git"}, {"pacman", "sudo pacman -S git"},
			{"zypper", "sudo zypper install git"}, {"apk", "sudo apk add git"}, {"xbps-install", "sudo xbps-install git"},
		} {
			if has(command[0]) {
				return GitInstaller{Command: strings.Fields(command[1])}, true
			}
		}
	}
	return GitInstaller{}, false
}

// Install runs it. On macOS it returns once the system's own window is open.
func (i GitInstaller) Install(ctx context.Context) error {
	if !i.Run || len(i.Command) == 0 {
		return errors.New("this has to be run in a terminal")
	}
	command := exec.CommandContext(ctx, i.Command[0], i.Command[1:]...)
	configureBackgroundCommand(command)
	output, err := command.CombinedOutput()
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	text := strings.TrimSpace(string(output))
	// The tools came in since the app looked.
	if strings.Contains(text, "already installed") {
		return nil
	}
	lines := strings.Split(text, "\n")
	return fmt.Errorf("%w: %s", err, strings.TrimSpace(lines[len(lines)-1]))
}
