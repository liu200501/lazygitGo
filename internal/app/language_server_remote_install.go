package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// A server downloaded for a remote workspace goes to a folder of the user's on
// its host: <managed>/<server>/<version>/bin/<program>, where the file
// <managed>/<server>/current names the version in use. The settings do not
// record it; the host is asked. What a package manager installs is installed
// with the host's own. Release archives are downloaded and unpacked on this
// computer and then uploaded, so the host needs neither unzip nor a way out to
// the internet for them.

const remoteLanguageInstallTimeout = 10 * time.Minute

// remoteLanguageFolderUploader is the part of a connection that sends a folder.
type remoteLanguageFolderUploader interface {
	UploadFolder(ctx context.Context, localRoot, remoteRoot string, progress sshworkspace.ProgressFunc) error
}

// remoteLanguageInstallScript installs a server with a package manager. Its
// arguments are the folder, the kind, the program and the packages.
const remoteLanguageInstallScript = `dest=$1 kind=$2 program=$3
shift 3
need() { command -v "$1" >/dev/null 2>&1 || { echo "$2 is required on the remote host" >&2; exit 1; }; }
set -e
mkdir -p "$dest/bin"
case $kind in
go)
	need go Go
	GOBIN=$dest/bin go install "$1" >&2
	;;
npm)
	need node Node.js
	need npm npm
	npm install --no-audit --no-fund --prefix "$dest/node" "$@" >&2
	[ -e "$dest/node/node_modules/.bin/$program" ] || { echo "the package has no $program" >&2; exit 1; }
	ln -s "../node/node_modules/.bin/$program" "$dest/bin/$program"
	;;
python)
	python=$(command -v python3 || command -v python) || { echo "Python is required on the remote host" >&2; exit 1; }
	"$python" -c 'import ensurepip, venv' 2>/dev/null || { echo "Python's venv module is required on the remote host (Debian and Ubuntu: apt install python3-venv)" >&2; exit 1; }
	"$python" -m venv "$dest/python" >&2
	"$dest/python/bin/python" -m pip install --upgrade "$1" >&2
	[ -x "$dest/python/bin/$program" ] || { echo "the package has no $program" >&2; exit 1; }
	ln -s "../python/bin/$program" "$dest/bin/$program"
	;;
ruby)
	need gem RubyGems
	gem install "$1" --no-document --install-dir "$dest/gems" --bindir "$dest/launcher" >&2
	cat >"$dest/bin/$program" <<END
#!/bin/sh
GEM_HOME='$dest/gems' GEM_PATH='$dest/gems' exec '$dest/launcher/$program' "\$@"
END
	chmod 755 "$dest/bin/$program"
	;;
dotnet)
	need dotnet "The .NET SDK"
	dotnet tool install "$@" --tool-path "$dest/bin" >&2
	;;
esac
`

// remoteLanguagePublishScript makes a version the one in use and drops the
// others. Its arguments are the server's folder and the version.
const remoteLanguagePublishScript = `set -e
printf '%s\n' "$2" >"$1/current.new"
mv -f "$1/current.new" "$1/current"
for old in "$1"/*/; do
	old=${old%/}
	[ "$old" = "$1/$2" ] || rm -rf "$old"
done
`

// canInstallLanguageServer reports that lazygitGo can download a server to the
// machine the open workspace is on.
func (a *app) canInstallLanguageServer(id string) bool {
	if !a.location.IsRemote() {
		return languageServerInstallable(id)
	}
	host := a.remoteLanguageHostReady()
	if host == nil {
		return false
	}
	if nodeLanguageServerPackages[id] != nil {
		return true
	}
	switch id {
	case goLanguageServerID, "ty", "ruff", "ruby", "csharp":
		return true
	}
	return host.tools.system != "" && host.tools.machine != "" &&
		managedLanguageServerInstallable(id, host.tools.system, host.tools.machine)
}

