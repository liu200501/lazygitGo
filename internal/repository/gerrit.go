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
	"strconv"
	"strings"
	"time"
	"unicode"
)

// GerritTool names the app's built-in Gerrit REST client. It uses
// the same hosting-command path as the external provider CLIs, so cancellation,
// command logging and error reporting stay in one place.
const GerritTool = "gerrit"

const (
	gerritURLVariable      = "GERRIT_URL"
	gerritRepoVariable     = "GERRIT_REPO"
	gerritUsernameVariable = "GERRIT_USERNAME"
	gerritTokenVariable    = "GERRIT_TOKEN"
)

// gerritTarget identifies the web/API root and the complete Gerrit project.
// Token is an HTTP access token or a legacy HTTP password, never the account
// password. Username is deliberately not secret.
type gerritTarget struct {
	root, project string
	username      string
	token         string
}

func (t gerritTarget) authenticated() bool { return t.username != "" && t.token != "" }

// expand fills the project placeholder. Gerrit project names contain slashes
// and must be escaped as one path component, not converted into a path tree.
func (t gerritTarget) expand(endpoint string) (string, error) {
	if strings.Contains(endpoint, "{project}") {
		if t.project == "" {
			return "", fmt.Errorf("%w: gerrit could not tell which project to use; set the project in Git setup", ErrPullRequestSetup)
		}
		endpoint = strings.ReplaceAll(endpoint, "{project}", url.PathEscape(t.project))
	}
	return strings.TrimLeft(endpoint, "/"), nil
}

// gerritRemoteProject derives the full project path from a clone URL. When an
// HTTP remote contains the configured Gerrit context path, that prefix is not
// part of the project name.
func gerritRemoteProject(remoteURL, root string) string {
	remoteURL = strings.TrimSpace(remoteURL)
	if remoteURL == "" {
		return ""
	}
	project := strings.TrimSuffix(strings.Trim(remoteURLPath(remoteURL), "/"), ".git")
	parsedRemote, remoteErr := url.Parse(remoteURL)
	parsedRoot, rootErr := url.Parse(root)
	if remoteErr == nil && rootErr == nil && parsedRemote.Host != "" && parsedRoot.Host != "" &&
		strings.EqualFold(parsedRemote.Host, parsedRoot.Host) {
		basePath := strings.Trim(parsedRoot.Path, "/")
		remotePath := strings.Trim(parsedRemote.Path, "/")
		if basePath != "" && (remotePath == basePath || strings.HasPrefix(remotePath, basePath+"/")) {
			project = strings.TrimSuffix(strings.Trim(strings.TrimPrefix(remotePath, basePath), "/"), ".git")
		}
	}
	if remoteErr == nil && (parsedRemote.Scheme == "http" || parsedRemote.Scheme == "https") {
		// /a/ is Gerrit's authenticated HTTP clone prefix. SSH project names
		// beginning with a/ are real names and must not lose that directory.
		project = strings.TrimPrefix(project, "a/")
	}
	return strings.Trim(project, "/")
}

func resolveGerritTarget(env []string, remoteURLs []string) gerritTarget {
	target := gerritTarget{
		root:     strings.TrimRight(strings.TrimSpace(environmentValue(env, gerritURLVariable)), "/"),
		project:  strings.TrimSuffix(strings.Trim(strings.TrimSpace(environmentValue(env, gerritRepoVariable)), "/"), ".git"),
		username: strings.TrimSpace(environmentValue(env, gerritUsernameVariable)),
		token:    strings.TrimSpace(environmentValue(env, gerritTokenVariable)),
	}
	rootHost := ""
	if parsed, err := url.Parse(target.root); err == nil {
		rootHost = parsed.Hostname()
	}
	if target.project == "" {
		for _, remoteURL := range remoteURLs {
			remoteHost := remoteURLHost(remoteURL)
			if parsed, err := url.Parse(remoteURL); err == nil && parsed.Host != "" {
				remoteHost = parsed.Hostname()
			}
			if rootHost != "" && remoteHost != "" && !strings.EqualFold(rootHost, remoteHost) {
				continue
			}
			if project := gerritRemoteProject(remoteURL, target.root); project != "" {
				target.project = project
				break
			}
		}
	}
	return target
}

