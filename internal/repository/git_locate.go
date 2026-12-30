package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Every command the app runs, and every tool those start, finds Git through this
// process's PATH. So the user's choice of Git, and the Git installed while the app
// runs, are put there: they work at once, without a restart.

// Reasons CheckGitPath rejects an entry.
var (
	ErrGitPathMissing       = errors.New("not found")
	ErrGitPathEmptyFolder   = errors.New("contains no git")
	ErrGitPathWrongName     = errors.New("is not named git")
	ErrGitPathNotExecutable = errors.New("is not executable")
	// ErrGitPathStub is macOS's own placeholder, which only offers to install Git.
	ErrGitPathStub = errors.New("is only a placeholder of macOS")
)

const macGitStub = "/usr/bin/git"

// GitSearch is what looking for Git on this computer found.
type GitSearch struct {
	// Current is the Git the app runs.
	Current GitInfo
	// Others are more that could be used instead.
	Others []GitInfo
	// Stub says macOS has only its placeholder.
	Stub bool
	// Entry is the user's own choice, and EntryError why it cannot be used.
	Entry      string
	EntryError error
}

func gitProgramName() string {
	if runtime.GOOS == "windows" {
		return "git.exe"
	}
	return "git"
}

// cleanPathEntry takes off what comes along when a path is pasted.
func cleanPathEntry(entry string) string {
	entry = strings.TrimSpace(entry)
	if len(entry) >= 2 && (entry[0] == '"' || entry[0] == '\'') && entry[len(entry)-1] == entry[0] {
		entry = strings.TrimSpace(entry[1 : len(entry)-1])
	}
	return expandHome(entry)
}

// CheckGitPath gives the executable an entry stands for: Git itself, the folder
// that holds it, or the folder Git was installed in.
func CheckGitPath(entry string) (string, error) {
	path := cleanPathEntry(entry)
	info, err := os.Stat(path)
	if path == "" || err != nil {
		return "", ErrGitPathMissing
	}
	candidate := path
	inFolder := func(folder string) string {
		for _, inside := range []string{"", "cmd", "bin"} {
			file := filepath.Join(folder, inside, gitProgramName())
			if found, err := os.Stat(file); err == nil && !found.IsDir() {
				return file
			}
		}
		return ""
	}
	if info.IsDir() {
		if candidate = inFolder(path); candidate == "" {
			return "", ErrGitPathEmptyFolder
		}
	} else if name := strings.TrimSuffix(strings.ToLower(filepath.Base(path)), ".exe"); name != "git" {
		// Git Bash and Git GUI stand in the folder Git was installed in.
		if name != "git-bash" && name != "git-cmd" && name != "git-gui" {
			return "", ErrGitPathWrongName
		}
		if candidate = inFolder(filepath.Dir(path)); candidate == "" {
			return "", ErrGitPathWrongName
		}
	}
	resolved, err := exec.LookPath(candidate)
	if err != nil {
		return "", ErrGitPathNotExecutable
	}
	if resolved, err = filepath.Abs(resolved); err != nil {
		return "", ErrGitPathNotExecutable
	}
	if isGitStub(resolved) {
		return "", ErrGitPathStub
	}
	return resolved, nil
}

// SetGitPath makes the user's Git the one every command runs. An empty entry, or
// one that cannot be used, leaves it to PATH and then to the usual folders.
func SetGitPath(entry string) error {
	toolPath.Lock()
	defer toolPath.Unlock()
	toolPath.git = strings.TrimSpace(entry)
	gitErr, _ := toolPath.apply()
	return gitErr
}

// toolPath is this process's PATH: what it started with, or the system has now,
// with the folders of the chosen Git and git-lfs.
var toolPath toolPathState

type toolPathState struct {
	sync.Mutex
	captured bool
	original string
	git, lfs string
}

