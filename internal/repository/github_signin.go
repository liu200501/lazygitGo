package repository

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// GitHubSignIn is what gh knows of the user on a server.
type GitHubSignIn struct {
	// Tool is false when there is no gh to ask.
	Tool bool
	// SignedIn is true when gh has a token, and Account whose it is.
	SignedIn bool
	Account  string
}

// GitHubCode is what the user types on GitHub's page to let gh in.
type GitHubCode struct{ Code, URL string }

var (
	// ErrSignInExpired is a code nobody entered in time.
	ErrSignInExpired = errors.New("the code expired")
	errSignInHost    = errors.New("invalid server name")

	signInHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	signInCode = regexp.MustCompile(`\b([A-Z0-9]{4}-[A-Z0-9]{4})\b`)
	signInPage = regexp.MustCompile(`https://\S+/login/device\S*`)
	ansiCodes  = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

func gitHubTool(ctx context.Context, arguments ...string) (*exec.Cmd, error) {
	program, err := ResolveHostingProgram("gh")
	if err != nil {
		return nil, &HostingToolMissingError{fmt.Errorf("%w: gh", ErrPullRequestSetup)}
	}
	command := executil.CommandContext(ctx, program, arguments...)
	command.Dir = os.TempDir()
	command.WaitDelay = time.Second
	// With a token in the environment gh refuses to sign in.
	environment := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}, strings.ToUpper(name))
	})
	command.Env = append(executil.HostingEnvironment(withProgramDirectoryOnPath(environment, program)), "NO_COLOR=1", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	return command, nil
}

// ReadGitHubSignIn asks gh without using the network. The token itself is dropped.
func ReadGitHubSignIn(ctx context.Context, host string) GitHubSignIn {
	if !signInHost.MatchString(host) {
		return GitHubSignIn{}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	command, err := gitHubTool(ctx, "auth", "token", "--hostname", host)
	if err != nil {
		return GitHubSignIn{}
	}
	found := GitHubSignIn{Tool: true}
	output, err := command.Output()
	if err != nil || len(strings.TrimSpace(string(output))) == 0 {
		return found
	}
	found.SignedIn = true
	if command, err = gitHubTool(ctx, "config", "get", "--host", host, "user"); err == nil {
		if output, err := command.Output(); err == nil {
			found.Account = strings.TrimSpace(string(output))
		}
	}
	return found
}

// SignInGitHub signs gh in through the browser. tell gets the code to enter, on
// another goroutine; the call then lasts until the user did, or ctx ends. With
// useForGit, Git's own pulls and pushes over HTTPS use the account too.
func SignInGitHub(ctx context.Context, host string, useForGit bool, tell func(GitHubCode)) error {
	if !signInHost.MatchString(host) {
		return errSignInHost
	}
	command, err := gitHubTool(ctx, "auth", "login", "--hostname", host, "--git-protocol", "https", "--web", "--skip-ssh-key")
	if err != nil {
		return err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	command.Stdout, command.Stderr = writer, writer
	if err := command.Start(); err != nil {
		writer.Close()
		return err
	}
	writer.Close()
	read := make(chan string, 1)
	go func() {
		var said []string
		var code GitHubCode
		lines := bufio.NewScanner(reader)
		for lines.Scan() {
			line := strings.TrimSpace(ansiCodes.ReplaceAllString(lines.Text(), ""))
			if match := signInCode.FindString(line); match != "" && code.Code == "" {
				code.Code = match
				// Every server has the page at the same place.
				code.URL = "https://" + host + "/login/device"
				tell(code)
				continue
			}
			if line != "" && !signInPage.MatchString(line) {
				said = append(said, line)
			}
		}
		read <- strings.Join(said[max(0, len(said)-3):], "\n")
	}()
	err = command.Wait()
	if err != nil {
		// A helper of gh may still hold the pipe.
		_ = reader.SetReadDeadline(time.Now().Add(time.Second))
	}
	var said string
	select {
	case said = <-read:
	case <-time.After(2 * time.Second):
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if strings.Contains(said, "expired") {
			return ErrSignInExpired
		}
		if said != "" {
			return errors.New(said)
		}
		return err
	}
	if !useForGit {
		return nil
	}
	if command, err = gitHubTool(ctx, "auth", "setup-git", "--hostname", host); err != nil {
		return err
	}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("gh auth setup-git: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
