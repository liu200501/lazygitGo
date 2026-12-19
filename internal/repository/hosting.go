package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// PullRequestProvider identifies which hosting CLI can act on a repository.
type PullRequestProvider string

const (
	PullRequestGitHub PullRequestProvider = "github"
	PullRequestGitLab PullRequestProvider = "gitlab"
	// PullRequestBitbucket covers Bitbucket Cloud and Data Center/Server. It
	// has no external CLI: the app's built-in client talks to its REST API.
	PullRequestBitbucket PullRequestProvider = "bitbucket"
	// PullRequestGitea covers Gitea and Forgejo, which share one REST API.
	// Like Bitbucket, the app's built-in client talks to it.
	PullRequestGitea PullRequestProvider = "gitea"
)

// ErrPullRequestSetup requires installing or authenticating a hosting CLI.
var ErrPullRequestSetup = errors.New("pull request hosting setup is incomplete")

// ErrPullRequestMissing reports that no request exists yet. This is not an
// authentication error and should offer PR creation rather than setup help.
var ErrPullRequestMissing = errors.New("no pull request exists for this branch")

// runLocalHostingCommand is a seam for tests: host CLIs must never be invoked
// by the unit suite. Remote sessions go through their own connected client.
var runLocalHostingCommand = func(ctx context.Context, directory, program string, arguments []string) (string, error) {
	resolved, err := ResolveHostingProgram(program)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, resolved, arguments...)
	configureBackgroundCommand(cmd)
	cmd.Dir = directory
	environment := os.Environ()
	if extra, ok := ctx.Value(hostingEnvironmentKey{}).([]string); ok && len(extra) > 0 {
		environment = hostingCommandEnvironment(environment, extra)
	}
	if remotes, ok := ctx.Value(gitlabRemotesKey{}).([]string); ok {
		if repo := gitlabRepoOverride(environment, remotes); repo != "" {
			environment = append(environment, repo)
		}
	}
	cmd.Env = withProgramDirectoryOnPath(environment, resolved)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	return hostingText(stdout.String(), stderr.String(), err), err
}

// hostingText is what a hosting command answered. Its answer is JSON or a link
// on stdout, which a warning on stderr, such as glab's notice of a new
// version, must not get into. A failure keeps both, to say what went wrong,
// and so does a command that answered on stderr alone.
func hostingText(stdout, stderr string, err error) string {
	if err == nil && strings.TrimSpace(stdout) != "" {
		return stdout
	}
	return stdout + stderr
}

type hostingEnvironmentKey struct{}

// hostingCredentialVariables are removed from the inherited environment when
// the user supplies credentials in the app, so an old shell token or a forced
// host cannot silently override the project they chose.
var hostingCredentialVariables = []string{
	"GITLAB_TOKEN", "GITLAB_ACCESS_TOKEN", "OAUTH_TOKEN", "GITLAB_HOST", "GITLAB_URI", "GL_HOST", "GITLAB_REPO",
	"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GH_HOST", "GH_REPO",
}

func hostingCommandEnvironment(base, extra []string) []string {
	blocked := make(map[string]bool, len(hostingCredentialVariables))
	for _, name := range hostingCredentialVariables {
		blocked[name] = true
	}
	result := make([]string, 0, len(base)+len(extra))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if !blocked[name] {
			result = append(result, entry)
		}
	}
	return append(result, extra...)
}

// hostingSecretValues returns the token values in env, for redaction.
func hostingSecretValues(env []string) []string {
	var secrets []string
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		if value != "" && strings.HasSuffix(name, "TOKEN") {
			secrets = append(secrets, value)
		}
	}
	return secrets
}

func redactHostingSecrets(text string, secrets []string) string {
	for _, secret := range secrets {
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}
	return text
}

// SetHostingEnvironment installs credentials (KEY=VALUE) for the hosting CLI.
// They apply to local repositories only: an SSH workspace runs the CLI on the
// remote machine and keeps using that machine's own authentication.
func (s *gitSession) SetHostingEnvironment(provider PullRequestProvider, env []string) {
	s.hostingHintsMu.Lock()
	s.hostingProvider = provider
	s.hostingEnv = append([]string(nil), env...)
	s.hostingHintsMu.Unlock()
}