func (a *app) installRemoteLanguageServer(profile languageServerProfile) {
	host := a.remoteLanguageHostReady()
	if host == nil || !a.canInstallLanguageServer(profile.ID) {
		return
	}
	id := profile.ID
	if a.lsp.installing == nil {
		a.lsp.installing = make(map[string]bool)
	}
	a.lsp.installing[id] = true
	connection := a.stopLanguageServerForLifecycle(id)
	a.notify("info", trf("Installing %s", profile.Name), tr("Installing it on the remote host…"))
	client, tools := host.client, host.tools
	go func() {
		defer a.recoverBackground()
		waitForLanguageServerClose(connection)
		err := installLanguageServerOnHost(client, tools, profile)
		a.update(func() {
			delete(a.lsp.installing, id)
			if err != nil {
				a.syncGoLanguageServer()
				a.notify("error", trf("Could not install %s", profile.Name), safeError(err))
				return
			}
			if !languageServerProfileEnabled(a.settings.LanguageServers, profile) {
				if a.settings.LanguageServers == nil {
					a.settings.LanguageServers = make(map[string]languageServerSettings)
				}
				server := a.settings.LanguageServers[id]
				server.Disabled = false
				a.settings.LanguageServers[id] = server
				a.saveSettings()
				a.loadGoLanguageServerDraft()
			}
			delete(a.lsp.stopped, id)
			a.notifyTranslated("success", trf("%s installed", profile.Name), "Code intelligence is now enabled for matching files.")
			if a.lsp.remote == host {
				a.lookAtRemoteLanguageHost(host, true)
			}
		})
	}()
}

// installLanguageServerOnHost puts a server on the host, checks that it runs
// there, and only then replaces the one there was.
func installLanguageServerOnHost(client remoteWorkspaceClient, tools remoteLanguageTools, profile languageServerProfile) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), remoteLanguageInstallTimeout)
	defer cancel()
	run := func(ctx context.Context, script string, arguments ...string) ([]byte, error) {
		return runRemoteLanguageScript(ctx, client, tools.environment, "", script, arguments...)
	}
	version := strconv.FormatInt(time.Now().UnixNano(), 36)
	folder := path.Join(tools.managed, profile.ID)
	target := path.Join(folder, version)
	defer func() {
		if err == nil {
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New("the installation took more than 10 minutes")
		}
		cleanup, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		_, _ = run(cleanup, `rm -rf -- "$1"`, target)
	}()
	install := func(kind string, packages ...string) error {
		_, err := run(ctx, remoteLanguageInstallScript, append([]string{target, kind, profile.Program}, packages...)...)
		return err
	}
	switch id := profile.ID; {
	case id == goLanguageServerID:
		err = install("go", versionedLanguageServerPackage("golang.org/x/tools/gopls", "@", profile.Version, "@latest"))
	case nodeLanguageServerPackages[id] != nil:
		err = install("npm", nodeLanguageServerPackageSpecs(profile, nodeLanguageServerPackages[id])...)
	case id == "ty" || id == "ruff":
		err = install("python", versionedLanguageServerPackage(id, "==", profile.Version, ""))
	case id == "ruby":
		err = install("ruby", versionedLanguageServerPackage("ruby-lsp", ":", profile.Version, ""))
	case id == "csharp":
		packages := []string{"csharp-ls"}
		if profile.Version != "" {
			packages = append(packages, "--version", profile.Version)
		}
		err = install("dotnet", packages...)
	default:
		err = uploadLanguageServerRelease(ctx, client, run, tools, profile, target)
	}
	if err != nil {
		return err
	}
	if !profile.ProtocolProbe {
		// A download may be for another system library than the host's.
		if _, err = run(ctx, `"$@" >/dev/null </dev/null`, append([]string{path.Join(target, "bin", profile.Program)}, profile.VersionArguments...)...); err != nil {
			return fmt.Errorf("%s does not run on the remote host: %w", profile.Name, err)
		}
	}
	_, err = run(ctx, remoteLanguagePublishScript, folder, version)
	return err
}