type gerritRequest struct {
	method, endpoint string
	body             []byte
	raw              bool
}

// gerritListedPaths are what the app replaces and deletes on a server: a
// change's commit message, and an edit of its own that was not published.
var gerritListedPaths = map[string]*regexp.Regexp{
	http.MethodPut:    regexp.MustCompile(`^changes/\d+/message$`),
	http.MethodDelete: regexp.MustCompile(`^changes/\d+/edit$`),
}

// parseGerritArguments accepts "api [--raw] ENDPOINT" reads and
// "api --method METHOD ENDPOINT --body JSON" writes. Raw responses are
// needed for Gerrit's base64 patch and file-content endpoints; all other
// responses have the XSSI prefix removed before they reach a JSON decoder.
func parseGerritArguments(arguments []string) (gerritRequest, error) {
	request := gerritRequest{method: http.MethodGet}
	if len(arguments) < 2 || arguments[0] != "api" {
		return request, errors.New("gerrit: only api requests are supported")
	}
	for i := 1; i < len(arguments); i++ {
		argument := arguments[i]
		if (argument == "--method" || argument == "--body") && i+1 < len(arguments) {
			i++
			if argument == "--method" {
				request.method = strings.ToUpper(arguments[i])
			} else {
				request.body = []byte(arguments[i])
			}
			continue
		}
		if argument == "--raw" && request.endpoint == "" && !request.raw {
			request.raw = true
			continue
		}
		if request.endpoint != "" || strings.HasPrefix(argument, "-") {
			return request, fmt.Errorf("gerrit: unexpected argument %q", argument)
		}
		request.endpoint = argument
	}
	if request.endpoint == "" {
		return request, errors.New("gerrit: an endpoint is required")
	}
	if strings.Contains(request.endpoint, "://") || strings.HasPrefix(request.endpoint, "//") || strings.Contains(request.endpoint, "#") {
		return request, errors.New("gerrit: endpoints are relative to the configured server")
	}
	if request.method != http.MethodGet && request.method != http.MethodPost {
		if paths := gerritListedPaths[request.method]; paths == nil || !paths.MatchString(request.endpoint) {
			return request, fmt.Errorf("gerrit: %s is not supported here", request.method)
		}
	}
	if request.body != nil && (request.method == http.MethodGet || !json.Valid(request.body)) {
		return request, errors.New("gerrit: a request body needs POST and valid JSON")
	}
	return request, nil
}

var gerritHTTPClient = &http.Client{Timeout: 60 * time.Second}

const gerritResponseLimit = 32 << 20

// stripGerritPrefix removes only Gerrit's exact magic prefix line. A missing
// prefix is tolerated for older servers and reverse proxies which strip it.
func stripGerritPrefix(data []byte) []byte {
	if len(data) >= 4 && string(data[:4]) == ")]}'" {
		data = data[4:]
		if len(data) > 0 && data[0] == '\r' {
			data = data[1:]
		}
		if len(data) > 0 && data[0] == '\n' {
			data = data[1:]
		}
	}
	return data
}

func validateGerritTarget(target gerritTarget) error {
	if target.root == "" {
		return fmt.Errorf("%w: enter the Gerrit server address in Git setup", ErrPullRequestSetup)
	}
	parsed, err := url.Parse(target.root)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("%w: enter a valid Gerrit HTTP(S) server address", ErrPullRequestSetup)
	}
	if strings.IndexFunc(target.username+target.token, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0 {
		return fmt.Errorf("%w: Gerrit credentials cannot contain control characters", ErrPullRequestSetup)
	}
	if (target.username == "") != (target.token == "") {
		return fmt.Errorf("%w: enter both the Gerrit username and access token, or leave both empty for anonymous access", ErrPullRequestSetup)
	}
	return nil
}

