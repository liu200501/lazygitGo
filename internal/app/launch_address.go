package app

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	"github.com/egoist/mygo/ui"
)

// typedAddress is what a user wrote on Home or the command line. One of path,
// ssh and problem is set.
type typedAddress struct {
	path    string
	ssh     *sshAddress
	problem string
}

// sshAddress is a machine as ssh:// names it. An empty user or root was left
// out; the root may start with ~.
type sshAddress struct {
	user, host string
	port       int
	root       string
}

const (
	addressUnknown     = "Open a folder, or an address that starts with ssh://, docker://, podman:// or wsl://. To copy a repository from a URL, use Clone repository."
	addressContainer   = "Write a container's folder as docker://container/path or podman://container/path."
	addressWSL         = "Write a WSL folder as wsl://distribution/path."
	addressWSLWindows  = "WSL folders open only on Windows."
	addressSSH         = "Write an SSH folder as ssh://user@host/path, or ssh://user@host:port/path."
	addressSSHPassword = "Leave the password out of the address. You can enter it when you connect."
)

// readAddress tells what text names. Anything without a scheme is a local
// folder, with ~ for the home folder.
func readAddress(text string) typedAddress {
	text = strings.TrimSpace(text)
	scheme, rest, ok := strings.Cut(text, "://")
	if !ok {
		return typedAddress{path: expandHome(text)}
	}
	scheme = strings.ToLower(scheme)
	text = scheme + "://" + rest
	switch scheme {
	case "ssh":
		if address, ok := canonicalRemoteReference(text); ok {
			return typedAddress{path: address}
		}
		return readSSHAddress(text)
	case "docker", "podman", "wsl":
		if address, ok := launchAddress(text); ok {
			return typedAddress{path: address}
		}
		if scheme != "wsl" {
			return typedAddress{problem: addressContainer}
		}
		if runtime.GOOS != "windows" {
			return typedAddress{problem: addressWSLWindows}
		}
		return typedAddress{problem: addressWSL}
	}
	return typedAddress{problem: addressUnknown}
}

func readSSHAddress(text string) typedAddress {
	u, err := url.Parse(text)
	if err != nil || u.Hostname() == "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(text, "#") {
		return typedAddress{problem: addressSSH}
	}
	if _, secret := u.User.Password(); secret {
		return typedAddress{problem: addressSSHPassword}
	}
	address := &sshAddress{user: u.User.Username(), host: u.Hostname(), port: sshworkspace.DefaultPort, root: u.Path}
	if u.Port() != "" {
		if address.port, err = strconv.Atoi(u.Port()); err != nil || address.port < 1 || address.port > 65535 {
			return typedAddress{problem: addressSSH}
		}
	}
	// As Git writes it, ssh://host/~/project is in the home folder.
	if home, ok := strings.CutPrefix(address.root, "/~"); ok && (home == "" || home[0] == '/') {
		address.root = "~" + home
	} else if address.root != "" {
		address.root = path.Clean(address.root)
	}
	if address.root == "/" {
		address.root = ""
	}
	return typedAddress{ssh: address}
}

func expandHome(name string) string {
	rest, ok := strings.CutPrefix(name, "~")
	if !ok || rest != "" && !os.IsPathSeparator(rest[0]) {
		return name
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return name
	}
	return filepath.Join(home, rest)
}

// profile finds the saved profile for the machine. Without a user in the
// address, the first one for its host and port will do.
func (s sshAddress) profile(profiles []sshworkspace.Profile) (sshworkspace.Profile, bool) {
	for _, profile := range profiles {
		port := profile.Port
		if port == 0 {
			port = sshworkspace.DefaultPort
		}
		if port == s.port && strings.EqualFold(strings.Trim(profile.Host, "[]"), s.host) && (s.user == "" || s.user == profile.Username) {
			return profile, true
		}
	}
	return sshworkspace.Profile{}, false
}

// resolveAddress is readAddress with the saved SSH profiles: an address of one
// becomes its workspace's, and ssh is left only for what needs the SSH dialog.
func resolveAddress(text string, profiles []sshworkspace.Profile) typedAddress {
	address := readAddress(text)
	if location, err := workspace.Parse(address.path); err == nil && location.IsRemote() {
		if _, ok := sshworkspace.ContainerProfileFromID(location.ProfileID); ok {
			return address
		}
		if slices.ContainsFunc(profiles, func(p sshworkspace.Profile) bool { return p.ID == location.ProfileID }) {
			return address
		}
		// Not a profile's ID, so it is the host itself.
		address = readSSHAddress(address.path)
	}
	if address.ssh != nil && path.IsAbs(address.ssh.root) {
		if profile, ok := address.ssh.profile(profiles); ok {
			return typedAddress{path: (workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: address.ssh.root}).String()}
		}
	}
	return address
}

