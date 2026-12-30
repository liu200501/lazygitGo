package gitmachine

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshkeys"
)

// Outcome is how a check of pushing ended.
type Outcome int

const (
	// CanPush: the server takes a push from there.
	CanPush Outcome = iota
	// CanRead: the server answers; there is no commit yet to try a push with.
	CanRead
	// NoRemote: the repository has no remote to push to.
	NoRemote
	// UnknownHost: the machine has never talked to the server.
	UnknownHost
	// ChangedHost: the server is not the one the machine knows by that name.
	ChangedHost
	// NoKey: the machine has no SSH key to offer.
	NoKey
	// KeyRefused: the server knows none of the keys.
	KeyRefused
	// KeyLocked: the key has a passphrase and no agent holds it.
	KeyLocked
	// KeyExposed: ssh does not touch a key that others can read.
	KeyExposed
	// NoSSH: the machine has no ssh program.
	NoSSH
	// NoCredentials: the server wants a sign-in, and Git there has none.
	NoCredentials
	// CredentialsRefused: the server did not take the sign-in Git has there.
	CredentialsRefused
	// NoAccess: signed in, but not allowed to push.
	NoAccess
	// NotFound: no such repository, or none this account may see.
	NotFound
	// Unreachable: no answer.
	Unreachable
	// Certificate: the machine does not trust the server's certificate.
	Certificate
	// Untrusted: Git refuses the folder, which another user owns.
	Untrusted
	// Failed: anything else, in Git's words.
	Failed
)

// Push is what a check of pushing found.
type Push struct {
	Outcome Outcome
	// Remote and URL are where it tried, and Remotes all there are.
	Remote, URL string
	Remotes     []string
	// Host is the server, and User the account name of an SSH address.
	Host, Port, User string
	SSH              bool
	// Fingerprint is the server's key, when ssh showed it.
	Fingerprint string
	Detail      string
}

// The remote is chosen as git push chooses it. A dry run signs in and asks for
// the right to push, and sends nothing; hooks do not run.
const pushScript = `LC_ALL=C GIT_TERMINAL_PROMPT=0 GCM_INTERACTIVE=never SSH_ASKPASS= GIT_ASKPASS= DISPLAY=
export LC_ALL GIT_TERMINAL_PROMPT GCM_INTERACTIVE SSH_ASKPASS GIT_ASKPASS DISPLAY
exec </dev/null
remotes=$(git remote) || exit $?
printf '%s\n' "$remotes" | while IFS= read -r one; do [ -n "$one" ] && printf 'remote=%s\n' "$one"; done
remote=$1
branch=$(git symbolic-ref --quiet --short HEAD)
[ -n "$remote" ] || remote=$(git config --get "branch.$branch.pushRemote")
[ -n "$remote" ] || remote=$(git config --get remote.pushDefault)
[ -n "$remote" ] || remote=$(git config --get "branch.$branch.remote")
if [ -z "$remote" ] || [ "$remote" = . ]; then
	remote=$(printf '%s\n' "$remotes" | grep -x origin || printf '%s\n' "$remotes" | head -n 1)
fi
[ -n "$remote" ] || exit 0
printf 'chosen=%s\nurl=%s\n' "$remote" "$(git remote get-url --push "$remote" 2>/dev/null || printf '%s' "$remote")"
if [ -z "$GIT_SSH" ]; then
	[ -n "$GIT_SSH_COMMAND" ] || GIT_SSH_COMMAND=$(git config --get core.sshCommand)
	[ -n "$GIT_SSH_COMMAND" ] || GIT_SSH_COMMAND=ssh
	case ${GIT_SSH_COMMAND%% *} in
	ssh | */ssh) GIT_SSH_COMMAND="$GIT_SSH_COMMAND -v -o BatchMode=yes -o ConnectTimeout=12"; export GIT_SSH_COMMAND ;;
	esac
fi
if git rev-parse --quiet --verify 'HEAD^{commit}' >/dev/null 2>&1; then
	echo tried=push
	git -c http.lowSpeedLimit=1 -c http.lowSpeedTime=20 push --dry-run --no-verify --no-signed --no-follow-tags --recurse-submodules=no "$remote" HEAD:refs/heads/lazygitgo-push-check
else
	echo tried=read
	git -c http.lowSpeedLimit=1 -c http.lowSpeedTime=20 ls-remote "$remote" HEAD
fi`

// CheckPush finds out whether the repository at root can push to remote, or to
// the one Git would choose when it is empty. It changes nothing on either side.
func CheckPush(ctx context.Context, run Runner, root, remote string) (Push, error) {
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	stdout, stderr, code, err := run(ctx, root, "sh", "-c", pushScript, "sh", remote)
	if err != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Push{}, err
	}
	return readPush(stdout, stderr, code, ctx.Err() != nil), nil
}

