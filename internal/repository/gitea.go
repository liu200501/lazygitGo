package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Gitea and Forgejo share one REST API under /api/v1. Like Bitbucket, they
// have no hosting CLI the app can rely on, so the app carries a small built-in
// client. It answers "api [--method METHOD] ENDPOINT [--body JSON]" requests
// and goes through the same command log, cancellation, secret redaction and
// error classification as an external CLI.
const GiteaTool = "gitea"

// The credential variables the app hands to the built-in tool.
const (
	giteaURLVariable   = "GITEA_URL"
	giteaTokenVariable = "GITEA_TOKEN"
	giteaRepoVariable  = "GITEA_REPO"
)

// giteaTarget is everything one request needs: where the API lives, which
// repository {repository} stands for, and the credential.
type giteaTarget struct {
	// root is the server's web address with any sub-path, without a trailing
	// slash: https://git.example.com or https://example.com/gitea.
	root        string
	owner, name string
	token       string
}

func (t giteaTarget) apiRoot() string { return t.root + "/api/v1/" }

func (t giteaTarget) repositoryPath() string {
	return "repos/" + url.PathEscape(t.owner) + "/" + url.PathEscape(t.name)
}

// expand fills the {repository}, {owner} and {repo} placeholders.
func (t giteaTarget) expand(endpoint string) (string, error) {
	if strings.Contains(endpoint, "{repository}") || strings.Contains(endpoint, "{owner}") || strings.Contains(endpoint, "{repo}") {
		if t.owner == "" || t.name == "" {
			return "", fmt.Errorf("%w: gitea could not tell which repository to use; set the project (owner/repository) in Git setup", ErrPullRequestSetup)
		}
	}
	endpoint = strings.ReplaceAll(endpoint, "{repository}", t.repositoryPath())
	endpoint = strings.ReplaceAll(endpoint, "{owner}", url.PathEscape(t.owner))
	endpoint = strings.ReplaceAll(endpoint, "{repo}", url.PathEscape(t.name))
	return strings.TrimPrefix(endpoint, "/"), nil
}

// giteaRemote splits a clone URL into the server root and the repository.
// HTTP clone URLs carry any sub-path before owner/repo; SSH clone URLs carry
// none, and their port is Git's, not the web server's.
func giteaRemote(remoteURL string) (root, owner, name string) {
	remoteURL = strings.TrimSpace(remoteURL)
	parts := strings.Split(strings.Trim(remoteURLPath(remoteURL), "/"), "/")
	if len(parts) >= 2 && parts[len(parts)-2] != "" && parts[len(parts)-1] != "" {
		owner, name = parts[len(parts)-2], strings.TrimSuffix(parts[len(parts)-1], ".git")
	}
	if parsed, err := url.Parse(remoteURL); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
		root = parsed.Scheme + "://" + strings.ToLower(parsed.Host)
		if len(parts) > 2 {
			root += "/" + strings.Join(parts[:len(parts)-2], "/")
		}
		return root, owner, name
	}
	if host := remoteURLHost(remoteURL); host != "" {
		if h, _, ok := strings.Cut(host, ":"); ok {
			host = h
		}
		root = "https://" + strings.ToLower(host)
	}
	return root, owner, name
}

