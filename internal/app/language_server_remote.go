package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// The language servers of a remote workspace run on its host, where the files,
// the toolchains and the dependencies are, and are spoken to over the
// connection the workspace has. A container is reached in the same way. What
// the settings say about a program on this computer does not count there: the
// host is asked once for the servers it has, those lazygitGo downloaded to it
// first.

// remoteLanguageServerLimit keeps servers from using up the sessions a
// connection may have, ten by default in OpenSSH, which Git, the terminals and
// the file transfers share.
const remoteLanguageServerLimit = 6

const (
	remoteLanguageProbeTimeout = 20 * time.Second
	remoteLanguageProbeRetry   = time.Minute
	remoteLanguageInitialize   = 60 * time.Second
	// remoteFormatterID precedes the id of the server a formatter belongs to.
	remoteFormatterID = "formatter/"
)

// remoteLanguageTools is what a host answered.
type remoteLanguageTools struct {
	environment     []string
	managed         string // the folder of the servers lazygitGo downloaded
	system, machine string // as uname tells them
	musl            bool
	programs        map[string]string // by server
	virtual         string            // the workspace's Python environment
	typeScriptSDK   map[string]string // of the servers that need its library, by server
}

// remoteLanguageHost is the host of the open remote workspace, as far as its
// language servers go. It belongs to one connection.
type remoteLanguageHost struct {
	client  remoteWorkspaceClient
	starter remoteProcessStarter
	root    string
	asked   string // what the last look was for
	at      time.Time
	looking bool
	again   bool // look once more after the one under way
	ready   bool
	err     string
	tools   remoteLanguageTools
	// full is set once the user was told that no more servers fit.
	full bool
}

// owns reports that lazygitGo downloaded the server to the host.
func (h *remoteLanguageHost) owns(id string) bool {
	return h.tools.managed != "" && strings.HasPrefix(h.tools.programs[id], h.tools.managed+"/"+id+"/")
}

func (h *remoteLanguageHost) launch() *remoteLanguageServerLaunch {
	return &remoteLanguageServerLaunch{starter: h.starter, environment: h.tools.environment}
}

// followLanguageServerHost keeps the servers with the workspace's host: those
// started elsewhere, or over a connection since replaced, are stopped. It
// reports whether servers can be started now.
func (a *app) followLanguageServerHost() bool {
	if !a.location.IsRemote() {
		if a.lsp.remote != nil {
			a.lsp.resetRepository()
			a.lsp.remote = nil
		}
		return true
	}
	client, err := a.remoteWorkspaceClient()
	starter, able := client.(remoteProcessStarter)
	if err != nil || !able || a.snapshot.Root == "" {
		a.lsp.resetRepository()
		a.lsp.remote = nil
		return false
	}
	host := a.lsp.remote
	if host == nil || host.client != client || host.root != a.snapshot.Root {
		a.lsp.resetRepository()
		host = &remoteLanguageHost{client: client, starter: starter, root: a.snapshot.Root}
		a.lsp.remote = host
	}
	a.lookAtRemoteLanguageHost(host, false)
	return host.ready
}

// remoteLanguageHostReady is the host of the open workspace once it answered.
func (a *app) remoteLanguageHostReady() *remoteLanguageHost {
	if host := a.lsp.remote; a.location.IsRemote() && host != nil && host.ready && host.root == a.snapshot.Root {
		return host
	}
	return nil
}

// remoteLanguageServerProgram is a server's program on the host, or empty.
func (a *app) remoteLanguageServerProgram(id string) string {
	if host := a.remoteLanguageHostReady(); host != nil {
		return host.tools.programs[id]
	}
	return ""
}