// apply works out the whole PATH first and sets it once, so that a command started
// meanwhile never misses a program.
func (p *toolPathState) apply() (gitErr, lfsErr error) {
	if !p.captured {
		p.captured, p.original = true, os.Getenv("PATH")
	}
	path := p.original
	defer func() { _ = os.Setenv("PATH", path) }()

	chosen := false
	if p.git != "" {
		var program string
		if program, gitErr = CheckGitPath(p.git); gitErr == nil {
			path, chosen = composePath(filepath.Dir(program), path, true), true
		}
	}
	if !chosen {
		current := lookInPath("git", path)
		stub := current != "" && isGitStub(current)
		if current == "" || stub {
			for _, directory := range currentGitDirectories() {
				if program, err := CheckGitPath(filepath.Join(directory, gitProgramName())); err == nil {
					// It has to come before a placeholder to be found at all.
					path = composePath(filepath.Dir(program), path, stub)
					break
				}
			}
		}
	}

	if p.lfs != "" {
		var directory string
		if directory, lfsErr = gitLFSDirectory(p.lfs); lfsErr == nil {
			path = composePath(directory, path, true)
			return gitErr, nil
		}
	}
	if lookInPath("git-lfs", path) != "" {
		return gitErr, lfsErr
	}
	for _, directory := range currentHostingToolDirectories() {
		if _, err := os.Stat(filepath.Join(directory, gitLFSProgramName())); err == nil {
			path = composePath(directory, path, false)
			break
		}
	}
	return gitErr, lfsErr
}

// lookInPath is exec.LookPath for a PATH that is not set yet.
func lookInPath(program, path string) string {
	for _, directory := range filepath.SplitList(path) {
		if !filepath.IsAbs(directory) {
			continue
		}
		if found, err := exec.LookPath(filepath.Join(directory, program)); err == nil {
			return found
		}
	}
	return ""
}

// composePath makes directory first (the user chose it) or last (a guess) on PATH.
func composePath(directory, original string, first bool) string {
	var rest []string
	if original != "" {
		rest = slices.DeleteFunc(filepath.SplitList(original), func(part string) bool { return part == directory })
	}
	if first {
		rest = append([]string{directory}, rest...)
	} else {
		rest = append(rest, directory)
	}
	return strings.Join(rest, string(os.PathListSeparator))
}

// RefreshToolPath takes in what was installed since the app started. Windows gives
// a running program no news of a changed PATH, so it is read from the system.
func RefreshToolPath() {
	forgetDeveloperTools()
	added := systemPathDirectories()
	toolPath.Lock()
	defer toolPath.Unlock()
	if !toolPath.captured {
		toolPath.captured, toolPath.original = true, os.Getenv("PATH")
	}
	toolPath.original = addToPath(toolPath.original, added)
	_, _ = toolPath.apply()
}

// RefreshPath is RefreshToolPath where the system's PATH has folders this one
// lacks, and nothing otherwise. A new terminal is to find what was installed
// since the app started.
func RefreshPath() {
	added := systemPathDirectories()
	toolPath.Lock()
	path := toolPath.original
	if !toolPath.captured {
		path = os.Getenv("PATH")
	}
	toolPath.Unlock()
	if len(filepath.SplitList(addToPath(path, added))) > len(filepath.SplitList(path)) {
		RefreshToolPath()
	}
}

func addToPath(path string, directories []string) string {
	known := filepath.SplitList(path)
	same := func(a, b string) bool {
		a, b = filepath.Clean(a), filepath.Clean(b)
		return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
	}
	for _, directory := range directories {
		directory = strings.Trim(strings.TrimSpace(directory), `"`)
		if directory == "" || !filepath.IsAbs(directory) ||
			slices.ContainsFunc(known, func(part string) bool { return same(part, directory) }) {
			continue
		}
		known = append(known, directory)
	}
	return strings.Join(known, string(os.PathListSeparator))
}

// gitDirectories are the places installers put Git.
func gitDirectories(goos, home string, env func(string) string) []string {
	var dirs []string
	under := func(root string, parts ...string) {
		if root != "" {
			dirs = append(dirs, filepath.Join(append([]string{root}, parts...)...))
		}
	}
	switch goos {
	case "windows":
		for _, root := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
			under(env(root), "Git", "cmd")
		}
		under(env("LOCALAPPDATA"), "Programs", "Git", "cmd")
		scoop := env("SCOOP")
		if scoop == "" && home != "" {
			scoop = filepath.Join(home, "scoop")
		}
		under(scoop, "apps", "git", "current", "cmd")
		under(env("ProgramData"), "scoop", "apps", "git", "current", "cmd")
	case "darwin":
		dirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin", "/usr/local/git/bin",
			"/Library/Developer/CommandLineTools/usr/bin", "/Applications/Xcode.app/Contents/Developer/usr/bin", "/run/current-system/sw/bin"}
		under(home, ".nix-profile", "bin")
	default:
		dirs = []string{"/usr/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin", "/snap/bin", "/run/current-system/sw/bin"}
		if home != "" {
			under(home, ".local", "bin")
			under(home, ".linuxbrew", "bin")
			under(home, ".nix-profile", "bin")
		}
	}
	return slices.Compact(dirs)
}