// resolveGiteaTarget combines the app's configuration (env) with the
// repository's remotes. Configured values win; the remotes fill in the rest.
func resolveGiteaTarget(env []string, remoteURLs []string) giteaTarget {
	server := strings.TrimRight(strings.TrimSpace(environmentValue(env, giteaURLVariable)), "/")
	project := strings.Trim(strings.TrimSpace(environmentValue(env, giteaRepoVariable)), "/")
	target := giteaTarget{token: strings.TrimSpace(environmentValue(env, giteaTokenVariable))}
	serverHost := ""
	if configured, err := url.Parse(server); err == nil {
		serverHost = configured.Hostname()
	}
	// The first remote is the push remote. A remote on the configured server
	// wins over it; an alias host (an SSH config name, say) is used otherwise.
	chosen := ""
	for _, remoteURL := range remoteURLs {
		host := remoteURLHost(remoteURL)
		if h, _, ok := strings.Cut(host, ":"); ok {
			host = h
		}
		if host == "" {
			continue
		}
		if chosen == "" {
			chosen = remoteURL
		}
		if serverHost != "" && strings.EqualFold(host, serverHost) {
			chosen = remoteURL
			break
		}
	}
	remoteRoot := ""
	if chosen != "" {
		remoteRoot, target.owner, target.name = giteaRemote(chosen)
	}
	if owner, name, ok := strings.Cut(project, "/"); ok && owner != "" && name != "" && !strings.Contains(name, "/") {
		target.owner, target.name = owner, strings.TrimSuffix(name, ".git")
	}
	switch configured, err := url.Parse(server); {
	case server == "" || err != nil || configured.Host == "":
		target.root = remoteRoot
	case strings.Trim(configured.Path, "/") == "":
		// The settings may keep only scheme and host; a sub-path comes from
		// the HTTP clone URL of the same server.
		target.root = server
		if remote, err := url.Parse(remoteRoot); err == nil && strings.EqualFold(remote.Host, configured.Host) && remote.Path != "" {
			target.root = configured.Scheme + "://" + configured.Host + remote.Path
		}
	default:
		target.root = server
	}
	return target
}

// giteaRequest is one parsed "api" command.
type giteaRequest struct {
	method, endpoint string
	body             []byte
	// include puts the answer's total ahead of its body, as a header.
	include bool
}

// parseGiteaArguments accepts "api [--include] [--method METHOD] ENDPOINT [--body JSON]".
// GET, POST and PATCH are allowed. What it may replace or delete is listed: a
// mistake in an address must not cost a branch or a repository.
func parseGiteaArguments(arguments []string) (giteaRequest, error) {
	request := giteaRequest{method: http.MethodGet}
	if len(arguments) < 2 || arguments[0] != "api" {
		return request, errors.New("gitea: only api requests are supported")
	}
	for i := 1; i < len(arguments); i++ {
		switch arguments[i] {
		case "--method", "--body":
			if i+1 >= len(arguments) {
				return request, fmt.Errorf("gitea: %s needs a value", arguments[i])
			}
			if arguments[i] == "--method" {
				request.method = strings.ToUpper(arguments[i+1])
			} else {
				request.body = []byte(arguments[i+1])
			}
			i++
		case "--include":
			request.include = true
		default:
			if request.endpoint != "" || strings.HasPrefix(arguments[i], "-") {
				return request, fmt.Errorf("gitea: unexpected argument %q", arguments[i])
			}
			request.endpoint = arguments[i]
		}
	}
	if request.endpoint == "" {
		return request, errors.New("gitea: an endpoint is required")
	}
	if strings.Contains(request.endpoint, "://") || strings.HasPrefix(request.endpoint, "//") {
		return request, errors.New("gitea: endpoints are relative to the configured server")
	}
	switch request.method {
	case http.MethodGet, http.MethodPost, http.MethodPatch:
	case http.MethodPut, http.MethodDelete:
		if !giteaListedPaths[request.method].MatchString(request.endpoint) || strings.Contains(request.endpoint+"/", "/../") {
			return request, fmt.Errorf("gitea: %s is not supported here", request.method)
		}
	default:
		return request, fmt.Errorf("gitea: method %s is not supported", request.method)
	}
	if request.body != nil && !json.Valid(request.body) {
		return request, errors.New("gitea: the request body is not valid JSON")
	}
	if request.method == http.MethodGet && request.body != nil {
		return request, errors.New("gitea: a GET request has no body")
	}
	return request, nil
}

// giteaListedPaths are what the app replaces: a file, as a commit, and the
// labels of an issue or request. And what it deletes: comments and reviews, a
// label off an issue, the asking of reviewers, and a merge the server was told to make later.
var giteaListedPaths = map[string]*regexp.Regexp{
	http.MethodPut:    regexp.MustCompile(`^(\{repository\}|repos/[^/?]+/[^/?]+)/contents/[^?]+$|^\{repository\}/issues/\d+/labels$`),
	http.MethodDelete: regexp.MustCompile(`^\{repository\}/((issues|pulls/\d+/reviews/\d+)/comments/\d+|issues/\d+/labels/\d+|pulls/\d+/(merge|requested_reviewers|reviews/\d+))$`),
}