// remoteLanguageServerCandidates are the names and paths to look for on the
// host: what the user typed, unless it is of a copy downloaded to this
// computer, else the server's usual name.
func (a *app) remoteLanguageServerCandidates(profile languageServerProfile) []string {
	server := a.settings.LanguageServers[profile.ID]
	if a.localLanguageServerCopy(server) {
		return []string{profile.Program}
	}
	programs := languageServerExecutableCandidates(server.Path, profile.Program)
	// A path is of this computer as a rule; the same program may be elsewhere
	// there.
	for _, program := range slices.Clone(programs) {
		if name := path.Base(filepath.ToSlash(program)); name != program && !slices.Contains(programs, name) {
			programs = append(programs, name)
		}
	}
	if !profile.Custom && !slices.Contains(programs, profile.Program) {
		programs = append(programs, profile.Program)
	}
	return slices.DeleteFunc(programs, func(program string) bool {
		return program == "" || strings.ContainsAny(program, "\n\x00") || strings.Contains(program, `\`)
	})
}

// localLanguageServerCopy reports settings that point into the servers
// downloaded to this computer.
func (a *app) localLanguageServerCopy(server languageServerSettings) bool {
	if server.Managed != nil {
		return true
	}
	dataDir := a.dataDir()
	if dataDir == "" {
		return false
	}
	inside := func(name string) bool { return filepath.IsAbs(name) && pathWithin(dataDir, name) }
	return slices.ContainsFunc(languageServerExecutableCandidates(server.Path, ""), inside) || slices.ContainsFunc(server.Arguments, inside)
}

func (a *app) remoteLanguageServerArguments(profile languageServerProfile) []string {
	server := a.settings.LanguageServers[profile.ID]
	if len(server.Arguments) == 0 || a.localLanguageServerCopy(server) {
		return append([]string(nil), profile.Arguments...)
	}
	return append([]string(nil), server.Arguments...)
}

// remoteLanguageItems is what to look for: each server's candidates in turn,
// and the formatters set for them.
func (a *app) remoteLanguageItems() (items []string, environment string) {
	for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
		for _, program := range a.remoteLanguageServerCandidates(profile) {
			items = append(items, profile.ID+":"+program)
		}
		server := a.settings.LanguageServers[profile.ID]
		if pythonLanguageServer(profile.ID) && environment == "" {
			environment = strings.TrimSpace(server.PythonEnvironment)
		}
		if command := strings.TrimSpace(server.Formatter); command != "" {
			if words, err := parseCodeFormatterCommand(command, ""); err == nil {
				items = append(items, remoteFormatterID+profile.ID+":"+words[0])
			}
		}
	}
	return items, environment
}

// lookAtRemoteLanguageHost asks the host what it has, in the background, when
// that is not known yet for the present settings. force asks anew.
func (a *app) lookAtRemoteLanguageHost(host *remoteLanguageHost, force bool) {
	if len(a.code.documents) == 0 && !a.settingsUI.open && !force {
		// Nothing needs a server: leave the user's shell alone.
		return
	}
	items, environment := a.remoteLanguageItems()
	asked := environment + "\x00" + strings.Join(items, "\x00")
	stale := time.Since(host.at) >= remoteLanguageProbeRetry && (!host.ready || a.remoteLanguageServerMissing())
	if !force && asked == host.asked && !stale {
		return
	}
	if host.looking {
		host.again = host.again || force || asked != host.asked
		return
	}
	host.asked, host.looking, host.again = asked, true, false
	client, root := host.client, host.root
	go func() {
		defer a.recoverBackground()
		tools, err := readRemoteLanguageTools(client, root, environment, items)
		a.updateChanged(func() bool {
			host.looking, host.at = false, time.Now()
			if a.lsp.remote != host {
				return false
			}
			if err != nil {
				host.err = safeError(err)
			} else {
				host.tools, host.ready, host.err = tools, true, ""
				if document := a.activeCodeDocument(); document != nil && document.loaded && a.workspaceTab == sectionCode {
					a.offerLanguageServerInstall(document.path)
				}
			}
			if host.again {
				a.lookAtRemoteLanguageHost(host, true)
			}
			a.syncGoLanguageServer()
			return true
		})
	}()
}

// remoteLanguageServerMissing reports an enabled server of an open file that
// the host does not have. The user may be installing it in a terminal.
func (a *app) remoteLanguageServerMissing() bool {
	if a.lsp.goMissing {
		return true
	}
	for _, server := range a.lsp.additional {
		if server.missing {
			return true
		}
	}
	return false
}

// readRemoteLanguageTools runs the probe. The user's shell is asked as they
// use it, since many set up their toolchains for that alone; when its start
// files do not end, a second look goes without them.
func readRemoteLanguageTools(client remoteWorkspaceClient, root, environment string, items []string) (remoteLanguageTools, error) {
	var err error
	for _, mode := range []string{"interactive", "login"} {
		var output []byte
		output, err = runRemoteLanguageProbe(client, append([]string{mode, root, environment}, items...))
		if err == nil {
			return parseRemoteLanguageTools(output)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			break
		}
	}
	return remoteLanguageTools{}, fmt.Errorf("look for language servers on the remote host: %w", err)
}

func runRemoteLanguageProbe(client remoteWorkspaceClient, arguments []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), remoteLanguageProbeTimeout)
	defer cancel()
	return runRemoteLanguageScript(ctx, client, nil, "", remoteLanguageProbe, arguments...)
}

// runRemoteLanguageScript runs a POSIX shell script on the host and returns
// what it printed. A failure carries the end of its error output.
func runRemoteLanguageScript(ctx context.Context, client remoteWorkspaceClient, environment []string, input, script string, arguments ...string) ([]byte, error) {
	var stdout bytes.Buffer
	stderr := &languageServerStderr{}
	command := append(append([]string(nil), environment...), "sh", "-c", script, "sh")
	_, err := client.RunStreaming(ctx, sshworkspace.ExecOptions{Stdin: strings.NewReader(input), Stdout: &stdout, Stderr: stderr},
		"env", append(command, arguments...)...)
	if err != nil {
		if ctx.Err() == nil {
			if said := stderr.lastLines(); said != "" {
				err = fmt.Errorf("%s: %w", said, err)
			}
		}
		return stdout.Bytes(), err
	}
	return stdout.Bytes(), nil
}

// remoteLanguageProbe prints what a host has, one tab-separated fact a line.
// Its arguments are how to ask the shell, the workspace, the Python
// environment set by the user, and id:program for each program to look for.
//
// Images set the PATH of their toolchains in the environment, which a login
// shell then replaces, so both paths are used, and then the usual folders.
const remoteLanguageProbe = `mode=$1 workspace=$2 virtual=$3
shift 3
base=$PATH
[ -n "$SHELL" ] || SHELL=$(getent passwd "$(id -un)" 2>/dev/null | cut -d: -f7)
[ -x "$SHELL" ] || SHELL=/bin/sh
known=
[ "$mode" = interactive ] && known=$("$SHELL" -ilc env </dev/null 2>/dev/null)
case $known in *PATH=*) ;; *) known=$("$SHELL" -lc env </dev/null 2>/dev/null) ;; esac
value() { printf '%s\n' "$known" | sed -n "s/^$1=//p" | tail -n 1; }
found=$(value PATH)
gopath=$(value GOPATH)
gopath=${gopath%%:*}
cargo=$(value CARGO_HOME)
PATH=${found:+$found:}$base:${gopath:-$HOME/go}/bin:${cargo:-$HOME/.cargo}/bin:$HOME/.local/bin:/usr/local/go/bin:/usr/local/bin:/opt/homebrew/bin:$HOME/.volta/bin:$HOME/.bun/bin:$HOME/.asdf/shims:$HOME/.local/share/mise/shims
export PATH
printf 'env\tPATH=%s\n' "$PATH"
for name in GOPATH GOROOT GOTOOLCHAIN CARGO_HOME RUSTUP_HOME JAVA_HOME DOTNET_ROOT; do
	text=$(value $name)
	[ -n "$text" ] || continue
	export "$name=$text"
	printf 'env\t%s=%s\n' "$name" "$text"
done
data=$(value XDG_DATA_HOME)
# An account of an image may have no home but /.
managed=${data:-${HOME%/}/.local/share}/lazygitGo/language-servers
printf 'managed\t%s\n' "$managed"
printf 'system\t%s\nmachine\t%s\n' "$(uname -s)" "$(uname -m)"
for name in /lib/ld-musl-*; do [ -e "$name" ] && printf 'musl\t1\n'; break; done
cd -- "$workspace" || exit
workspace=$(pwd)
[ -n "$virtual" ] || virtual=.venv
case $virtual in
'~/'*) virtual=$HOME/${virtual#'~/'} ;;
/*) ;;
*) virtual=$workspace/$virtual ;;
esac
if [ -d "$virtual" ]; then printf 'virtual\t%s\n' "$virtual"; else virtual=; fi
for id in astro vue; do
	for name in "$workspace" "$managed/$id/$(cat "$managed/$id/current" 2>/dev/null)/node"; do
		name=$name/node_modules/typescript/lib
		[ -f "$name/typescript.js" ] || continue
		printf 'sdk\t%s\t%s\n' "$id" "$name"
		break
	done
done
RUSTUP_AUTO_INSTALL=0
export RUSTUP_AUTO_INSTALL
last=
for item; do
	id=${item%%:*} program=${item#*:} path=
	[ "$id" = "$last" ] && continue
	case $program in
	'~/'*) program=$HOME/${program#'~/'} ;;
	esac
	case $program in
	*/*) [ -f "$program" ] && [ -x "$program" ] && path=$program ;;
	*)
		case $id in
		ty | ruff | basedpyright) [ -n "$virtual" ] && [ -x "$virtual/bin/$program" ] && path=$virtual/bin/$program ;;
		esac
		if [ -z "$path" ]; then
			current=$(cat "$managed/$id/current" 2>/dev/null)
			[ -n "$current" ] && [ -x "$managed/$id/$current/bin/$program" ] && path=$managed/$id/$current/bin/$program
		fi
		[ -n "$path" ] || path=$(command -v -- "$program" 2>/dev/null)
		;;
	esac
	case $path in /*) ;; *) continue ;; esac
	case $id:$program in
	typescript:tsc)
		# The language server is part of TypeScript from version 7.
		case $("$path" --version 2>/dev/null </dev/null) in
		*' '[7-9].* | *' '[1-9][0-9].*) ;;
		*) continue ;;
		esac
		;;
	rust:rust-analyzer)
		# rustup leaves a program by this name that only says it is missing.
		"$path" --version >/dev/null 2>&1 </dev/null || continue
		;;
	esac
	printf 'program\t%s\t%s\n' "$id" "$path"
	last=$id
done
printf 'end\n'
`

func parseRemoteLanguageTools(output []byte) (remoteLanguageTools, error) {
	tools := remoteLanguageTools{programs: make(map[string]string), typeScriptSDK: make(map[string]string)}
	complete := false
	for line := range strings.Lines(string(output)) {
		kind, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		switch kind {
		case "env":
			tools.environment = append(tools.environment, value)
		case "managed":
			tools.managed = value
		case "system":
			tools.system = map[string]string{"Linux": "linux", "Darwin": "darwin"}[value]
		case "machine":
			tools.machine = map[string]string{"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}[value]
		case "musl":
			tools.musl = true
		case "virtual":
			tools.virtual = value
		case "sdk":
			if id, sdk, ok := strings.Cut(value, "\t"); ok {
				tools.typeScriptSDK[id] = sdk
			}
		case "program":
			if id, program, ok := strings.Cut(value, "\t"); ok {
				tools.programs[id] = program
			}
		case "end":
			complete = true
		}
	}
	if !complete || !path.IsAbs(tools.managed) {
		return remoteLanguageTools{}, errors.New("the remote host gave no complete answer")
	}
	return tools, nil
}

// languageServerStartable reports that there is a program to start.
func (a *app) languageServerStartable(profile languageServerProfile) bool {
	return profile.Custom && !a.location.IsRemote() || a.languageServerExecutableAvailable(profile)
}

// prepareRemoteLanguageServerLaunch makes launch one on the host of the open
// workspace, and returns the program to start there.
func (a *app) prepareRemoteLanguageServerLaunch(launch *languageServerLaunch, profile languageServerProfile) []string {
	host := a.remoteLanguageHostReady()
	launch.Remote = host.launch()
	launch.Program = host.tools.programs[profile.ID]
	launch.Arguments = a.remoteLanguageServerArguments(profile)
	launch.Env = nil
	if pythonLanguageServer(profile.ID) && host.tools.virtual != "" {
		launch.Env = []string{"VIRTUAL_ENV=" + host.tools.virtual}
	}
	// The connection and a machine that is new to the project both take time.
	launch.InitializeTimeout = max(launch.InitializeTimeout, remoteLanguageInitialize)
	return []string{launch.Program}
}

// remoteLanguageServersFull reports that no more servers fit the connection.
// One left out starts once another is stopped.
func (a *app) remoteLanguageServersFull() bool {
	if !a.location.IsRemote() {
		return false
	}
	running := 0
	if a.lsp.goServer != nil || a.lsp.goStarting {
		running++
	}
	for _, server := range a.lsp.additional {
		if server.connection != nil || server.starting {
			running++
		}
	}
	if running < remoteLanguageServerLimit {
		return false
	}
	if host := a.lsp.remote; host != nil && !host.full {
		host.full = true
		a.notify("info", tr("Language servers"), tr("Too many language servers run on the remote host. Stop one to start another."))
	}
	return true
}

// remoteLanguageServerOptions are the options that depend on the files of the
// workspace. files are those it lists.
func remoteLanguageServerOptions(client remoteWorkspaceClient, tools remoteLanguageTools, id, root string, files, openFiles []string) map[string]any {
	switch id {
	case "rust":
		options := rustLanguageServerOptionsOn(remoteRustWorkspaceDisk(client, tools, root, files), root, files, openFiles)
		linked, _ := options["linkedProjects"].([]string)
		for i := range linked {
			linked[i] = filepath.ToSlash(linked[i])
		}
		return options
	case "java":
		return javaLanguageServerOptions(func(name string) bool { return slices.Contains(files, name) })
	case "astro", "vue":
		if sdk := tools.typeScriptSDK[id]; sdk != "" {
			return volarLanguageServerOptions(id, sdk)
		}
		return nil
	}
	return languageServerInitializationOptions(id, "", "")
}

func remoteRustWorkspaceDisk(client remoteWorkspaceClient, tools remoteLanguageTools, root string, files []string) rustWorkspaceDisk {
	return rustWorkspaceDisk{
		regular: func(name string) bool {
			relative, ok := strings.CutPrefix(filepath.ToSlash(name), strings.TrimSuffix(root, "/")+"/")
			return ok && slices.Contains(files, relative)
		},
		workspaces: func(projects map[string]bool) map[string]bool {
			return resolveRemoteCargoWorkspaces(client, tools.environment, projects)
		},
	}
}

func resolveRemoteCargoWorkspaces(client remoteWorkspaceClient, environment []string, projects map[string]bool) map[string]bool {
	const script = `for project; do
	case $project in
	*/Cargo.toml) (cd -- "$(dirname -- "$project")" && cargo locate-project --workspace --manifest-path "$project" --message-format plain) 2>/dev/null && continue ;;
	esac
	printf '%s\n' "$project"
