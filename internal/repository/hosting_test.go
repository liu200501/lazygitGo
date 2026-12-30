package repository

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type hostingCommandRecord struct {
	program   string
	arguments []string
	directory string
}

func newHostingSession(t *testing.T, url string) (string, HostingSession, *[]hostingCommandRecord) {
	t.Helper()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "readme.txt", "readme\n", "initial")
	runGit(t, dir, "remote", "add", "origin", url)
	calls := &[]hostingCommandRecord{}
	previous := runLocalHostingCommand
	runLocalHostingCommand = func(_ context.Context, directory, program string, arguments []string) (string, error) {
		*calls = append(*calls, hostingCommandRecord{
			program: program, arguments: append([]string(nil), arguments...), directory: directory,
		})
		return "https://host.example/team/project/pulls/42\n", nil
	}
	t.Cleanup(func() { runLocalHostingCommand = previous })
	return dir, session, calls
}

func TestHostingCommandWithoutRemoteSaysSo(t *testing.T) {
	_, session, _ := newHostingSession(t, "git@github.com:team/project.git")
	runLocalHostingCommand = func(context.Context, string, string, []string) (string, error) {
		return "no git remotes found\n", errors.New("exit status 1")
	}
	if _, err := session.OpenPullRequest(context.Background(), "topic"); !errors.Is(err, ErrNoRemote) {
		t.Fatalf("error = %v, want ErrNoRemote", err)
	}
}

func TestOpenPullRequestCommands(t *testing.T) {
	for _, test := range []struct{ remote, tool, arguments string }{
		{"git@github.com:team/project.git", "gh", "pr view topic --json url --jq .url"},
		{"https://gitlab.com/team/project.git", "glab", "mr view topic --jq .web_url"},
	} {
		t.Run(test.tool, func(t *testing.T) {
			dir, session, calls := newHostingSession(t, test.remote)
			ctx := context.Background()
			link, err := session.OpenPullRequest(ctx, "topic")
			if err != nil || link != "https://host.example/team/project/pulls/42" {
				t.Fatalf("resolved URL = %q, %v", link, err)
			}
			if len(*calls) != 1 {
				t.Fatalf("commands = %+v, want one browser lookup", *calls)
			}
			call := (*calls)[0]
			wantDir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			callDir, err := filepath.EvalSymlinks(call.directory)
			if err != nil {
				t.Fatal(err)
			}
			if call.program != test.tool || callDir != wantDir || strings.Join(call.arguments, " ") != test.arguments {
				t.Fatalf("command = %+v, want %s %s from %s", call, test.tool, test.arguments, wantDir)
			}
		})
	}
}

func TestSelfHostedGitLabRemoteSelectsGlab(t *testing.T) {
	_, session, calls := newHostingSession(t, "git@gitlab.internal.example:team/project.git")
	tool, err := session.PullRequestTool(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tool != "glab" {
		t.Fatalf("tool = %q, want glab", tool)
	}
	if len(*calls) != 0 {
		t.Fatalf("provider detection executed hosting commands: %v", *calls)
	}
}

func TestHostingProviderUsesRemoteHostNotRepositoryPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		remote string
		want   PullRequestProvider
	}{
		{remote: "ssh://git@gitlab.internal.example:2222/team/project.git", want: PullRequestGitLab},
		{remote: "https://github.enterprise.example/team/project.git", want: PullRequestGitHub},
		{remote: "https://code.example/team/gitlab.com-mirror.git", want: ""},
	}
	for _, test := range tests {
		if got := pullRequestProviderForURLs([]string{test.remote}); got != test.want {
			t.Errorf("provider for %q = %q, want %q", test.remote, got, test.want)
		}
	}
}

func TestUnsupportedHostFailsWithoutExecuting(t *testing.T) {
	_, session, calls := newHostingSession(t, "git@code.example:team/project.git")
	if _, err := session.PullRequestTool(context.Background()); err == nil {
		t.Fatal("expected an unsupported-host error")
	}
	if len(*calls) != 0 {
		t.Fatalf("unexpected execution: %v", *calls)
	}
}

func TestCheckPullRequestReadyUsesAuthStatus(t *testing.T) {
	_, session, calls := newHostingSession(t, "git@github.com:team/project.git")
	if err := session.CheckPullRequestReady(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("auth calls = %d, want 1", len(*calls))
	}
	if (*calls)[0].program != "gh" || strings.Join((*calls)[0].arguments, " ") != "auth status" {
		t.Fatalf("auth invocation = %+v", (*calls)[0])
	}
}

func TestHostingFailuresAreActionable(t *testing.T) {
	for _, test := range []struct {
		name    string
		output  string
		wantErr error
	}{
		{name: "missing CLI", output: "gh: command not found", wantErr: ErrPullRequestSetup},
		{name: "no existing request", output: "no pull requests found for branch main", wantErr: ErrPullRequestMissing},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, session, _ := newHostingSession(t, "git@github.com:team/project.git")
			cause := errors.New("exit status 1")
			if test.name == "missing CLI" {
				cause = exec.ErrNotFound
			}
			runLocalHostingCommand = func(context.Context, string, string, []string) (string, error) {
				return test.output, cause
			}
			_, err := session.OpenPullRequest(context.Background(), "main")
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("open error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestAuthFailureRequestsSetup(t *testing.T) {
	_, session, _ := newHostingSession(t, "git@github.com:team/project.git")
	runLocalHostingCommand = func(context.Context, string, string, []string) (string, error) {
		return "not logged in to github.com", errors.New("exit status 1")
	}
	err := session.CheckPullRequestReady(context.Background())
	if !errors.Is(err, ErrPullRequestSetup) {
		t.Fatalf("auth error = %v, want ErrPullRequestSetup", err)
	}
}
