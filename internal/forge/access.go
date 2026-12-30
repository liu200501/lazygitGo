package forge

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// What to tell someone whose credentials were refused. The values are English
// UI text, so the app translates them.
const (
	HintSignInRejected    = "The sign-in was rejected. Update the token in Git setup or sign in again."
	HintGitHubNoAccess    = "Your GitHub token is not allowed to do this. It needs write access to pull requests and contents."
	HintGitLabNoAccess    = "Your GitLab token is not allowed to do this. It needs the api scope and enough access to the project."
	HintGiteaNoAccess     = "Your access token is not allowed to do this. It needs the write:repository and write:issue scopes, and access to the repository."
	HintGerritNoAccess    = "Your Gerrit account is not allowed to do this here. Ask a project owner for the permission."
	HintBitbucketNoAccess = "Your Bitbucket token is not allowed to do this. It needs write access to pull requests, and to the repository to merge."
	HintRerunNoAccess     = "Your account or token is not allowed to run these checks again. It needs write access to the repository and its CI."
	HintNoRepositories    = "Your account or token is not allowed to list or create repositories here. The token needs repo access on GitHub, api on GitLab, or write:user and write:repository on Gitea."
	HintNoReading         = "Your account or token is not allowed to read this. It needs read access to the repository, its requests and its issues."
	// HintGitHubHidden goes with a 404 for a change of something that was read.
	HintGitHubHidden = "GitHub says that this does not exist. It also says so where your account or token is not allowed to change it."
	HintSingleSignOn = "This organization asks for single sign-on. Authorize your token for it on GitHub, in your account's settings for tokens."
	HintNotVisible   = "The server does not show this repository to your account. Check the project and the token in Git setup."

	HintGitHubReadOnly  = "This token can only read. Give it the repo scope to comment, approve or merge."
	HintGitLabReadOnly  = "This token can only read. Give it the api scope to comment, approve or merge."
	HintGiteaReadOnly   = "This token can only read. Give it the write:repository and write:issue scopes to comment, approve or merge."
	HintGiteaNoIssues   = "This token cannot write comments or issues. Give it the write:issue scope."
	HintAnonymousAccess = "Add an access token in Git setup to comment, approve or merge."
)

// What to do about a server that did not answer, or not as expected.
const (
	HintUnreachable = "The server did not answer. Check its address in Git setup, and your network or VPN."
	// The two for a repository on another machine whose server is asked from there.
	HintNoForwarding = "The SSH server does not allow forwarding, so the server cannot be reached from there with the configuration saved here. Choose another way in Git setup."
	// HintNotFromHere takes HintUnreachable's place where the server was asked from
	// this computer for a repository on another machine.
	HintNotFromHere   = "This computer did not reach the server. If the repository's machine can, choose to connect from there under Git hosting in Git setup."
	HintNotFromThere  = "The repository's machine did not reach the server. Check the address in Git setup and that machine's network, or connect from this computer."
	HintCertificate   = "This computer does not trust the server's certificate. Add the authority that issued it to the system's trusted certificates, or check the server's address."
	HintPlainHTTP     = "The server speaks HTTP, not HTTPS. Enter its address with http:// in Git setup."
	HintNotAnAPI      = "The server answered with a web page, not with data. Check its address in Git setup; a proxy or a sign-in page may stand in between."
	HintRateLimit     = "The server has had too many requests from this account or network. Wait a few minutes, then try again."
	HintPendingReview = "You have begun a review of this request on GitHub's own page. Send or discard it there first: GitHub takes one at a time."
)

// Notice is a failure told in words of the app's own, as English UI text that
// it translates.
type Notice string

func (n Notice) Error() string { return string(n) }

// AccessError is a failure whose remedy is known: the credentials, a
// permission, the server's address or its state. Hint says what to do; Err
// keeps the server's own words.
type AccessError struct {
	Hint string
	Err  error
}

func (e *AccessError) Error() string { return e.Hint + " " + e.Err.Error() }
func (e *AccessError) Unwrap() error { return e.Err }

var (
	rejectedPattern  = regexp.MustCompile(`http 401|401 unauthorized|bad credentials`)
	notFoundPattern  = regexp.MustCompile(`http 404|404 not found`)
	forbiddenPattern = regexp.MustCompile(`http 403|403 forbidden|insufficient_scope|resource not accessible|required scope|not have the required scopes|not allowed to merge`)
)