done`
	var names []string
	for project := range projects {
		names = append(names, filepath.ToSlash(project))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := runRemoteLanguageScript(ctx, client, environment, "", script, names...)
	if err != nil {
		return projects
	}
	resolved := make(map[string]bool, len(projects))
	for line := range strings.Lines(string(output)) {
		if line = strings.TrimSpace(line); path.IsAbs(line) {
			resolved[path.Clean(line)] = true
		}
	}
	if len(resolved) == 0 {
		return projects
	}
	return resolved
}

// statRemoteLanguageFiles returns the size and time of files of the workspace
// in one round trip, leaving out those that are gone.
func statRemoteLanguageFiles(client remoteWorkspaceClient, root string, names []string) (map[string]languageServerFileStamp, error) {
	names = slices.DeleteFunc(slices.Clone(names), func(name string) bool { return strings.Contains(name, "\n") })
	if len(names) == 0 {
		return nil, nil
	}
	// GNU and BusyBox take one spelling, BSD and macOS the other.
	const script = `cd -- "$1" || exit
if stat -c %s . >/dev/null 2>&1; then
	xargs -0 stat -c '%f %s %y	%n' -- 2>/dev/null
else
	xargs -0 stat -f '%Xp %z %Fm	%N' -- 2>/dev/null