// gitAddress is the address of a repository to clone, when text is one: a web
// address, git@host:path, or an ssh:// one that is a repository by its name or
// its host, as others are folders to work in. A "git clone" before it is left out.
func gitAddress(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, "git clone "); ok {
		text = strings.TrimSpace(rest)
	}
	if text == "" || strings.ContainsAny(text, " \t\r\n") {
		return "", false
	}
	named := strings.HasSuffix(strings.TrimRight(text, "/"), ".git")
	if strings.Contains(text, "://") {
		address, err := url.Parse(text)
		if err != nil || address.Hostname() == "" || strings.Trim(address.Path, "/") == "" {
			return "", false
		}
		switch strings.ToLower(address.Scheme) {
		case "https", "http":
			return text, true
		case "ssh":
			known := slices.Contains([]string{"github.com", "gitlab.com", "bitbucket.org", "codeberg.org"}, strings.ToLower(address.Hostname()))
			return text, named || known
		}
		return "", false
	}
	host, _, _ := strings.Cut(text, ":")
	return text, (named || strings.Contains(host, "@")) && repository.ValidateCloneURL(text) == nil
}

// openAddress opens what the path field holds. An SSH machine that is not
// saved yet goes to the profile form, filled in from the address.
func (a *app) openAddress(policy openPolicy) {
	if strings.TrimSpace(a.path) == "" {
		a.beginOpenWithPolicy(policy)
		return
	}
	address := resolveAddress(a.path, a.settings.SSHProfiles)
	switch {
	case address.problem != "":
		a.offerInitPath, a.errMissingPath = "", ""
		a.state, a.errMessage = stateError, tr(address.problem)
	case address.ssh != nil:
		a.connectAddress(*address.ssh)
	default:
		a.path = address.path
		if !a.confirmMissingPickerFolder(policy) {
			a.beginOpenWithPolicy(policy)
		}
	}
}

func (a *app) connectAddress(address sshAddress) {
	if a.state == stateError {
		a.state, a.errMessage, a.errMissingPath = stateEmpty, "", ""
	}
	a.openSSHWorkspacePicker()
	a.showRemoteTab(false)
	if profile, ok := address.profile(a.settings.SSHProfiles); ok {
		// No folder, or one in the home folder, which the machine has to name.
		a.selectSSHWorkspaceProfileAndBrowse(profile.ID, false)
		a.loadSSHFolder(address.root, address.root != "", false)
		return
	}
	a.openSSHProfileForm("")
	draft := &a.ssh.profileDraft
	draft.Host, draft.Port = address.host, strconv.Itoa(address.port)
	if address.user != "" {
		draft.Username = address.user
	}
	if address.root != "" {
		draft.DefaultRoot = address.root
	}
}

// addressIcon shows what kind of address the path field holds.
func addressIcon(text string) *ui.SVG {
	text = strings.ToLower(strings.TrimSpace(text))
	for prefix, icon := range map[string]*ui.SVG{
		"docker://": containerIcon, "podman://": containerIcon, "ssh://container.": containerIcon, "ssh://containerat.": containerIcon,
		"wsl://": terminalIcon, `\\wsl.localhost\`: terminalIcon, `\\wsl$\`: terminalIcon,
	} {
		if strings.HasPrefix(text, prefix) {
			return icon
		}
	}
	if strings.HasPrefix(text, "ssh://") {
		return remotesIcon
	}
	return folderIcon
}

// launchAddress turns the short addresses of the command line into the ones
// the app opens: docker://name/path and podman://name/path for a folder in a
// container, and wsl://distribution/path for one inside WSL.
func launchAddress(arg string) (string, bool) {
	scheme, rest, ok := strings.Cut(arg, "://")
	if !ok {
		return "", false
	}
	name, dir, _ := strings.Cut(rest, "/")
	dir = path.Clean("/" + dir)
	switch scheme {
	case "docker", "podman":
		if !container.ValidEngine(scheme) || !container.ValidName(name) {
			return "", false
		}
		location := workspace.Location{Kind: workspace.SSH, ProfileID: sshworkspace.ContainerProfile(scheme, name).ID, Root: dir}
		address := location.String()
		return address, address != ""
	case "wsl":
		if name == "" {
			return "", false
		}
		host := `\\wsl.localhost\` + name + strings.ReplaceAll(dir, "/", `\`)
		if _, _, ok := repository.WSLLocation(host); !ok {
			return "", false // WSL is only on Windows
		}
		return host, true
	}
	return "", false
}

// wslArgument is a Linux path typed in a WSL terminal, as the Windows app
// reaches it: the terminal's folder says which distribution it is in.
func wslArgument(workingDir, arg string) (string, bool) {
	if !strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "//") {
		return "", false
	}
	distribution, _, ok := repository.WSLLocation(workingDir)
	if !ok {
		return "", false
	}
	return `\\wsl.localhost\` + distribution + strings.ReplaceAll(path.Clean(arg), "/", `\`), true
}