// uploadLanguageServerRelease downloads a server's release for the host's
// system to this computer and sends it over.
func uploadLanguageServerRelease(ctx context.Context, client remoteWorkspaceClient,
	run func(context.Context, string, ...string) ([]byte, error), tools remoteLanguageTools, profile languageServerProfile, target string) error {
	uploader, ok := client.(remoteLanguageFolderUploader)
	if !ok {
		return errors.New("the connection cannot upload files")
	}
	if minimum := map[string]int{"java": 25, "kotlin": 17}[profile.ID]; minimum > 0 {
		output, err := run(ctx, `java -version 2>&1`)
		major := 0
		if err == nil {
			major, err = javaMajorVersionFrom(string(output))
		}
		if err != nil || major < minimum {
			return fmt.Errorf("Java %d or newer is required on the remote host to run %s", minimum, profile.Name)
		}
	}
	local, err := os.MkdirTemp("", "lazygitgo-language-server-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(local)
	platform := languageServerPlatform{goos: tools.system, goarch: tools.machine, musl: tools.musl,
		zig: func() (string, error) {
			output, err := run(ctx, `zig version`)
			return string(output), err
		}}
	var installation languageServerInstallation
	switch profile.ID {
	case "marksman":
		installation, err = installMarksmanFor(ctx, local, platform, profile.Version)
	case "java":
		installation, err = downloadJavaLanguageServer(ctx, local)
	default:
		installation, err = installLanguageServerReleaseFor(ctx, local, profile, platform)
	}
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(local, installation.Path)
	if err != nil {
		return err
	}
	if err := uploader.UploadFolder(ctx, local, target, nil); err != nil {
		return err
	}
	// The program finds its own files beside itself, so it stays where the
	// archive has it.
	const script = `set -e
chmod 755 "$1/$2"
[ "$1/$2" = "$1/bin/$3" ] && exit
mkdir -p "$1/bin"
printf '#!/bin/sh\nexec "%s" "$@"\n' "$1/$2" >"$1/bin/$3"
chmod 755 "$1/bin/$3"`
	_, err = run(ctx, script, target, filepath.ToSlash(relative), profile.Program)
	return err
}

func (a *app) removeRemoteLanguageServer(profile languageServerProfile) {
	host := a.remoteLanguageHostReady()
	if host == nil || !host.owns(profile.ID) || a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Remove managed language server",
		message:      profile.Name,
		detail:       tr("This deletes the copy lazygitGo downloaded to the remote host."),
		confirmLabel: "Continue",
		run: func() {
			if a.lsp.remote != host || !host.owns(profile.ID) || a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
				return
			}
			if a.lsp.uninstalling == nil {
				a.lsp.uninstalling = make(map[string]bool)
			}
			a.lsp.uninstalling[profile.ID] = true
			connection := a.stopLanguageServerForLifecycle(profile.ID)
			client, folder := host.client, path.Join(host.tools.managed, profile.ID)
			go func() {
				defer a.recoverBackground()
				waitForLanguageServerClose(connection)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				_, err := runRemoteLanguageScript(ctx, client, nil, "", `rm -rf -- "$1"`, folder)
				a.update(func() {
					delete(a.lsp.uninstalling, profile.ID)
					if err != nil {
						a.notify("error", trf("Could not remove %s", profile.Name), safeError(err))
					} else {
						a.notifyTranslated("success", trf("%s removed", profile.Name), "lazygitGo's managed copy was removed.")
					}
					if a.lsp.remote == host {
						a.lookAtRemoteLanguageHost(host, true)
					}
				})
			}()
		},
	})
}

// remoteLanguageServerTest is the Test button's work for a server on the host.
func (a *app) remoteLanguageServerTest(profile languageServerProfile) func() (string, error) {
	host := a.remoteLanguageHostReady()
	if host == nil || host.tools.programs[profile.ID] == "" {
		message := tr("No executable found")
		return func() (string, error) { return "", errors.New(message) }
	}
	launch := languageServerLaunch{Root: a.snapshot.Root, Settings: languageServerConfiguration(profile.ID)}
	programs := a.prepareRemoteLanguageServerLaunch(&launch, profile)
	client, tools := host.client, host.tools
	return func() (string, error) {
		if profile.ProtocolProbe {
			launch.InitializationOptions = remoteLanguageServerOptions(client, tools, profile.ID, launch.Root, nil, nil)
			connection, err := connectLanguageServerCandidates(launch, programs)
			if connection != nil {
				connection.Close()
				waitForLanguageServerClose(connection)
			}
			return "", err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		output, err := runRemoteLanguageScript(ctx, client, tools.environment, "", `"$@" 2>&1 </dev/null`,
			append([]string{programs[0]}, profile.VersionArguments...)...)
		if text := strings.TrimSpace(string(output)); err != nil && text != "" {
			err = fmt.Errorf("%s: %w", text, err)
		}
		return strings.TrimSpace(string(output)), err
	}
}
