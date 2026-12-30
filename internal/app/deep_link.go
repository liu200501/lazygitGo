package app

import (
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// lazygitgo:// links let a web page open a repository or a pull request here:
//
//	lazygitgo://open?repo=<https or ssh remote URL>
//	    with at most one of &branch=<name>, &commit=<hash>, &pr=<number>, &issue=<number>
//	lazygitgo://open?path=<absolute folder on this computer>
//	lazygitgo://clone?url=<https or ssh remote URL>
//
// Values are query-escaped. Any page can send one, so a link is untrusted: it
// is read strictly here, and it only navigates. A repository that is not on this
// computer fills in the clone form, and a folder the app has not opened before is
// asked about first; nothing is cloned, checked out or connected to by a link.
// deep_link_open.go finds the repository and deep_link_target.go goes to what
// the link names in it.

// deepLinkScheme is also in urlSchemes in mygo.json, which registers it with
// the system.
const deepLinkScheme = "lazygitgo"

const (
	maxDeepLink       = 4096
	maxDeepLinkRemote = 1024
	maxDeepLinkPath   = 1024
	maxDeepLinkBranch = 255
)

// deepLink is a link that was read. One of path and repo is set; at most one of
// branch, commit, pr and issue is, and only with repo.
type deepLink struct {
	clone          bool
	repo, path     string
	branch, commit string
	pr, issue      int
}

func (l deepLink) hasTarget() bool {
	return l.branch != "" || l.commit != "" || l.pr > 0 || l.issue > 0
}

// Why a link is refused, as UI text.
const (
	deepLinkTooLong    = "The link is too long."
	deepLinkMalformed  = "The link is not one that lazygitGo understands."
	deepLinkBadRemote  = "The link does not name a repository by an HTTPS or SSH address without credentials."
	deepLinkBadPath    = "The link does not name a folder on this computer by its full path."
	deepLinkBadTarget  = "The link names a branch, commit, pull request or issue in a way that is not valid."
	deepLinkOnlyOnePer = "The link asks for more than one thing."
)

// isDeepLink reports whether a command line argument is a link, however
// malformed, so that it is never taken for a path. MyGo hands it to OnOpenURL.
func isDeepLink(arg string) bool {
	scheme, _, ok := strings.Cut(strings.TrimSpace(arg), ":")
	return ok && strings.EqualFold(scheme, deepLinkScheme)
}

// readDeepLink reads a link, or says why it is refused.
func readDeepLink(raw string) (link deepLink, problem string) {
	if len(raw) > maxDeepLink {
		return deepLink{}, deepLinkTooLong
	}
	u, err := url.Parse(raw)
	if err != nil || !plainLinkText(raw) || !strings.EqualFold(u.Scheme, deepLinkScheme) || u.Opaque != "" || u.User != nil ||
		u.Port() != "" || u.Path != "" && u.Path != "/" || strings.Contains(raw, "#") {
		return deepLink{}, deepLinkMalformed
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return deepLink{}, deepLinkMalformed
	}
	allowed := map[string][]string{"open": {"repo", "path", "branch", "commit", "pr", "issue"}, "clone": {"url"}}[strings.ToLower(u.Host)]
	values := map[string]string{}
	for _, key := range allowed {
		if given, ok := query[key]; ok {
			if len(given) != 1 || given[0] == "" || !plainLinkText(given[0]) {
				return deepLink{}, deepLinkMalformed
			}
			values[key] = given[0]
			delete(query, key)
		}
	}
	// What is left is unknown. An unknown action allows nothing at all.
	if len(query) > 0 || len(values) == 0 {
		return deepLink{}, deepLinkMalformed
	}

	if path, ok := values["path"]; ok {
		if len(values) > 1 {
			return deepLink{}, deepLinkOnlyOnePer
		}
		if path, ok = deepLinkPath(path, runtime.GOOS); !ok {
			return deepLink{}, deepLinkBadPath
		}
		return deepLink{path: path}, ""
	}
	link.repo = values["repo"]
	if address, ok := values["url"]; ok {
		link.clone, link.repo = true, address
	}
	if !validDeepLinkRemote(link.repo) {
		return deepLink{}, deepLinkBadRemote
	}
	if !link.clone && len(values) > 2 {
		return deepLink{}, deepLinkOnlyOnePer
	}
	valid := true
	for key, value := range values {
		switch key {
		case "branch":
			link.branch, valid = value, validDeepLinkBranch(value)
		case "commit":
			link.commit, valid = strings.ToLower(value), deepLinkCommit.MatchString(value)
		case "pr":
			link.pr, valid = deepLinkNumber(value)
		case "issue":
			link.issue, valid = deepLinkNumber(value)
		}
		if !valid {
			return deepLink{}, deepLinkBadTarget
		}
	}
	return link, ""
}

// plainLinkText refuses what could break a line or make the text a question
// shows read as something else: control characters and the invisible ones that
// turn the direction of the writing around.
func plainLinkText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) || r == utf8.RuneError
	})
}