// giteaHTTPClient is a seam for tests.
var giteaHTTPClient = &http.Client{Timeout: 60 * time.Second}

// giteaResponseLimit bounds one response; a pull request diff is the largest
// thing read.
const giteaResponseLimit = 32 << 20

// runGitea performs one request and returns the response body.
func runGitea(ctx context.Context, target giteaTarget, arguments []string) (string, error) {
	request, err := parseGiteaArguments(arguments)
	if err != nil {
		return "", err
	}
	contentType := ""
	if request.body != nil {
		contentType = "application/json"
	}
	body, header, err := giteaAnswer(ctx, target, request.method, request.endpoint, contentType, request.body)
	if err == nil && request.include {
		included := ""
		if total := header.Get(giteaTotal); total != "" {
			included = giteaTotal + ": " + total + "\n"
		}
		body = included + "\n" + body
	}
	return body, err
}

// giteaTotal is the header with how many entries a list has over all pages.
const giteaTotal = "X-Total-Count"

func sendGitea(ctx context.Context, target giteaTarget, method, endpoint, contentType string, content []byte) (string, error) {
	body, _, err := giteaAnswer(ctx, target, method, endpoint, contentType, content)
	return body, err
}

// giteaAnswer sends one call, with a body where contentType names one.
func giteaAnswer(ctx context.Context, target giteaTarget, method, endpoint, contentType string, content []byte) (string, http.Header, error) {
	if target.root == "" {
		return "", nil, fmt.Errorf("%w: gitea could not tell which server to use; set the server address in Git setup", ErrPullRequestSetup)
	}
	endpoint, err := target.expand(endpoint)
	if err != nil {
		return "", nil, err
	}
	var body io.Reader
	if contentType != "" {
		body = bytes.NewReader(content)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, method, target.apiRoot()+endpoint, body)
	if err != nil {
		return "", nil, fmt.Errorf("gitea: %w", err)
	}
	httpRequest.Header.Set("Accept", "application/json, text/plain;q=0.9, */*;q=0.1")
	httpRequest.Header.Set("User-Agent", "lazygitGo")
	if contentType != "" {
		httpRequest.Header.Set("Content-Type", contentType)
	}
	if target.token != "" {
		httpRequest.Header.Set("Authorization", "token "+target.token)
	}
	response, err := doHostingRequest(giteaHTTPClient, httpRequest)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", nil, ctxErr
		}
		return "", nil, fmt.Errorf("gitea: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, giteaResponseLimit+1))
	if err != nil {
		return "", nil, fmt.Errorf("gitea: read response: %w", err)
	}
	if len(data) > giteaResponseLimit {
		return "", nil, errors.New("gitea: the response is too large")
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return string(data), response.Header, nil
	}
	message := giteaErrorMessage(data)
	if message == "" {
		message = http.StatusText(response.StatusCode)
	}
	switch {
	case response.StatusCode == http.StatusUnauthorized:
		return string(data), nil, fmt.Errorf("%w: gitea: %s (HTTP %d). Add a Gitea access token in Git setup",
			ErrPullRequestSetup, message, response.StatusCode)
	case response.StatusCode == http.StatusForbidden && target.token == "":
		return string(data), nil, fmt.Errorf("%w: gitea: %s (HTTP %d). Add a Gitea access token in Git setup",
			ErrPullRequestSetup, message, response.StatusCode)
	case response.StatusCode == http.StatusNotFound && target.token == "":
		// Gitea hides private repositories from anonymous requests.
		return string(data), nil, fmt.Errorf("gitea: %s (HTTP %d). If the repository is private, add a Gitea access token in Git setup",
			message, response.StatusCode)
	case response.StatusCode == http.StatusMethodNotAllowed && giteaErrorMessage(data) == "":
		return string(data), nil, fmt.Errorf("gitea: this server does not support the request (HTTP %d)", response.StatusCode)
	}
	return string(data), nil, fmt.Errorf("gitea: %s (HTTP %d)", message, response.StatusCode)
}