var signingKeys = regexp.MustCompile(`(?m)^debug1: (?:Offering public key|Server accepts key): `)

func readPush(stdout, stderr string, code int, late bool) Push {
	var push Push
	var tried string
	for line := range strings.Lines(stdout) {
		switch key, value, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "="); key {
		case "remote":
			push.Remotes = append(push.Remotes, value)
		case "chosen":
			push.Remote = value
		case "url":
			push.Host, push.Port, push.User, push.SSH = address(value)
			push.URL = repository.RedactSecrets(value)
		case "tried":
			tried = value
		}
	}
	output := strings.ReplaceAll(stderr, "\r\n", "\n")
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(output, part) })
	}
	log := sshkeys.ReadLog(output, errors.New("not yet"))
	push.Fingerprint = log.Fingerprint
	push.Detail = lastLines(output, 3)
	push.Outcome = func() Outcome {
		switch {
		case late:
			return Unreachable
		case code == 0 && tried == "push":
			return CanPush
		case code == 0 && tried == "read":
			return CanRead
		case code == 0 && push.Remote == "":
			return NoRemote
		case has("dubious ownership", "unsafe repository"):
			return Untrusted
		case has("cannot run ssh", "ssh: not found", "ssh: command not found"):
			return NoSSH
		// The words of the service come before those of ssh, which signed in.
		case has("epository not found", "does not appear to be a git repository", "could not be found", "' not found", "returned error: 404", "Push to create is not enabled"):
			return NotFound
		case has("denied to ", "returned error: 403", "not allowed to push", "not authorized to write", "read-only", "read only", "insufficient permission", "marked as read"):
			return NoAccess
		case has("could not read Username", "could not read Password", "terminal prompts disabled"):
			return NoCredentials
		case has("Authentication failed for", "returned error: 401"):
			return CredentialsRefused
		case has("SSL certificate problem", "server certificate verification failed", "certificate verify failed"):
			return Certificate
		case has("Could not resolve host", "Failed to connect to", "Couldn't connect to server", "Connection timed out", "Operation too slow", "Operation timed out"):
			return Unreachable
		}
		switch log.Outcome {
		case sshkeys.UnknownHost:
			return UnknownHost
		case sshkeys.ChangedHost:
			return ChangedHost
		case sshkeys.Exposed:
			return KeyExposed
		case sshkeys.Locked:
			return KeyLocked
		case sshkeys.Unreachable:
			return Unreachable
		case sshkeys.Refused:
			// Only the log says whether there was a key; without it, one is assumed.
			if strings.Contains(output, "debug1: ") && !signingKeys.MatchString(output) {
				return NoKey
			}
			return KeyRefused
		}
		return Failed
	}()
	if push.Outcome == CanPush || push.Outcome == CanRead {
		push.Detail = ""
	}
	return push
}

// Certain says that a dry run settles the right to push. Gitea and Forgejo let
// everybody who can read begin a push, for their pull requests without a branch,
// and turn it down only when something arrives. A server of one's own may be one.
func (p Push) Certain() bool {
	switch p.Host {
	case "", "github.com", "ssh.github.com", "gitlab.com", "altssh.gitlab.com", "bitbucket.org", "altssh.bitbucket.org":
		return true
	}
	return false
}

var scpLike = regexp.MustCompile(`^(?:([^@/:\s]+)@)?(\[[^\]]+\]|[^/:\s]{2,}):`)

// address is the server of a remote's address; it is empty for a folder.
func address(remote string) (host, port, user string, ssh bool) {
	if strings.Contains(remote, "://") {
		parsed, err := url.Parse(remote)
		if err != nil {
			return "", "", "", false
		}
		ssh = parsed.Scheme == "ssh" || parsed.Scheme == "git+ssh" || parsed.Scheme == "ssh+git"
		if ssh && parsed.User != nil {
			user = parsed.User.Username()
		}
		return parsed.Hostname(), parsed.Port(), user, ssh
	}
	if match := scpLike.FindStringSubmatch(remote); match != nil {
		return match[2], "", match[1], true
	}
	return "", "", "", false
}

// SignInCommand is the line that connects to the server by hand, to see its
// fingerprint and accept it. It is empty where the address is not fit for a shell.
func (p Push) SignInCommand() string {
	if !p.SSH || !sshkeys.ValidHost(p.Host) || p.User != "" && !account.MatchString(p.User) {
		return ""
	}
	line := "ssh -T "
	if p.Port != "" {
		line += "-p " + p.Port + " "
	}
	if p.User != "" {
		line += p.User + "@"
	}
	return line + p.Host
}

var account = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