var (
	deepLinkCommit = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	deepLinkDigits = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
	deepLinkHost   = regexp.MustCompile(`^(?:[A-Za-z0-9_][A-Za-z0-9._-]*|[0-9A-Fa-f.]*:[0-9A-Fa-f:.]*)$`)
	deepLinkUser   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	windowsFolder  = regexp.MustCompile(`^[A-Za-z]:[\\/][^:]*$`)
)

func deepLinkNumber(text string) (int, bool) {
	if !deepLinkDigits.MatchString(text) {
		return 0, false
	}
	number, err := strconv.Atoi(text)
	return number, err == nil
}

// validDeepLinkBranch follows what Git allows in a branch's name.
func validDeepLinkBranch(name string) bool {
	return len(name) <= maxDeepLinkBranch && !strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "/") &&
		!strings.HasSuffix(name, "/") && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, ".lock") &&
		!strings.ContainsAny(name, " ~^:?*[\\") && !strings.Contains(name, "..") && !strings.Contains(name, "//") && !strings.Contains(name, "@{")
}

// deepLinkPath is a full path of the system the app runs on. A share is
// refused before anything looks at it: on Windows only asking whether
// \\server\share exists signs in to that server.
func deepLinkPath(path, goos string) (string, bool) {
	if len(path) > maxDeepLinkPath {
		return "", false
	}
	if goos == "windows" {
		if !windowsFolder.MatchString(path) || onNetworkDrive(path) {
			return "", false
		}
	} else if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return "", false
	}
	return filepath.Clean(path), true
}

// validDeepLinkRemote accepts https://, ssh:// and git@host:path, and nothing
// that Git could take for an option or for a helper to run, such as ext::.
func validDeepLinkRemote(address string) bool {
	if len(address) > maxDeepLinkRemote || strings.HasPrefix(address, "-") || strings.ContainsAny(address, `\?#`) ||
		strings.ContainsFunc(address, unicode.IsSpace) || repository.ValidateCloneURL(address) != nil {
		return false
	}
	remote, ok := remoteIdentity(address)
	if !ok || !deepLinkHost.MatchString(remote.host) || strings.HasPrefix(remote.path, "-") || !plainLinkText(remote.path) {
		return false
	}
	if remote.user != "" && !deepLinkUser.MatchString(remote.user) {
		return false
	}
	// user:password@host/path reads as the host "user" in Git's short form, and
	// ext::command as the host "ext".
	return strings.Contains(address, "://") || !strings.Contains(remote.path, "@") && !strings.Contains(address, "::")
}

// --- telling repositories apart ---

// remoteID is what the addresses of one repository share, whichever way they
// reach it.
type remoteID struct {
	host, path string
	// port is a web server's own, "" for the usual one and for SSH, whose port
	// says nothing of the web server's.
	port string
	user string
}

// Hosts that serve SSH under a name of its own.
var sshHostNames = map[string]string{
	"ssh.github.com": "github.com", "altssh.gitlab.com": "gitlab.com", "altssh.bitbucket.org": "bitbucket.org",
}