// giteaErrorMessage reads Gitea's {"message": "...", "url": "..."} error shape.
func giteaErrorMessage(data []byte) string {
	var shape struct {
		Message string   `json:"message"`
		Errors  []string `json:"errors"`
	}
	if json.Unmarshal(data, &shape) != nil {
		text := strings.TrimSpace(string(data))
		if len(text) > 0 && len(text) <= 200 && !looksLikeHTML(text) {
			return text
		}
		return ""
	}
	message := strings.TrimSpace(shape.Message)
	if len(shape.Errors) > 0 {
		message = strings.TrimSpace(message + ": " + strings.Join(shape.Errors, "; "))
	}
	return strings.TrimPrefix(message, ": ")
}

func (s *gitSession) giteaTarget() giteaTarget {
	s.hostingHintsMu.Lock()
	env := append([]string(nil), s.hostingEnv...)
	s.hostingHintsMu.Unlock()
	return resolveGiteaTarget(env, s.bitbucketRemoteURLs())
}

// checkGiteaAccess asks who the credential belongs to, for the settings
// dialog's connection test.
func checkGiteaAccess(ctx context.Context, env []string) (string, error) {
	target := resolveGiteaTarget(env, nil)
	if target.token == "" {
		return "", fmt.Errorf("%w: enter a Gitea access token to test the connection", ErrPullRequestSetup)
	}
	if target.root == "" {
		return "", fmt.Errorf("%w: enter the Gitea server address to test the connection", ErrPullRequestSetup)
	}
	output, err := runGitea(ctx, target, []string{"api", "user"})
	if err != nil {
		return "", err
	}
	var user struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	if json.Unmarshal([]byte(output), &user) != nil {
		return "", errors.New("gitea: unexpected response from the server")
	}
	if user.Login != "" {
		return user.Login, nil
	}
	if user.Username != "" {
		return user.Username, nil
	}
	return "", errors.New("gitea: the server did not name the account")
}

// isBuiltInHostingTool reports whether program is one of the app's own
// clients rather than an external CLI.
func isBuiltInHostingTool(program string) bool {
	return isBitbucketTool(program) || program == GiteaTool || program == GerritTool
}

// giteaOpenPullPages bounds the open-request search for a branch. The API has
// no source-branch filter, so the open requests are read page by page.
const giteaOpenPullPages = 10

// openGiteaPullRequest finds the open request whose source is branch. A
// request from this repository wins over a fork's branch of the same name.
func (s *gitSession) openGiteaPullRequest(ctx context.Context, branch string) (string, error) {
	branch = strings.TrimPrefix(branch, "refs/heads/")
	forkLink := ""
	for page := 1; page <= giteaOpenPullPages; page++ {
		query := url.Values{"state": {"open"}, "sort": {"recentupdate"}, "limit": {"50"}, "page": {fmt.Sprint(page)}}
		output, err := s.runHosting(ctx, GiteaTool, []string{"api", "{repository}/pulls?" + query.Encode()})
		if err != nil {
			return "", err
		}
		var pulls []struct {
			HTMLURL string          `json:"html_url"`
			Head    giteaPullBranch `json:"head"`
			Base    giteaPullBranch `json:"base"`
		}
		if json.Unmarshal([]byte(output), &pulls) != nil {
			return "", errors.New("gitea: unexpected pull request listing")
		}
		for _, pull := range pulls {
			if pull.Head.Ref != branch {
				continue
			}
			link := pullRequestLink(pull.HTMLURL)
			if link == "" {
				return "", fmt.Errorf("could not find a pull request URL for %s", branch)
			}
			if pull.Head.Repo == nil || pull.Base.Repo == nil || strings.EqualFold(pull.Head.Repo.FullName, pull.Base.Repo.FullName) {
				return link, nil
			}
			if forkLink == "" {
				forkLink = link
			}
		}
		if len(pulls) < 50 {
			break
		}
	}
	if forkLink != "" {
		return forkLink, nil
	}
	return "", ErrPullRequestMissing
}

// giteaPullBranch is one side of a pull request. Repo is null when a fork
// has been deleted.
type giteaPullBranch struct {
	Ref  string `json:"ref"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}
