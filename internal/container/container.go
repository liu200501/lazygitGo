// Package container finds the running containers of Docker and Podman and opens
// a connection into one: it copies a small helper there and talks to it over
// "exec -i". Nothing is installed in the image and no port is opened.
//
// Everything goes through the engine's own command, so a remote host set up as
// a Docker context or in DOCKER_HOST works as it does in a terminal.
package container

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The engines that can be reached.
const (
	Docker = "docker"
	Podman = "podman"
)

// Container is one running container.
type Container struct {
	// ID tells one container from another: both engines may hold one of a name.
	ID string
	// Paused takes no command until it is unpaused.
	Paused bool
	// Context is the Docker context or Podman connection it was found through,
	// when it has to be remembered; empty follows the engine's current one.
	Context string
	// Pinned is the context or connection it was found through even when that
	// is the engine's current one, so that a saved address still means this
	// container after the current one changes. Empty when there is no name.
	Pinned                      string
	Engine, Name, Image, Status string
	// Workdir is where the image says work starts; often the repository.
	Workdir string
}

// ErrNoEngine means neither engine's command is on this machine.
var ErrNoEngine = errors.New("neither Docker nor Podman is installed")

// ValidEngine reports whether engine is one of the two.
func ValidEngine(engine string) bool { return engine == Docker || engine == Podman }

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// ValidName reports whether name is a container name as both engines allow one,
// which also keeps it from being read as an option.
func ValidName(name string) bool { return validName.MatchString(name) }

// Find is the path of an engine's command: the one the user gave, if it works,
// or else the one found.
func Find(engine string) (string, bool) {
	if entry, ok := given.Load(engine); ok && entry != "" {
		if path, err := CheckPath(engine, entry.(string)); err == nil {
			return path, true
		}
	}
	return Detect(engine)
}

// Detect looks for an engine's command. An app started from the desktop has
// a short PATH, so the usual install folders are searched as well.
func Detect(engine string) (string, bool) {
	if !ValidEngine(engine) {
		return "", false
	}
	if path, err := exec.LookPath(engine); err == nil {
		return path, true
	}
	name := commandName(engine)
	home, _ := os.UserHomeDir()
	for _, folder := range installFolders(runtime.GOOS, home, os.Getenv) {
		path := filepath.Join(folder, name)
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0) {
			return path, true
		}
	}
	return "", false
}

// installFolders are where Docker and Podman are known to put their commands,
// the likelier first.
func installFolders(goos, home string, env func(string) string) []string {
	var folders []string
	// A folder under an unset variable would be a relative one.
	under := func(root string, parts ...string) {
		if root != "" {
			folders = append(folders, filepath.Join(append([]string{root}, parts...)...))
		}
	}
	if goos == "windows" {
		for _, root := range []string{env("ProgramFiles"), env("LOCALAPPDATA")} {
			under(root, "Docker", "Docker", "resources", "bin")
			under(root, "RedHat", "Podman")
			under(root, "Programs", "Podman")
			under(root, "Rancher Desktop", "resources", "resources", "win32", "bin")
			under(root, "Programs", "Rancher Desktop", "resources", "resources", "win32", "bin")
		}
		// Docker Desktop installed for one user.
		under(env("LOCALAPPDATA"), "Programs", "DockerDesktop", "resources", "bin")
		under(env("LOCALAPPDATA"), "Microsoft", "WinGet", "Links")
		under(env("ProgramData"), "chocolatey", "bin")
		under(home, "scoop", "shims")
		under(home, ".rd", "bin")
		return folders
	}
	// Homebrew, the engines' own installers and the system.
	folders = append(folders, "/usr/local/bin", "/opt/homebrew/bin", "/opt/podman/bin", "/usr/bin")
	// Docker Desktop for one user, OrbStack, Rancher Desktop.
	under(home, ".docker", "bin")
	under(home, ".orbstack", "bin")
	under(home, ".rd", "bin")
	if goos == "darwin" {
		// Inside the apps, for when their links were never made or were lost.
		for _, apps := range []string{"/Applications", filepath.Join(home, "Applications")} {
			under(apps, "Docker.app", "Contents", "Resources", "bin")
			under(apps, "OrbStack.app", "Contents", "MacOS", "xbin")
			under(apps, "Rancher Desktop.app", "Contents", "Resources", "resources", "darwin", "bin")
		}
		folders = append(folders, "/opt/local/bin") // MacPorts
	} else {
		folders = append(folders, "/snap/bin", "/home/linuxbrew/.linuxbrew/bin")
		under(home, ".linuxbrew", "bin")
	}
	// Rootless Docker and hand installs, then Nix.
	under(home, "bin")
	under(home, ".local", "bin")
	under(home, ".nix-profile", "bin")
	return append(folders, "/run/current-system/sw/bin", "/nix/var/nix/profiles/default/bin")
}