// remedies are failures the server, gh, glab or the network has words of its
// own for. The first that fits is used; the texts are in lower case.
var remedies = []struct {
	words *regexp.Regexp
	hint  string
}{
	{regexp.MustCompile(`forwarding is not allowed by the ssh server`), HintNoForwarding},
	{regexp.MustCompile(`not reached from the workspace's machine`), HintNotFromThere},
	{regexp.MustCompile(`rate limit|http 429|too many requests|429 retry later`), HintRateLimit},
	{regexp.MustCompile(`one pending review per pull request`), HintPendingReview},
	{regexp.MustCompile(`token is required|authentication required`), HintAnonymousAccess},
	{regexp.MustCompile(`saml enforcement|organization saml|single sign-on`), HintSingleSignOn},
	{regexp.MustCompile(`repository was archived|repo is archived|repository [^ ]* is archived|> is archived`), ReadOnlyArchived},
	{regexp.MustCompile(`because (the )?(issue|conversation) is locked|comment on a locked issue`), BlockedLocked},
	{regexp.MustCompile(`could not resolve to a repository|404 project not found`), HintNotVisible},
	{regexp.MustCompile(`x509:|certificate signed by unknown authority|failed to verify certificate|certificate is not trusted|unable to get local issuer`), HintCertificate},
	{regexp.MustCompile(`does not look like a tls handshake|http response to https client|wrong version number`), HintPlainHTTP},
	{regexp.MustCompile(`error connecting to|no such host|dial tcp|connection refused|connection reset|i/o timeout|network is unreachable|no route to host|client\.timeout|tls handshake timeout|unexpected eof`), HintUnreachable},
	{regexp.MustCompile(`invalid character '<' looking for`), HintNotAnAPI},
}

func credentialsRejected(err error) bool {
	return err != nil && rejectedPattern.MatchString(strings.ToLower(err.Error()))
}

func accessForbidden(err error) bool {
	if err == nil {
		return false
	}
	// A rate limit also answers 403, and no permission would help it.
	text := strings.ToLower(err.Error())
	return forbiddenPattern.MatchString(text) && !strings.Contains(text, "rate limit")
}

// Explain adds what to do to a failed reading, where its words say what is
// wrong. Any other failure stays as it is.
func Explain(err error) error {
	return explain(err, HintNoReading, "")
}

// ExplainList is Explain for the lists of a repository: what a server does not
// find then is the repository itself.
func ExplainList(err error) error {
	return explain(err, HintNoReading, HintNotVisible)
}

// explain is Explain with the hints for what is not allowed and for what is not
// there; without one, such a failure stays as it is.
func explain(err error, forbidden, missing string) error {
	var known *AccessError
	var notice Notice
	if err == nil || errors.As(err, &known) || errors.As(err, &notice) {
		return err
	}
	text := strings.ToLower(err.Error())
	for _, remedy := range remedies {
		if remedy.words.MatchString(text) {
			return &AccessError{remedy.hint, err}
		}
	}
	switch {
	case credentialsRejected(err):
		return &AccessError{HintSignInRejected, err}
	case accessForbidden(err) && forbidden != "":
		return &AccessError{forbidden, err}
	case missing != "" && notFoundPattern.MatchString(text):
		return &AccessError{missing, err}
	}
	return err
}

var noAccessHints = map[Provider]string{GitHub: HintGitHubNoAccess, GitLab: HintGitLabNoAccess, Gitea: HintGiteaNoAccess,
	Gerrit: HintGerritNoAccess, Bitbucket: HintBitbucketNoAccess}

// explainAccess adds what to do to a refused write.
func explainAccess(provider Provider, err error) error {
	explained := explain(err, noAccessHints[provider], "")
	if known := (*AccessError)(nil); provider == GitHub && err != nil && !errors.As(explained, &known) && strings.Contains(err.Error(), "(HTTP 404)") {
		return &AccessError{HintGitHubHidden, err}
	}
	return explained
}

// explainWrite is explainAccess for a change that was just refused. GitLab
// answers a merge or an approval by someone whose role is too low as if they
// were not signed in; whether they are is asked.
func (c *cliClient) explainWrite(ctx context.Context, provider Provider, err error) error {
	var known *AccessError
	if provider == GitLab && credentialsRejected(err) && !errors.As(err, &known) {
		if _, asked := c.quiet(ctx, "glab", "api", "user"); asked == nil {
			return &AccessError{HintGitLabNoAccess, err}
		}
	}
	return explainAccess(provider, err)
}