// CheckHostingAccess verifies credentials before they are saved by asking the
// provider who the token belongs to. It runs the CLI locally.
func CheckHostingAccess(ctx context.Context, provider PullRequestProvider, env []string) (string, error) {
	switch provider {
	case PullRequestBitbucket:
		return checkBitbucketAccess(ctx, env)
	case PullRequestGitea:
		return checkGiteaAccess(ctx, env)
	}
	tool := pullRequestTool(provider)
	if tool == "" {
		return "", errors.New("unsupported hosting provider")
	}
	secrets := hostingSecretValues(env)
	ctx = context.WithValue(ctx, hostingEnvironmentKey{}, append([]string(nil), env...))
	output, err := runLocalHostingCommand(ctx, "", tool, []string{"api", "user"})
	output = redactHostingSecrets(strings.TrimSpace(output), secrets)
	if errors.Is(err, exec.ErrNotFound) {
		return "", fmt.Errorf("%w: install %s first", ErrPullRequestSetup, tool)
	}
	if err != nil {
		return "", fmt.Errorf("%s: %s", tool, redactHostingSecrets(RedactSecrets(firstUsefulLine(output, err.Error())), secrets))
	}
	var identity struct {
		Username string `json:"username"`
		Login    string `json:"login"`
	}
	if json.Unmarshal([]byte(output), &identity) != nil {
		return "", fmt.Errorf("%s: unexpected response from the server", tool)
	}
	if identity.Username != "" {
		return identity.Username, nil
	}
	return identity.Login, nil
}

// firstUsefulLine skips the CLI's bare "ERROR" banner and blank lines.
func firstUsefulLine(texts ...string) string {
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.EqualFold(line, "error") {
				return line
			}
		}
	}
	return "request failed"
}

// PullRequestProvider finds a supported host from the configured remote URLs.
// It deliberately considers transport URLs, not the visible web-URL aliases.
func (s *gitSession) pullRequestProvider() PullRequestProvider {
	if provider := s.pullRequestProviderFromRemotes(); provider != "" {
		return provider
	}
	// A host the user connected with a token is a stated fact about its provider.
	s.hostingHintsMu.Lock()
	connected := s.hostingProvider
	s.hostingHintsMu.Unlock()
	if connected != "" {
		return connected
	}
	// A company host such as git.corp.example names neither provider. The web
	// address the user set for the remote does, when it is a gitlab or github host.
	s.hostingHintsMu.Lock()
	hints := append([]string(nil), s.hostingHints...)
	s.hostingHintsMu.Unlock()
	return pullRequestProviderForHosts(hints)
}

// SetHostingHints gives the session the remotes' web addresses, so a custom
// host the user marked as GitLab or GitHub gets the matching CLI.
func (s *gitSession) SetHostingHints(addresses []string) {
	s.hostingHintsMu.Lock()
	s.hostingHints = append([]string(nil), addresses...)
	s.hostingHintsMu.Unlock()
}

func (s *gitSession) pullRequestProviderFromRemotes() PullRequestProvider {
	preferred := ""
	if branch, err := s.currentBranch(); err == nil {
		preferred = branch.PushRemote
		if preferred == "" {
			preferred = branch.UpstreamRemote
		}
	}
	for _, remote := range s.git.Loaders.RemoteLoader.GetRemotes() {
		if preferred != "" && remote.Name != preferred {
			continue
		}
		provider := pullRequestProviderForURLs(append(append([]string{}, remote.Urls...), remote.PushUrls...))
		if preferred != "" || provider != "" {
			return provider
		}
	}
	return ""
}

// pullRequestProviderForHosts reads the provider from the host names of web
// addresses: only the host counts, never a path that happens to say "github".
func pullRequestProviderForHosts(addresses []string) PullRequestProvider {
	for _, address := range addresses {
		parsed, err := url.Parse(strings.TrimSpace(address))
		if err != nil {
			continue
		}
		if provider := pullRequestProviderForHost(parsed.Hostname()); provider != "" {
			return provider
		}
	}
	return ""
}

func pullRequestProviderForURLs(urls []string) PullRequestProvider {
	for _, remoteURL := range urls {
		if provider := pullRequestProviderForHost(remoteURLHost(remoteURL)); provider != "" {
			return provider
		}
	}
	return ""
}