fi
printf 'end\n'`
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := runRemoteLanguageScript(ctx, client, nil, strings.Join(names, "\x00")+"\x00", script, root)
	if err != nil {
		return nil, err
	}
	text, complete := strings.CutSuffix(string(output), "end\n")
	if !complete {
		return nil, errors.New("the remote host gave no complete answer")
	}
	stamps := make(map[string]languageServerFileStamp, len(names))
	for line := range strings.Lines(text) {
		facts, name, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		mode, version, _ := strings.Cut(facts, " ")
		kind, err := strconv.ParseUint(mode, 16, 32)
		if !ok || err != nil || kind&0o170000 != 0o100000 {
			continue
		}
		stamps[name] = languageServerFileStamp{version: version}
	}
	return stamps, nil
}

// readLanguageServerFile returns how to read a file a server names, which may
// be outside the workspace, as those of a standard library are.
func (a *app) readLanguageServerFile() func(name string) ([]byte, error) {
	if !a.location.IsRemote() {
		return readWorkingFile
	}
	client, err := a.remoteWorkspaceClient()
	return func(name string) ([]byte, error) {
		if err != nil {
			return nil, err
		}
		return client.ReadFile(filepath.ToSlash(name))
	}
}

// absoluteCodePath reports a full path on the machine the workspace is on.
func (a *app) absoluteCodePath(name string) bool {
	return filepath.IsAbs(name) || a.location.IsRemote() && path.IsAbs(filepath.ToSlash(name))
}

// remoteCodeFormatter runs a formatter on the host as runCodeFormatter does
// here.
func (a *app) remoteCodeFormatter(id string) func(commandLine, filePath, root, input string) (string, error) {
	host := a.remoteLanguageHostReady()
	if host == nil {
		return nil
	}
	client, environment, program := host.client, host.tools.environment, host.tools.programs[remoteFormatterID+id]
	return func(commandLine, filePath, root, input string) (string, error) {
		words, err := parseCodeFormatterCommand(commandLine, filepath.ToSlash(filePath))
		if err != nil {
			return "", err
		}
		name, arguments := remoteToolCommand(environment, program, words[1:])
		return runRemoteCodeFormatter(func(ctx context.Context, options sshworkspace.ExecOptions) error {
			options.Dir = root
			_, err := client.RunStreaming(ctx, options, name, arguments...)
			return err
		}, input)
	}
}

// runRemoteCodeFormatter gives a formatter on the host its input and reads what
// it writes.
func runRemoteCodeFormatter(run func(context.Context, sshworkspace.ExecOptions) error, input string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*codeFormatterTimeout)
	defer cancel()
	var stdout bytes.Buffer
	stderr := &languageServerStderr{}
	err := run(ctx, sshworkspace.ExecOptions{Stdin: strings.NewReader(input), Stdout: &stdout, Stderr: stderr})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("%w after %s", errCodeFormatterTimedOut, 2*codeFormatterTimeout)
	}
	if err != nil {
		if said := terminalColors.ReplaceAllString(stderr.lastLines(), ""); said != "" {
			return "", fmt.Errorf("%s: %w", said, err)
		}
		return "", err
	}
	if input != "" && stdout.Len() == 0 {
		return "", errCodeFormatterEmptyOutput
	}
	return stdout.String(), nil
}
