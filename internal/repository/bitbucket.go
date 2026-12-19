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
	"strings"
	"time"
)

// Bitbucket has no hosting CLI comparable to gh or glab, so the app carries a
// small built-in, read-only one. It answers "api ENDPOINT" requests
// over HTTPS, and goes through the same command log, cancellation, secret
// redaction and error classification as an external CLI.
//
// Bitbucket Cloud (bitbucket.org) and Bitbucket Data Center/Server have
// different REST APIs, so they are separate tools sharing one provider.
const (
	BitbucketCloudTool  = "bitbucket"
	BitbucketServerTool = "bitbucket-server"
)

// The credential variables the app hands to the built-in tool, like GH_TOKEN
// or GITLAB_TOKEN for the external CLIs.
const (
	bitbucketURLVariable   = "BITBUCKET_URL"
	bitbucketTokenVariable = "BITBUCKET_TOKEN"
	bitbucketRepoVariable  = "BITBUCKET_REPO"
)

// isBitbucketTool reports whether program is one of the built-in tools.
func isBitbucketTool(program string) bool {
	return program == BitbucketCloudTool || program == BitbucketServerTool
}

// bitbucketCloudHost reports whether host is Bitbucket Cloud rather than a
// self-managed Data Center or Server instance.
func bitbucketCloudHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "bitbucket.org" || host == "www.bitbucket.org" || host == "api.bitbucket.org"
}

// bitbucketTarget is everything one request needs: where the API lives, which
// repository {repository} stands for, and the credential.
type bitbucketTarget struct {
	cloud bool
	// apiRoot ends in "/". Cloud: https://api.bitbucket.org/2.0/. Data Center:
	// the server root, so endpoints name rest/api/1.0/... or plugins/... .
	apiRoot string
	// owner is the Cloud workspace or the Data Center project key; slug is the
	// repository's slug.
	owner, slug string
	token       string
}

func (t bitbucketTarget) repositoryPath() string {
	if t.cloud {
		return "repositories/" + url.PathEscape(t.owner) + "/" + url.PathEscape(t.slug)
	}
	return "rest/api/1.0/projects/" + url.PathEscape(t.owner) + "/repos/" + url.PathEscape(t.slug)
}

// expand fills the placeholders an endpoint may use. {repository} is the
// repository's API path, {owner} the workspace or project key.
func (t bitbucketTarget) expand(endpoint string) (string, error) {
	if strings.Contains(endpoint, "{repository}") || strings.Contains(endpoint, "{owner}") {
		if t.owner == "" || t.slug == "" {
			return "", fmt.Errorf("%w: bitbucket could not tell which repository to use; set the project (workspace/repository) in Git hosting settings", ErrPullRequestSetup)
		}
	}
	endpoint = strings.ReplaceAll(endpoint, "{repository}", t.repositoryPath())
	endpoint = strings.ReplaceAll(endpoint, "{owner}", url.PathEscape(t.owner))
	return strings.TrimPrefix(endpoint, "/"), nil
}

func environmentValue(env []string, name string) string {
	value := ""
	for _, entry := range env {
		if key, v, ok := strings.Cut(entry, "="); ok && key == name {
			value = v
		}
	}
	return value
}

// bitbucketServerRoot is the scheme, host and any context path (such as
// /bitbucket) of a Data Center remote. HTTP clone URLs carry the context path
// before /scm/; SSH clone URLs carry none, and their port is Git's, not the
// web server's.
func bitbucketServerRoot(remoteURL string) string {
	remoteURL = strings.TrimSpace(remoteURL)
	if parsed, err := url.Parse(remoteURL); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
		root := parsed.Scheme + "://" + strings.ToLower(parsed.Host)
		if before, _, ok := strings.Cut(parsed.Path, "/scm/"); ok {
			root += strings.TrimRight(before, "/")
		}
		return root
	}
	if host := remoteURLHost(remoteURL); host != "" {
		if h, _, ok := strings.Cut(host, ":"); ok {
			host = h
		}
		return "https://" + strings.ToLower(host)
	}
	return ""
}

// bitbucketRepositoryFromPath reads owner and slug from a clone URL path or a
// web address path. It accepts Cloud's workspace/slug, Data Center's
// scm/PROJECT/slug and projects/PROJECT/repos/slug/browse, and personal
// repositories written ~user/slug or users/user/repos/slug.
func bitbucketRepositoryFromPath(path string) (owner, slug string) {
	path = strings.Trim(path, "/")
	if _, after, ok := strings.Cut("/"+path, "/scm/"); ok {
		path = after
	}
	parts := strings.Split(path, "/")
	for i := 0; i+3 < len(parts); i++ {
		if parts[i+2] != "repos" {
			continue
		}
		switch parts[i] {
		case "projects":
			return parts[i+1], strings.TrimSuffix(parts[i+3], ".git")
		case "users":
			return "~" + parts[i+1], strings.TrimSuffix(parts[i+3], ".git")
		}
	}
	if len(parts) < 2 || parts[len(parts)-2] == "" || parts[len(parts)-1] == "" {
		return "", ""
	}
	return parts[len(parts)-2], strings.TrimSuffix(parts[len(parts)-1], ".git")
}