func pullRequestProviderForHost(host string) PullRequestProvider {
	host = strings.ToLower(strings.TrimSpace(host))
	switch {
	case strings.Contains(host, "github"):
		return PullRequestGitHub
	case strings.Contains(host, "gitlab"):
		return PullRequestGitLab
	case strings.Contains(host, "bitbucket"):
		return PullRequestBitbucket
	case host == "codeberg.org" || strings.Contains(host, "gitea") || strings.Contains(host, "forgejo"):
		return PullRequestGitea
	default:
		return ""
	}
}

// remoteURLHost extracts only the network host, so repository paths cannot
// accidentally select a provider. It accepts ordinary URLs and Git's common
// scp-like [user@]host:path syntax.
func remoteURLHost(remoteURL string) string {
	remoteURL = strings.TrimSpace(remoteURL)
	if parsed, err := url.Parse(remoteURL); err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	at := strings.LastIndex(remoteURL, "@")
	if at < 0 {
		return ""
	}
	host, path, ok := strings.Cut(remoteURL[at+1:], ":")
	if !ok || host == "" || path == "" || strings.ContainsAny(host, "/\\") {
		return ""
	}
	return host
}

func pullRequestTool(provider PullRequestProvider) string {
	switch provider {
	case PullRequestGitHub:
		return "gh"
	case PullRequestGitLab:
		return "glab"
	case PullRequestBitbucket:
		return BitbucketCloudTool
	case PullRequestGitea:
		return GiteaTool
	}
	return ""
}

// PullRequestTool reports which supported CLI can serve this repository, or
// an actionable error describing why hosting actions are unavailable.
func (s *gitSession) PullRequestTool(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	provider := s.pullRequestProvider()
	if provider == PullRequestBitbucket {
		return bitbucketToolForTarget(s.bitbucketTarget()), nil
	}
	if tool := pullRequestTool(provider); tool != "" {
		return tool, nil
	}
	return "", errors.New("pull request actions support GitHub (gh), GitLab (glab), Bitbucket and Gitea repositories; configure one of those remotes")
}

// runHosting executes gh, glab or a built-in client in the repository without prefixing it with
// Git. Output and failure are recorded in the command log just like a Git
// action, so users can diagnose authentication, missing CLIs and API errors.
func (s *gitSession) runHosting(ctx context.Context, program string, arguments []string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if program == "" {
		return "", errors.New("hosting command is required")
	}
	var output string
	var err error
	complete := s.commandLog.Begin(program + " " + strings.Join(arguments, " "))
	var secrets []string
	if s.sshClient == nil {
		s.hostingHintsMu.Lock()
		env := append([]string(nil), s.hostingEnv...)
		s.hostingHintsMu.Unlock()
		if len(env) > 0 {
			ctx = context.WithValue(ctx, hostingEnvironmentKey{}, env)
			secrets = hostingSecretValues(env)
		}
	}
	if program == "glab" && s.sshClient == nil {
		ctx = context.WithValue(ctx, gitlabRemotesKey{}, s.bitbucketRemoteURLs())
	}
	if isBitbucketTool(program) {
		// The built-in client runs here even for an SSH workspace: there is
		// no remote CLI to defer to, and the request goes to the server.
		target := s.bitbucketTarget()
		if target.token != "" {
			secrets = append(secrets, target.token)
			if _, secret, ok := strings.Cut(target.token, ":"); ok {
				secrets = append(secrets, secret)
			}
		}
		output, err = runBitbucket(ctx, target, arguments)
	} else if program == GiteaTool {
		// Like Bitbucket, the built-in client runs here even for an SSH workspace.
		target := s.giteaTarget()
		if target.token != "" {
			secrets = append(secrets, target.token)
		}
		output, err = runGitea(ctx, target, arguments)
	} else if s.sshClient != nil {
		var stdout, stderr bytes.Buffer
		_, err = s.sshClient.RunStreaming(ctx, sshworkspace.ExecOptions{
			Dir: s.git.RepoPaths.WorktreePath(), Stdout: &stdout, Stderr: &stderr,
		}, program, arguments...)
		output = hostingText(stdout.String(), stderr.String(), err)
	} else {
		output, err = runLocalHostingCommand(ctx, s.git.RepoPaths.WorktreePath(), program, arguments)
	}
	output = redactHostingSecrets(output, secrets)
	if err != nil && len(secrets) > 0 {
		if message := err.Error(); redactHostingSecrets(message, secrets) != message {
			err = errors.New(redactHostingSecrets(message, secrets))
		}
	}
	complete(output, err != nil)
	if err != nil && isBuiltInHostingTool(program) {
		// The built-in client already classified the failure and named the
		// server's message; wrapping it again would repeat both.
		return output, err
	}
	if err != nil {
		// A missing CLI and a missing PR are not the same problem. Preserve
		// actionable classifications instead of turning both into a generic
		// red command-log entry.
		details := strings.ToLower(output + " " + err.Error())
		if errors.Is(err, exec.ErrNotFound) ||
			strings.Contains(details, "executable file not found") ||
			strings.Contains(details, "command not found") ||
			strings.Contains(details, ": "+strings.ToLower(program)+": not found") {
			return output, fmt.Errorf("%w: install %s, then authenticate it with '%s auth login'", ErrPullRequestSetup, program, program)
		}
		if strings.Contains(details, "no pull requests found") || strings.Contains(details, "no merge requests found") {
			return output, ErrPullRequestMissing
		}
		return output, fmt.Errorf("%s: %w%s", program, err, commandOutputSummary(output))
	}
	return output, nil
}