func remoteIdentity(address string) (remoteID, bool) {
	address = strings.TrimSpace(address)
	var id remoteID
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil {
			return remoteID{}, false
		}
		scheme := strings.ToLower(u.Scheme)
		switch scheme {
		case "http", "https":
			if port := u.Port(); port != "" && port != map[string]string{"http": "80", "https": "443"}[scheme] {
				id.port = port
			}
		case "ssh", "git", "git+ssh", "ssh+git":
		default:
			return remoteID{}, false
		}
		id.user, id.host, id.path = u.User.Username(), u.Hostname(), u.Path
	} else {
		host, path, ok := strings.Cut(address, ":")
		// One letter is a Windows drive, and a slash comes first in a folder.
		if !ok || strings.ContainsAny(host, `/\`) {
			return remoteID{}, false
		}
		if at := strings.LastIndex(host, "@"); at >= 0 {
			id.user, host = host[:at], host[at+1:]
		}
		if len(host) < 2 {
			return remoteID{}, false
		}
		id.host, id.path = host, path
	}
	id.host = strings.ToLower(id.host)
	if web := sshHostNames[id.host]; web != "" {
		id.host = web
	}
	id.path = strings.Trim(strings.TrimSuffix(strings.Trim(id.path, "/"), ".git"), "/")
	return id, id.host != "" && id.path != ""
}

// matches reports whether two addresses name one repository. exact is false
// where only the case of the path differs, which most servers ignore.
func (r remoteID) matches(other remoteID) (same, exact bool) {
	same = r.host == other.host && (r.port == "" || other.port == "" || r.port == other.port) && strings.EqualFold(r.path, other.path)
	return same, same && r.path == other.path
}

// --- making links ---

// newDeepLink is the link to one thing of a repository, or "" where the address
// is not one a link may hold.
func newDeepLink(repo, key, value string) string {
	link := deepLinkScheme + "://open?repo=" + url.QueryEscape(repo) + "&" + key + "=" + url.QueryEscape(value)
	if _, problem := readDeepLink(link); problem != "" {
		return ""
	}
	return link
}

// shareableRemote is a remote's address as someone else can use it: without
// credentials, and without the name of the user's own account.
func shareableRemote(address string) string {
	address = strings.TrimSpace(address)
	id, ok := remoteIdentity(address)
	if !ok {
		return ""
	}
	if u, err := url.Parse(address); err == nil && strings.Contains(address, "://") {
		if u.User = nil; id.user == "git" && !strings.HasPrefix(strings.ToLower(u.Scheme), "http") {
			u.User = url.User("git")
		}
		u.RawQuery, u.ForceQuery, u.Fragment = "", false, ""
		address = u.String()
	} else if at := strings.Index(address, "@"); at >= 0 && at < strings.Index(address, ":") && id.user != "git" {
		address = address[at+1:]
	}
	if !validDeepLinkRemote(address) {
		return ""
	}
	return address
}

// linkRemote is the address a link names a remote by. A host without a dot is
// a nickname from this computer's SSH configuration, so the web address stands
// in for it where there is one.
func (a *app) linkRemote(remote repository.Remote) string {
	for _, address := range remote.URLs {
		shared := shareableRemote(address)
		if shared == "" {
			continue
		}
		if id, _ := remoteIdentity(shared); !strings.Contains(id.host, ".") {
			web := shareableRemote(a.remoteWebAddress(remote))
			if id, ok := remoteIdentity(web); ok && strings.Contains(id.host, ".") {
				return web
			}
		}
		return shared
	}
	return ""
}

// copyDeepLinkItem adds the entry that copies a link, where there is one.
func (a *app) copyDeepLinkItem(m *ui.Menu, services uiServices, link string) {
	if link != "" {
		m.Item(tr("Copy lazygitGo link")).OnClick(handler(func() { a.notifyCopied(services, "lazygitGo link", link) }))
	}
}

func (a *app) linkRemoteNamed(name string) string {
	for _, remote := range a.snapshot.Remotes {
		if remote.Name == name {
			return a.linkRemote(remote)
		}
	}
	return ""
}

func (a *app) branchDeepLink(remote, branch string) string {
	return newDeepLink(a.linkRemoteNamed(remote), "branch", branch)
}

// commitDeepLink names the repository by origin where that can be shared.
func (a *app) commitDeepLink(commit repository.Commit) string {
	if link := newDeepLink(a.linkRemoteNamed("origin"), "commit", commit.Hash); link != "" {
		return link
	}
	for _, remote := range a.snapshot.Remotes {
		if link := newDeepLink(a.linkRemote(remote), "commit", commit.Hash); link != "" {
			return link
		}
	}
	return ""
}

// requestDeepLink names the project the request is in, which with a fork need
// not be one of the remotes.
func (a *app) requestDeepLink(item forge.ChangeRequest) string {
	number := strconv.Itoa(item.Number)
	if project, ok := remoteIdentity(forge.RequestProjectURL(item.URL)); ok {
		for _, remote := range a.snapshot.Remotes {
			for _, address := range append([]string{a.remoteWebAddress(remote)}, remote.URLs...) {
				if id, ok := remoteIdentity(address); ok {
					if same, _ := id.matches(project); same {
						return newDeepLink(a.linkRemote(remote), "pr", number)
					}
				}
			}
		}
		// The web address of a Bitbucket server is not one to clone from.
		if link := newDeepLink(forge.RequestProjectURL(item.URL), "pr", number); link != "" && item.Provider != forge.Bitbucket {
			return link
		}
	}
	return newDeepLink(a.linkRemoteNamed(a.requestRemote(item)), "pr", number)
}