func remoteURLPath(remoteURL string) string {
	remoteURL = strings.TrimSpace(remoteURL)
	if parsed, err := url.Parse(remoteURL); err == nil && parsed.Host != "" {
		return parsed.Path
	}
	if at := strings.LastIndex(remoteURL, "@"); at >= 0 {
		if _, path, ok := strings.Cut(remoteURL[at+1:], ":"); ok {
			return path
		}
	}
	return ""
}

// resolveBitbucketTarget combines the app's configuration (env) with the
// repository's remotes. Configured values win; the remotes fill in the rest,
// so a repository works without any configuration when it is public.
func resolveBitbucketTarget(env []string, remoteURLs []string) bitbucketTarget {
	server := strings.TrimRight(environmentValue(env, bitbucketURLVariable), "/")
	project := strings.Trim(environmentValue(env, bitbucketRepoVariable), "/")
	target := bitbucketTarget{token: strings.TrimSpace(environmentValue(env, bitbucketTokenVariable))}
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
	var remoteRoot string
	if chosen != "" {
		target.owner, target.slug = bitbucketRepositoryFromPath(remoteURLPath(chosen))
		remoteRoot = bitbucketServerRoot(chosen)
	}
	if project != "" {
		if owner, slug := bitbucketRepositoryFromPath(project); owner != "" {
			target.owner, target.slug = owner, slug
		}
	}
	if server == "" {
		server = remoteRoot
	} else if configured, err := url.Parse(server); err == nil && strings.Trim(configured.Path, "/") == "" {
		// The settings keep only scheme and host; a context path comes from
		// the HTTP clone URL of the same server.
		if remote, err := url.Parse(remoteRoot); err == nil && strings.EqualFold(remote.Host, configured.Host) && remote.Path != "" {
			server = remoteRoot
		}
	}
	parsed, err := url.Parse(server)
	if err != nil || parsed.Host == "" {
		target.cloud = true
		target.apiRoot = "https://api.bitbucket.org/2.0/"
		return target
	}
	if bitbucketCloudHost(parsed.Hostname()) {
		target.cloud = true
		target.apiRoot = "https://api.bitbucket.org/2.0/"
		return target
	}
	target.apiRoot = strings.TrimRight(server, "/") + "/"
	return target
}

// bitbucketToolForTarget is the tool the forge module speaks to.
func bitbucketToolForTarget(target bitbucketTarget) string {
	if target.cloud {
		return BitbucketCloudTool
	}
	return BitbucketServerTool
}

// parseBitbucketArguments accepts "api ENDPOINT". The built-in client only
// reads: it has no way to send a method or a body, so nothing it runs can
// change anything on the server.
func parseBitbucketArguments(arguments []string) (string, error) {
	if len(arguments) != 2 || arguments[0] != "api" {
		return "", errors.New("bitbucket: only read requests (api ENDPOINT) are supported")
	}
	endpoint := arguments[1]
	if endpoint == "" || strings.HasPrefix(endpoint, "-") {
		return "", errors.New("bitbucket: an endpoint is required")
	}
	if strings.Contains(endpoint, "://") || strings.HasPrefix(endpoint, "//") {
		return "", errors.New("bitbucket: endpoints are relative to the configured server")
	}
	return endpoint, nil
}

// bitbucketHTTPClient is a seam for tests.
var bitbucketHTTPClient = &http.Client{Timeout: 60 * time.Second}

// bitbucketResponseLimit bounds one response; a pull request diff is the
// largest thing read.
const bitbucketResponseLimit = 32 << 20

func setBitbucketAuthorization(header http.Header, token string) {
	if token == "" {
		return
	}
	// "user:token" is Basic authentication: a Bitbucket Cloud API token with
	// the account email, or a Data Center user and token.
	// A bare token is a bearer token: Cloud repository, project or workspace
	// access tokens, and Data Center HTTP access tokens.
	if user, secret, ok := strings.Cut(token, ":"); ok && user != "" && secret != "" {
		header.Set("Authorization", "Basic "+basicCredentials(user, secret))
		return
	}
	header.Set("Authorization", "Bearer "+token)
}

func basicCredentials(user, secret string) string {
	request := &http.Request{Header: http.Header{}}
	request.SetBasicAuth(user, secret)
	return strings.TrimPrefix(request.Header.Get("Authorization"), "Basic ")
}

