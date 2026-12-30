package repository

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Bitbucket has no hosting CLI comparable to gh or glab, so the app carries a
// small built-in one. It answers "api [--method METHOD] ENDPOINT [--body JSON]"
// requests, and goes through the same command log, cancellation, secret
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
// repository's API path, {owner} the workspace or project key and {slug} the
// repository's name.
func (t bitbucketTarget) expand(endpoint string) (string, error) {
	if strings.Contains(endpoint, "{repository}") || strings.Contains(endpoint, "{owner}") || strings.Contains(endpoint, "{slug}") {
		if t.owner == "" || t.slug == "" {
			return "", fmt.Errorf("%w: bitbucket could not tell which repository to use; set the project (workspace/repository) in Git setup", ErrPullRequestSetup)
		}
	}
	endpoint = strings.ReplaceAll(endpoint, "{repository}", t.repositoryPath())
	endpoint = strings.ReplaceAll(endpoint, "{owner}", url.PathEscape(t.owner))
	endpoint = strings.ReplaceAll(endpoint, "{slug}", url.PathEscape(t.slug))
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

// bitbucketWhoami is the endpoint that says whose the credential is on Data
// Center, as {"name":"jdoe"}. Its API has none, but names the account in the
// headers of every answer.
const bitbucketWhoami = "whoami"

// bitbucketListedPaths are what the app changes on a server, by method: what
// belongs to a pull request, the branch of one that was merged, and a pipeline
// it starts. A mistake in an address must not cost a repository. A POST to one
// makes a fork of it, on Data Center.
var bitbucketListedPaths = map[string]*regexp.Regexp{
	http.MethodPost: regexp.MustCompile(`^\{repository\}(/(pipelines/|pull-?requests(/\d+/(comments(/\d+/(resolve|apply-suggestion))?|merge|decline|reopen|approve|request-changes))?))?(\?[^/]*)?$` +
		`|^rest/git/latest/projects/\{owner\}/repos/\{slug\}/pull-requests/\d+/rebase$`),
	http.MethodPut: regexp.MustCompile(`^\{repository\}/pull-?requests/\d+(/(comments/\d+|participants/[^/?]+|review))?$`),
	http.MethodDelete: regexp.MustCompile(`^\{repository\}/pull-?requests/\d+/(comments/\d+(/resolve)?|approve|request-changes|auto-merge)(\?version=\d+)?$` +
		`|^rest/branch-utils/latest/projects/\{owner\}/repos/\{slug\}/branches$`),
}

// parseBitbucketArguments accepts "api [--method METHOD] ENDPOINT [--body JSON]".
func parseBitbucketArguments(arguments []string) (giteaRequest, error) {
	request := giteaRequest{method: http.MethodGet}
	if len(arguments) < 2 || arguments[0] != "api" {
		return request, errors.New("bitbucket: only api requests are supported")
	}
	for i := 1; i < len(arguments); i++ {
		switch argument := arguments[i]; {
		case (argument == "--method" || argument == "--body") && i+1 < len(arguments):
			i++
			if argument == "--method" {
				request.method = strings.ToUpper(arguments[i])
			} else {
				request.body = []byte(arguments[i])
			}
		case request.endpoint != "" || strings.HasPrefix(argument, "-"):
			return request, fmt.Errorf("bitbucket: unexpected argument %q", argument)
		default:
			request.endpoint = argument
		}
	}
	if request.endpoint == "" {
		return request, errors.New("bitbucket: an endpoint is required")
	}
	if strings.Contains(request.endpoint, "://") || strings.HasPrefix(request.endpoint, "//") {
		return request, errors.New("bitbucket: endpoints are relative to the configured server")
	}
	if request.method != http.MethodGet {
		if paths := bitbucketListedPaths[request.method]; paths == nil || !paths.MatchString(request.endpoint) {
			return request, fmt.Errorf("bitbucket: %s is not supported here", request.method)
		}
	}
	if request.body != nil && (request.method == http.MethodGet || !json.Valid(request.body)) {
		return request, errors.New("bitbucket: a request body needs a write and valid JSON")
	}
	return request, nil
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
	request, err := parseBitbucketArguments(arguments)
	if err != nil {
		return "", err
	}
	if request.endpoint == bitbucketWhoami && !target.cloud {
		return bitbucketServerAccount(ctx, target)
	}
	contentType := ""
	if request.method != http.MethodGet {
		// Data Center refuses a write without the type, body or not.
		contentType = "application/json"
	}
	output, _, err := sendBitbucket(ctx, target, request.method, request.endpoint, contentType, request.body)
	return output, err
}

// bitbucketServerAccount answers bitbucketWhoami; the name is empty for an
// anonymous reader.
func bitbucketServerAccount(ctx context.Context, target bitbucketTarget) (string, error) {
	_, header, err := sendBitbucket(ctx, target, http.MethodGet, "rest/api/1.0/application-properties", "", nil)
	if err != nil {
		return "", err
	}
	name := header.Get("X-AUSERNAME")
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	if name == "" && target.token != "" {
		// A proxy may drop the header. This page does not know access tokens.
		if page, _, err := sendBitbucket(ctx, target, http.MethodGet, "plugins/servlet/applinks/whoami", "", nil); err == nil {
			if page = strings.TrimSpace(page); !strings.ContainsAny(page, "<>{}\n") {
				name = page
			}
		}
	}
	answer, err := json.Marshal(map[string]string{"name": name})
	return string(answer), err
}

// sendBitbucket sends one call, with a body where contentType names one, and
// returns the answer and its headers.
func sendBitbucket(ctx context.Context, target bitbucketTarget, method, endpoint, contentType string, content []byte) (string, http.Header, error) {
	endpoint, err := target.expand(endpoint)
	if err != nil {
		return "", nil, err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, method, target.apiRoot+endpoint, bytes.NewReader(content))
	if err != nil {
		return "", nil, fmt.Errorf("bitbucket: %w", err)
	}
	httpRequest.Header.Set("Accept", "application/json, text/plain;q=0.9, */*;q=0.1")
	httpRequest.Header.Set("User-Agent", "lazygitGo")
	if contentType != "" {
		httpRequest.Header.Set("Content-Type", contentType)
		// Data Center takes a form only from who says it is not a page's.
		httpRequest.Header.Set("X-Atlassian-Token", "no-check")
	}
	setBitbucketAuthorization(httpRequest.Header, target.token)
	response, err := doHostingRequest(bitbucketHTTPClient, httpRequest)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", nil, ctxErr
		}
		return "", nil, fmt.Errorf("bitbucket: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, bitbucketResponseLimit+1))
	if err != nil {
		return "", nil, fmt.Errorf("bitbucket: read response: %w", err)
	}
	if len(data) > bitbucketResponseLimit {
		return "", nil, errors.New("bitbucket: the response is too large")
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return string(data), response.Header, nil
	}
	output, err := bitbucketRefusal(target, response.StatusCode, data)
	return output, nil, err
}

// bitbucketRefusal says why a call was refused, and what to do where that is
// known.
func bitbucketRefusal(target bitbucketTarget, status int, data []byte) (string, error) {
	message := bitbucketErrorMessage(data)
	if message == "" {
		message = http.StatusText(status)
	}
	switch {
	case status == http.StatusForbidden && strings.Contains(message, "Basic Authentication has been disabled"):
		return string(data), fmt.Errorf("%w: bitbucket: %s (HTTP %d). Enter the HTTP access token alone, without a username, in Git setup",
			ErrPullRequestSetup, message, status)
	case status == http.StatusUnauthorized && target.token != "" && bytes.Contains(data, []byte("AuthorisationException")):
		// Data Center's word for a known account that may not do this.
		return string(data), fmt.Errorf("bitbucket: %s (HTTP 403)", message)
	case (status == http.StatusUnauthorized || status == http.StatusForbidden) && target.token == "":
		return string(data), fmt.Errorf("%w: bitbucket: an access token is required: %s (HTTP %d). Add a Bitbucket access token in Git setup",
			ErrPullRequestSetup, message, status)
	case status == http.StatusUnauthorized:
		return string(data), fmt.Errorf("%w: bitbucket: %s (HTTP %d). Add a Bitbucket access token in Git setup",
			ErrPullRequestSetup, message, status)
	case status == http.StatusNotFound && target.token == "":
		// Bitbucket hides private repositories from anonymous requests.
		return string(data), fmt.Errorf("bitbucket: %s (HTTP %d). If the repository is private, add a Bitbucket access token in Git setup",
			message, status)
	}
	return string(data), fmt.Errorf("bitbucket: %s (HTTP %d)", message, status)
}

// bitbucketErrorMessage reads Cloud's {"error":{"message","detail"}} and Data
// Center's {"errors":[{"message"}]} error shapes.
func bitbucketErrorMessage(data []byte) string {
	var shape struct {
		// Message is all there is where the server itself refuses, before its
		// API is asked.
		Message string `json:"message"`
		Error   *struct {
			Message string          `json:"message"`
			Detail  json.RawMessage `json:"detail"`
		} `json:"error"`
		Errors []struct {
			Message string `json:"message"`
			// Vetoes are the reasons a merge check has against a merge.
			Vetoes []struct {
				Summary string `json:"summaryMessage"`
				Detail  string `json:"detailedMessage"`
			} `json:"vetoes"`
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
		// The detail is a sentence, or names the scopes a token lacks.
		var detail string
		var scopes struct {
			Required []string `json:"required"`
		}
		if json.Unmarshal(shape.Error.Detail, &detail) != nil && json.Unmarshal(shape.Error.Detail, &scopes) == nil && len(scopes.Required) > 0 {
			detail = "it needs " + strings.Join(scopes.Required, ", ")
		}
		if detail = strings.TrimSpace(detail); detail != "" && detail != message {
			message = strings.TrimSpace(message + ": " + detail)
		}
		return message
	}
	var messages []string
	add := func(message string) {
		if message = strings.TrimSpace(message); message != "" && !slices.Contains(messages, message) {
			messages = append(messages, message)
		}
	}
	add(shape.Message)
	for _, item := range shape.Errors {
		add(item.Message)
		for _, veto := range item.Vetoes {
			add(cmp.Or(veto.Detail, veto.Summary))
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
	output, err := runBitbucket(ctx, target, []string{"api", bitbucketWhoami})
	if err != nil {
		return "", err
	}
	var account struct {
		Name string `json:"name"`
	}
	if json.Unmarshal([]byte(output), &account) != nil || account.Name == "" {
		return "", fmt.Errorf("%w: bitbucket did not accept the access token", ErrPullRequestSetup)
	}
	return account.Name, nil
}