func currentGitDirectories() []string {
	home, _ := os.UserHomeDir()
	return append(registeredGitDirectories(), gitDirectories(runtime.GOOS, home, os.Getenv)...)
}

// macOS keeps a program at /usr/bin/git that is not Git: until Apple's developer
// tools are there, running it opens a system window that offers them.
var developerTools struct {
	sync.Mutex
	known, ready bool
}

func forgetDeveloperTools() {
	developerTools.Lock()
	developerTools.known = false
	developerTools.Unlock()
}

// developerToolsReady asks for the chosen developer folder, which opens nothing.
var developerToolsReady = func() bool {
	developerTools.Lock()
	defer developerTools.Unlock()
	if !developerTools.known {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p").Output()
		folder := strings.TrimSpace(string(out))
		developerTools.known, developerTools.ready = true, false
		if err == nil && folder != "" {
			_, err = os.Stat(filepath.Join(folder, "usr", "bin", "git"))
			developerTools.ready = err == nil
		}
	}
	return developerTools.ready
}

func isGitStub(path string) bool {
	return runtime.GOOS == "darwin" && path == macGitStub && !developerToolsReady()
}

// GitAvailable says whether there is a Git to run. It does not start it, and does
// not take macOS's placeholder for one, which would open a system window.
func GitAvailable() bool {
	path, err := exec.LookPath("git")
	return err == nil && !isGitStub(path)
}

// gitInstallation is what two programs of one installation share.
func gitInstallation(program string) string {
	if real, err := filepath.EvalSymlinks(program); err == nil {
		program = real
	}
	if runtime.GOOS != "windows" {
		return program
	}
	folder := strings.ToLower(filepath.Dir(program))
	for _, inside := range []string{`\mingw64\bin`, `\clangarm64\bin`, `\mingw32\bin`, `\cmd`, `\bin`} {
		if root, ok := strings.CutSuffix(folder, inside); ok {
			return root
		}
	}
	return folder
}

// SearchGit looks for every Git on this computer, after taking in what the system
// has now. It never fails: that there is none is a result.
func SearchGit(ctx context.Context) GitSearch {
	RefreshToolPath()
	toolPath.Lock()
	search := GitSearch{Entry: toolPath.git}
	toolPath.Unlock()
	if search.Entry != "" {
		_, search.EntryError = CheckGitPath(search.Entry)
	}
	search.Current = DetectGit(ctx)
	current, lookErr := exec.LookPath("git")
	search.Stub = lookErr == nil && isGitStub(current)

	var programs, seen []string
	if lookErr == nil {
		seen = append(seen, gitInstallation(current))
	}
	directories := append(filepath.SplitList(os.Getenv("PATH")), currentGitDirectories()...)
	for _, directory := range directories {
		if !filepath.IsAbs(directory) {
			continue
		}
		program, err := CheckGitPath(filepath.Join(directory, gitProgramName()))
		if err != nil {
			continue
		}
		// Scoop's shim starts the Git in its apps folder, which is found itself.
		if strings.Contains(strings.ToLower(program), `\scoop\shims\`) {
			continue
		}
		// Apple's program and the one in its tools are the same Git.
		if runtime.GOOS == "darwin" && strings.Contains(program, "/Developer/") && !search.Stub {
			continue
		}
		key := gitInstallation(program)
		if !slices.Contains(seen, key) {
			seen, programs = append(seen, key), append(programs, program)
		}
	}
	found := make([]GitInfo, len(programs))
	var reads sync.WaitGroup
	for i, program := range programs {
		reads.Go(func() { found[i] = readGit(ctx, program) })
	}
	reads.Wait()
	search.Others = slices.DeleteFunc(found, func(info GitInfo) bool { return !info.Installed })
	return search
}