// runBitbucket performs one request and returns the response body.
func runBitbucket(ctx context.Context, target bitbucketTarget, arguments []string) (string, error) {
	endpoint, err := parseBitbucketArguments(arguments)
	if err != nil {
		return "", err
	}
	endpoint, err = target.expand(endpoint)
	if err != nil {
		return "", err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, target.apiRoot+endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("bitbucket: %w", err)
	}
	httpRequest.Header.Set("Accept", "application/json, text/plain;q=0.9, */*;q=0.1")
	httpRequest.Header.Set("User-Agent", "lazygitGo")
	setBitbucketAuthorization(httpRequest.Header, target.token)
	response, err := bitbucketHTTPClient.Do(httpRequest)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		return "", fmt.Errorf("bitbucket: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, bitbucketResponseLimit+1))
	if err != nil {
		return "", fmt.Errorf("bitbucket: read response: %w", err)
	}
	if len(data) > bitbucketResponseLimit {
		return "", errors.New("bitbucket: the response is too large")
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return string(data), nil
	}
	message := bitbucketErrorMessage(data)
	if message == "" {
		message = http.StatusText(response.StatusCode)
	}
	switch {
	case response.StatusCode == http.StatusUnauthorized,
		response.StatusCode == http.StatusForbidden && target.token == "":
		return string(data), fmt.Errorf("%w: bitbucket: %s (HTTP %d). Add a Bitbucket access token in Git hosting settings",
			ErrPullRequestSetup, message, response.StatusCode)
	case response.StatusCode == http.StatusNotFound && target.token == "":
		// Bitbucket hides private repositories from anonymous requests.
		return string(data), fmt.Errorf("bitbucket: %s (HTTP %d). If the repository is private, add a Bitbucket access token in Git hosting settings",
			message, response.StatusCode)
	}
	return string(data), fmt.Errorf("bitbucket: %s (HTTP %d)", message, response.StatusCode)
}

// bitbucketErrorMessage reads Cloud's {"error":{"message","detail"}} and Data
// Center's {"errors":[{"message"}]} error shapes.
func bitbucketErrorMessage(data []byte) string {
	var shape struct {
		Error *struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
		} `json:"error"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(data, &shape) != nil {
		text := strings.TrimSpace(string(data))
		if len(text) > 0 && len(text) <= 200 && !bytes.ContainsAny(data, "<>") {
			return text
		}
		return ""
	}
	if shape.Error != nil {
		message := strings.TrimSpace(shape.Error.Message)
		if detail := strings.TrimSpace(shape.Error.Detail); detail != "" && detail != message {
			message = strings.TrimSpace(message + ": " + detail)
		}
		return message
	}
	var messages []string
	for _, item := range shape.Errors {
		if message := strings.TrimSpace(item.Message); message != "" {
			messages = append(messages, message)
		}
	}
	return strings.Join(messages, "; ")
}

// bitbucketRemoteURLs lists the transport URLs of the remote that hosting
// actions use, the push remote first.
func (s *gitSession) bitbucketRemoteURLs() []string {
	preferred := ""
	if branch, err := s.currentBranch(); err == nil {
		preferred = branch.PushRemote
		if preferred == "" {
			preferred = branch.UpstreamRemote
		}
	}
	var first, rest []string
	for _, remote := range s.git.Loaders.RemoteLoader.GetRemotes() {
		urls := append(append([]string{}, remote.Urls...), remote.PushUrls...)
		if remote.Name == preferred || preferred == "" && remote.Name == "origin" {
			first = append(first, urls...)
		} else {
			rest = append(rest, urls...)
		}
	}
	return append(first, rest...)
}

func (s *gitSession) bitbucketTarget() bitbucketTarget {
	s.hostingHintsMu.Lock()
	env := append([]string(nil), s.hostingEnv...)
	s.hostingHintsMu.Unlock()
	return resolveBitbucketTarget(env, s.bitbucketRemoteURLs())
}

// checkBitbucketAccess asks who the credential belongs to, for the settings
// dialog's connection test.
func checkBitbucketAccess(ctx context.Context, env []string) (string, error) {
	target := resolveBitbucketTarget(env, nil)
	if target.token == "" {
		return "", fmt.Errorf("%w: enter a Bitbucket access token to test the connection", ErrPullRequestSetup)
	}
	if target.cloud {
		output, err := runBitbucket(ctx, target, []string{"api", "user"})
		if err != nil {
			return "", err
		}
		var user struct {
			Nickname    string `json:"nickname"`
			DisplayName string `json:"display_name"`
			Username    string `json:"username"`
		}
		if json.Unmarshal([]byte(output), &user) != nil {
			return "", errors.New("bitbucket: unexpected response from the server")
		}
		for _, name := range []string{user.Nickname, user.Username, user.DisplayName} {
			if name != "" {
				return name, nil
			}
		}
		return "", errors.New("bitbucket: the server did not name the account")
	}
	output, err := runBitbucket(ctx, target, []string{"api", "plugins/servlet/applinks/whoami"})
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(output)
	if name == "" || strings.ContainsAny(name, "<>{}\n") {
		return "", fmt.Errorf("%w: bitbucket did not accept the access token", ErrPullRequestSetup)
	}
	return name, nil
}