// RunHostingCommand is the transport seam used by the provider-neutral forge
// module. It retains this session's local/SSH execution, command logging,
// cancellation and sanitized error classification without exposing gitSession.
func (s *gitSession) RunHostingCommand(ctx context.Context, program string, arguments []string) (string, error) {
	tool, err := s.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	if program != tool {
		return "", fmt.Errorf("hosting command %q does not match repository provider", program)
	}
	return s.runHosting(ctx, program, arguments)
}

// CheckPullRequestReady verifies the hosting CLI exists and is authenticated
// before a workflow opens a form or starts a check read. It is called only
// after an explicit action, never while drawing the UI.
func (s *gitSession) CheckPullRequestReady(ctx context.Context) error {
	tool, err := s.PullRequestTool(ctx)
	if err != nil {
		return err
	}
	if isBuiltInHostingTool(tool) {
		// Reading the repository proves both the address and the access.
		_, err = s.runHosting(ctx, tool, []string{"api", "{repository}"})
		return err
	}
	_, err = s.runHosting(ctx, tool, []string{"auth", "status"})
	if err == nil || errors.Is(err, ErrPullRequestSetup) {
		return err
	}
	return fmt.Errorf("%w: authenticate %s with '%s auth login', then retry. %s",
		ErrPullRequestSetup, tool, tool, commandOutputSummary(safeHostingErrorText(err)))
}

func safeHostingErrorText(err error) string {
	if err == nil {
		return ""
	}
	return RedactSecrets(err.Error())
}

// OpenPullRequest resolves the existing request's URL without launching a
// browser. The caller opens it on the desktop, which is essential for SSH
// workspaces where this CLI executes on the remote host.
func (s *gitSession) OpenPullRequest(ctx context.Context, branch string) (string, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return "", errors.New("a branch is required to view its pull request")
	}
	tool, err := s.PullRequestTool(ctx)
	if err != nil {
		return "", err
	}
	if isBitbucketTool(tool) {
		return s.openBitbucketPullRequest(ctx, tool, branch)
	}
	if tool == GiteaTool {
		return s.openGiteaPullRequest(ctx, branch)
	}
	var arguments []string
	switch tool {
	case "gh":
		arguments = []string{"pr", "view", branch, "--json", "url", "--jq", ".url"}
	case "glab":
		arguments = []string{"mr", "view", branch, "--jq", ".web_url"}
	}
	output, err := s.runHosting(ctx, tool, arguments)
	if err != nil {
		return "", err
	}
	link := pullRequestLink(output)
	if link == "" {
		return "", fmt.Errorf("could not find a pull request URL for %s", branch)
	}
	return link, nil
}

// pullRequestLink extracts a validated browser URL from CLI output. It does
// not allow credentials or non-HTTP schemes to reach the desktop opener.
func pullRequestLink(output string) string {
	for _, field := range strings.Fields(output) {
		field = strings.Trim(field, `"'<>();,`)
		candidate, err := url.ParseRequestURI(field)
		if err != nil || (candidate.Scheme != "https" && candidate.Scheme != "http") ||
			candidate.Host == "" || candidate.User != nil {
			continue
		}
		return field
	}
	return ""
}