// List is the running containers of the engines that answer. One that is not
// installed or not running is not mentioned while another works: only when
// none answers does the error say why.
func List(ctx context.Context) ([]Container, error) {
	// Both are asked at once, so a slow one does not add to the other.
	engines := []string{Docker, Podman}
	lists := make([][]Container, len(engines))
	failures := make([]error, len(engines))
	installed := false
	var asking sync.WaitGroup
	for i, engine := range engines {
		path, ok := Find(engine)
		if !ok {
			continue
		}
		installed = true
		asking.Go(func() {
			defer safego.Catch(&failures[i])
			lists[i], failures[i] = listCurrent(ctx, engine, path)
		})
	}
	asking.Wait()
	var all []Container
	var problems []error
	answered := false
	for i, engine := range engines {
		if _, ok := Find(engine); !ok {
			continue
		}
		if failures[i] != nil {
			problems = append(problems, failures[i])
		} else {
			answered = true
		}
		// "docker" may be Podman under another name: one list is enough.
		for _, one := range lists[i] {
			if !slices.ContainsFunc(all, func(c Container) bool { return c.ID == one.ID }) {
				all = append(all, one)
			}
		}
	}
	if !installed {
		return nil, ErrNoEngine
	}
	if answered {
		return all, nil
	}
	return all, errors.Join(problems...)
}

// listCurrent is the running containers of where the engine's command goes when
// nothing is said.
func listCurrent(ctx context.Context, engine, path string) ([]Container, error) {
	here := currentPlace(ctx, engine, path)
	place := ""
	if here.Remote {
		place = here.Context
	}
	found, err := list(ctx, engine, path, place)
	for i := range found {
		found[i].Pinned = here.Context
	}
	return found, err
}

func list(ctx context.Context, engine, path, place string) ([]Container, error) {
	output, err := run(ctx, engine, path, nil, at(engine, place, "ps", "-a", "--filter", "status=running", "--filter", "status=paused",
		"--format", "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}")...)
	if err != nil {
		return nil, err
	}
	var found []Container
	var names []string
	for line := range strings.Lines(output) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(fields) != 4 || !ValidName(fields[1]) {
			continue
		}
		found = append(found, Container{Engine: engine, Context: place, Pinned: place, ID: fields[0], Name: fields[1], Image: fields[2], Status: fields[3],
			// Both engines list a paused one as running, and say so here.
			Paused: strings.Contains(strings.ToLower(fields[3]), "paused")})
		names = append(names, fields[1])
	}
	if len(names) == 0 {
		return found, nil
	}
	// The folder is a convenience: the list is good without it. One container
	// that has ended since fails the command, which still tells of the others.
	output, _ = run(ctx, engine, path, nil, at(engine, place, append([]string{"inspect", "--type", "container", "--format", "{{.Name}}\t{{.Config.WorkingDir}}"}, names...)...)...)
	for line := range strings.Lines(output) {
		name, folder, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		for i := range found {
			if found[i].Name == strings.TrimPrefix(name, "/") {
				found[i].Workdir = folder
			}
		}
	}
	return found, nil
}

// outputDelay is how long a command that has ended or was stopped waits for
// what it started, such as the ssh of a remote context, to close its output.
const outputDelay = 2 * time.Second

// run is one command of an engine, its complaint being the error. What it said
// before failing is returned with the error.
func run(ctx context.Context, engine, path string, stdin []byte, args ...string) (string, error) {
	command := executil.CommandContext(ctx, path, args...)
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	command.WaitDelay = outputDelay
	if stdin != nil {
		command.Stdin = strings.NewReader(string(stdin))
	}
	// The command itself did well when only its output was left open.
	if err := command.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return stdout.String(), fmt.Errorf("%s: %s", engine, lastLines(message, 4))
		}
		return stdout.String(), fmt.Errorf("%s: %w", engine, err)
	}
	return stdout.String(), nil
}

func lastLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