// runGerrit performs one request. Authentication uses /a/ after the
// configured context path, which is both Gerrit's routing rule and necessary
// to avoid accidentally sending credentials to a different URL root.
func runGerrit(ctx context.Context, target gerritTarget, arguments []string) (string, error) {
	request, err := parseGerritArguments(arguments)
	if err != nil {
		return "", err
	}
	if err := validateGerritTarget(target); err != nil {
		return "", err
	}
	endpoint, err := target.expand(request.endpoint)
	if err != nil {
		return "", err
	}
	root := target.root
	if target.authenticated() {
		root += "/a"
	}
	httpRequest, err := http.NewRequestWithContext(ctx, request.method, root+"/"+endpoint, bytes.NewReader(request.body))
	if err != nil {
		return "", fmt.Errorf("gerrit: %w", err)
	}
	httpRequest.Header.Set("User-Agent", "lazygitGo")
	if request.body != nil {
		httpRequest.Header.Set("Content-Type", "application/json")
	}
	if request.raw {
		httpRequest.Header.Set("Accept", "text/plain, application/octet-stream;q=0.9, */*;q=0.1")
	} else {
		httpRequest.Header.Set("Accept", "application/json")
	}
	if target.authenticated() {
		httpRequest.SetBasicAuth(target.username, target.token)
	}
	response, err := doHostingRequest(gerritHTTPClient, httpRequest)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		return "", fmt.Errorf("gerrit: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, gerritResponseLimit+1))
	if err != nil {
		return "", fmt.Errorf("gerrit: read response: %w", err)
	}
	if len(data) > gerritResponseLimit {
		return "", errors.New("gerrit: the response is too large")
	}
	if !request.raw {
		data = stripGerritPrefix(data)
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return string(data), nil
	}
	message := gerritErrorMessage(data)
	if message == "" {
		message = http.StatusText(response.StatusCode)
	}
	switch {
	case response.StatusCode == http.StatusUnauthorized:
		return string(data), fmt.Errorf("%w: gerrit: %s (HTTP %d). Check the Gerrit username and access token in Git setup", ErrPullRequestSetup, message, response.StatusCode)
	case response.StatusCode == http.StatusForbidden && !target.authenticated():
		return string(data), fmt.Errorf("%w: gerrit: %s (HTTP %d). Add Gerrit credentials in Git setup", ErrPullRequestSetup, message, response.StatusCode)
	case response.StatusCode == http.StatusNotFound && !target.authenticated():
		return string(data), fmt.Errorf("gerrit: %s (HTTP %d). If the change or project is private, add Gerrit credentials in Git setup", message, response.StatusCode)
	}
	return string(data), fmt.Errorf("gerrit: %s (HTTP %d)", message, response.StatusCode)
}

// looksLikeHTML tells an error page from a sentence, which may compare sizes.
func looksLikeHTML(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), "<") || strings.Contains(text, "</")
}

func gerritErrorMessage(data []byte) string {
	text := strings.TrimSpace(string(stripGerritPrefix(data)))
	var shape struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(stripGerritPrefix(data), &shape) == nil {
		if message := strings.TrimSpace(cmp.Or(shape.Message, shape.Error)); message != "" {
			text = message
		}
	}
	if text == "" || len(text) > 400 || looksLikeHTML(text) {
		return ""
	}
	return text
}

func (s *gitSession) gerritTarget() gerritTarget {
	s.hostingHintsMu.Lock()
	env := append([]string(nil), s.hostingEnv...)
	s.hostingHintsMu.Unlock()
	return resolveGerritTarget(env, s.bitbucketRemoteURLs())
}

// GerritTarget exposes the configured web root and project to the Gerrit
// adapter, which needs them to construct links absent from ChangeInfo.
func (s *gitSession) GerritTarget(ctx context.Context) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	target := s.gerritTarget()
	if err := validateGerritTarget(target); err != nil {
		return "", "", err
	}
	return target.root, target.project, nil
}

var gerritChangeIDPattern = regexp.MustCompile(`(?i)^\s*Change-Id:\s*(I[0-9a-f]{40})\s*$`)

// gerritHeadChangeID reads the Change-Id trailer from the final trailer block.
// It deliberately identifies only HEAD, not every change in a stacked branch.
func gerritHeadChangeID(message string) string {
	message = strings.ReplaceAll(message, "\r\n", "\n")
	lines := strings.Split(strings.TrimRightFunc(message, unicode.IsSpace), "\n")
	for index := len(lines) - 1; index >= 0 && strings.TrimSpace(lines[index]) != ""; index-- {
		if match := gerritChangeIDPattern.FindStringSubmatch(lines[index]); len(match) == 2 {
			return match[1]
		}
	}
	return ""
}

func (s *gitSession) openGerritPullRequest(ctx context.Context) (string, error) {
	message, err := s.cmd.New([]string{"git", "log", "-1", "--format=%B"}).RunWithOutput()
	if err != nil {
		return "", fmt.Errorf("gerrit: read HEAD commit message: %w", err)
	}
	changeID := gerritHeadChangeID(message)
	if changeID == "" {
		return "", fmt.Errorf("%w: the HEAD commit has no Gerrit Change-Id", ErrPullRequestMissing)
	}
	target := s.gerritTarget()
	if err := validateGerritTarget(target); err != nil {
		return "", err
	}
	if target.project == "" {
		return "", fmt.Errorf("%w: set the Gerrit project in Git setup", ErrPullRequestSetup)
	}
	query := url.Values{"n": {"1"}, "q": {"project:" + strconv.Quote(target.project) + " change:" + changeID + " status:open"}}
	output, err := s.runHosting(ctx, GerritTool, []string{"api", "changes/?" + query.Encode()})
	if err != nil {
		return "", err
	}
	var changes []struct {
		Project string `json:"project"`
		Number  int    `json:"_number"`
	}
	if err := json.Unmarshal([]byte(output), &changes); err != nil {
		return "", fmt.Errorf("gerrit: decode the HEAD change: %w", err)
	}
	if len(changes) == 0 {
		return "", fmt.Errorf("%w: no open Gerrit change has the HEAD Change-Id", ErrPullRequestMissing)
	}
	if len(changes) != 1 {
		return "", errors.New("more than one open Gerrit change has the HEAD Change-Id; choose it in the Pull Requests page")
	}
	project := changes[0].Project
	if project == "" {
		project = target.project
	}
	if changes[0].Number <= 0 {
		return "", errors.New("gerrit: the HEAD change has no valid number")
	}
	return strings.TrimRight(target.root, "/") + "/c/" + url.PathEscape(project) + "/+/" + fmt.Sprint(changes[0].Number), nil
}

func checkGerritAccess(ctx context.Context, env []string) (string, error) {
	target := resolveGerritTarget(env, nil)
	if target.authenticated() {
		output, err := runGerrit(ctx, target, []string{"api", "accounts/self"})
		if err != nil {
			return "", err
		}
		var account struct {
			AccountID int    `json:"_account_id"`
			Username  string `json:"username"`
			Name      string `json:"name"`
		}
		if json.Unmarshal([]byte(output), &account) != nil {
			return "", errors.New("gerrit: unexpected response from the server")
		}
		if account.Username != "" {
			return account.Username, nil
		}
		if account.Name != "" {
			return account.Name, nil
		}
		if account.AccountID != 0 {
			return target.username, nil
		}
		return "", errors.New("gerrit: the server did not identify the account")
	}
	output, err := runGerrit(ctx, target, []string{"api", "config/server/version"})
	if err != nil {
		return "", err
	}
	var version string
	if json.Unmarshal([]byte(output), &version) != nil || strings.TrimSpace(version) == "" {
		return "", errors.New("gerrit: unexpected response from the server")
	}
	return "anonymous", nil
}
